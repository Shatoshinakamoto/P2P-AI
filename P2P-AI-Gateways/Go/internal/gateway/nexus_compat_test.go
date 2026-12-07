// nexus_compat_test.go -- Pass 8 (ADR-054): the gateway's side of the P2P-AI <-> NEXUS Engine profile contract.
//
// C3: nexus.features is read strictly; a request with tools goes to a nexus-proxy node only when its proxy declared
// tool-calls-out (tool calls come back to the gateway's approvals), and such a node still serves plain chat.
// C2: the NEXUS Engine token ledger (completed event nexus_tokens) is validated, counted per cluster for nexus-proxy
// nodes only, and never reaches clients.
// Security controls exercised: CWE-20, CWE-117 (allow-lists), NIST AC-4 and OWASP LLM06 (tool routing), CWE-400.
package gateway

import (
	"strings"
	"testing"
)

func TestNexusFeaturesOf(t *testing.T) {
	rec := func(features any) Map {
		return Map{"model_engine": "nexus-proxy", "nexus": Map{"profile_version": 1.0, "engine_version": "0.1.0", "features": features}}
	}
	got := nexusFeaturesOf(rec([]any{"stateless", "tool-calls-out", "stateless"}))
	if strings.Join(got, ",") != "stateless,tool-calls-out" {
		t.Fatalf("dedupe and order: %v", got)
	}
	long := make([]any, maxNexusFeatures+1)
	for i := range long {
		long[i] = "f"
	}
	for name, caps := range map[string]Map{
		"ollama node":     {"model_engine": "ollama", "nexus": Map{"profile_version": 1.0, "features": []any{"tool-calls-out"}}},
		"no record":       {"model_engine": "nexus-proxy"},
		"profile v2":      {"model_engine": "nexus-proxy", "nexus": Map{"profile_version": 2.0, "features": []any{"tool-calls-out"}}},
		"not a list":      rec("tool-calls-out"),
		"too many":        rec(long),
		"markup mixed in": rec([]any{"tool-calls-out", "<script>"}),
		"newline":         rec([]any{"tool-calls-out\nx"}),
		"not a string":    rec([]any{"tool-calls-out", 1.0}),
		"upper case":      rec([]any{"Tool-Calls-Out"}),
	} {
		if got := nexusFeaturesOf(caps); len(got) != 0 {
			t.Errorf("%s: got %v, want none", name, got)
		}
	}
}

func TestToolSafeNode(t *testing.T) {
	cases := []struct {
		n    *Node
		safe bool
	}{
		{&Node{}, true},                      // HTTP node
		{&Node{ModelEngine: "ollama"}, true}, // attached Ollama node
		{&Node{ModelEngine: "nexus-proxy"}, false},
		{&Node{ModelEngine: "nexus-proxy", NexusFeatures: []string{"stateless"}}, false},
		{&Node{ModelEngine: "nexus-proxy", NexusFeatures: []string{"stateless", "tool-calls-out"}}, true},
	}
	for i, c := range cases {
		if toolSafeNode(c.n) != c.safe {
			t.Errorf("case %d: toolSafeNode = %v", i, !c.safe)
		}
	}
	all := []*Node{cases[0].n, cases[2].n, cases[4].n}
	if got := toolSafeNodes(all); len(got) != 2 || got[0] != cases[0].n || got[1] != cases[4].n {
		t.Fatalf("toolSafeNodes kept %d", len(got))
	}
	if len(all) != 3 || all[1] != cases[2].n {
		t.Fatal("toolSafeNodes must not change its input")
	}
}

// capsNexusWithout is a nexus-proxy node whose handshake did not list tool-calls-out.
func capsNexusWithout(base Map) Map {
	out := capsWithEngine(base, "nexus-proxy")
	out["nexus"] = Map{"profile_version": float64(1), "engine_version": "0.1.0", "features": []any{"stateless"}}
	return out
}

func TestToolRequestsSkipNexusWithoutToolCallsOut(t *testing.T) {
	ae := agentEnv(t, nil)
	ollNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "ollama"))
	nxNode, _ := newToolNode(t, ae, capsNexusWithout(toolCaps(false)))
	owner, _, pid := copiedProject(t, ae)
	ollScript := newScript(ollNode,
		callToolsWithPromptTokens(10, toolCallOf("read_file", Map{"path": "a.txt"})),
		answerWithPromptTokens("from-ollama", 12))
	nxScript := newScript(nxNode, answerWithPromptTokens("from-nexus", 5))
	req := Map{"model": "m", "messages": []Map{{"role": "user", "content": "Read a.txt."}},
		"p2p": Map{"project_id": pid, "tools": []string{"list_files", "read_file"}}}
	r := mustStatus(t, ae.call("POST", "/v1/chat/completions", owner, req), 200, "chat with tools")
	if nxScript.count() != 0 || ollScript.count() != 2 {
		t.Fatalf("a nexus node without tool-calls-out must get no tool request (ollama=%d nexus=%d): %s",
			ollScript.count(), nxScript.count(), r.text)
	}
	// With model_engine nexus-proxy only the unsafe node is left: fail closed, never a silent fallback.
	req["p2p"].(Map)["model_engine"] = "nexus-proxy"
	res := ae.call("POST", "/v1/chat/completions", owner, req)
	if res.status == 200 || nxScript.count() != 0 {
		t.Fatalf("explicit nexus-proxy with no tool-safe nexus node must fail: %d %s (nexus=%d)", res.status, res.text, nxScript.count())
	}
}

func TestNexusTokensOfAndChatChunk(t *testing.T) {
	good := Map{"original": 900.0, "packed": 300.0, "saved": 600.0}
	if got := nexusTokensOf(good); got == nil || got["packed"] != 300.0 {
		t.Fatalf("valid ledger: %v", got)
	}
	for name, v := range map[string]any{
		"missing":      Map{"original": 1.0, "packed": 1.0},
		"fraction":     Map{"original": 1.5, "packed": 1.0, "saved": 0.0},
		"negative":     Map{"original": 1.0, "packed": -1.0, "saved": 0.0},
		"too large":    Map{"original": 2e9, "packed": 1.0, "saved": 0.0},
		"saved > orig": Map{"original": 1.0, "packed": 0.0, "saved": 2.0},
		"string":       Map{"original": "1", "packed": 0.0, "saved": 0.0},
		"not a map":    "900",
	} {
		if nexusTokensOf(v) != nil {
			t.Errorf("%s must be dropped", name)
		}
	}
	c := chatChunk("m", "ok", nil, "", true, Map{"tokens": 3.0, nexusTokensField: good}, 9)
	if nexusTokensOf(c[nexusTokensField]) == nil {
		t.Fatalf("final chunk must carry the validated ledger: %v", c)
	}
	c = chatChunk("m", "ok", nil, "", true, Map{"tokens": 3.0, nexusTokensField: Map{"original": "<b>"}}, 9)
	if _, present := c[nexusTokensField]; present {
		t.Fatal("an invalid ledger must not be passed on")
	}
}

func TestNexusTokenMetricsCountNexusNodesOnly(t *testing.T) {
	g := &Gateway{metrics: newMetrics()}
	ledger := Map{nexusTokensField: Map{"original": 900.0, "packed": 300.0, "saved": 600.0}}
	g.observeNodeStats(&Node{Cluster: "edge", ModelEngine: "nexus-proxy"}, ledger)
	g.observeNodeStats(&Node{Cluster: "edge", ModelEngine: "nexus-proxy"}, ledger)
	g.observeNodeStats(&Node{Cluster: "edge", ModelEngine: "ollama"}, ledger) // not a Nexus node: not counted
	g.metrics.mu.Lock()
	s := *g.metrics.nexusTokens["edge"]
	g.metrics.mu.Unlock()
	if s != [2]float64{1800, 600} {
		t.Fatalf("sums %v", s)
	}
	for i := 0; i < maxLatencySeries+5; i++ {
		g.metrics.observeNexusTokens("c"+strings.Repeat("x", i%3)+string(rune('a'+i%26))+string(rune('a'+i/26)), 1, 1)
	}
	g.metrics.mu.Lock()
	n := len(g.metrics.nexusTokens)
	g.metrics.mu.Unlock()
	if n > maxLatencySeries {
		t.Fatalf("series must be capped, got %d", n)
	}
}

func TestNodeAttachNexusTokenLedgerEndToEnd(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.MetricsToken = metricsToken })
	f := newFakeNode(t, ae)
	f.extraCaps = Map{"model_engine": "nexus-proxy", "nexus": Map{"profile_version": 1.0, "engine_version": "0.1.0",
		"features": []any{"stateless", "tool-calls-out"}}}
	f.attach(enroll)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 || nodes[0].ModelEngine != "nexus-proxy" || strings.Join(nodes[0].NexusFeatures, ",") != "stateless,tool-calls-out" {
		t.Fatalf("attached nodes %+v", nodes)
	}
	cluster := nodes[0].Cluster
	ledger := Map{"original": 900, "packed": 300, "saved": 600}
	f.mu.Lock()
	f.onRun = func(Map) []Map {
		return []Map{{"type": "token", "token": "hello"}, {"type": "completed", "tokens": 1, nexusTokensField: ledger}}
	}
	f.mu.Unlock()
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	c := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false}))
	eq(t, c.status, 200, c.text)
	if strings.Contains(c.text, nexusTokensField) {
		t.Fatalf("the ledger must not reach clients: %s", c.text)
	}
	s := ae.call("POST", "/v1/chat/completions", k, chat("hi", nil)) // streamed
	eq(t, s.status, 200, s.text)
	if strings.Contains(s.text, nexusTokensField) {
		t.Fatalf("the ledger must not reach streaming clients: %s", s.text)
	}
	txt := ae.call("GET", "/metrics", metricsToken, nil).text
	lbl := func(kind string) string {
		return `p2p_gateway_nexus_prompt_tokens_total{cluster="` + cluster + `",kind="` + kind + `"}`
	}
	eq(t, metricValue(t, txt, lbl("original")), 1800.0, "original tokens")
	eq(t, metricValue(t, txt, lbl("packed")), 600.0, "packed tokens")
	st := ae.call("GET", "/v1/status", adminKey, nil)
	if !strings.Contains(st.text, `"nexus_features":["stateless","tool-calls-out"]`) {
		t.Fatalf("admin status must list the node's nexus features: %s", st.text)
	}
}
