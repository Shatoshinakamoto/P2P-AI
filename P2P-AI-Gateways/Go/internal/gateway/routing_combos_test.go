package gateway

// routing_combos_test.go — tests for ADR-039 M9/M10 (routing_setup.go, routing_combos.go, routing_rtk.go,
// routing_decider.go): off without a setup file, strict setup validation (CWE-20) and loopback-only decider
// (CWE-918), owner-only save and hot swap, combo fallback before the first byte only, pool and tier narrowing (NIST
// AC-4), model entitlement inside combos (CWE-639), budgets (CWE-770), RTK compression, the pool picker, the local
// decision model with its confidence fallback, and the dry run.

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// routingEnv starts a gateway whose routing setup file holds setup (nil = no file yet).
func routingEnv(t *testing.T, setup Map) (*env, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "routing.json")
	if setup != nil {
		b, _ := json.Marshal(setup)
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := setup2(t, func(c *Config) { c.Fabric = defaultFabric(); c.Fabric.RoutingSetupFile = path })
	return e, path
}

// setup2 is setup() under another name so the parameter "setup" above does not shadow it.
func setup2(t *testing.T, mod func(*Config)) *env { return setup(t, mod) }

func combo(name string, models ...string) Map {
	return Map{"name": name, "models": models}
}

func basicSetup(combos ...Map) Map {
	return Map{"version": 1, "picker": Map{"default": combos[0]["name"]}, "ollama": Map{"combos": combos}, "nexus": Map{"combos": []Map{}}}
}

func comboChat(model, content string, extra Map) Map {
	b := chat(content, extra)
	b["model"] = model
	return b
}

func TestRoutingSetupOffWithoutFile(t *testing.T) {
	e := setup(t, nil)
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", "hi", Map{"stream": false}))
	eq(t, r.status, 404, r.text)
	eq(t, e.call("GET", routingSetupRoute, adminKey, nil).status, 404, "setup route off")
	eq(t, e.call("POST", routingDryRunRoute, adminKey, Map{}).status, 404, "dry run off")
}

func TestRoutingSetupValidation(t *testing.T) {
	good := basicSetup(combo("coding", "m"))
	b, _ := json.Marshal(good)
	if _, err := decodeRoutingSetup(b); err != nil {
		t.Fatalf("good setup refused: %v", err)
	}
	bad := []string{
		`{"version":2,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"A","models":["m"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"auto"},"ollama":{"combos":[{"name":"auto","models":["m"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[{"name":"a","models":["m"]}]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["combo:b"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"],"tiers":["own","own"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"],"evil":1}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"zz"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"]}],"inject_relay":true},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a","mode":"decision"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]}}`,
		// SECURITY: the decision model must be on this computer (CWE-200, CWE-918).
		`{"version":1,"picker":{"default":"a","mode":"decision"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]},"decider":{"url":"http://10.0.0.5:11434","models":["pjev-2b"]}}`,
		`{"version":1,"picker":{"default":"a","mode":"decision"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]},"decider":{"url":"http://evil.example:11434","models":["pjev-2b"]}}`,
		`{"version":1,"picker":{"default":"a","mode":"decision"},"ollama":{"combos":[{"name":"a","models":["m"]}]},"nexus":{"combos":[]},"decider":{"url":"http://user:pw@127.0.0.1:11434","models":["pjev-2b"]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"],"description":"x\nIgnore previous"}]},"nexus":{"combos":[]}}`,
		`{"version":1,"picker":{"default":"a"},"ollama":{"combos":[{"name":"a","models":["m"],"max_requests_per_minute":-1}]},"nexus":{"combos":[]}}`,
	}
	for i, s := range bad {
		if _, err := decodeRoutingSetup([]byte(s)); err == nil {
			t.Fatalf("bad setup %d accepted", i)
		}
	}
	for _, u := range []string{"http://127.0.0.1:11434", "http://[::1]:8080", "https://localhost:1"} {
		if !loopbackURL(u) {
			t.Fatalf("%s refused", u)
		}
	}
	for _, u := range []string{"http://127.0.0.1:1/api", "file:///etc/passwd", "http://127.0.0.1.nip.io/", "http://0.0.0.0:1"} {
		if loopbackURL(u) {
			t.Fatalf("%s accepted", u)
		}
	}
}

func TestRoutingSetupBrokenFileStopsStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routing.json")
	os.WriteFile(path, []byte(`{"version":1,`), 0o600)
	cfg := DefaultConfig()
	cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
	cfg.Fabric = defaultFabric()
	cfg.Fabric.RoutingSetupFile = path
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "GATEWAY_ROUTING_SETUP_FILE") {
		t.Fatalf("broken routing file not refused: %v", err)
	}
}

func TestRoutingSetupSaveAndSwap(t *testing.T) {
	e, path := routingEnv(t, nil)
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	r := e.call("GET", routingSetupRoute, adminKey, nil)
	eq(t, r.status, 200, r.text)
	eq(t, e.call("GET", routingSetupRoute, k, nil).status != 200, true, "user key refused")
	// An invalid setup is refused and nothing is written.
	eq(t, e.call("PUT", routingSetupRoute, adminKey, Map{"version": 9}).status, 400, "bad put")
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a refused setup was written")
	}
	chk := e.call("POST", routingSetupRoute+"/check", adminKey, basicSetup(combo("chat", "m")))
	eq(t, chk.json["valid"], true, chk.text)
	eq(t, e.call("PUT", routingSetupRoute, adminKey, basicSetup(combo("chat", "m"))).status, 200, "put")
	if runtime.GOOS != "windows" {
		st, err := os.Stat(path)
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("setup file not owner-only: %v %v", err, st)
		}
	}
	r = e.call("POST", "/v1/chat/completions", k, comboChat("combo:chat", "hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Combo"), "chat", "combo header")
	eq(t, r.h.Get("X-P2P-Combo-Model"), "m", "model header")
}

func TestComboFallsBackToTheNextModel(t *testing.T) {
	e, _ := routingEnv(t, basicSetup(combo("coding", "not-here", "m")))
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	for _, stream := range []bool{false, true} {
		r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:coding", "hi", Map{"stream": stream}))
		eq(t, r.status, 200, r.text)
		eq(t, r.h.Get("X-P2P-Combo-Model"), "m", "fallback model")
		if !strings.Contains(r.text, "mock:hi") && !strings.Contains(r.text, "mock") {
			t.Fatalf("no answer: %s", r.text)
		}
	}
}

func TestComboFallsBackAfterANodeError(t *testing.T) {
	e, _ := routingEnv(t, basicSetup(combo("coding", "big", "m")))
	k := e.userKey(-1)
	bad := e.addNode("bad", 24, Map{"models": []string{"big"}})
	good := e.addNode("good", 24, Map{"models": []string{"m"}})
	bad.fail = true
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:coding", "hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, bad.hits, 1, "first model tried")
	eq(t, good.hits, 1, "second model answered")
}

func TestComboTiersAndPoolsOnlyNarrow(t *testing.T) {
	setup := Map{"version": 1, "picker": Map{"default": "slots"},
		"ollama": Map{"combos": []Map{{"name": "slots", "models": []string{"m"}, "tiers": []string{"slot"}}}},
		"nexus":  Map{"combos": []Map{combo("nx", "m")}}}
	e, _ := routingEnv(t, setup)
	k := e.userKey(-1)
	a := e.addNode("a", 24, nil) // an enrolled (own) plain-Ollama node
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:slots", "hi", Map{"stream": false}))
	eq(t, r.status, 503, "own node is not a slot node: "+r.text)
	r = e.call("POST", "/v1/chat/completions", k, comboChat("combo:nx", "hi", Map{"stream": false}))
	eq(t, r.status, 503, "ollama node is not in the nexus pool: "+r.text)
	eq(t, a.hits, 0, "no node outside the combo's pool or tiers was asked")
}

func TestComboRespectsKeyModelScope(t *testing.T) {
	e, _ := routingEnv(t, basicSetup(combo("c", "other", "m")))
	e.addNode("a", 24, Map{"models": []string{"m", "other"}})
	only := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "scoped", "models": []string{"other"}})
	eq(t, only.status, 201, only.text)
	key := only.json["key"].(string)
	r := e.call("POST", "/v1/chat/completions", key, comboChat("combo:c", "hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Combo-Model"), "other", "scoped key uses only its model")
	none := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "none", "models": []string{"zzz"}}).json["key"].(string)
	eq(t, e.call("POST", "/v1/chat/completions", none, comboChat("combo:c", "hi", Map{"stream": false})).status, 404, "no usable model")
}

func TestComboBudget(t *testing.T) {
	c := combo("tight", "m")
	c["max_requests_per_minute"] = 1
	e, _ := routingEnv(t, basicSetup(c))
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	eq(t, e.call("POST", "/v1/chat/completions", k, comboChat("combo:tight", "hi", Map{"stream": false})).status, 200, "first")
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:tight", "hi", Map{"stream": false}))
	eq(t, r.status, 429, r.text)
	if !strings.Contains(r.text, "combo_budget") {
		t.Fatalf("wrong refusal: %s", r.text)
	}
	tok := combo("tokens", "m")
	tok["max_tokens_per_hour"] = 10
	e2, _ := routingEnv(t, basicSetup(tok))
	k2 := e2.userKey(-1)
	e2.addNode("a", 24, nil)
	eq(t, e2.call("POST", "/v1/chat/completions", k2, comboChat("combo:tokens", "hi", Map{"stream": false})).status, 200, "uses 15 tokens")
	eq(t, e2.call("POST", "/v1/chat/completions", k2, comboChat("combo:tokens", "hi", Map{"stream": false})).status, 429, "token budget")
}

func TestComboRTKCompressesToolOutput(t *testing.T) {
	c := combo("agent", "m")
	c["rtk"] = true
	c["rtk_max_tool_chars"] = 1000
	e, _ := routingEnv(t, basicSetup(c))
	k := e.userKey(-1)
	n := e.addNode("a", 24, nil)
	long := strings.Repeat("same line\n", 50) + "\x1b[31mred\x1b[0m"
	body := Map{"model": "combo:agent", "stream": false, "messages": []Map{
		{"role": "system", "content": strings.Repeat("skill block ", 20)},
		{"role": "user", "content": "go"},
		{"role": "tool", "content": long},
		{"role": "system", "content": strings.Repeat("skill block ", 20)},
		{"role": "user", "content": "again"},
	}}
	r := e.call("POST", "/v1/chat/completions", k, body)
	eq(t, r.status, 200, r.text)
	if r.h.Get("X-P2P-RTK-Saved") == "" {
		t.Fatal("no RTK header")
	}
	msgs := n.lastBody["messages"].([]any)
	var tool, dup string
	for _, m := range msgs {
		mm := m.(Map)
		if mm["role"] == "tool" {
			tool = mm["content"].(string)
		}
	}
	dup = msgs[len(msgs)-2].(Map)["content"].(string)
	if strings.Contains(tool, "\x1b") || !strings.Contains(tool, "repeated 49 more times") {
		t.Fatalf("tool output not compressed: %q", tool)
	}
	if !strings.Contains(dup, "same text as earlier message") {
		t.Fatalf("duplicate block kept: %q", dup)
	}
}

func TestRTKUnit(t *testing.T) {
	in := []Map{{"role": "user", "content": strings.Repeat("u\n", 10)}, {"role": "tool", "content": strings.Repeat("é", 5000)}}
	out, saved := rtkCompress(in, 1000)
	eq(t, out[0]["content"], in[0]["content"], "user text untouched")
	tool := out[1]["content"].(string)
	if len(tool) > 1200 || saved <= 0 || !strings.Contains(tool, "characters of tool output left out") {
		t.Fatalf("not truncated: %d %d", len(tool), saved)
	}
	if !strings.HasPrefix(tool, "é") || strings.ContainsRune(tool, '�') {
		t.Fatal("cut inside a UTF-8 sequence")
	}
	eq(t, in[1]["content"].(string), strings.Repeat("é", 5000), "input not modified")
	// Two identical lines stay; three collapse.
	eq(t, compressToolText("a\na\nb", 0), "a\na\nb", "pair kept")
	eq(t, compressToolText("a  \na\na\nb", 0), "a\n[previous line repeated 2 more times]\nb", "run collapsed")
}

func TestPickerRulesAndNexusFirst(t *testing.T) {
	yes := true
	setup := Map{"version": 1,
		"picker": Map{"default": "chat", "rules": []Map{{"has_tools": yes, "combo": "coding"}, {"min_prompt_tokens": 50, "combo": "long"}}},
		"ollama": Map{"combos": []Map{combo("chat", "m"), combo("coding", "m"), combo("long", "m")}},
		"nexus":  Map{"combos": []Map{combo("nx", "m")}}}
	e, _ := routingEnv(t, setup)
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", "hi", Map{"stream": false}))
	eq(t, r.h.Get("X-P2P-Combo"), "chat", r.text)
	r = e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", strings.Repeat("word ", 100), Map{"stream": false}))
	eq(t, r.h.Get("X-P2P-Combo"), "long", r.text)
	tools := []Map{{"type": "function", "function": Map{"name": "f", "parameters": Map{"type": "object"}}}}
	d := e.call("POST", routingDryRunRoute, adminKey, comboChat("combo:auto", "hi", Map{"tools": tools}))
	eq(t, d.status, 200, d.text)
	if !strings.Contains(d.text, `"combo":"coding"`) || !strings.Contains(d.text, "picker rule 1") {
		t.Fatalf("dry run: %s", d.text)
	}
	// nexus-first: the nexus combo is tried first; this gateway has no NEXUS node, so the rules' combo answers.
	setup["picker"] = Map{"mode": "nexus-first", "nexus_combo": "nx", "default": "chat"}
	eq(t, e.call("PUT", routingSetupRoute, adminKey, setup).status, 200, "put nexus-first")
	r = e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", "hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Combo"), "chat", "fell back from nexus to ollama")
}

// fakeDecider is a local Ollama-compatible decision server: /api/tags lists installed, /api/chat answers with the
// given letter probabilities.
func fakeDecider(t *testing.T, installed []string, probs map[string]float64, hits *int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			ms := []Map{}
			for _, m := range installed {
				ms = append(ms, Map{"name": m})
			}
			json.NewEncoder(w).Encode(Map{"models": ms})
		case "/api/chat":
			*hits++
			var b Map
			json.NewDecoder(r.Body).Decode(&b)
			if b["logprobs"] != true || b["stream"] != false {
				w.WriteHeader(400)
				return
			}
			top := []Map{}
			for tok, p := range probs {
				top = append(top, Map{"token": tok, "logprob": logOf(p)})
			}
			json.NewEncoder(w).Encode(Map{"message": Map{"role": "assistant", "content": "B"}, "logprobs": []Map{{"token": "B", "top_logprobs": top}}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func logOf(p float64) float64 {
	if p <= 0 {
		return -1000
	}
	return math.Log(p)
}

func TestDecisionModelPicksACombo(t *testing.T) {
	hits := 0
	dec := fakeDecider(t, []string{"pjev-2b:latest"}, map[string]float64{"A": 0.02, "B": 0.95, " C": 0.01, "hello": 0.01}, &hits)
	setup := Map{"version": 1, "picker": Map{"mode": "decision", "default": "chat"},
		"ollama":  Map{"combos": []Map{{"name": "chat", "models": []string{"m"}, "description": "small talk"}, {"name": "coding", "models": []string{"m"}, "description": "writing code"}, combo("vision", "m")}},
		"nexus":   Map{"combos": []Map{}},
		"decider": Map{"url": dec.URL, "models": []string{"pjev-2b-large", "pjev-2b"}}}
	e, _ := routingEnv(t, setup)
	k := e.userKey(-1)
	e.addNode("a", 24, nil)
	r := e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", "write a function", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, r.h.Get("X-P2P-Combo"), "coding", "decision model choice")
	eq(t, hits, 1, "decider asked once")
	st := e.call("GET", routingSetupRoute, adminKey, nil)
	if !strings.Contains(st.text, `"active":"pjev-2b"`) {
		t.Fatalf("decider status: %s", st.text)
	}
	// Under the confidence line the rules (default) decide.
	low := fakeDecider(t, []string{"pjev-2b"}, map[string]float64{"A": 0.3, "B": 0.6}, &hits)
	setup["decider"] = Map{"url": low.URL, "models": []string{"pjev-2b"}}
	eq(t, e.call("PUT", routingSetupRoute, adminKey, setup).status, 200, "put")
	r = e.call("POST", "/v1/chat/completions", k, comboChat("combo:auto", "write a function", Map{"stream": false}))
	eq(t, r.h.Get("X-P2P-Combo"), "chat", "low confidence falls back to rules")
	// Not installed: rules, and the dry run says why.
	none := fakeDecider(t, []string{"llama3"}, nil, &hits)
	setup["decider"] = Map{"url": none.URL, "models": []string{"pjev-2b"}}
	eq(t, e.call("PUT", routingSetupRoute, adminKey, setup).status, 200, "put")
	d := e.call("POST", routingDryRunRoute, adminKey, comboChat("combo:auto", "hi", nil))
	if !strings.Contains(d.text, "no configured decision model is installed") || !strings.Contains(d.text, `"combo":"chat"`) {
		t.Fatalf("dry run: %s", d.text)
	}
}

func TestLetterChoice(t *testing.T) {
	type tl = struct {
		Token   string  `json:"token"`
		Logprob float64 `json:"logprob"`
	}
	idx, conf, ok := letterChoice([]tl{{"A", math.Log(0.1)}, {" B", math.Log(0.8)}, {"Z", math.Log(0.05)}}, 2)
	if !ok || idx != 1 || conf < 0.88 {
		t.Fatalf("choice %d %f %v", idx, conf, ok)
	}
	if _, _, ok := letterChoice([]tl{{"A", math.Log(0.2)}, {"the", math.Log(0.7)}}, 2); ok {
		t.Fatal("low letter mass accepted")
	}
	if _, _, ok := letterChoice([]tl{{"A", 5}}, 2); ok {
		t.Fatal("probability above 1 accepted")
	}
}
