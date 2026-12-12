// Tests for served_model_engine on chat answers (served_engine.go): non-stream OpenAI, Ollama chat and generate
// bodies, the last OpenAI stream chunk, the last Ollama stream line, and a nexus-proxy node. Never a node name.
package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestServedEngineOnChatAnswers(t *testing.T) {
	e := setup(t, nil)
	e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	r := e.call("POST", "/v1/chat/completions", k, chat("hello", nil))
	eq(t, r.json["served_model_engine"], "ollama", "openai body")
	if strings.Contains(r.text, "n1") {
		t.Fatalf("node name leaked: %s", r.text)
	}
	eq(t, e.call("POST", "/api/chat", k, chat("hi", Map{"stream": false})).json["served_model_engine"], "ollama", "ollama chat")
	eq(t, e.call("POST", "/api/generate", k, Map{"model": "m", "prompt": "yo", "stream": false}).json["served_model_engine"], "ollama", "generate")

	s := e.call("POST", "/v1/chat/completions", k, chat("a b", Map{"stream": true}))
	var withEngine []Map
	for _, l := range strings.Split(s.text, "\n") {
		if strings.HasPrefix(l, "data: {") {
			var m Map
			if err := json.Unmarshal([]byte(l[6:]), &m); err != nil {
				t.Fatal(err)
			}
			if m["served_model_engine"] != nil {
				withEngine = append(withEngine, m)
			}
		}
	}
	// Exactly one chunk carries it: the one with finish_reason (the last before [DONE] without usage).
	if len(withEngine) != 1 || withEngine[0]["served_model_engine"] != "ollama" ||
		withEngine[0]["choices"].([]any)[0].(Map)["finish_reason"] != "stop" {
		t.Fatalf("stream chunks with engine: %v", withEngine)
	}
	o := e.call("POST", "/api/chat", k, chat("a b", nil))
	lines := strings.Split(strings.TrimSpace(o.text), "\n")
	var last Map
	json.Unmarshal([]byte(lines[len(lines)-1]), &last)
	eq(t, last["served_model_engine"], "ollama", "ollama stream last line")
}

func TestServedEngineNexusNode(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.extraCaps = Map{"model_engine": "nexus-proxy", "nexus": Map{"profile_version": 1.0, "engine_version": "0.1.0",
		"features": []any{"stateless", "tool-calls-out"}}}
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	c := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false}))
	eq(t, c.status, 200, c.text)
	eq(t, c.json["served_model_engine"], "nexus-proxy", "nexus engine (Ollama-style body)")
	s := ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": true}))
	if !strings.Contains(s.text, `"served_model_engine":"nexus-proxy"`) {
		t.Fatalf("stream lacks the engine: %s", s.text)
	}
}
