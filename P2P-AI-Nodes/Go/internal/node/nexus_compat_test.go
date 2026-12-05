package node

// nexus_compat_test.go — Pass 8 (ADR-054): the node's side of the P2P-AI ↔ NEXUS Engine profile contract.
//
// C1: the profile's C8 limits are known to the node (config or the handshake's optional `limits` record); in "auto" a
// call over them goes straight to Ollama, in "nexus-proxy" it is refused locally; a busy handshake keeps the state.
// C2: the proxy's token-ledger headers reach the completed event as `nexus_tokens`, validated, and cannot be forged by
// a backend body.
// Security controls exercised: CWE-20 (strict shapes), CWE-400/CWE-770 (limits), CWE-117 (numbers only).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNexusHandshakeLimitsRecord(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{"profile": "p2p-ai", "profile_version": 1.0, "engine_version": "0.1.0", "service": "nexus-proxy"}
	}
	good := base()
	good["limits"] = map[string]any{"max_tokens": 8192.0, "max_body_bytes": 1048576.0, "max_concurrent": 4.0}
	info, err := parseNexusHandshake(good)
	if err != nil || info.Limits == nil || *info.Limits != (NexusLimits{MaxTokens: 8192, MaxBodyBytes: 1048576, MaxConcurrent: 4}) {
		t.Fatalf("valid limits: %#v %v", info, err)
	}
	// Every malformed record is ignored (nil), never a handshake failure and never "no limit".
	for name, lim := range map[string]any{
		"not an object":      "8192",
		"missing key":        map[string]any{"max_tokens": 8192.0, "max_body_bytes": 1048576.0},
		"fraction":           map[string]any{"max_tokens": 8192.5, "max_body_bytes": 1048576.0, "max_concurrent": 4.0},
		"string number":      map[string]any{"max_tokens": "8192", "max_body_bytes": 1048576.0, "max_concurrent": 4.0},
		"tokens above range": map[string]any{"max_tokens": 131073.0, "max_body_bytes": 1048576.0, "max_concurrent": 4.0},
		"body below range":   map[string]any{"max_tokens": 1.0, "max_body_bytes": 1023.0, "max_concurrent": 4.0},
		"zero concurrency":   map[string]any{"max_tokens": 1.0, "max_body_bytes": 1024.0, "max_concurrent": 0.0},
		"negative":           map[string]any{"max_tokens": -1.0, "max_body_bytes": 1024.0, "max_concurrent": 1.0},
	} {
		m := base()
		m["limits"] = lim
		info, err := parseNexusHandshake(m)
		if err != nil || info.Limits != nil {
			t.Fatalf("%s: limits %#v err %v", name, info, err)
		}
	}
}

func TestNexusLimitsFromHandshakeReplaceConfig(t *testing.T) {
	o, _, f := ollamaWithNexus(t, false)
	if got := o.nx.limits(); got != (NexusLimits{NexusDefaultMaxTokens, NexusDefaultMaxBodyBytes, NexusDefaultMaxConcurrent}) {
		t.Fatalf("defaults: %#v", got)
	}
	f.set(func(f *fakeNexus) {
		f.handshake["limits"] = map[string]any{"max_tokens": 8.0, "max_body_bytes": 2048.0, "max_concurrent": 2.0}
	})
	o.nx.handshake()
	if got := o.nx.limits(); got != (NexusLimits{8, 2048, 2}) {
		t.Fatalf("proxy limits: %#v", got)
	}
}

func TestNexusOverTokenLimitGoesToOllamaInAuto(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	o.nx.cfgLimits.MaxTokens = 8
	o.nx.handshake()
	// collect asks for 16 tokens: above the profile's 8, so Nexus is not even asked.
	out, err := collect(t, o, map[string]any{"prompt": "hi"})
	if err != nil || strings.Contains(out, "from-nexus") {
		t.Fatalf("out %q err %v", out, err)
	}
	if f.served() != 0 || ollamaGenerates(m) != 1 {
		t.Fatalf("nexus %d ollama %d", f.served(), ollamaGenerates(m))
	}
	if o.Engine() != ModelEngineNexusProxy {
		t.Fatal("a local limit refusal must not take Nexus out of use")
	}
}

func TestNexusOverBodyLimitGoesToOllamaInAuto(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	o.nx.cfgLimits.MaxBodyBytes = 1024
	o.nx.handshake()
	out, err := collect(t, o, map[string]any{"prompt": strings.Repeat("x", 2000)})
	if err != nil || strings.Contains(out, "from-nexus") || f.served() != 0 || ollamaGenerates(m) != 1 {
		t.Fatalf("out %q err %v nexus %d ollama %d", out, err, f.served(), ollamaGenerates(m))
	}
	// A small call still goes to Nexus.
	if out, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil || out != "from-nexus" {
		t.Fatalf("small call: %q %v", out, err)
	}
}

func TestNexusForcedOverLimitRefusedLocally(t *testing.T) {
	o, m, f := ollamaWithNexus(t, true)
	o.nx.cfgLimits.MaxTokens = 8
	if _, err := collect(t, o, map[string]any{"prompt": "hi"}); err != errNexusTokens {
		t.Fatalf("forced over the token limit: %v", err)
	}
	o.nx.cfgLimits.MaxTokens = NexusDefaultMaxTokens
	o.nx.cfgLimits.MaxBodyBytes = 1024
	if _, err := collect(t, o, map[string]any{"prompt": strings.Repeat("x", 2000)}); err != errNexusBody {
		t.Fatalf("forced over the body limit: %v", err)
	}
	if f.served() != 0 || ollamaGenerates(m) != 0 {
		t.Fatalf("nothing may be sent: nexus %d ollama %d", f.served(), ollamaGenerates(m))
	}
	if o.Engine() != ModelEngineNexusProxy {
		t.Fatal("forced engine stays nexus-proxy")
	}
}

func TestNexusConcurrencyFullGoesToOllamaInAutoOnly(t *testing.T) {
	o, m, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	o.nx.inflight.Store(int32(NexusDefaultMaxConcurrent)) // the proxy is full of this node's calls
	if out, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil || strings.Contains(out, "from-nexus") {
		t.Fatalf("auto, full: %q %v", out, err)
	}
	if f.served() != 0 || ollamaGenerates(m) != 1 {
		t.Fatalf("auto, full: nexus %d ollama %d", f.served(), ollamaGenerates(m))
	}
	if o.nx.inflight.Load() != int32(NexusDefaultMaxConcurrent) {
		t.Fatal("a refused call must not change the count")
	}
	// Forced: the count never refuses; the call is sent and the slot is given back.
	of, mf, ff := ollamaWithNexus(t, true)
	of.nx.inflight.Store(int32(NexusDefaultMaxConcurrent))
	if out, err := collect(t, of, map[string]any{"prompt": "hi"}); err != nil || out != "from-nexus" {
		t.Fatalf("forced, full: %q %v", out, err)
	}
	if ff.served() != 1 || ollamaGenerates(mf) != 0 || of.nx.inflight.Load() != int32(NexusDefaultMaxConcurrent) {
		t.Fatalf("forced: nexus %d ollama %d inflight %d", ff.served(), ollamaGenerates(mf), of.nx.inflight.Load())
	}
}

func TestNexusSlotReleasedOnEveryPath(t *testing.T) {
	o, _, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	_, _ = collect(t, o, map[string]any{"prompt": "hi"})
	f.set(func(f *fakeNexus) { f.status = 503 })
	_, _ = collect(t, o, map[string]any{"prompt": "hi"}) // falls back to Ollama
	f.set(func(f *fakeNexus) { f.status = 0 })
	res, err := o.inferDo(t.Context(), "/api/embed", map[string]any{"model": "m:1", "input": []any{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if o.nx.inflight.Load() != 1 {
		t.Fatalf("an embed answer holds its slot until closed, inflight %d", o.nx.inflight.Load())
	}
	res.Body.Close()
	res.Body.Close() // a second close must not release twice
	if o.nx.inflight.Load() != 0 {
		t.Fatalf("every slot must be given back, inflight %d", o.nx.inflight.Load())
	}
}

func TestNexusBusyHandshakeKeepsState(t *testing.T) {
	for _, status := range []int{503, 429} {
		o, _, f := ollamaWithNexus(t, false)
		o.nx.handshake()
		f.set(func(f *fakeNexus) { f.hsStatus = status })
		if o.nx.handshake() || o.Engine() != ModelEngineNexusProxy {
			t.Fatalf("%d: a busy handshake must keep Nexus in use", status)
		}
		// From "not in use", a busy answer does not bring it in either.
		o2, _, f2 := ollamaWithNexus(t, false)
		f2.set(func(f *fakeNexus) { f.hsStatus = status })
		if o2.nx.handshake() || o2.Engine() != ModelEngineOllama {
			t.Fatalf("%d: a busy handshake must not turn Nexus on", status)
		}
	}
	// Other errors still take it out of use.
	o, _, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	f.set(func(f *fakeNexus) { f.hsStatus = 500 })
	if !o.nx.handshake() || o.Engine() != ModelEngineOllama {
		t.Fatal("a 500 handshake must take Nexus out of use")
	}
}

// finalChunk runs one generate call and returns its done chunk.
func finalChunk(t *testing.T, o *Ollama) map[string]any {
	t.Helper()
	var final map[string]any
	err := o.Stream("m:1", map[string]any{"prompt": "hi"}, 16, func(ch map[string]any) bool {
		if done, _ := ch["done"].(bool); done {
			final = ch
		}
		return true
	})
	if err != nil || final == nil {
		t.Fatalf("stream: %v final %v", err, final)
	}
	return final
}

func TestNexusTokenLedgerHeaders(t *testing.T) {
	ledger := map[string]string{"X-Nexus-Original-Tokens": "900", "X-Nexus-Packed-Tokens": "300", "X-Nexus-Tokens-Saved": "600"}
	o, _, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	f.set(func(f *fakeNexus) { f.hdr = ledger })
	got, _ := finalChunk(t, o)[nexusTokensKey].(map[string]any)
	if got["original"] != int64(900) || got["packed"] != int64(300) || got["saved"] != int64(600) {
		t.Fatalf("ledger: %#v", got)
	}
	ev := map[string]any{}
	addBackendTimings(ev, finalChunk(t, o))
	if b, _ := json.Marshal(ev[nexusTokensKey]); string(b) != `{"original":900,"packed":300,"saved":600}` {
		t.Fatalf("completed event: %s", b)
	}
	for name, h := range map[string]map[string]string{
		"missing":        {"X-Nexus-Original-Tokens": "900", "X-Nexus-Packed-Tokens": "300"},
		"text":           {"X-Nexus-Original-Tokens": "900", "X-Nexus-Packed-Tokens": "300", "X-Nexus-Tokens-Saved": "lots"},
		"negative":       {"X-Nexus-Original-Tokens": "-1", "X-Nexus-Packed-Tokens": "0", "X-Nexus-Tokens-Saved": "0"},
		"too large":      {"X-Nexus-Original-Tokens": "10000000000", "X-Nexus-Packed-Tokens": "0", "X-Nexus-Tokens-Saved": "0"},
		"saved > orig":   {"X-Nexus-Original-Tokens": "10", "X-Nexus-Packed-Tokens": "0", "X-Nexus-Tokens-Saved": "11"},
		"injection text": {"X-Nexus-Original-Tokens": "9\r\nX: y", "X-Nexus-Packed-Tokens": "0", "X-Nexus-Tokens-Saved": "0"},
	} {
		f.set(func(f *fakeNexus) { f.hdr = h })
		if v, present := finalChunk(t, o)[nexusTokensKey]; present {
			t.Fatalf("%s: ledger must be left out, got %#v", name, v)
		}
	}
}

func TestNexusTokenLedgerCannotBeForgedByABody(t *testing.T) {
	forged := map[string]any{"original": 1e6, "packed": 1.0, "saved": 999999.0}
	o, _, f := ollamaWithNexus(t, false)
	o.nx.handshake()
	f.set(func(f *fakeNexus) { f.doneExtra = map[string]any{nexusTokensKey: forged} })
	if v, present := finalChunk(t, o)[nexusTokensKey]; present {
		t.Fatalf("a body field must never pass as the ledger: %#v", v)
	}
	// addBackendTimings also refuses a ledger that is not the node's own int64 form.
	ev := map[string]any{}
	addBackendTimings(ev, map[string]any{"done": true, nexusTokensKey: forged})
	if _, present := ev[nexusTokensKey]; present {
		t.Fatal("float ledger values come from a body and must be dropped")
	}
	addBackendTimings(ev, map[string]any{"done": true, nexusTokensKey: map[string]any{"original": int64(1), "packed": int64(0), "saved": int64(2)}})
	if _, present := ev[nexusTokensKey]; present {
		t.Fatal("saved above original must be dropped")
	}
}

func TestValidateNexusLimitKeys(t *testing.T) {
	dir := t.TempDir()
	tok := filepath.Join(dir, "tok")
	if err := os.WriteFile(tok, []byte(testNexusToken), 0o600); err != nil {
		t.Fatal(err)
	}
	ok := Defaults()
	ok.NexusTokenFile = tok
	if err := validateModelEngine(ok); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	for name, mut := range map[string]func(c *Config){
		"tokens 0":         func(c *Config) { c.NexusMaxTokens = 0 },
		"tokens too high":  func(c *Config) { c.NexusMaxTokens = nexusMaxTokensCap + 1 },
		"body too small":   func(c *Config) { c.NexusMaxBodyBytes = nexusMinBodyBytes - 1 },
		"body too large":   func(c *Config) { c.NexusMaxBodyBytes = nexusMaxBodyBytesCap + 1 },
		"concurrency 0":    func(c *Config) { c.NexusMaxConcurrent = 0 },
		"concurrency high": func(c *Config) { c.NexusMaxConcurrent = nexusMaxConcurrentCap + 1 },
	} {
		c := ok
		mut(&c)
		if err := validateModelEngine(c); err == nil {
			t.Fatalf("%s must be refused", name)
		}
		c.ModelEngine = ModelEngineOllama // nexus_* keys are ignored with ollama
		if err := validateModelEngine(c); err != nil {
			t.Fatalf("%s with ollama: %v", name, err)
		}
	}
}

// TestNexusRefreshResendsCapsOnRecordChange (Pass 8 G1): a proxy upgrade that keeps the engine kind but changes the
// version or the feature list (e.g. tool-calls-out going away) re-sends capabilities, so the gateway's tool routing
// (ADR-054 C3) follows; an unchanged handshake sends nothing.
func TestNexusRefreshResendsCapsOnRecordChange(t *testing.T) {
	gw, _, n := setup(t)
	f := newFakeNexus(t)
	x, err := newNexusBackend(f.URL, TLSConfig{}, false, testNexusToken, false, NexusLimits{})
	if err != nil {
		t.Fatal(err)
	}
	n.Ol.SetNexus(x)
	n.handshakeNexusNow()
	if err := n.Register(); err != nil {
		t.Fatal(err)
	}
	if _, err := n.authed("/v1/node/capabilities", n.Capabilities()); err != nil {
		t.Fatal(err)
	}
	sentFeatures := func() string {
		gw.mu.Lock()
		defer gw.mu.Unlock()
		rec, _ := gw.Caps["nexus"].(map[string]any)
		b, _ := json.Marshal(rec["features"])
		v, _ := rec["engine_version"].(string)
		return v + " " + string(b)
	}
	if got := sentFeatures(); got != `0.1.0 ["stateless","tool-calls-out"]` {
		t.Fatalf("first caps %s", got)
	}
	recheck := func() { n.nexusCheck.Store(1); n.refreshNexus() } // pretend the last check was long ago
	gw.mu.Lock()
	gw.Caps = nil
	gw.mu.Unlock()
	recheck()
	gw.mu.Lock()
	unchanged := gw.Caps == nil
	gw.mu.Unlock()
	if !unchanged {
		t.Fatal("an unchanged handshake must not re-send capabilities")
	}
	f.set(func(f *fakeNexus) {
		f.handshake["engine_version"] = "0.2.0"
		f.handshake["features"] = []any{"stateless"}
	})
	recheck()
	if got := sentFeatures(); got != `0.2.0 ["stateless"]` {
		t.Fatalf("caps after the proxy upgrade %s", got)
	}
	if n.Ol.Engine() != ModelEngineNexusProxy {
		t.Fatal("the engine kind did not change; only the record did")
	}
}

// TestNexusNotImplementedIsPerRequest (Pass 8 G3): 501 (a route this proxy build does not serve, e.g.
// pull_unavailable) falls back for the request but does not take Nexus out of use; 500/502 still do.
func TestNexusNotImplementedIsPerRequest(t *testing.T) {
	for status, down := range map[int]bool{501: false, 503: false, 500: true, 502: true} {
		o, m, f := ollamaWithNexus(t, false)
		o.nx.handshake()
		f.set(func(f *fakeNexus) { f.status = status })
		if _, err := collect(t, o, map[string]any{"prompt": "hi"}); err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if ollamaGenerates(m) != 1 {
			t.Fatalf("%d: the request must fall back to Ollama", status)
		}
		if gotDown := o.Engine() == ModelEngineOllama; gotDown != down {
			t.Fatalf("%d: taken out of use = %v, want %v", status, gotDown, down)
		}
	}
}
