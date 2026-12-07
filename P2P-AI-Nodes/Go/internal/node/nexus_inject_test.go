package node

// nexus_inject_test.go — tests for the node half of the ADR-039 M9 injection relay (nexus_inject.go): the flag goes
// only to a NEXUS proxy, the proxy's session line is allow-listed and kept on the node, inject_job reaches the proxy
// for the right job only (keyed by upstream, NIST AC-4), and hostile bodies are refused (CWE-20).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestParseInjectRequest(t *testing.T) {
	good := map[string]any{"job_id": "j1", "content": "add tests", "when": "after_answer", "as": "context", "extend_tokens": 100.0}
	if _, err := parseInjectRequest(good); err != nil {
		t.Fatal(err)
	}
	for i, bad := range []map[string]any{
		{"job_id": "j1"},
		{"job_id": "j1", "content": strings.Repeat("a", maxInjectBytes+1)},
		{"job_id": "j1", "content": "x", "when": "later"},
		{"job_id": "j1", "content": "x", "as": "system"},
		{"job_id": "j1", "content": "x", "extend_tokens": 9000.0},
		{"job_id": "j1", "content": "x", "url": "http://evil"},
	} {
		if _, err := parseInjectRequest(bad); err == nil {
			t.Fatalf("bad inject %d accepted", i)
		}
	}
}

func TestNoteInjectSessionAllowList(t *testing.T) {
	defer injects.drop("k1")
	if noteInjectSession("k1", map[string]any{"nexus_session": "../../x", "nexus_inject_mode": "native"}) != "" {
		t.Fatal("bad session id accepted")
	}
	if noteInjectSession("k1", map[string]any{"nexus_session": strings.Repeat("a", 32), "nexus_inject_mode": "evil"}) != "" {
		t.Fatal("bad mode accepted")
	}
	if noteInjectSession("k1", map[string]any{"nexus_session": strings.Repeat("a", 32), "nexus_inject_mode": "native"}) != "native" {
		t.Fatal("good session refused")
	}
}

func TestStreamPassesInjectOnlyToNexus(t *testing.T) {
	o, m, f := ollamaWithNexus(t, true)
	_ = m
	if !o.nx.handshake() {
		t.Fatal("handshake")
	}
	cmdBody := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "hi"}}, "nexus_inject": true}
	if _, err := collect(t, o, cmdBody); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	got := f.lastBody["nexus_inject"]
	f.mu.Unlock()
	if got != true {
		t.Fatalf("proxy did not get nexus_inject: %v", got)
	}
	// Plain Ollama never sees the flag.
	plain := NewMockOllama(map[string]string{"m:1": "sha256:" + strings.Repeat("a", 64)})
	t.Cleanup(plain.Close)
	po, err := NewOllamaWithPolicy(plain.URL, TLSConfig{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t, po, cmdBody); err != nil {
		t.Fatal(err)
	}
	plain.mu.Lock()
	defer plain.mu.Unlock()
	for _, r := range plain.Requests {
		if b, _ := r["body"].(map[string]any); b != nil && b["nexus_inject"] != nil {
			t.Fatal("plain Ollama got nexus_inject")
		}
	}
}

func TestInjectJobReachesTheProxy(t *testing.T) {
	gw, _, n := setup(t)
	var mu sync.Mutex
	var paths []string
	var bodies []map[string]any
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testNexusToken {
			w.WriteHeader(401)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/nexus/sessions/") {
			w.WriteHeader(404) // the handshake: not a P2P-AI profile here, which this test does not need
			return
		}
		mu.Lock()
		defer mu.Unlock()
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		paths, bodies = append(paths, r.URL.Path), append(bodies, b)
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(map[string]any{"mode": "native", "queued": true, "when": "now"})
	}))
	t.Cleanup(proxy.Close)
	x, err := newNexusBackend(proxy.URL, TLSConfig{}, false, testNexusToken, true, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	n.Ol.SetNexus(x)
	cycle(t, n)
	sid := strings.Repeat("b", 32)
	key, _ := execKey(n.Upstream(), "job-1")
	injects.put(key, injectSession{proxyID: sid, mode: "native"})
	defer injects.drop(key)
	gw.Send(cmd("i1", "inject_job", map[string]any{"job_id": "job-1", "content": "also tests", "as": "context"}), EnvOpts{})
	gw.Send(cmd("i2", "inject_job", map[string]any{"job_id": "job-2", "content": "x"}), EnvOpts{})
	gw.Send(cmd("i3", "inject_job", map[string]any{"job_id": "job-1", "content": "x", "url": "http://evil"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("i1") != nil && gw.Result("i2") != nil && gw.Result("i3") != nil })
	if gw.Result("i1")["ok"] != true || gw.Result("i1")["mode"] != "native" {
		t.Fatalf("i1 %v", gw.Result("i1"))
	}
	if errCode(gw.Result("i2")) != "not_found" || errCode(gw.Result("i3")) != "invalid_argument" {
		t.Fatalf("i2 %v i3 %v", gw.Result("i2"), gw.Result("i3"))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 1 || paths[0] != "/api/nexus/sessions/"+sid+"/inject" || bodies[0]["content"] != "also tests" || bodies[0]["as"] != "context" {
		t.Fatalf("proxy calls %v %v", paths, bodies)
	}
}
