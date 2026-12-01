package node

// Integration tests: real Node against mock gateway + mock Ollama (real Ollama when P2P_REAL_OLLAMA=1).

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

var d1, d2, d3 = strings.Repeat("1", 64), strings.Repeat("2", 64), strings.Repeat("3", 64)

func cmd(id, typ string, body map[string]any) map[string]any {
	return map[string]any{"command_id": id, "type": typ, typ: body}
}

func setup(t *testing.T) (*MockGateway, *MockOllama, *Node) {
	t.Helper()
	gw := NewMockGateway()
	ol := NewMockOllama(map[string]string{"llama3.2:1b": d1, "llama3.2:3b": d2, "qwen2.5:7b": d3, "random-model:1": strings.Repeat("f", 64)})
	t.Cleanup(func() { gw.Close(); ol.Close() })
	cfgJSON, _ := json.Marshal(map[string]any{"node_name": "t", "gateway_url": gw.URL, "gateway_id": "gw-1",
		"gateway_public_key_hex": hexStr(gw.Pub), "identity_key_file": filepath.Join(t.TempDir(), "k"), "ollama_url": ol.URL,
		"status_listen": "", "hardware": map[string]any{"cpu_cores": 4, "ram_gb": 16}, "compress_min_bytes": 16,
		"max_cpu_util_pct": 100, "max_ram_util_pct": 100}) // real CPU/RAM readings on a busy CI runner must not trip the overload policy
	cfg, err := ParseConfig(cfgJSON)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewNode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Shutdown)
	return gw, ol, n
}

func hexStr(b []byte) string {
	return strings.ToLower(func() string {
		s := ""
		for _, x := range b {
			s += string("0123456789abcdef"[x>>4]) + string("0123456789abcdef"[x&15])
		}
		return s
	}())
}

func cycle(t *testing.T, n *Node) {
	t.Helper()
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	// load_model/unload_model now finish on the model worker (modelwork.go); wait so checks see their results.
	if !n.waitModelIdle(10 * time.Second) {
		t.Fatal("model worker did not finish")
	}
}

func errMsg(r map[string]any) string  { return str(sub(r, "error"), "message") }
func errCode(r map[string]any) string { return str(sub(r, "error"), "code") }

func (m *MockOllama) loadedNames() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var l []string
	for k := range m.Loaded {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}
func (m *MockOllama) setLoaded(names ...string) {
	m.mu.Lock()
	for _, n := range names {
		m.Loaded[n] = true
	}
	m.mu.Unlock()
}

func TestRegisterAndCapabilities(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	if !gw.AuthOK || gw.Caps["peer_id"] != n.Ident.PeerID || gw.Caps["max_loaded_models"] != float64(2) {
		t.Fatalf("caps %v", gw.Caps)
	}
	if !reflect.DeepEqual(gw.Caps["recommended_models"], []any{"llama3.1:8b", "llama3.2:3b"}) {
		t.Fatalf("recommended %v", gw.Caps["recommended_models"])
	}
	if len(gw.Heartbeats) != 1 {
		t.Fatal("no heartbeat")
	}
}

func TestGatewayIdentityMismatch(t *testing.T) {
	gw, _, n := setup(t)
	gw.GatewayIDRep = "evil"
	if n.Register() == nil {
		t.Fatal("registered with wrong gateway")
	}
}

func TestLoadCapAndUnload(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	gw.Send(cmd("l1", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:1b", "digest": d1}}), EnvOpts{})
	gw.Send(cmd("l2", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:3b", "digest": d2}}), EnvOpts{})
	gw.Send(cmd("l3", "load_model", map[string]any{"model": map[string]any{"name": "qwen2.5:7b", "digest": d3}}), EnvOpts{})
	cycle(t, n)
	if gw.Result("l1")["ok"] != true || gw.Result("l2")["ok"] != true || gw.Result("l3")["ok"] == true || errMsg(gw.Result("l3")) != "too_many_models" {
		t.Fatalf("%v", gw.Results)
	}
	if !reflect.DeepEqual(ol.loadedNames(), []string{"llama3.2:1b", "llama3.2:3b"}) {
		t.Fatal(ol.loadedNames())
	}
	gw.Send(cmd("u1", "unload_model", map[string]any{"digest": d1}), EnvOpts{})
	cycle(t, n)
	if gw.Result("u1")["ok"] != true || !reflect.DeepEqual(ol.loadedNames(), []string{"llama3.2:3b"}) {
		t.Fatal(ol.loadedNames())
	}
}

func TestAllowlistDenied(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	gw.Send(cmd("x", "load_model", map[string]any{"model": map[string]any{"name": "random-model:1", "digest": strings.Repeat("f", 64)}}), EnvOpts{})
	cycle(t, n)
	if errCode(gw.Result("x")) != "permission_denied" || len(ol.loadedNames()) != 0 {
		t.Fatal(gw.Result("x"))
	}
}

func TestBadEnvelopesAndReplay(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	gw.Send(cmd("e1", "health_check", nil), EnvOpts{Issued: 1, Expires: 2})
	gw.Send(cmd("e2", "health_check", nil), EnvOpts{GatewayID: "other"})
	gw.Send(cmd("e3", "health_check", nil), EnvOpts{Key: other})
	cycle(t, n)
	for _, k := range []string{"e1", "e2", "e3"} {
		if r := gw.Result(k); r == nil || r["ok"] == true {
			t.Fatalf("%s accepted: %v", k, r)
		}
	}
	gw.Send(cmd("ok", "health_check", nil), EnvOpts{})
	e := gw.Envelope(cmd("r", "health_check", nil), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, e, e)
	gw.mu.Unlock()
	cycle(t, n)
	if gw.Result("ok")["ok"] != true || errCode(gw.Result("r")) != "replay" {
		t.Fatalf("%v %v", gw.Result("ok"), gw.Result("r"))
	}
}

func TestUnknownCommandRejected(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	gw.Send(map[string]any{"command_id": "sh", "type": "exec_shell", "exec_shell": map[string]any{"cmd": "calc"}}, EnvOpts{})
	cycle(t, n)
	if errCode(gw.Result("sh")) != "invalid_argument" {
		t.Fatal(gw.Result("sh"))
	}
}

// TestMalformedEnvelopeRefusedWithItsCommandID: a forged envelope without signature_hex, or with a wrong field type,
// is answered invalid_argument under its own command_id (NODE-SPEC 3.1), and no command runs.
func TestMalformedEnvelopeRefusedWithItsCommandID(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	e := gw.Envelope(map[string]any{"command_id": "nosig", "type": "health_check", "health_check": map[string]any{}}, EnvOpts{})
	raw, _ := json.Marshal(e)
	var noSig, badType map[string]any
	_ = json.Unmarshal(raw, &noSig)
	delete(noSig, "signature_hex")
	_ = json.Unmarshal(raw, &badType)
	badType["command_id"], badType["issued_at_unix"] = "badtype", "1000"
	gw.mu.Lock()
	gw.RawQueue = append(gw.RawQueue, noSig, badType)
	gw.mu.Unlock()
	cycle(t, n)
	for _, id := range []string{"nosig", "badtype"} {
		r := gw.Result(id)
		if r["ok"] != false || errCode(r) != "unauthenticated" || str(sub(r, "error"), "message") != "invalid_argument" {
			t.Errorf("%s: %v", id, r)
		}
	}
}

func completed(ev []map[string]any) bool {
	for _, e := range ev {
		if e["type"] == "completed" || e["type"] == "error" {
			return true
		}
	}
	return false
}

func TestInferenceCompressedWithFiles(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	ol.setLoaded("llama3.2:1b")
	gw.Send(cmd("r1", "run_inference", map[string]any{"job_id": "j1", "model_digest": d1, "prompt_gzip_b64": CompressB64([]byte(strings.Repeat("hello world ", 10))),
		"options": map[string]any{"max_tokens": 64, "temperature": 0.1, "context_tokens": 512},
		"files":   []any{map[string]any{"name": "f.txt", "gzip_b64": CompressB64([]byte("FILEBODY")), "sha256": SHA256Hex([]byte("FILEBODY"))}}}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return completed(gw.EventsFor("j1")) })
	ev := gw.EventsFor("j1")
	if ev[0]["type"] != "queued" {
		t.Fatal(ev[0])
	}
	var text strings.Builder
	tokenEvents := 0
	for _, e := range ev {
		if s, ok := e["token"].(string); ok {
			text.WriteString(s)
		}
		if e["type"] == "token" {
			tokenEvents++
		}
	}
	done := ev[len(ev)-1]
	if done["type"] != "completed" || !strings.Contains(text.String(), "FILEBODY") || !strings.Contains(text.String(), "hello") {
		t.Fatalf("%v %q", done, text.String())
	}
	// NODE-SPEC 3.3: token_events lets the gateway tell that no token event was lost on the way.
	if n, ok := done["token_events"].(float64); !ok || int(n) != tokenEvents || tokenEvents == 0 {
		t.Fatalf("token_events = %v, %d token events sent", done["token_events"], tokenEvents)
	}
	back, err := DecompressB64(done["result_gzip_b64"].(string), 1<<20)
	if err != nil || string(back) != text.String() || done["result_sha256"] != SHA256Hex(back) {
		t.Fatal("result mismatch")
	}
	ol.mu.Lock()
	var opts any
	for _, r := range ol.Requests {
		if b := r["body"].(map[string]any); b["prompt"] != "" {
			opts = b["options"]
		}
	}
	ol.mu.Unlock()
	if !reflect.DeepEqual(opts, map[string]any{"num_predict": float64(64), "temperature": 0.1, "num_ctx": float64(512)}) {
		t.Fatalf("options %v", opts)
	}
}

func TestToolCallsAndChat(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	ol.setLoaded("llama3.2:1b")
	gw.Send(cmd("t1", "run_inference", map[string]any{"job_id": "jt", "model_digest": d1, "prompt": "",
		"messages": []any{map[string]any{"role": "user", "content": "w?"}},
		"tools":    []any{map[string]any{"type": "function", "function": map[string]any{"name": "get_weather", "parameters": map[string]any{}}}}}), EnvOpts{})
	gw.Send(cmd("t2", "run_inference", map[string]any{"job_id": "jc", "model_digest": d1, "prompt": "", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return completed(gw.EventsFor("jt")) && completed(gw.EventsFor("jc")) })
	found := false
	for _, e := range gw.EventsFor("jt") {
		if tc, ok := e["tool_calls"].([]any); ok && tc[0].(map[string]any)["function"].(map[string]any)["name"] == "get_weather" {
			found = true
		}
	}
	var chat strings.Builder
	for _, e := range gw.EventsFor("jc") {
		if s, ok := e["token"].(string); ok {
			chat.WriteString(s)
		}
	}
	if !found || chat.String() != "hi there" {
		t.Fatalf("tool=%v chat=%q", found, chat.String())
	}
}

func TestInferencePolicyAndBomb(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	gw.Send(cmd("n1", "run_inference", map[string]any{"job_id": "jn", "model_digest": d1, "prompt": "x"}), EnvOpts{})
	cycle(t, n)
	ol.setLoaded("llama3.2:1b")
	gw.Send(cmd("n2", "run_inference", map[string]any{"job_id": "jctx", "model_digest": d1, "prompt": "x", "options": map[string]any{"context_tokens": 1e6}}), EnvOpts{})
	gw.Send(cmd("n3", "run_inference", map[string]any{"job_id": "jbomb", "model_digest": d1, "prompt_gzip_b64": CompressB64(make([]byte, 20_000_000))}), EnvOpts{})
	cycle(t, n)
	if errMsg(gw.Result("n1")) != "not_loaded" || errMsg(gw.Result("n2")) != "context_too_large" {
		t.Fatalf("%v %v", gw.Result("n1"), gw.Result("n2"))
	}
	waitFor(t, func() bool { return completed(gw.EventsFor("jbomb")) })
	ev := gw.EventsFor("jbomb")
	if sub(ev[len(ev)-1], "error")["code"] != "invalid_argument" {
		t.Fatal(ev)
	}
}

func TestConcurrencyLimitAndCancel(t *testing.T) {
	_, _, n := setup(t)
	n.Exec.cfg.MaxConcurrentJobs = 1
	n.Exec.Sched.setCap(1)
	if n.Exec.Admit("a") != "" || n.Exec.Admit("b") != "resource_exhausted" {
		t.Fatal("limit")
	}
	n.Exec.Cancel("a")
	if n.Exec.stopCode("a") != "cancelled" {
		t.Fatal("cancel")
	}
}

func TestReconcileHardCap(t *testing.T) {
	gw, ol, n := setup(t)
	ol.setLoaded("llama3.2:1b", "llama3.2:3b", "qwen2.5:7b")
	cycle(t, n)
	if len(ol.loadedNames()) > 2 {
		t.Fatal("cap not enforced")
	}
	if _, ok := sub(gw.Heartbeats[0], "status")["active_jobs"]; !ok {
		t.Fatal("heartbeat status")
	}
}

func TestReRegisterAfter401(t *testing.T) {
	gw, _, n := setup(t)
	cycle(t, n)
	gw.mu.Lock()
	gw.token = "changed"
	gw.mu.Unlock()
	if n.Cycle() == nil || n.Registered() {
		t.Fatal("expected failure and unregistered")
	}
	cycle(t, n)
	if !n.Registered() {
		t.Fatal("not re-registered")
	}
}

func TestRunOnceExitCodes(t *testing.T) {
	gw, _, n := setup(t)
	if n.Run(true) != 0 {
		t.Fatal("once ok")
	}
	gw.Close()
	n2, _ := NewNode(n.Cfg)
	if n2.Run(true) != 1 {
		t.Fatal("once fail")
	}
}

func TestRealOllamaOptIn(t *testing.T) {
	if os.Getenv("P2P_REAL_OLLAMA") == "" {
		t.Skip("set P2P_REAL_OLLAMA=1")
	}
	o, _ := NewOllama("http://127.0.0.1:11434")
	if !o.Alive() {
		t.Fatal("ollama not reachable")
	}
	tags, _ := o.Tags()
	for _, tg := range tags {
		if len(tg.Digest) != 64 {
			t.Fatal("digest")
		}
	}
}

// TestOutputTokenCap: NODE-SPEC 7. num_predict is always sent (the node's limit when the gateway sends none), a bad
// max_tokens never reaches Ollama, and the node stops reading at the cap when the backend ignores num_predict.
// TestResourceAdmission: NODE-SPEC 4. A model that can't fit in free RAM + VRAM, or any new load or job while RAM use
// is above the limit, is refused with resource_exhausted before Ollama is asked to do anything.
func TestResourceAdmission(t *testing.T) {
	if _, avail := ramStatus(16 << 30); avail < 0 {
		t.Skip("no RAM reading on this host")
	}
	gw, ol, n := setup(t)
	cycle(t, n)
	ol.mu.Lock()
	ol.Sizes["qwen2.5:7b"] = 1 << 52 // 4 PiB: larger than any test machine's free memory
	ol.mu.Unlock()
	gw.Send(cmd("big", "load_model", map[string]any{"model": map[string]any{"name": "qwen2.5:7b", "digest": d3}}), EnvOpts{})
	gw.Send(cmd("fits", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:1b", "digest": d1}}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("big") != nil && gw.Result("fits") != nil })
	errOf := func(id string) map[string]any { e, _ := gw.Result(id)["error"].(map[string]any); return e }
	if e := errOf("big"); e["code"] != "resource_exhausted" || e["message"] != "insufficient_memory" {
		t.Fatalf("big: %v", gw.Result("big"))
	}
	if gw.Result("fits")["ok"] != true {
		t.Fatalf("fits: %v", gw.Result("fits"))
	}
	loadedNames := func() []string {
		ol.mu.Lock()
		defer ol.mu.Unlock()
		var l []string
		for k, v := range ol.Loaded {
			if v {
				l = append(l, k)
			}
		}
		return l
	}
	if l := loadedNames(); len(l) != 1 || l[0] != "llama3.2:1b" {
		t.Fatalf("loaded %v: the big model must never reach Ollama", l)
	}
	// RAM use above the limit: no new load and no job. 1 % is below any real reading.
	n.Cfg.MaxRAMUtilPct = 1
	gw.Send(cmd("hot", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:3b", "digest": d2}}), EnvOpts{})
	gw.Send(cmd("job", "run_inference", map[string]any{"job_id": "jram", "model_digest": d1, "prompt": "a b"}), EnvOpts{})
	gw.Send(cmd("again", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:1b", "digest": d1}}), EnvOpts{}) // no-op, allowed
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("hot") != nil && gw.Result("job") != nil && gw.Result("again") != nil })
	for _, id := range []string{"hot", "job"} {
		if e := errOf(id); e["code"] != "resource_exhausted" || e["message"] != "overloaded" {
			t.Fatalf("%s: %v", id, gw.Result(id))
		}
	}
	if ev := gw.EventsFor("jram"); len(ev) == 0 || ev[len(ev)-1]["type"] != "error" {
		t.Fatalf("jram events %v", ev)
	}
	if gw.Result("again")["ok"] != true {
		t.Fatalf("again: %v", gw.Result("again"))
	}
	if l := loadedNames(); len(l) != 1 {
		t.Fatalf("loaded %v", l)
	}
}

func TestOutputTokenCap(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	ol.setLoaded("llama3.2:1b")
	words := make([]string, 40)
	for i := range words {
		words[i] = fmt.Sprintf("w%d", i)
	}
	long := strings.Join(words, " ")
	gw.Send(cmd("c1", "run_inference", map[string]any{"job_id": "jcap", "model_digest": d1, "prompt": long, "options": map[string]any{"max_tokens": 3}}), EnvOpts{})
	gw.Send(cmd("c2", "run_inference", map[string]any{"job_id": "jdef", "model_digest": d1, "prompt": "a b"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return completed(gw.EventsFor("jcap")) && completed(gw.EventsFor("jdef")) })
	// Second round: max_concurrent_jobs is 2, so a third job sent at once could be refused as resource_exhausted.
	gw.Send(cmd("c3", "run_inference", map[string]any{"job_id": "jbad", "model_digest": d1, "prompt": "a b", "options": map[string]any{"max_tokens": -1}}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return completed(gw.EventsFor("jbad")) })
	ev := gw.EventsFor("jcap")
	var text strings.Builder
	for _, e := range ev {
		if s, ok := e["token"].(string); ok {
			text.WriteString(s)
		}
	}
	done := ev[len(ev)-1]
	if done["type"] != "completed" || done["tokens"] != float64(3) || text.String() != "echo:w0 w1 w2 " {
		t.Fatalf("cap not enforced: %v %q", done, text.String())
	}
	bad := gw.EventsFor("jbad")
	if e, _ := bad[len(bad)-1]["error"].(map[string]any); e["code"] != "invalid_argument" {
		t.Fatalf("max_tokens -1 not refused: %v", bad[len(bad)-1])
	}
	ol.mu.Lock()
	defer ol.mu.Unlock()
	short := 0
	for _, r := range ol.Requests {
		b := r["body"].(map[string]any)
		np := b["options"].(map[string]any)["num_predict"]
		switch b["prompt"] {
		case long:
			if np != float64(3) {
				t.Fatalf("num_predict %v, want 3", np)
			}
		case "a b":
			short++
			if np != float64(4096) {
				t.Fatalf("num_predict %v, want the 4096 default", np)
			}
		}
	}
	if short != 1 {
		t.Fatalf("the refused job reached Ollama (%d requests)", short)
	}
}
