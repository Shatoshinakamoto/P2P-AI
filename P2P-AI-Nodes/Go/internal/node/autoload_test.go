package node

// autoload_test.go -- tests for the opt-in auto_load behaviour (NODE-SPEC section 10).
//
// Security: auto_load must only ever load a model the operator both allowed and installed,
// must never pull, and must be off unless configured (deny by default, NIST SP 800-53 CM-7).

import (
	"os"
	"path/filepath"
	"testing"
)

// The Docker recovery stage: the provider Ollama restarted, so nothing is loaded. With
// auto_load the node loads its allowed, installed model again by itself.
func TestAutoLoadRecoversAfterOllamaRestart(t *testing.T) {
	gw, ol, n := setup(t)
	_ = gw
	n.Cfg.AutoLoad = true
	n.Cfg.AllowedModels = []string{"not-installed:1", "llama3.2:3b"}
	cycle(t, n)
	waitFor(t, func() bool { ol.mu.Lock(); defer ol.mu.Unlock(); return ol.Loaded["llama3.2:3b"] })
	n.wg.Wait()
	ol.mu.Lock()
	loaded := len(ol.Loaded)
	ol.mu.Unlock()
	if loaded != 1 {
		t.Fatalf("auto_load loaded %d models, want exactly 1", loaded)
	}
	// Simulate the Ollama restart: everything is unloaded; the next cycle loads it again.
	ol.mu.Lock()
	ol.Loaded = map[string]bool{}
	ol.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { ol.mu.Lock(); defer ol.mu.Unlock(); return ol.Loaded["llama3.2:3b"] })
}

func TestAutoLoadOffByDefaultAndNeverPulls(t *testing.T) {
	_, ol, n := setup(t)
	if n.Cfg.AutoLoad {
		t.Fatal("auto_load must default to false")
	}
	cycle(t, n)
	n.wg.Wait()
	ol.mu.Lock()
	if len(ol.Loaded) != 0 {
		t.Fatalf("a model was loaded with auto_load off: %v", ol.Loaded)
	}
	ol.mu.Unlock()

	// On, but the only allowed model is not installed: nothing is pulled or loaded.
	n.Cfg.AutoLoad, n.Cfg.AllowPull = true, true
	n.Cfg.AllowedModels = []string{"evil-model:1"}
	cycle(t, n)
	n.wg.Wait()
	ol.mu.Lock()
	defer ol.mu.Unlock()
	if _, pulled := ol.Installed["evil-model:1"]; pulled || len(ol.Loaded) != 0 {
		t.Fatalf("auto_load pulled or loaded a model that was not installed: %v %v", ol.Installed, ol.Loaded)
	}
}

func TestAutoLoadSkippedWhenNoModelSlots(t *testing.T) {
	_, ol, n := setup(t)
	n.Cfg.AutoLoad, n.Cfg.MaxLoadedModels = true, 0
	n.Cfg.AllowedModels = []string{"llama3.2:1b"}
	cycle(t, n)
	n.wg.Wait()
	ol.mu.Lock()
	defer ol.mu.Unlock()
	if len(ol.Loaded) != 0 {
		t.Fatal("auto_load loaded a model although max_loaded_models is 0")
	}
}

func TestAutoLoadConfigParsed(t *testing.T) {
	c, err := ParseConfig([]byte(`{"node_name":"n","gateway_url":"http://g","gateway_id":"g",` +
		`"gateway_public_key_hex":"` + hexStr(make([]byte, 32)) + `","auto_load":true}`))
	if err != nil || !c.AutoLoad {
		t.Fatalf("auto_load not parsed: %v %v", c.AutoLoad, err)
	}
	if _, err := ParseConfig([]byte(`{"node_name":"n","gateway_url":"http://g","gateway_id":"g",` +
		`"gateway_public_key_hex":"` + hexStr(make([]byte, 32)) + `","auto_load":"yes"}`)); err == nil {
		t.Fatal("non-boolean auto_load accepted")
	}
}

// enroll_token_file: the gateway enrollment token is read from its own file and sent on hello
// only. Security: malformed or unreadable files fail closed (CWE-798, CWE-113).
func TestReadEnrollToken(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if tok, err := ReadEnrollToken(""); err != nil || tok != "" {
		t.Fatalf("empty path = %q %v", tok, err)
	}
	if tok, err := ReadEnrollToken(write("ok", "  enroll-token-0123456789\n")); err != nil || tok != "enroll-token-0123456789" {
		t.Fatalf("valid token = %q %v", tok, err)
	}
	for name, content := range map[string]string{"short": "too-short", "space": "enroll token 0123456789",
		"newline": "enroll-token-0123\r\nX-Evil: 1"} {
		if _, err := ReadEnrollToken(write(name, content)); err == nil {
			t.Fatalf("%s token accepted", name)
		}
	}
	if _, err := ReadEnrollToken(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing token file accepted")
	}
	_, _, n := setup(t)
	if n.helloHdr() != nil {
		t.Fatal("hello header sent without a token")
	}
	n.Cfg.EnrollTokenFile = write("bad", "x")
	if _, err := NewNode(n.Cfg); err == nil {
		t.Fatal("NewNode accepted a malformed enroll_token_file")
	}
	n.Cfg.EnrollTokenFile = write("good", "enroll-token-0123456789")
	n2, err := NewNode(n.Cfg)
	if err != nil {
		t.Fatal(err)
	}
	if h := n2.helloHdr(); h["Authorization"] != "Bearer enroll-token-0123456789" {
		t.Fatalf("hello header = %v", h)
	}
}
