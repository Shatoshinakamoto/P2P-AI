package node

// Tests for the backend timings in the completed event (NODE-SPEC 3.3, latency stage 0).
// SECURITY: the backend's numbers are input; these tests check that only whole numbers in
// [0, 2^53-1] are forwarded and everything else is left out (CWE-20).

import (
	"fmt"
	"strings"
	"testing"
)

func TestAddBackendTimingsBounds(t *testing.T) {
	cases := []struct {
		in   any
		want any // nil = left out
	}{
		{float64(1500000), int64(1500000)},
		{float64(0), int64(0)},
		{float64(maxTimingNs), int64(maxTimingNs)},
		{float64(-1), nil},
		{1.5, nil},
		{float64(1 << 54), nil},
		{"1500000", nil},
		{true, nil},
		{nil, nil},
		{map[string]any{"ns": 1.0}, nil},
	}
	for _, c := range cases {
		ev := map[string]any{}
		addBackendTimings(ev, map[string]any{"load_duration": c.in, "prompt_eval_duration": c.in, "eval_duration": c.in})
		for _, f := range backendTimingFields {
			got, ok := ev[f]
			if c.want == nil && ok {
				t.Fatalf("%s=%v forwarded as %v, want it left out", f, c.in, got)
			}
			if c.want != nil && got != c.want {
				t.Fatalf("%s=%v forwarded as %v, want %v", f, c.in, got, c.want)
			}
		}
	}
	ev := map[string]any{}
	addBackendTimings(ev, nil) // no final chunk
	if len(ev) != 0 {
		t.Fatalf("timings added without a final chunk: %v", ev)
	}

	// ADR-038 E2: prompt_eval_count is forwarded only when it is a whole number in [0, 1e9] (CWE-20).
	pecCases := []struct {
		in   any
		want any
	}{
		{float64(0), int64(0)},
		{float64(420), int64(420)},
		{float64(maxPromptEvalCount), int64(maxPromptEvalCount)},
		{float64(-1), nil},
		{12.5, nil},
		{float64(maxPromptEvalCount + 1), nil},
		{"420", nil},
		{true, nil},
		{nil, nil},
	}
	for _, c := range pecCases {
		ev := map[string]any{}
		addBackendTimings(ev, map[string]any{"prompt_eval_count": c.in})
		got, ok := ev["prompt_eval_count"]
		if c.want == nil && ok {
			t.Fatalf("prompt_eval_count=%v forwarded as %v, want it left out", c.in, got)
		}
		if c.want != nil && got != c.want {
			t.Fatalf("prompt_eval_count=%v forwarded as %v, want %v", c.in, got, c.want)
		}
	}
}

func TestCompletedEventCarriesBackendTimings(t *testing.T) {
	gw, ol, n := setup(t)
	cycle(t, n)
	ol.setLoaded("llama3.2:1b")
	last := func(job string) map[string]any {
		ev := gw.EventsFor(job)
		return ev[len(ev)-1]
	}
	run := func(job, prompt string, opts map[string]any) map[string]any {
		t.Helper()
		body := map[string]any{"job_id": job, "model_digest": d1, "prompt": prompt}
		if opts != nil {
			body["options"] = opts
		}
		gw.Send(cmd("c-"+job, "run_inference", body), EnvOpts{})
		cycle(t, n)
		waitFor(t, func() bool { return completed(gw.EventsFor(job)) })
		done := last(job)
		if done["type"] != "completed" {
			t.Fatalf("%s did not complete: %v", job, done)
		}
		return done
	}

	ol.mu.Lock()
	ol.Timings = map[string]any{"load_duration": 1500000, "prompt_eval_duration": 2500000, "eval_duration": 3500000, "prompt_eval_count": 128}
	ol.mu.Unlock()
	done := run("jtime", "a b", nil)
	// The mock gateway decodes the event as JSON, so the integers arrive as float64.
	for f, want := range map[string]float64{"load_duration": 1500000, "prompt_eval_duration": 2500000, "eval_duration": 3500000, "prompt_eval_count": 128} {
		if done[f] != want {
			t.Fatalf("%s = %v, want %v (event %v)", f, done[f], want, done)
		}
	}

	// Hostile or broken backend numbers are left out; the job itself still completes.
	ol.mu.Lock()
	ol.Timings = map[string]any{"load_duration": -5, "prompt_eval_duration": "soon", "eval_duration": 0.5, "prompt_eval_count": -7}
	ol.mu.Unlock()
	done = run("jbad", "a b", nil)
	for _, f := range append(backendTimingFields[:], "prompt_eval_count") {
		if v, ok := done[f]; ok {
			t.Fatalf("bad %s forwarded as %v", f, v)
		}
	}

	// The output-token cap stops the stream before Ollama's final chunk: no timings are sent.
	ol.mu.Lock()
	ol.Timings = map[string]any{"load_duration": 1500000, "prompt_eval_duration": 2500000, "eval_duration": 3500000}
	ol.mu.Unlock()
	words := make([]string, 40)
	for i := range words {
		words[i] = fmt.Sprintf("w%d", i)
	}
	done = run("jcap", strings.Join(words, " "), map[string]any{"max_tokens": 3})
	for _, f := range backendTimingFields {
		if v, ok := done[f]; ok {
			t.Fatalf("%s = %v sent without a final chunk", f, v)
		}
	}
}
