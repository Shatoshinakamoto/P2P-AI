// statefile_test.go: GATEWAY_STATE_FILE persistence of API keys and usage.
//
// Covers: keys survive a restart; the file is owner-only and replaced atomically; a failed
// save is retried instead of dropped; a corrupt or oversized file stops start-up instead of
// being silently overwritten; a stored record can never replace the root admin key.
package gateway

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestStateFileRoundTrip: a key created through the admin API works after a restart, and
// the file holds the digest only, with owner-only permissions.
func TestStateFileRoundTrip(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	e := setup(t, func(c *Config) { c.StateFile = state })
	r := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "web", "monthly_token_cap": 1000})
	eq(t, r.status, 201, "create key")
	secret, _ := r.json["key"].(string)
	if secret == "" {
		t.Fatal("no key returned")
	}
	e.gw.Keys.Save()

	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatal("secret written to the state file (CWE-256)")
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(state)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("state file mode %o, want 600", fi.Mode().Perm())
		}
	}
	// No temporary file is left behind.
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(state), ".state.json.*.tmp")); len(m) != 0 {
		t.Fatalf("temporary files left: %v", m)
	}

	e2 := setup(t, func(c *Config) { c.StateFile = state })
	if err := e2.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	eq(t, e2.call("GET", "/v1/usage", secret, nil).status, 200, "key works after restart")
}

// TestStateFileSaveRetries: a save that fails (here: the directory does not exist yet) keeps
// the changes and succeeds on a later tick, instead of losing them silently.
func TestStateFileSaveRetries(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "later")
	state := filepath.Join(dir, "state.json")
	e := setup(t, func(c *Config) { c.StateFile = state })
	_, secret, err := e.gw.Keys.Create("web", "user", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.gw.Keys.Save()
	if _, err := os.Stat(state); err == nil {
		t.Fatal("save cannot have succeeded without the directory")
	}
	if !e.gw.Keys.dirty {
		t.Fatal("failed save dropped the pending changes")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	e.gw.Keys.Save()
	e2 := setup(t, func(c *Config) { c.StateFile = state })
	eq(t, e2.call("GET", "/v1/usage", secret, nil).status, 200, "key saved on retry")
}

// TestStateFileUnreadableStopsStartup: a corrupt or oversized file must stop the gateway and
// stay untouched, so the operator can repair it (fail closed).
func TestStateFileUnreadableStopsStartup(t *testing.T) {
	saved := maxStateFileBytes
	maxStateFileBytes = 4096 // keep the oversized case small and fast
	t.Cleanup(func() { maxStateFileBytes = saved })
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"corrupt", []byte(`{"keys": [`)},
		{"oversized", append([]byte(`{"keys":[],"usage":{},"x":"`), make([]byte, maxStateFileBytes)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := filepath.Join(t.TempDir(), "state.json")
			if err := os.WriteFile(state, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			e := setup(t, func(c *Config) { c.StateFile, c.Listen = state, "127.0.0.1:0" })
			err := e.gw.InitErr()
			if err == nil || !strings.Contains(err.Error(), "GATEWAY_STATE_FILE") {
				t.Fatalf("start-up must fail on a %s state file, got %v", tc.name, err)
			}
			if err := e.gw.ListenAndServe(); err == nil || !strings.Contains(err.Error(), "GATEWAY_STATE_FILE") {
				t.Fatalf("ListenAndServe must refuse to start, got %v", err)
			}
			// Serve must refuse too, and release the listener it was given.
			ln, lerr := net.Listen("tcp", "127.0.0.1:0")
			if lerr != nil {
				t.Fatal(lerr)
			}
			if err := e.gw.Serve(ln); err == nil || !strings.Contains(err.Error(), "GATEWAY_STATE_FILE") {
				t.Fatalf("Serve must refuse to start, got %v", err)
			}
			// A closed listener fails Accept at once; an open one would time out (bounded, so a
			// regression fails instead of hanging).
			_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
			c, aerr := ln.Accept()
			if aerr == nil {
				c.Close()
			}
			if ne, ok := aerr.(net.Error); aerr == nil || (ok && ne.Timeout()) {
				t.Fatal("refused Serve left the listener open")
			}
			e.gw.Close() // runs Save: must not overwrite the file
			got, _ := os.ReadFile(state)
			if len(got) != len(tc.data) {
				t.Fatal("unreadable state file was overwritten")
			}
		})
	}
}

// TestStateFileCannotReplaceRootKey: a stored record named admin-root (Save never writes
// one) is ignored, so GATEWAY_ADMIN_KEY keeps working and the stored digest does not.
func TestStateFileCannotReplaceRootKey(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	other := "p2p-not-the-admin-key-but-stored-as-root"
	rec := `{"keys":[{"id":"admin-root","name":"root","role":"admin","hash":"` + sha256Hex([]byte(other)) + `"}],"usage":{}}`
	if err := os.WriteFile(state, []byte(rec), 0o600); err != nil {
		t.Fatal(err)
	}
	e := setup(t, func(c *Config) { c.StateFile = state })
	if err := e.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	eq(t, e.call("GET", "/v1/admin/keys", adminKey, nil).status, 200, "GATEWAY_ADMIN_KEY still admin")
	if s := e.call("GET", "/v1/admin/keys", other, nil).status; s != 401 && s != 403 {
		t.Fatalf("stored admin-root record accepted: %d", s)
	}
}
