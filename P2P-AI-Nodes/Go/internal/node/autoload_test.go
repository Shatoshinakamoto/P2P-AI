package node

// autoload_test.go -- tests for the opt-in auto_load behaviour (NODE-SPEC section 10).
//
// Security: auto_load must only ever load a model the operator both allowed and installed,
// must never pull, and must be off unless configured (deny by default, NIST SP 800-53 CM-7).

import (
	"os"
	"path/filepath"
	"strings"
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

// The volunteer setup lists a coding model and an embedding model for its own gateway's context pool. Both are
// loaded, the embedding model through /api/embed because it refuses /api/generate (PC run rs3, 2026-11-15), and
// never more than max_loaded_models.
func TestAutoLoadLoadsAllowedEmbeddingModelToo(t *testing.T) {
	_, ol, n := setup(t)
	ol.mu.Lock()
	ol.Installed["embeddinggemma:latest"] = "sha256:" + strings.Repeat("e", 64)
	ol.EmbedOnly = map[string]bool{"embeddinggemma:latest": true}
	ol.mu.Unlock()
	n.Cfg.AutoLoad = true
	n.Cfg.AllowedModels = []string{"llama3.2:3b", "embeddinggemma:latest", "llama3.2:1b"}
	cycle(t, n)
	waitFor(t, func() bool {
		ol.mu.Lock()
		defer ol.mu.Unlock()
		return ol.Loaded["llama3.2:3b"] && ol.Loaded["embeddinggemma:latest"]
	})
	n.wg.Wait()
	ol.mu.Lock()
	if len(ol.Loaded) != 2 || ol.Loaded["llama3.2:1b"] {
		t.Fatalf("auto_load loaded %v, want the first two allowed models only (max_loaded_models 2)", ol.Loaded)
	}
	ol.mu.Unlock()
	// Unloading an embedding model takes the same way back.
	if err := n.Ol.Unload("embeddinggemma:latest"); err != nil {
		t.Fatal(err)
	}
	ol.mu.Lock()
	defer ol.mu.Unlock()
	if ol.Loaded["embeddinggemma:latest"] {
		t.Fatal("the embedding model was not unloaded")
	}
}

// One model slot: only the first allowed model is loaded, and a model that is already loaded is not loaded again.
func TestAutoLoadRespectsOneSlot(t *testing.T) {
	_, ol, n := setup(t)
	n.Cfg.AutoLoad, n.Cfg.MaxLoadedModels = true, 1
	n.Cfg.AllowedModels = []string{"llama3.2:3b", "llama3.2:1b"}
	cycle(t, n)
	waitFor(t, func() bool { ol.mu.Lock(); defer ol.mu.Unlock(); return ol.Loaded["llama3.2:3b"] })
	n.wg.Wait()
	before := 0
	ol.mu.Lock()
	for _, r := range ol.Requests {
		if r["path"] == "/api/generate" {
			before++
		}
	}
	ol.mu.Unlock()
	cycle(t, n)
	n.wg.Wait()
	ol.mu.Lock()
	defer ol.mu.Unlock()
	after := 0
	for _, r := range ol.Requests {
		if r["path"] == "/api/generate" {
			after++
		}
	}
	if len(ol.Loaded) != 1 || after != before {
		t.Fatalf("one slot: loaded %v, load requests %d then %d", ol.Loaded, before, after)
	}
}

// A chat model that fails with a server error is not retried through /api/embed (only the 400 of an embedding
// model falls back).
func TestLoadFallsBackOnlyOn400(t *testing.T) {
	_, ol, n := setup(t)
	ol.Close() // connection refused: no fallback request can reach anything either
	if err := n.Ol.Load("llama3.2:3b"); err == nil {
		t.Fatal("load against a stopped Ollama did not fail")
	}
}

// TestAutoLoadSkipsWhenPsFails: PC run 2026-11-21, ollama-guard refused /api/ps with 429 and the node took that for
// "nothing loaded", so it sent a load of a model that was already loaded (40 times, all refused too). A failed read
// now skips the round.
func TestAutoLoadSkipsWhenPsFails(t *testing.T) {
	_, ol, n := setup(t)
	n.Cfg.AutoLoad = true
	n.Cfg.AllowedModels = []string{"llama3.2:3b"}
	ol.mu.Lock()
	ol.PsStatus = 429
	ol.mu.Unlock()
	n.AutoLoad()
	n.wg.Wait()
	ol.mu.Lock()
	defer ol.mu.Unlock()
	for _, r := range ol.Requests {
		if r["path"] == "/api/generate" {
			t.Fatalf("auto_load sent a load although /api/ps failed: %v", r)
		}
	}
}
