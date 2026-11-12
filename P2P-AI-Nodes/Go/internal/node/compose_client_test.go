//go:build !windows

package node

// compose_client_test.go -- compose_up_test forwarding to a compose broker (compose_client.go).
//
// A fake broker listens on a Unix socket in a temp directory and records what the node sends. The tests check that
// the node forwards the gateway's signed envelope unchanged, relays the broker's result, applies its own
// deny-by-default and origin rules first, refuses a broker that has a network or no usable engine, runs one test
// at a time, and passes on only known error codes and fixed words.

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeCompose struct {
	mu        sync.Mutex
	network   string // reported in info; "" = "none"
	engineOK  *bool  // reported in info; nil = true
	envelopes []map[string]any
	release   chan struct{} // when non-nil, test requests block until it is closed
	answer    func(w http.ResponseWriter)
}

func (f *fakeCompose) got() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.envelopes...)
}

func startCompose(t *testing.T, f *fakeCompose) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cmp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "c.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		network, ok, rel, ans := f.network, f.engineOK, f.release, f.answer
		f.mu.Unlock()
		switch r.URL.Path {
		case "/v1/compose/info":
			if network == "" {
				network = "none"
			}
			engOK := ok == nil || *ok
			writeJSON(w, map[string]any{"version": "0.1.0", "network": network, "tools": []string{"compose_up_test"},
				"engine": map[string]any{"ok": engOK, "version": "29.0.0"}, "limits": map[string]any{"max_services": 5}})
		case "/v1/compose/test":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			env, _ := body["envelope"].(map[string]any)
			f.mu.Lock()
			f.envelopes = append(f.envelopes, env)
			f.mu.Unlock()
			if rel != nil {
				<-rel
			}
			if ans != nil {
				ans(w)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "result": map[string]any{"request_id": "ct_0123456789abcdef",
				"outcome": "passed", "services": []any{map[string]any{"name": "app", "state": "exited", "logs": "ok"}},
				"cleanup": "complete"}})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return sock
}

func composeTest(id, origin string) map[string]any {
	return cmd(id, "compose_up_test", map[string]any{"request_id": "ct_0123456789abcdef", "origin": origin,
		"compose": map[string]any{"services": map[string]any{"app": map[string]any{"image": "busybox:1.37"}}}})
}

func TestComposeTestForwardsSignedEnvelopeAndRelaysResult(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeCompose{}
	n.Cfg.ComposeSocket = startCompose(t, f)
	cycle(t, n)
	if rec := sub(gw.Caps, "compose"); str(rec, "network") != "none" {
		t.Fatalf("capabilities compose record = %v", gw.Caps["compose"])
	}
	env := gw.Envelope(composeTest("ct1", ""), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("ct1") != nil })
	r := gw.Result("ct1")
	if r["ok"] != true || str(sub(r, "result"), "outcome") != "passed" || str(sub(r, "result"), "cleanup") != "complete" {
		t.Fatalf("result = %v", r)
	}
	// SECURITY: the broker must see exactly the gateway's signed bytes, so it can verify them.
	got := f.got()
	if len(got) != 1 || str(got[0], "payload_b64") != env.PayloadB64 || str(got[0], "signature_hex") != env.SignatureHex ||
		str(got[0], "nonce_hex") != env.NonceHex {
		t.Fatalf("forwarded envelope = %v", got)
	}
}

func TestComposeTestRefusedWithoutBroker(t *testing.T) {
	gw, _, n := setup(t)
	gw.Send(composeTest("ct0", ""), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("ct0"); r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "compose_tests_disabled" {
		t.Fatalf("result = %v", r)
	}
	if _, ok := gw.Caps["compose"]; ok {
		t.Fatal("capabilities must not advertise a broker that is not configured")
	}
}

func TestComposeTestNodePolicyAppliesBeforeForwarding(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeCompose{}
	n.Cfg.ComposeSocket = startCompose(t, f)
	n.Cfg.Mode = "ADMIN_ONLY"
	gw.Send(composeTest("ct2", "public"), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("ct2"); r["ok"] != false || errMsg(r) != "origin_denied" {
		t.Fatalf("origin: %v", r)
	}
	n.Cfg.Mode = "DISABLED"
	gw.Send(composeTest("ct3", "admin"), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("ct3"); r["ok"] != false || errMsg(r) != "disabled" {
		t.Fatalf("disabled: %v", r)
	}
	n.Cfg.Mode = "PUBLIC"
	gw.Send(cmd("ct4", "compose_up_test", map[string]any{"request_id": "ct_0123456789abcdef"}), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("ct4"); r["ok"] != false || errCode(r) != "invalid_argument" {
		t.Fatalf("no compose: %v", r)
	}
	if len(f.got()) != 0 {
		t.Fatalf("the broker was reached: %v", f.got())
	}
}

// SECURITY: a broker with a network, or whose engine cannot run tests, is neither advertised nor used.
func TestComposeTestRefusesABrokerThatIsNotIsolated(t *testing.T) {
	no := false
	for name, f := range map[string]*fakeCompose{"network": {network: "attached"}, "engine": {engineOK: &no}} {
		gw, _, n := setup(t)
		n.Cfg.ComposeSocket = startCompose(t, f)
		cycle(t, n)
		if _, ok := gw.Caps["compose"]; ok {
			t.Fatalf("%s: advertised", name)
		}
		gw.Send(composeTest("ct5", ""), EnvOpts{})
		cycle(t, n)
		waitFor(t, func() bool { return gw.Result("ct5") != nil })
		if r := gw.Result("ct5"); r["ok"] != false || errCode(r) != "unavailable" || len(f.got()) != 0 {
			t.Fatalf("%s: %v (forwarded %d)", name, r, len(f.got()))
		}
	}
}

func TestComposeTestErrorsPassOnlyKnownCodes(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeCompose{}
	n.Cfg.ComposeSocket = startCompose(t, f)
	for id, c := range map[string]struct {
		body              string
		code, msg, reason string
	}{
		"ce1": {`{"ok":false,"error":{"code":"refused","message":"an image comes from a registry that this volunteer does not allow","reason":"registry"}}`, "refused", "an image comes from a registry that this volunteer does not allow", "registry"},
		"ce2": {`{"ok":false,"error":{"code":"weird_code","message":"x","reason":"Bad Reason!"}}`, "internal", "x", ""},
		"ce3": {`{"ok":false,"error":{"code":"pull_failed","message":"` + strings.Repeat("m", 300) + `","reason":"rate_limited"}}`, "pull_failed", "compose broker refused the test", "rate_limited"},
		"ce4": {`not json`, "internal", "compose broker answer invalid", ""},
	} {
		body := c.body
		f.mu.Lock()
		f.answer = func(w http.ResponseWriter) { w.WriteHeader(403); _, _ = w.Write([]byte(body)) }
		f.mu.Unlock()
		gw.Send(composeTest(id, ""), EnvOpts{})
		cycle(t, n)
		waitFor(t, func() bool { return gw.Result(id) != nil })
		r := gw.Result(id)
		if r["ok"] != false || errCode(r) != c.code || errMsg(r) != c.msg || str(r, "error_reason") != c.reason {
			t.Errorf("%s: %v", id, r)
		}
	}
}

func TestComposeTestOneAtATime(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeCompose{release: make(chan struct{})}
	n.Cfg.ComposeSocket = startCompose(t, f)
	gw.Send(composeTest("cb1", ""), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return len(f.got()) == 1 })
	gw.Send(composeTest("cb2", ""), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("cb2"); r["ok"] != false || errCode(r) != "resource_exhausted" {
		t.Fatalf("second test: %v", r)
	}
	close(f.release)
	waitFor(t, func() bool { return gw.Result("cb1") != nil })
	waitFor(t, func() bool { return !n.composeBusy.Load() })
}

func TestComposeSocketConfigValidation(t *testing.T) {
	parse := func(sock string) (Config, error) {
		raw, _ := json.Marshal(map[string]any{"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1",
			"gateway_public_key_hex": hexStr(make([]byte, 32)), "compose_socket": sock})
		return ParseConfig(raw)
	}
	if c, err := parse("/run/p2p-compose/../p2p-compose/compose.sock"); err != nil || c.ComposeSocket != "/run/p2p-compose/compose.sock" {
		t.Fatalf("valid compose_socket: %v %q", err, c.ComposeSocket)
	}
	for _, bad := range []string{"relative.sock", "/" + strings.Repeat("a", 120)} {
		if _, err := parse(bad); err == nil {
			t.Fatalf("compose_socket %q accepted", bad)
		}
	}
}
