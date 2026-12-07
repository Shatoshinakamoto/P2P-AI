// nexus_tool_loop_test.go -- tests for ADR-038 phase E2: gateway tool loops on NEXUS nodes,
// real prompt_eval_count propagation from attached nodes, model_engine filtering, automatic
// nexus-proxy preference for tool-bearing runs, and trust/approval invariance.
//
// Security controls exercised:
//   - Input validation on model_engine and node-reported prompt_eval_count (CWE-20).
//   - Trust boundary invariance: an untrusted nexus-proxy node is never picked for a trusted run
//     (NIST AC-4, SC-24, CWE-636).
//   - Write-tool approval invariance: write calls still pause in awaiting_approval on nexus-proxy
//     nodes (NIST AC-3, OWASP LLM06).
//   - Least disclosure: run views and chat p2p blocks report engine kind only, never node names
//     (CWE-200).
package gateway

import (
	"testing"
	"time"
)

func capsWithEngine(base Map, engine string) Map {
	out := Map{}
	for k, v := range base {
		out[k] = v
	}
	out["model_engine"] = engine
	if engine == "nexus-proxy" {
		// The feature list of a real profile-v1 nexus-proxy (nexus-engine PROXY_FEATURES, ADR-054 C3).
		out["nexus"] = Map{"profile_version": float64(1), "engine_version": "0.1.0", "features": []any{"stateless",
			"tool-calls-out", "os-prefixed-tools", "stage-toolcards", "ollama-routes", "pull", "bearer-token", "limits"}}
	}
	return out
}

func answerWithPromptTokens(text string, promptTokens int) func(Map) []Map {
	return func(Map) []Map {
		return []Map{
			{"type": "token", "token": text},
			{"type": "completed", "tokens": 3, "prompt_eval_count": promptTokens},
		}
	}
}

func callToolsWithPromptTokens(promptTokens int, calls ...Map) func(Map) []Map {
	return func(Map) []Map {
		list := make([]any, len(calls))
		for i, c := range calls {
			list[i] = c
		}
		return []Map{
			{"type": "token", "token": "", "tool_calls": list},
			{"type": "completed", "tokens": 2, "prompt_eval_count": promptTokens},
		}
	}
}

func TestChatChunkPromptEvalCountBounds(t *testing.T) {
	// Valid whole integer in [1, 1e9] overrides the gateway's byte estimate.
	got := chatChunk("m", "ok", nil, "", true, Map{"tokens": float64(5), "prompt_eval_count": float64(77)}, 999)
	if got["prompt_eval_count"] != 77 {
		t.Fatalf("prompt_eval_count = %v, want 77", got["prompt_eval_count"])
	}
	// Hostile, zero, fractional, oversized or non-numeric values fall back to promptTokens (CWE-20).
	for _, bad := range []any{float64(0), float64(-3), 12.5, float64(1e9 + 1), "77", true, nil} {
		got = chatChunk("m", "ok", nil, "", true, Map{"tokens": float64(5), "prompt_eval_count": bad}, 321)
		if got["prompt_eval_count"] != 321 {
			t.Fatalf("bad prompt_eval_count=%v gave %v, want fallback 321", bad, got["prompt_eval_count"])
		}
	}
}

func TestNexusToolLoopChatWithToolsPrefersNexusAndPropagatesPromptTokens(t *testing.T) {
	ae := agentEnv(t, nil)
	// Attach Ollama node first so its registration order would otherwise tie-break ahead of NEXUS.
	ollNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "ollama"))
	nxNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "nexus-proxy"))
	owner, _, pid := copiedProject(t, ae)

	ollScript := newScript(ollNode, answerWithPromptTokens("from-ollama", 5000))
	nxScript := newScript(
		nxNode,
		callToolsWithPromptTokens(42, toolCallOf("read_file", Map{"path": "a.txt"})),
		answerWithPromptTokens("alpha summary", 64),
	)

	req := Map{
		"model": "m",
		"messages": []Map{
			{"role": "user", "content": "Read a.txt and summarize it."},
		},
		"p2p": Map{
			"project_id": pid,
			"tools":      []string{"list_files", "read_file"},
		},
	}
	r := mustStatus(t, ae.call("POST", "/v1/chat/completions", owner, req), 200, "chat with tools")
	if ollScript.count() != 0 || nxScript.count() != 2 {
		t.Fatalf("expected nexus-proxy preference (ollama=%d, nexus=%d)", ollScript.count(), nxScript.count())
	}
	usage, _ := r.json["usage"].(map[string]any)
	if usage["prompt_tokens"] != float64(42+64) {
		t.Fatalf("usage.prompt_tokens = %v, want 106 (full response: %s)", usage["prompt_tokens"], r.text)
	}
	p2p, _ := r.json["p2p"].(map[string]any)
	if p2p["served_model_engine"] != "nexus-proxy" {
		t.Fatalf("p2p.served_model_engine = %v, want nexus-proxy (full: %s)", p2p["served_model_engine"], r.text)
	}
	if _, leaked := p2p["node"]; leaked {
		t.Fatalf("node identity leaked in p2p response: %v", p2p)
	}
}

func TestNexusToolLoopAgentRunAndWriteApproval(t *testing.T) {
	ae := agentEnv(t, nil)
	nxNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "nexus-proxy"))
	owner, _, pid := copiedProject(t, ae)

	newScript(
		nxNode,
		callToolsWithPromptTokens(55, toolCallOf("read_file", Map{"path": "a.txt"})),
		callToolsWithPromptTokens(70, toolCallOf("write_file", Map{"path": "b.txt", "text": "beta\n"})),
		answerWithPromptTokens("wrote b.txt", 80),
	)

	body := runBody(pid, "read_file", "write_file")
	body["model_engine"] = "nexus-proxy"
	id := startRun(t, ae, owner, body)

	// Write tool must still pause with pending_approval on a nexus-proxy node (NIST AC-3, OWASP LLM06).
	a := pendingOf(t, ae, owner, id)
	if a["tool"] != "write_file" {
		t.Fatalf("expected pending write_file approval, got %v", a)
	}
	mustStatus(t, decide(ae, owner, id, Map{
		"approval_id":      a["id"],
		"decision":         "approve",
		"arguments_sha256": a["arguments_sha256"],
	}), 200, "approve write")
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted || run["result"] != "wrote b.txt" {
		t.Fatalf("run did not complete cleanly: %v", run)
	}
	if run["model_engine"] != "nexus-proxy" || run["served_model_engine"] != "nexus-proxy" {
		t.Fatalf("engine fields wrong: model_engine=%v served=%v", run["model_engine"], run["served_model_engine"])
	}
	usage, _ := run["usage"].(map[string]any)
	if usage["prompt_tokens"] != float64(55+70+80) {
		t.Fatalf("usage.prompt_tokens = %v, want 205", usage["prompt_tokens"])
	}
}

func TestNexusToolLoopEngineFilterValidationAndTrustInvariance(t *testing.T) {
	ae := agentEnv(t, nil)
	ollNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "ollama"))
	nxNode, _ := newToolNode(t, ae, capsWithEngine(toolCaps(false), "nexus-proxy"))
	owner, _, pid := copiedProject(t, ae)

	// Invalid model_engine values fail closed with 400 invalid_request (CWE-20).
	for _, bad := range []any{"bogus", "", 123, true} {
		b := runBody(pid, "list_files")
		b["model_engine"] = bad
		r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, b), 400, "bad model_engine")
		if errCode(r) != "invalid_request" {
			t.Fatalf("bad model_engine=%v gave code %q, want invalid_request", bad, errCode(r))
		}
		cb := Map{
			"model":    "m",
			"messages": []Map{{"role": "user", "content": "hi"}},
			"p2p":      Map{"project_id": pid, "tools": []string{"list_files"}, "model_engine": bad},
		}
		cr := mustStatus(t, ae.call("POST", "/v1/chat/completions", owner, cb), 400, "bad chat model_engine")
		if errCode(cr) != "invalid_request" {
			t.Fatalf("bad chat model_engine=%v gave code %q, want invalid_request", bad, errCode(cr))
		}
	}

	// Explicit model_engine="ollama" routes to ollama even when nexus-proxy is available.
	ollScript := newScript(ollNode, answerWithPromptTokens("ollama-ok", 180))
	nxScript := newScript(nxNode, answerWithPromptTokens("nexus-ok", 45))
	b := runBody(pid, "list_files")
	b["model_engine"] = "ollama"
	id := startRun(t, ae, owner, b)
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted || run["served_model_engine"] != "ollama" || ollScript.count() != 1 || nxScript.count() != 0 {
		t.Fatalf("explicit ollama failed: run=%v ollama=%d nexus=%d", run, ollScript.count(), nxScript.count())
	}

	// Trust invariance (NIST AC-4): lower nexus-proxy to TrustPublic, keep ollama at TrustTrusted.
	ae.gw.Reg.mu.Lock()
	for _, n := range ae.gw.Reg.Nodes {
		if n.ModelEngine == "nexus-proxy" {
			n.SetTrust(TrustPublic)
		} else {
			n.SetTrust(TrustTrusted)
		}
	}
	ae.gw.Reg.mu.Unlock()

	// Trusted run with model_engine="any" MUST pick the trusted ollama node, never untrusted nexus-proxy.
	ollScript2 := newScript(ollNode, answerWithPromptTokens("trusted-ollama", 200))
	nxScript2 := newScript(nxNode, answerWithPromptTokens("untrusted-nexus", 40))
	tb := runBody(pid, "list_files")
	tb["model_engine"] = "any"
	r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, tb, "X-P2P-Trust", "trusted"), 202, "trusted any")
	trun := waitRun(t, ae, owner, r.json["id"].(string))
	if trun["state"] != agentCompleted || trun["served_model_engine"] != "ollama" || ollScript2.count() != 1 || nxScript2.count() != 0 {
		t.Fatalf("trust boundary broken: run=%v ollama=%d nexus=%d", trun, ollScript2.count(), nxScript2.count())
	}

	// Trusted run requiring model_engine="nexus-proxy" fails closed with no_eligible_node (NIST AC-4, CWE-636).
	nb := runBody(pid, "list_files")
	nb["model_engine"] = "nexus-proxy"
	r2 := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, nb, "X-P2P-Trust", "trusted"), 202, "trusted nexus")
	nrun := waitRun(t, ae, owner, r2.json["id"].(string))
	if nrun["state"] != agentFailed || runErr(nrun) != "no_eligible_node" {
		t.Fatalf("expected no_eligible_node for untrusted nexus-proxy, got %v", nrun)
	}
	if nxScript2.count() != 0 {
		t.Fatalf("untrusted nexus-proxy node was called %d times", nxScript2.count())
	}
	_ = time.Second
}
