package gateway

// options_test.go -- tests for generation option validation and the output cap (options.go).
//
// Security cases: invalid types and out-of-range values are refused with 400 on every inference
// API (CWE-20); every request reaches the node with a bounded num_predict, including "no limit"
// (-1) and huge values (CWE-770); unknown option keys never reach the node.

import (
	"strings"
	"testing"
)

func TestCheckOptions(t *testing.T) {
	good := []Map{
		{}, {"temperature": 0.0}, {"temperature": 2.0}, {"top_p": 1.0}, {"top_k": 40.0}, {"seed": -7.0},
		{"num_ctx": 131072.0}, {"num_predict": 1.0}, {"num_predict": -1.0}, {"num_predict": -2.0},
		{"stop": "x"}, {"stop": []any{"a", "b"}}, {"temperature": nil},
	}
	for _, o := range good {
		if s := checkOptions(o); s != "" {
			t.Fatalf("%v refused: %s", o, s)
		}
	}
	sixteen := make([]any, 17)
	for i := range sixteen {
		sixteen[i] = "s"
	}
	bad := []Map{
		{"temperature": 2.5}, {"temperature": "1"}, {"top_p": 1.5}, {"top_k": 1.5}, {"top_k": 5000.0},
		{"seed": 0.5}, {"seed": "1"}, {"num_ctx": 0.0}, {"num_ctx": 1e9}, {"num_predict": 0.0},
		{"num_predict": -3.0}, {"num_predict": 2.5}, {"num_predict": "100"}, {"stop": sixteen},
		{"stop": strings.Repeat("x", 201)}, {"stop": []any{1.0}}, {"stop": 5.0},
	}
	for _, o := range bad {
		if checkOptions(o) == "" {
			t.Fatalf("%v accepted", o)
		}
	}
	o := Map{"num_gpu": 99.0, "temperature": nil}
	eq(t, checkOptions(o), "", "unknown keys are dropped, not refused")
	eq(t, len(o), 0, "unknown key and null removed")
}

func TestCapOutput(t *testing.T) {
	for _, c := range []struct {
		in   any
		want float64
	}{{nil, 64}, {-1.0, 64}, {-2.0, 64}, {1e15, 64}, {65.0, 64}, {64.0, 64}, {10.0, 10}} {
		o := Map{}
		if c.in != nil {
			o["num_predict"] = c.in
		}
		capOutput(o, 64)
		eq(t, o["num_predict"], c.want, "capped value")
	}
	o := Map{}
	capOutput(o, 0)
	eq(t, o["num_predict"], float64(4096), "an unset cap still bounds the output")
}

func TestGenerationOptionBounds(t *testing.T) {
	e := setup(t, func(c *Config) { c.MaxOutputTokens = 64 })
	m := e.addNode("n1", 24, nil)
	user := e.userKey(-1)
	sent := func() Map {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.lastBody["options"].(Map)
	}
	msgs := []Map{{"role": "user", "content": "hi"}}

	// The cap applies on every API, with and without a client value.
	eq(t, e.call("POST", "/v1/chat/completions", user, Map{"model": "m", "messages": msgs}).status, 200, "chat")
	eq(t, sent()["num_predict"], float64(64), "default = cap")
	eq(t, e.call("POST", "/v1/chat/completions", user, Map{"model": "m", "messages": msgs, "max_tokens": 1e15}).status, 200, "huge max_tokens")
	eq(t, sent()["num_predict"], float64(64), "huge max_tokens lowered to the cap")
	eq(t, e.call("POST", "/v1/chat/completions", user, Map{"model": "m", "messages": msgs, "max_completion_tokens": 10, "seed": 3, "stop": []string{"x"}}).status, 200, "small")
	o := sent()
	eq(t, o["num_predict"], float64(10), "small value kept")
	eq(t, o["seed"], float64(3), "seed forwarded")
	eq(t, e.call("POST", "/api/chat", user, Map{"model": "m", "messages": msgs, "stream": false,
		"options": Map{"num_predict": -1, "num_gpu": 99, "num_ctx": 2048}}).status, 200, "ollama no-limit")
	o = sent()
	eq(t, o["num_predict"], float64(64), "-1 (no limit) becomes the cap")
	eq(t, o["num_ctx"], float64(2048), "num_ctx forwarded")
	if _, has := o["num_gpu"]; has {
		t.Fatal("unknown option reached the node")
	}
	eq(t, e.call("POST", "/api/generate", user, Map{"model": "m", "prompt": "hi", "stream": false}).status, 200, "generate")
	eq(t, sent()["num_predict"], float64(64), "generate capped")
	eq(t, e.call("POST", "/v1/completions", user, Map{"model": "m", "prompt": "hi", "max_tokens": 1000}).status, 200, "completions")
	eq(t, sent()["num_predict"], float64(64), "completions capped")

	// Invalid values are refused on every API (CWE-20). The admin key avoids the user key's rate limit.
	for _, b := range []Map{
		{"max_tokens": 0}, {"max_tokens": -1}, {"max_tokens": 2.5}, {"max_tokens": "5"}, {"temperature": 9},
		{"top_p": "x"}, {"seed": 1.5}, {"stop": []string{"a", "b", "c", "d", "e"}},
	} {
		b["model"], b["messages"] = "m", msgs
		eq(t, e.call("POST", "/v1/chat/completions", adminKey, b).status, 400, "openai refused")
	}
	for _, o := range []Map{{"num_predict": 0}, {"num_predict": "1"}, {"num_ctx": 1e9}, {"top_k": -1}, {"stop": 5}} {
		eq(t, e.call("POST", "/api/chat", adminKey, Map{"model": "m", "messages": msgs, "options": o}).status, 400, "ollama refused")
		eq(t, e.call("POST", "/api/generate", adminKey, Map{"model": "m", "prompt": "x", "options": o}).status, 400, "generate refused")
	}
	eq(t, e.call("POST", "/v1/completions", adminKey, Map{"model": "m", "prompt": "x", "top_p": 1.5}).status, 400, "completions top_p")
}
