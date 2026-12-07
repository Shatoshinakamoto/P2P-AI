package gateway

// Tests for the backend timings attached nodes send in their completed event (NODE-SPEC 3.3,
// latency stage 0): the gateway records them in its latency histograms and speed estimate, and
// does not pass them on to clients. SECURITY: the numbers come from the node, so the tests also check that bad values
// are dropped and that a claimed speed cannot exceed maxTokenRate (CWE-20).

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestNodeTimingBounds(t *testing.T) {
	for _, c := range []struct {
		in   any
		want int64
		ok   bool
	}{
		{1.5e6, 1500000, true},
		{0.0, 0, true},
		{float64(maxNodeTimingNs), maxNodeTimingNs, true},
		{-1.0, 0, false},
		{0.5, 0, false},
		{math.Pow(2, 54), 0, false},
		{math.NaN(), 0, false},
		{math.Inf(1), 0, false},
		{"1500000", 0, false},
		{true, 0, false},
		{nil, 0, false},
		{json.Number("1500000"), 0, false},
	} {
		got, ok := nodeTiming(c.in)
		if ok != c.ok || got != c.want {
			t.Fatalf("nodeTiming(%v) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestGenStatsSpeedBound(t *testing.T) {
	if o := genStats(Map{"eval_count": 50.0, "eval_duration": 1e9}); o.Tokens != 50 || o.GenSeconds != 1 {
		t.Fatalf("honest stats: %+v", o)
	}
	// 5 tokens in 1 ns is 5e9 tokens/s: the reported time is ignored and wall-clock time is used.
	if o := genStats(Map{"eval_count": 5.0, "eval_duration": 1.0}); o.Tokens != 5 || o.GenSeconds != 0 {
		t.Fatalf("absurd speed accepted: %+v", o)
	}
}

func TestChatChunkCarriesNodeTimings(t *testing.T) {
	final := Map{"type": "completed", "tokens": 5.0, "load_duration": 2e8, "prompt_eval_duration": 1e8, "eval_duration": 5e8}
	o := chatChunk("m", "", nil, "", true, final, 3)
	for field, want := range map[string]any{"load_duration": int64(2e8), "prompt_eval_duration": int64(1e8), "eval_duration": int64(5e8), "eval_count": 5} {
		eq(t, o[field], want, field)
	}
	// Untrusted numbers that are not whole numbers in [0, 2^53-1] are dropped, not clamped.
	o = chatChunk("m", "", nil, "", true, Map{"tokens": 5.0, "load_duration": -5.0, "prompt_eval_duration": 0.5, "eval_duration": math.Pow(2, 60)}, 3)
	for _, field := range nodeTimingFields {
		if v, ok := o[field]; ok {
			t.Fatalf("bad %s kept as %v", field, v)
		}
	}
	if o = chatChunk("m", "x", nil, "", false, nil, 0); o["load_duration"] != nil || o["eval_count"] != nil {
		t.Fatalf("a token chunk carries final stats: %v", o)
	}
}

func TestNodeAttachRecordsBackendTimings(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.MetricsToken = metricsToken })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes %v", nodes)
	}
	cluster := nodes[0].Cluster
	var timings Map // what the node puts in its completed event; read under f.mu
	f.mu.Lock()
	f.onRun = func(Map) []Map {
		f.mu.Lock()
		ev := Map{"type": "completed", "tokens": 5}
		for k, v := range timings {
			ev[k] = v
		}
		f.mu.Unlock()
		return []Map{{"type": "token", "token": "hello world"}, ev}
	}
	timings = Map{"load_duration": 2e8, "prompt_eval_duration": 1e8, "eval_duration": 5e8} // 5 tokens in 0.5 s
	f.mu.Unlock()
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)

	c := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false}))
	eq(t, c.status, 200, c.text)
	eq(t, c.json["eval_count"], 5.0, "eval_count")
	// Node-reported timings are not passed on to clients, as for HTTP-registered nodes.
	for _, field := range nodeTimingFields {
		if v, ok := c.json[field]; ok {
			t.Fatalf("%s passed on to the client as %v", field, v)
		}
	}
	s := ae.call("POST", "/api/chat", k, chat("hi", nil))
	eq(t, s.status, 200, s.text)
	if !strings.Contains(s.text, `"done":true`) {
		t.Fatalf("stream did not finish: %q", s.text)
	}
	eq(t, ae.call("POST", "/v1/chat/completions", k, chat("hi", nil)).status, 200, "openai chat")

	txt := ae.call("GET", "/metrics", metricsToken, nil).text
	lbl := `{cluster="` + cluster + `"}`
	for series, want := range map[string]float64{
		"p2p_gateway_node_load_seconds_count" + lbl:            3,
		"p2p_gateway_node_load_seconds_sum" + lbl:              0.6,
		"p2p_gateway_node_prompt_eval_seconds_sum" + lbl:       0.3,
		"p2p_gateway_generation_tokens_per_second_count" + lbl: 3,
		"p2p_gateway_generation_tokens_per_second_sum" + lbl:   30,
		"p2p_gateway_inference_dispatch_seconds_count":         3,
	} {
		if got := metricValue(t, txt, series); math.Abs(got-want) > 1e-9 {
			t.Fatalf("%s = %v, want %v", series, got, want)
		}
	}

	// Untrusted numbers: negative, fractional and a string are dropped; a whole number beyond
	// the node timeout (5 s here) and an absurd speed are not recorded. Requests still succeed.
	f.mu.Lock()
	timings = Map{"load_duration": -5.0, "prompt_eval_duration": 0.5, "eval_duration": "soon"}
	f.mu.Unlock()
	eq(t, ae.call("POST", "/api/chat", k, chat("bad", Map{"stream": false})).status, 200, "bad timings")
	f.mu.Lock()
	timings = Map{"load_duration": 6e9, "prompt_eval_duration": math.Pow(2, 60), "eval_duration": 1.0}
	f.mu.Unlock()
	eq(t, ae.call("POST", "/api/chat", k, chat("slow", Map{"stream": false})).status, 200, "out-of-range timings")
	txt = ae.call("GET", "/metrics", metricsToken, nil).text
	eq(t, metricValue(t, txt, "p2p_gateway_node_load_seconds_count"+lbl), 3.0, "bad loads not recorded")
	eq(t, metricValue(t, txt, "p2p_gateway_node_prompt_eval_seconds_count"+lbl), 3.0, "bad prompt evals not recorded")
	eq(t, metricValue(t, txt, "p2p_gateway_generation_tokens_per_second_count"+lbl), 3.0, "bad speeds not recorded")
	eq(t, metricValue(t, txt, "p2p_gateway_inference_dispatch_seconds_count"), 5.0, "dispatch counts every request")
}
