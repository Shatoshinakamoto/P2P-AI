package node

// nexus_backend_test.go — ADR-038 E1: the node prefers a NEXUS Engine proxy for inference when its P2P-AI profile
// handshake answers, falls back to Ollama, and never leaks the profile token.
//
// The fake proxy below answers like nexus-engine's profile gate (docs/features/p2p-ai-profile.md C4-C6): bearer token
// on every route, the handshake at /nexus/p2p/profile, Ollama-format NDJSON on /api/chat and /api/generate.

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const testNexusToken = "nexus-test-token-0123456789abcdef0123456789"

type fakeNexus struct {
	*httptest.Server
	mu        sync.Mutex
	handshake map[string]any    // nil = 404 (profile off)
	status    int               // non-zero: every inference route answers this status
	calls     []string          // inference paths served
	badAuth   int               // requests without the right bearer token
	hsStatus  int               // non-zero: the handshake answers this status (ADR-054 C1 busy handling)
	hdr       map[string]string // extra headers on inference answers (the token-ledger headers, ADR-054 C2)
	doneExtra map[string]any    // extra fields in the final (done) chunk, e.g. a forged nexus_tokens
	lastBody  map[string]any    // the last inference request body (LIC-10b pass-through checks)
}

func newFakeNexus(t *testing.T) *fakeNexus {
	f := &fakeNexus{handshake: map[string]any{"profile": "p2p-ai", "profile_version": 1, "engine_version": "0.1.0",
		"service": "nexus-proxy", "features": []any{"stateless", "tool-calls-out"}}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+testNexusToken {
			f.badAuth++
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case nexusHandshakePath:
			if f.hsStatus != 0 {
				w.WriteHeader(f.hsStatus)
				return
			}
			if f.handshake == nil {
				w.WriteHeader(404)
				return
			}
			writeJSON(w, f.handshake)
		case "/api/chat", "/api/generate", "/api/embed":
			f.calls = append(f.calls, r.URL.Path)
			f.lastBody = nil
			_ = json.NewDecoder(r.Body).Decode(&f.lastBody)
			if f.status != 0 {
				w.WriteHeader(f.status)
				return
			}
			for k, v := range f.hdr {
				w.Header().Set(k, v)
			}
			done := map[string]any{"done": true, "eval_count": 1}
			for k, v := range f.doneExtra {
				done[k] = v
			}
			switch r.URL.Path {
			case "/api/chat":
				writeND(w, map[string]any{"message": map[string]any{"role": "assistant", "content": "from-nexus"}, "done": false}, done)
			case "/api/generate":
				writeND(w, map[string]any{"response": "from-nexus", "done": false}, done)
			default:
				writeJSON(w, map[string]any{"embeddings": [][]float64{{9, 9}}, "prompt_eval_count": 2})
			}
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeNexus) set(fn func(f *fakeNexus)) { f.mu.Lock(); fn(f); f.mu.Unlock() }
func (f *fakeNexus) served() int               { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) }

// ollamaWithNexus builds an Ollama client on a mock Ollama with the fake proxy attached.
func ollamaWithNexus(t *testing.T, forced bool) (*Ollama, *MockOllama, *fakeNexus) {
	t.Helper()
	m := NewMockOllama(map[string]string{"m:1": "sha256:" + strings.Repeat("a", 64)})
	t.Cleanup(m.Close)
	o, err := NewOllamaWithPolicy(m.URL, TLSConfig{}, false)
	if err != nil {
		t.Fatal(err)
	}
	f := newFakeNexus(t)
	x, err := newNexusBackend(f.URL, TLSConfig{}, false, testNexusToken, forced, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	o.SetNexus(x)
	return o, m, f
}

func ollamaGenerates(m *MockOllama) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := 0
	for _, r := range m.Requests {
		if p, _ := r["path"].(string); p == "/api/generate" || p == "/api/chat" || p == "/api/embed" {
			c++
		}
	}
	return c
}

func collect(t *testing.T, o *Ollama, cmd map[string]any) (string, error) {
	t.Helper()
	var b strings.Builder
	err := o.Stream("m:1", cmd, 16, func(ch map[string]any) bool {
		b.WriteString(str(ch, "response"))
		b.WriteString(str(sub(ch, "message"), "content"))
		return true
	})
	return b.String(), err
}

func TestNexusHandshakeAccepted(t *testing.T) {
	o, _, _ := ollamaWithNexus(t, false)
	if o.Engine() != ModelEngineOllama {
		t.Fatal("before the handshake the engine must be ollama")
	}
	if !o.nx.handshake() {
		t.Fatal("handshake should change the state")
	}
	info := o.NexusInfo()
	if o.Engine() != ModelEngineNexusProxy || info == nil || info.EngineVersion != "0.1.0" || len(info.Features) != 2 {
		t.Fatalf("engine %s info %#v", o.Engine(), info)
	}
}

func TestNexusHandshakeShapes(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{"profile": "p2p-ai", "profile_version": 1.0, "engine_version": "0.1.0", "service": "nexus-proxy"}
	}
	if _, err := parseNexusHandshake(good()); err != nil {
		t.Fatalf("good handshake refused: %v", err)
	}
	bad := map[string]func(m map[string]any){
		"wrong profile":     func(m map[string]any) { m["profile"] = "other" },
		"profile v2":        func(m map[string]any) { m["profile_version"] = 2.0 },
		"version as string": func(m map[string]any) { m["profile_version"] = "1" },
		"runtime service":   func(m map[string]any) { m["service"] = "nexus-runtime" },
		"missing version":   func(m map[string]any) { delete(m, "engine_version") },
		"version injection": func(m map[string]any) { m["engine_version"] = "1.0\nFAKE LOG LINE" },
		"long version":      func(m map[string]any) { m["engine_version"] = strings.Repeat("1", 65) },
		"features not list": func(m map[string]any) { m["features"] = "x" },
		"feature markup":    func(m map[string]any) { m["features"] = []any{"<script>"} },
		"feature number":    func(m map[string]any) { m["features"] = []any{1.0} },
		"too many features": func(m map[string]any) {
			l := []any{}
			for i := 0; i <= maxNexusFeatures; i++ {
				l = append(l, "f"+strings.Repeat("x", i%10))
			}
			m["features"] = l
		},
	}
	for name, mut := range bad {
		m := good()
		mut(m)
		if _, err := parseNexusHandshake(m); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestNexusProfileOffStaysOnOllama(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	f.set(func(f *fakeNexus) { f.handshake = nil })
	o.nx.handshake()
	if o.Engine() != ModelEngineOllama || o.NexusInfo() != nil {
		t.Fatal("a 404 handshake must leave Nexus out of use")
	}
	if out, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil || strings.Contains(out, "from-nexus") {
		t.Fatalf("out %q err %v", out, err)
	}
	if f.served() != 0 || ollamaGenerates(m) != 1 {
		t.Fatalf("nexus served %d, ollama %d", f.served(), ollamaGenerates(m))
	}
}

func TestNexusServesInferenceWhenUp(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	out, err := collect(t, o, map[string]any{"prompt": "hi"})
	if err != nil || out != "from-nexus" {
		t.Fatalf("generate: out %q err %v", out, err)
	}
	out, err = collect(t, o, map[string]any{"messages": []any{map[string]any{"role": "user", "content": "hi"}}})
	if err != nil || out != "from-nexus" {
		t.Fatalf("chat: out %q err %v", out, err)
	}
	vecs, pt, err := o.Embed(map[string]any{"model": "m:1", "input": []any{"a"}}, time.Second)
	if err != nil || len(vecs) != 1 || vecs[0][0] != 9 || pt != 2 {
		t.Fatalf("embed: %v %d %v", vecs, pt, err)
	}
	if f.served() != 3 || ollamaGenerates(m) != 0 {
		t.Fatalf("nexus served %d, ollama %d", f.served(), ollamaGenerates(m))
	}
	if f.badAuth != 0 {
		t.Fatal("every call must carry the bearer token")
	}
}

func TestNexusFailureFallsBackAndMarksDown(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	f.set(func(f *fakeNexus) { f.status = 500 })
	out, err := collect(t, o, map[string]any{"prompt": "hi"})
	if err != nil || strings.Contains(out, "from-nexus") {
		t.Fatalf("fallback: out %q err %v", out, err)
	}
	if ollamaGenerates(m) != 1 || o.Engine() != ModelEngineOllama {
		t.Fatalf("ollama %d engine %s", ollamaGenerates(m), o.Engine())
	}
	// Down: the next call goes straight to Ollama without trying Nexus.
	_, _ = collect(t, o, map[string]any{"prompt": "hi"})
	if f.served() != 1 {
		t.Fatalf("nexus tried %d times while down", f.served())
	}
	// A good handshake brings it back.
	f.set(func(f *fakeNexus) { f.status = 0 })
	if !o.nx.handshake() || o.Engine() != ModelEngineNexusProxy {
		t.Fatal("handshake must bring Nexus back")
	}
}

func TestNexusBusyFallsBackWithoutMarkingDown(t *testing.T) {
	for _, status := range []int{503, 400, 404, 413} {
		o, m, f := ollamaWithNexus(t, false)
		o.nx.handshake()
		f.set(func(f *fakeNexus) { f.status = status })
		if _, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if ollamaGenerates(m) != 1 || o.Engine() != ModelEngineNexusProxy {
			t.Fatalf("%d: ollama %d engine %s", status, ollamaGenerates(m), o.Engine())
		}
	}
}

func TestNexusWrongTokenMarksDown(t *testing.T) {
	o, _, _ := ollamaWithNexus(t, false)
	o.nx.handshake()
	o.nx.auth = map[string]string{"Authorization": "Bearer wrong-token-wrong-token-wrong-token-00"}
	if _, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil {
		t.Fatal(err)
	}
	if o.Engine() != ModelEngineOllama {
		t.Fatal("a 401 must take Nexus out of use")
	}
}

func TestNexusForcedHasNoFallback(t *testing.T) {
	o, m, f := ollamaWithNexus(t, true)
	if o.Engine() != ModelEngineNexusProxy {
		t.Fatal("a forced engine is nexus-proxy even before the handshake")
	}
	f.set(func(f *fakeNexus) { f.status = 500 })
	if _, err := collect(t, o, map[string]any{"prompt": "hi"}); err == nil {
		t.Fatal("forced nexus-proxy must fail, not fall back")
	}
	if _, _, err := o.Embed(map[string]any{"model": "m:1", "input": []any{"a"}}, time.Second); err == nil {
		t.Fatal("forced embed must fail, not fall back")
	}
	if ollamaGenerates(m) != 0 {
		t.Fatal("forced nexus-proxy must never send inference to Ollama")
	}
}

func TestNexusTokenNeverLogged(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	o, _, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	f.set(func(f *fakeNexus) { f.status = 500 })
	_, _ = collect(t, o, map[string]any{"prompt": "hi"})
	f.set(func(f *fakeNexus) { f.handshake = map[string]any{"profile": "x"} })
	o.nx.handshake()
	f.Close()
	o.nx.handshake()
	if strings.Contains(buf.String(), testNexusToken) {
		t.Fatal("the token reached the log")
	}
	if !strings.Contains(buf.String(), "model engine: NEXUS Engine proxy") {
		t.Fatalf("state changes should be logged: %q", buf.String())
	}
}

func TestReadNexusToken(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "tok")
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if tok, err := ReadNexusToken(write(testNexusToken + "\n")); err != nil || tok != testNexusToken {
		t.Fatalf("good token: %q %v", tok, err)
	}
	for name, v := range map[string]string{"short": "abc", "space": strings.Repeat("a", 20) + " " + strings.Repeat("b", 20),
		"newline inside": strings.Repeat("a", 20) + "\r\nX-Evil: 1" + strings.Repeat("b", 20), "long": strings.Repeat("a", 4097)} {
		_, err := ReadNexusToken(write(v))
		if err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "aaaa") {
			t.Errorf("%s: error echoes the token", name)
		}
	}
	if _, err := ReadNexusToken(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing file accepted")
	}
	if tok, err := ReadNexusToken(""); err != nil || tok != "" {
		t.Error("empty path must mean no token")
	}
}

func TestValidateModelEngine(t *testing.T) {
	base := Defaults()
	if err := validateModelEngine(base); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	cases := map[string]func(c *Config){
		"runtime reserved":    func(c *Config) { c.ModelEngine = ModelEngineNexusRuntime },
		"unknown engine":      func(c *Config) { c.ModelEngine = "vllm" },
		"forced needs token":  func(c *Config) { c.ModelEngine = ModelEngineNexusProxy },
		"metadata address":    func(c *Config) { c.NexusURL = "http://169.254.169.254:11435" },
		"remote without opt":  func(c *Config) { c.NexusURL = "https://8.8.8.8:11435" },
		"not http":            func(c *Config) { c.NexusURL = "file:///etc/passwd" },
		"empty url":           func(c *Config) { c.NexusURL = "" },
		"tls on plain http":   func(c *Config) { c.NexusTLS.PinSHA256 = strings.Repeat("a", 64) },
		"userinfo in the url": func(c *Config) { c.NexusURL = "http://user:pw@127.0.0.1:11435" },
	}
	for name, mut := range cases {
		c := base
		mut(&c)
		if err := validateModelEngine(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c := base
	c.ModelEngine, c.NexusURL = ModelEngineOllama, "http://169.254.169.254" // nexus_* ignored with ollama
	if err := validateModelEngine(c); err != nil {
		t.Errorf("ollama engine should ignore nexus_url: %v", err)
	}
	c = base
	c.ModelEngine, c.NexusTokenFile = ModelEngineNexusProxy, "tok"
	if err := validateModelEngine(c); err != nil {
		t.Errorf("forced with token: %v", err)
	}
}

func TestCapabilitiesReportTheModelEngine(t *testing.T) {
	_, _, n := setup(t)
	if n.Capabilities()["model_engine"] != ModelEngineOllama {
		t.Fatalf("model_engine = %v", n.Capabilities()["model_engine"])
	}
	if _, has := n.Capabilities()["nexus"]; has {
		t.Fatal("no nexus record without Nexus")
	}
	f := newFakeNexus(t)
	x, err := newNexusBackend(f.URL, TLSConfig{}, false, testNexusToken, false, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	n.Ol.SetNexus(x)
	n.handshakeNexusNow()
	caps := n.Capabilities()
	rec, _ := caps["nexus"].(map[string]any)
	if caps["model_engine"] != ModelEngineNexusProxy || rec["engine_version"] != "0.1.0" || rec["profile_version"] != 1 {
		t.Fatalf("caps %v %#v", caps["model_engine"], rec)
	}
	for k, v := range caps {
		if strings.Contains(strings.ToLower(k), "token") || strings.Contains(toJSON(v), testNexusToken) {
			t.Fatalf("capabilities carry the token under %s", k)
		}
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// TestNexusLiveProxy runs against a real nexus-proxy in its P2P-AI profile when P2P_NEXUS_LIVE_URL and
// P2P_NEXUS_LIVE_TOKEN_FILE are set (skipped otherwise). The proxy's Ollama must serve P2P_NEXUS_LIVE_MODEL (default
// llama3.2:1b), or run with NEXUS_MOCK_OLLAMA=1. It checks the handshake, a streamed generate, a streamed chat and an
// embed through the real profile gate, and that the node sends nothing to its own Ollama meanwhile.
func TestNexusLiveProxy(t *testing.T) {
	base, tokFile := os.Getenv("P2P_NEXUS_LIVE_URL"), os.Getenv("P2P_NEXUS_LIVE_TOKEN_FILE")
	if base == "" || tokFile == "" {
		t.Skip("set P2P_NEXUS_LIVE_URL and P2P_NEXUS_LIVE_TOKEN_FILE to run against a real nexus-proxy")
	}
	model := os.Getenv("P2P_NEXUS_LIVE_MODEL")
	if model == "" {
		model = "llama3.2:1b"
	}
	tok, err := ReadNexusToken(tokFile)
	if err != nil {
		t.Fatal(err)
	}
	m := NewMockOllama(map[string]string{})
	t.Cleanup(m.Close)
	o, err := NewOllamaWithPolicy(m.URL, TLSConfig{}, false)
	if err != nil {
		t.Fatal(err)
	}
	x, err := newNexusBackend(base, TLSConfig{}, false, tok, false, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	o.SetNexus(x)
	x.handshake()
	info := o.NexusInfo()
	if info == nil || o.Engine() != ModelEngineNexusProxy {
		t.Fatal("the real proxy did not pass the handshake")
	}
	t.Logf("nexus engine %s, features %v", info.EngineVersion, info.Features)
	for name, cmd := range map[string]map[string]any{
		"generate": {"prompt": "Say hi."},
		"chat":     {"messages": []any{map[string]any{"role": "user", "content": "Say hi."}}},
	} {
		var b strings.Builder
		chunks := 0
		err := o.Stream(model, cmd, 32, func(ch map[string]any) bool {
			chunks++
			b.WriteString(str(ch, "response"))
			b.WriteString(str(sub(ch, "message"), "content"))
			return true
		})
		if err != nil || chunks == 0 {
			t.Fatalf("%s: err %v, %d chunks", name, err, chunks)
		}
		t.Logf("%s: %d chunks, %d characters", name, chunks, b.Len())
	}
	if _, _, err := o.Embed(map[string]any{"model": model, "input": []any{"hello"}}, 30*time.Second); err != nil {
		t.Logf("embed through nexus: %v (the model may not embed; a 4xx falls back by design)", err)
	}
	if o.Engine() != ModelEngineNexusProxy {
		t.Fatal("the real proxy was taken out of use")
	}
	if n := ollamaGenerates(m); n != 0 {
		t.Logf("%d call(s) fell back to the node's own Ollama", n)
	}
}
