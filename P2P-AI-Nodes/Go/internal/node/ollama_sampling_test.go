package node

// ollama_sampling_test.go -- PRV-23b: the sampling options and the Think switch a run_inference command may carry
// (samplingOptions and StreamCtx in ollama.go), and reasoning events (executor_sender.go).
// SECURITY tests: only in-range, allow-listed values reach Ollama (CWE-20); reasoning never joins the answer text.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestSamplingOptions(t *testing.T) {
	got := samplingOptions(map[string]any{"top_p": 0.9, "top_k": 40.0, "seed": -7.0, "stop": []any{"END", "###"}, "evil": "x"})
	if got["top_p"] != 0.9 || got["top_k"] != 40 || got["seed"] != int64(-7) || len(got["stop"].([]string)) != 2 || got["evil"] != nil {
		t.Fatalf("good values: %v", got)
	}
	if s := samplingOptions(map[string]any{"stop": "one"})["stop"].([]string); len(s) != 1 || s[0] != "one" {
		t.Fatalf("single stop: %v", s)
	}
	many := make([]any, maxStopWords+1)
	for i := range many {
		many[i] = "x"
	}
	for name, bad := range map[string]map[string]any{
		"top_p out of range": {"top_p": 1.5},
		"top_k fraction":     {"top_k": 2.5},
		"top_k too big":      {"top_k": 5000.0},
		"seed fraction":      {"seed": 1.5},
		"seed too big":       {"seed": 1e17},
		"seed as string":     {"seed": "7"},
		"too many stops":     {"stop": many},
		"stop too long":      {"stop": []any{strings.Repeat("a", maxStopBytes+1)}},
		"stop not a string":  {"stop": []any{"a", 3.0}},
		"empty stop":         {"stop": []any{""}},
	} {
		if got := samplingOptions(bad); len(got) != 0 {
			t.Errorf("%s passed on: %v", name, got)
		}
	}
}

// TestStreamCtxPassesSamplingAndThink checks the body Ollama receives and that "thinking" chunks come back unchanged.
func TestStreamCtxPassesSamplingAndThink(t *testing.T) {
	var mu sync.Mutex
	var seen map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = nil
		_ = json.Unmarshal(b, &seen)
		mu.Unlock()
		_, _ = io.WriteString(w, `{"message":{"role":"assistant","content":"","thinking":"hmm"},"done":false}`+"\n"+
			`{"message":{"role":"assistant","content":"ok"},"done":false}`+"\n"+`{"done":true,"eval_count":2}`+"\n")
	}))
	defer srv.Close()
	o, err := NewOllama(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	cmd := map[string]any{"messages": []any{map[string]any{"role": "user", "content": "hi"}}, "think": true,
		"options": map[string]any{"temperature": 0.1, "top_p": 0.5, "seed": 3.0, "stop": []any{"END"}, "top_k": 9.5}}
	var thinking, text strings.Builder
	if err := o.Stream("m", cmd, 64, func(ch map[string]any) bool {
		msg := sub(ch, "message")
		thinking.WriteString(str(msg, "thinking"))
		text.WriteString(str(msg, "content"))
		return true
	}); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	opts := seen["options"].(map[string]any)
	think := seen["think"]
	mu.Unlock()
	if opts["top_p"] != 0.5 || opts["seed"] != 3.0 || opts["temperature"] != 0.1 || opts["num_predict"] != 64.0 || opts["top_k"] != nil {
		t.Fatalf("options sent: %v", opts)
	}
	if think != true {
		t.Fatalf("think not sent: %v", think)
	}
	if thinking.String() != "hmm" || text.String() != "ok" {
		t.Fatalf("thinking %q text %q", thinking.String(), text.String())
	}
	// A non-boolean think is never forwarded.
	cmd["think"] = "yes"
	_ = o.Stream("m", cmd, 64, func(map[string]any) bool { return true })
	mu.Lock()
	defer mu.Unlock()
	if _, has := seen["think"]; has {
		t.Fatalf("non-boolean think forwarded: %v", seen["think"])
	}
}

// TestSenderKeepsReasoningApart checks that reasoning and answer text never share a token event.
func TestSenderKeepsReasoningApart(t *testing.T) {
	var mu sync.Mutex
	var evs []map[string]any
	s := newJobSender(func(ev map[string]any) { mu.Lock(); evs = append(evs, ev); mu.Unlock() })
	s.reasoningText("a")
	s.reasoningText("b")
	s.token("X")
	s.reasoningText("c")
	n := s.finish()
	mu.Lock()
	defer mu.Unlock()
	if n != len(evs) {
		t.Fatalf("sent %d, recorded %d", n, len(evs))
	}
	var reasoning, text strings.Builder
	for _, ev := range evs {
		r, _ := ev["reasoning"].(string)
		tok, _ := ev["token"].(string)
		if r != "" && tok != "" {
			t.Fatalf("mixed event: %v", ev)
		}
		reasoning.WriteString(r)
		text.WriteString(tok)
	}
	if reasoning.String() != "abc" || text.String() != "X" {
		t.Fatalf("reasoning %q text %q", reasoning.String(), text.String())
	}
}
