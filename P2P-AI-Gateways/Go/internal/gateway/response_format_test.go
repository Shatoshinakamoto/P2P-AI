package gateway

// Tests for PRV-23b (response_format.go and the attach path): structured output and Think are strictly checked, the
// sampling options and think reach the node in the signed run command, and the node's reasoning comes back as
// reasoning_content / thinking without entering the answer or its integrity check.
//
// SECURITY: covers CWE-20 (closed shapes), CWE-400 (schema size and depth), CWE-354 (reasoning never breaks or
// bypasses the result hash check).

import (
	"strings"
	"sync"
	"testing"
)

func TestParseResponseFormat(t *testing.T) {
	if f, e := parseResponseFormat(nil); f != nil || e != nil {
		t.Fatal("absent format must be nil")
	}
	if f, e := parseResponseFormat(Map{"type": "text"}); f != nil || e != nil {
		t.Fatal("text means no format")
	}
	f, e := parseResponseFormat(Map{"type": "json_object"})
	if e != nil || f["type"] != "object" {
		t.Fatalf("json_object: %v %v", f, e)
	}
	schema := Map{"type": "object", "properties": Map{"a": Map{"type": "string"}}}
	f, e = parseResponseFormat(Map{"type": "json_schema", "json_schema": Map{"name": "x", "schema": schema}})
	if e != nil || f["properties"] == nil {
		t.Fatalf("json_schema: %v %v", f, e)
	}
	deep := Map{"type": "object"}
	cur := deep
	for i := 0; i < 12; i++ {
		n := Map{"type": "object"}
		cur["properties"] = Map{"x": n}
		cur = n
	}
	for name, v := range map[string]any{
		"not an object":  "json",
		"unknown type":   Map{"type": "xml"},
		"empty schema":   Map{"type": "json_schema", "json_schema": Map{"schema": Map{}}},
		"schema missing": Map{"type": "json_schema"},
		"too deep":       Map{"type": "json_schema", "json_schema": Map{"schema": deep}},
		"too large":      Map{"type": "json_schema", "json_schema": Map{"schema": Map{"description": strings.Repeat("x", 20000)}}},
	} {
		if _, e := parseResponseFormat(v); e == nil || e.status != 400 {
			t.Errorf("%s: want 400, got %v", name, e)
		}
	}
}

func TestParseThink(t *testing.T) {
	for _, c := range []struct {
		think, effort any
		want          string // "nil", "true", "false" or "400"
	}{
		{nil, nil, "nil"}, {true, nil, "true"}, {false, "high", "false"}, {nil, "none", "false"}, {nil, "low", "true"},
		{"yes", nil, "400"}, {nil, "max", "400"}, {nil, 3.0, "400"},
	} {
		b, e := parseThink(c.think, c.effort)
		got := "nil"
		switch {
		case e != nil:
			got = "400"
		case b != nil && *b:
			got = "true"
		case b != nil:
			got = "false"
		}
		eq(t, got, c.want, "think")
	}
}

// thinkNode is an attached fake node that records the run command and answers with reasoning, then text.
func thinkNode(t *testing.T) (*attachEnv, string, func() Map) {
	t.Helper()
	var mu sync.Mutex
	var last Map
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.onRun = func(body Map) []Map {
		mu.Lock()
		last = body
		mu.Unlock()
		return []Map{{"type": "token", "token": "", "reasoning": "Let me think."}, tokenEv("Answer."),
			{"type": "completed", "tokens": 2, "result_sha256": hexSum("Answer."), "token_events": 2}}
	}
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	return ae, ae.userKey(-1), func() Map { mu.Lock(); defer mu.Unlock(); return last }
}

func TestAttachedRunCarriesSamplingThinkAndFormat(t *testing.T) {
	ae, k, last := thinkNode(t)
	r := ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"top_p": 0.5, "seed": 7, "stop": []any{"END"}, "temperature": 0.2,
		"reasoning_effort": "high", "response_format": Map{"type": "json_object"}}))
	eq(t, r.status, 200, r.text)
	msg := r.json["choices"].([]any)[0].(Map)["message"].(Map)
	eq(t, msg["content"], "Answer.", "answer text has no reasoning")
	eq(t, msg["reasoning_content"], "Let me think.", "reasoning_content")
	body := last()
	opts, _ := body["options"].(Map)
	eq(t, opts["top_p"], 0.5, "top_p reaches the node")
	eq(t, opts["seed"], 7.0, "seed reaches the node")
	eq(t, opts["temperature"], 0.2, "temperature")
	stops, _ := opts["stop"].([]any)
	if len(stops) != 1 || stops[0] != "END" {
		t.Fatalf("stop: %v", opts["stop"])
	}
	eq(t, body["think"], true, "think reaches the node")
	if f, _ := body["format"].(Map); f["type"] != "object" {
		t.Fatalf("format: %v", body["format"])
	}
	// A bad value never reaches a node.
	r = ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"think": "yes"}))
	eq(t, r.status, 400, r.text)
}

func TestAttachedStreamSendsReasoningSeparately(t *testing.T) {
	ae, k, _ := thinkNode(t)
	r := ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": true, "think": true}))
	eq(t, r.status, 200, r.text)
	if !strings.Contains(r.text, `"reasoning_content":"Let me think."`) {
		t.Fatalf("no reasoning_content in stream: %s", r.text)
	}
	if !strings.Contains(r.text, `"content":"Answer."`) || strings.Contains(r.text, `"content":"Let me think."`) {
		t.Fatalf("reasoning leaked into content: %s", r.text)
	}
	o := ae.call("POST", "/api/chat", k, chat("hi", Map{"think": true}))
	if !strings.Contains(o.text, `"thinking":"Let me think."`) {
		t.Fatalf("ollama stream lacks thinking: %s", o.text)
	}
}
