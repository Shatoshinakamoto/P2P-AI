// agent_runs_trust_test.go tests trust levels (trust.go) in agent runs (agent_runs_exec.go):
// the level a run keeps from its start request, the model calls and the tool calls it routes
// only to nodes at or above that level, and the fail-closed answer when no node qualifies.
//
// SECURITY: these tests guard NIST AC-4 (a run's prompt, file reads and write arguments go
// only to nodes at the caller's level), SC-24 / CWE-636 (no fallback to a lower node) and
// CWE-1188 (an unknown stored level counts as the strictest one).
package gateway

import (
	"strings"
	"testing"
)

func TestAgentRunTrust(t *testing.T) {
	ae := agentEnv(t, nil) // enrolled nodes are trusted, keys need trusted
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}

	// The run keeps the key's level; a header cannot lower it.
	m := newScript(f, callTools(toolCallOf("list_files", nil)))
	r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "list_files"), "X-P2P-Trust", "public"), 202, "start")
	eq(t, r.json["trust"], any("trusted"), "level at start")
	run := waitRun(t, ae, owner, r.json["id"].(string))
	if run["state"] != agentCompleted || run["trust"] != "trusted" || tn.count() != 1 || m.count() != 2 {
		t.Fatalf("run at the key's level: %v (tool calls %d, model calls %d)", run, tn.count(), m.count())
	}

	// An unknown header is refused before anything is stored, and not echoed (CWE-20, CWE-117).
	for _, bad := range []string{"secret", "PRIVATE"} {
		r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "list_files"), "X-P2P-Trust", bad)
		if r.status != 400 || strings.Contains(r.text, bad) {
			t.Fatalf("bad header %q: %d %s", bad, r.status, r.text)
		}
	}
	list := mustStatus(t, ae.call("GET", "/v1/agents/runs", owner, nil), 200, "list").json["data"].([]any)
	eq(t, len(list), 1, "runs stored after bad headers")

	// A header that raises the level above every node: the run fails closed before the model
	// or the node sees anything (no lower fallback).
	m = newScript(f, callTools(toolCallOf("list_files", nil)))
	r = mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "list_files"), "X-P2P-Trust", "private"), 202, "start private")
	eq(t, r.json["trust"], any("private"), "raised level")
	run = waitRun(t, ae, owner, r.json["id"].(string))
	if run["state"] != agentFailed || runErr(run) != "no_eligible_node" || m.count() != 0 || tn.count() != 1 {
		t.Fatalf("private run on a trusted node: %v (model calls %d, tool calls %d)", run, m.count(), tn.count())
	}

	// An admin lowers the node while the model is proposing a call: the call is refused before
	// it reaches the node (checked at every call, not only at start), and the next model call
	// fails closed too.
	m = newScript(f, func(b Map) []Map {
		nodes[0].SetTrust(TrustPublic)
		return callTools(toolCallOf("list_files", nil))(b)
	})
	id := startRun(t, ae, owner, runBody(pid, "list_files"))
	run = waitRun(t, ae, owner, id)
	if run["state"] != agentFailed || runErr(run) != "no_eligible_node" || m.count() != 1 || tn.count() != 1 {
		t.Fatalf("run on a node lowered mid-run: %v (model calls %d, tool calls %d)", run, m.count(), tn.count())
	}
	calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json["calls"].([]any)
	if len(calls) != 1 || calls[0].(map[string]any)["state"] != "failed" || calls[0].(map[string]any)["code"] != "no_eligible_node" {
		t.Fatalf("calls on a lowered node: %v", calls)
	}

	// Raised again: runs flow.
	nodes[0].SetTrust(TrustTrusted)
	m = newScript(f, callTools(toolCallOf("list_files", nil)))
	run = waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid, "list_files")))
	if run["state"] != agentCompleted || tn.count() != 2 || m.count() != 2 {
		t.Fatalf("run after raising: %v (tool calls %d, model calls %d)", run, tn.count(), m.count())
	}
}

func TestAgentRunTrustLevel(t *testing.T) {
	// SECURITY: the stricter of the stored level and the key's level now; an unknown stored
	// value counts as private (fail closed, CWE-1188).
	ae := agentEnv(t, nil)
	g := ae.gw
	trusted := &APIKey{ID: "k1"}                      // GATEWAY_DEFAULT_MIN_TRUST (trusted)
	public := &APIKey{ID: "k2", MinTrust: "public"}   // may use public nodes
	private := &APIKey{ID: "k3", MinTrust: "private"} // only the gateway's own node
	cases := []struct {
		stored string
		key    *APIKey
		want   Trust
	}{
		{"public", public, TrustPublic},
		{"public", trusted, TrustTrusted},
		{"trusted", public, TrustTrusted},
		{"public", private, TrustPrivate},
		{"private", public, TrustPrivate},
		{"", public, TrustPrivate},
		{"bogus", public, TrustPrivate},
		{"public", nil, TrustPrivate},
	}
	for _, c := range cases {
		if got := g.agentTrust(&agentRun{Trust: c.stored}, c.key); got != c.want {
			t.Fatalf("stored %q, key %+v: got %s, want %s", c.stored, c.key, got, c.want)
		}
	}
}

func TestAgentRunApprovalTrust(t *testing.T) {
	// SECURITY: an approval does not override the trust level: a write approved while the copy's
	// node was lowered is refused before the node sees the file text (NIST AC-4).
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	m := newScript(f, callTools(toolCallOf("write_file", Map{"path": "b.txt", "text": "x"})))
	id := startRun(t, ae, owner, runBody(pid, "write_file"))
	a := pendingOf(t, ae, owner, id)
	nodes[0].SetTrust(TrustPublic) // an admin lowers the node while the call waits
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentFailed || runErr(run) != "no_eligible_node" || tn.count() != 0 || m.count() != 1 {
		t.Fatalf("approved write on a lowered node: %v (tool calls %d, model calls %d)", run, tn.count(), m.count())
	}
	calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json["calls"].([]any)
	if len(calls) != 1 || calls[0].(map[string]any)["code"] != "no_eligible_node" {
		t.Fatalf("calls: %v", calls)
	}
}
