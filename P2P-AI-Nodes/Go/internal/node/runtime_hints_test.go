package node

// runtime_hints_test.go - ADR-048 opt-in runtime pieces (runtime_hints.go): context buckets (D32), the result copy on
// request (A6), concurrency from OLLAMA_NUM_PARALLEL (A7) and kv_bytes_per_token (D2). Security cases: a bucket never
// exceeds max_context_tokens (CWE-770); malformed settings and hostile backend numbers are refused or dropped (CWE-20,
// CWE-190).

import (
	"strings"
	"testing"
	"time"
)

func TestPickCtx(t *testing.T) {
	for _, c := range []struct{ req, loaded, max, want int }{
		{0, 0, 8192, 0},             // nothing asked, nothing loaded: backend default
		{0, 4096, 8192, 4096},       // nothing asked: keep the loaded runner (no reload)
		{3000, 0, 8192, 4096},       // rounded up to its bucket
		{3000, 8192, 8192, 8192},    // loaded runner is big enough: reused
		{5000, 4096, 8192, 8192},    // loaded runner too small: bucket
		{5000, 0, 6000, 6000},       // SECURITY: bucket capped by max_context_tokens
		{4096, 0, 4096, 4096},       // exact bucket
		{3000, 65536, 8192, 4096},   // loaded runner above max is not reused (operator cap, CWE-770)
		{200000, 0, 300000, 200000}, // above the largest bucket: kept as asked
	} {
		if got := pickCtx(c.req, c.loaded, c.max); got != c.want {
			t.Errorf("pickCtx(%d, %d, %d) = %d, want %d", c.req, c.loaded, c.max, got, c.want)
		}
	}
}

func TestValidateRuntimeHints(t *testing.T) {
	c := Defaults()
	c.ResultCopy = ""
	if err := validateRuntimeHints(&c); err != nil || c.ResultCopy != ResultCopyAlways {
		t.Fatalf("empty result_copy: %v %q", err, c.ResultCopy)
	}
	c.ResultCopy = "sometimes"
	if err := validateRuntimeHints(&c); err == nil {
		t.Fatal("unknown result_copy word accepted")
	}
	c = Defaults()
	c.ConcurrencyFromOllama = true
	t.Setenv("OLLAMA_NUM_PARALLEL", "6")
	if err := validateRuntimeHints(&c); err != nil || c.MaxConcurrentJobs != 6 {
		t.Fatalf("OLLAMA_NUM_PARALLEL=6: %v %d", err, c.MaxConcurrentJobs)
	}
	for _, bad := range []string{"0", "65", "-1", "4x", "1e3"} {
		c = Defaults()
		c.ConcurrencyFromOllama = true
		t.Setenv("OLLAMA_NUM_PARALLEL", bad)
		if err := validateRuntimeHints(&c); err == nil {
			t.Errorf("OLLAMA_NUM_PARALLEL=%q accepted", bad)
		}
	}
	// Off (default): the variable is ignored.
	c = Defaults()
	t.Setenv("OLLAMA_NUM_PARALLEL", "9")
	if err := validateRuntimeHints(&c); err != nil || c.MaxConcurrentJobs != 2 {
		t.Fatalf("switch off still used OLLAMA_NUM_PARALLEL: %d", c.MaxConcurrentJobs)
	}
	// Unset variable with the switch on keeps max_concurrent_jobs.
	c = Defaults()
	c.ConcurrencyFromOllama = true
	t.Setenv("OLLAMA_NUM_PARALLEL", "")
	if err := validateRuntimeHints(&c); err != nil || c.MaxConcurrentJobs != 2 {
		t.Fatalf("unset variable: %v %d", err, c.MaxConcurrentJobs)
	}
}

func TestKVBytesPerToken(t *testing.T) {
	rec := func(m map[string]any) map[string]any { return map[string]any{"model_info": m} }
	// Llama 3.1 8B: 32 layers, 32 heads, 8 KV heads, width 4096 -> 2*32*8*128*2 = 131072 bytes per token.
	llama := rec(map[string]any{"general.architecture": "llama", "llama.block_count": 32.0, "llama.attention.head_count": 32.0,
		"llama.attention.head_count_kv": 8.0, "llama.embedding_length": 4096.0})
	if got := kvBytesPerToken(llama); got != 131072 {
		t.Fatalf("llama 8B kv = %d, want 131072", got)
	}
	// No head_count_kv: every head has its own K and V.
	mha := rec(map[string]any{"general.architecture": "x", "x.block_count": 2.0, "x.attention.head_count": 4.0, "x.embedding_length": 64.0})
	if got := kvBytesPerToken(mha); got != 2*2*4*16*2 {
		t.Fatalf("mha kv = %d", got)
	}
	for name, bad := range map[string]map[string]any{
		"no arch":       rec(map[string]any{"llama.block_count": 32.0}),
		"huge layers":   rec(map[string]any{"general.architecture": "x", "x.block_count": 1e12, "x.attention.head_count": 4.0, "x.embedding_length": 64.0}),
		"uneven width":  rec(map[string]any{"general.architecture": "x", "x.block_count": 2.0, "x.attention.head_count": 3.0, "x.embedding_length": 64.0}),
		"kv over heads": rec(map[string]any{"general.architecture": "x", "x.block_count": 2.0, "x.attention.head_count": 4.0, "x.attention.head_count_kv": 8.0, "x.embedding_length": 64.0}),
		"fraction":      rec(map[string]any{"general.architecture": "x", "x.block_count": 2.5, "x.attention.head_count": 4.0, "x.embedding_length": 64.0}),
		"nil":           nil,
	} {
		if got := kvBytesPerToken(bad); got != 0 {
			t.Errorf("%s: kv = %d, want 0", name, got)
		}
	}
}

// runHintJob runs one job on an executor with cfg against m and returns the events and the last /api/generate body.
func runHintJob(t *testing.T, m *MockOllama, cfg Config, body map[string]any) ([]map[string]any, map[string]any) {
	t.Helper()
	o, err := NewOllamaWithPolicy(m.URL, TLSConfig{}, false)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{t: t}
	e := NewExecutor(cfg, o, rec.emit, MainUpstream)
	if c := e.Admit("j"); c != "" {
		t.Fatal(c)
	}
	e.Run("j", "m:1", body)
	m.mu.Lock()
	defer m.mu.Unlock()
	var last map[string]any
	for _, r := range m.Requests {
		if r["path"] == "/api/generate" {
			last, _ = r["body"].(map[string]any)
		}
	}
	return rec.snapshot(), last
}

// With ctx_buckets on, a job's context is rounded up, and a loaded runner's context is kept; off, it passes as asked.
func TestCtxBucketsInJob(t *testing.T) {
	m := NewMockOllama(map[string]string{"m:1": "sha256:" + strings.Repeat("a", 64)})
	t.Cleanup(m.Close)
	cfg := Defaults()
	numCtx := func(b map[string]any) float64 { return num(sub(b, "options"), "num_ctx") }
	if _, b := runHintJob(t, m, cfg, map[string]any{"prompt": "hi", "options": map[string]any{"context_tokens": 3000.0}}); numCtx(b) != 3000 {
		t.Fatalf("switch off: num_ctx %v, want 3000", numCtx(b))
	}
	cfg.CtxBuckets = true
	if _, b := runHintJob(t, m, cfg, map[string]any{"prompt": "hi", "options": map[string]any{"context_tokens": 3000.0}}); numCtx(b) != 4096 {
		t.Fatalf("bucket: num_ctx %v, want 4096", numCtx(b))
	}
	m.mu.Lock()
	m.Loaded["m:1"] = true
	m.PsCtx = map[string]int{"m:1": 8192}
	m.mu.Unlock()
	time.Sleep(10 * time.Millisecond)
	o, _ := NewOllamaWithPolicy(m.URL, TLSConfig{}, false) // fresh client: no cached /api/ps answer
	body := map[string]any{"prompt": "hi", "options": map[string]any{"context_tokens": 3000.0}}
	applyCtxBucket(body, "m:1", o, cfg.MaxContextTokens)
	if got := num(sub(body, "options"), "context_tokens"); got != 8192 {
		t.Fatalf("loaded runner: context %v, want 8192 (reuse)", got)
	}
}

// result_copy on_request: the gzip copy goes only when the command asks for it.
func TestResultCopyOnRequest(t *testing.T) {
	m := NewMockOllama(map[string]string{"m:1": "sha256:" + strings.Repeat("a", 64)})
	t.Cleanup(m.Close)
	cfg := Defaults()
	cfg.CompressMinBytes = 1
	hasCopy := func(evs []map[string]any) bool {
		for _, ev := range evs {
			if ev["type"] == "completed" {
				_, ok := ev["result_gzip_b64"]
				return ok
			}
		}
		t.Fatal("no completed event")
		return false
	}
	if evs, _ := runHintJob(t, m, cfg, map[string]any{"prompt": "hi"}); !hasCopy(evs) {
		t.Fatal("always: no copy")
	}
	cfg.ResultCopy = ResultCopyOnRequest
	if evs, _ := runHintJob(t, m, cfg, map[string]any{"prompt": "hi"}); hasCopy(evs) {
		t.Fatal("on_request without result_copy: copy sent")
	}
	if evs, _ := runHintJob(t, m, cfg, map[string]any{"prompt": "hi", "result_copy": "yes"}); hasCopy(evs) {
		t.Fatal("on_request with a non-boolean result_copy: copy sent")
	}
	if evs, _ := runHintJob(t, m, cfg, map[string]any{"prompt": "hi", "result_copy": true}); !hasCopy(evs) {
		t.Fatal("on_request with result_copy true: no copy")
	}
}

// Loaded entries carry kv_bytes_per_token and context_tokens when known.
func TestLoadedWireRuntimeHints(t *testing.T) {
	d := strings.Repeat("b", 64)
	modelSizes.mu.Lock()
	modelSizes.kv = map[string]int64{d: 131072}
	modelSizes.mu.Unlock()
	t.Cleanup(func() { modelSizes.mu.Lock(); modelSizes.kv = nil; modelSizes.mu.Unlock() })
	out := loadedWireSized([]Running{{Name: "a", Digest: d, CtxTokens: 8192}, {Name: "b", Digest: "c"}}, nil)
	if out[0]["kv_bytes_per_token"] != int64(131072) || out[0]["context_tokens"] != 8192 {
		t.Fatalf("hints missing: %v", out[0])
	}
	if _, ok := out[1]["kv_bytes_per_token"]; ok {
		t.Fatalf("unknown model got hints: %v", out[1])
	}
	if psCtxTokens(map[string]any{"context_length": 1.5}) != 0 || psCtxTokens(map[string]any{"context_length": 4096.0}) != 4096 ||
		psCtxTokens(map[string]any{"context_length": 1e9}) != 0 {
		t.Fatal("psCtxTokens bounds")
	}
}
