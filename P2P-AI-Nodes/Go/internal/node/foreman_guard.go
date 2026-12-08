// foreman_guard.go — opt-in agent guardrail for foreman loops (config "foreman_guardrail", default off).
//
// Purpose: apply the shared defensive guardrail (internal/guardrail, a byte-compatible port of nexus-engine's
// mcp_nx::guardrail) to the tool calls a foreman loop's model proposes (foreman.go, NR-10). The grant already caps
// model calls and tokens on the gateway side; this adds a node-owned turn / token / side-effect budget, an approval
// threshold and a hash-chained audit trail of every decision, so a node operator can make foreman work read-only or
// tightly bounded no matter what grant arrives.
//
// Trust boundaries: tool names and arguments come from a model (untrusted, OWASP LLM01/LLM06); the profile is the
// node operator's config file. A foreman loop runs unattended, so there is nobody to approve: a call the guardrail
// sends to approval is refused (fail closed, NIST AC-3).
//
// Security controls: budgets (CWE-400, CWE-770), deny-by-default levels from the node's own tool table, never the
// model's claim (NIST AC-6), decision log with SHA-256 chain and fixed reason codes, never arguments (NIST AU-2,
// AU-10, CWE-532), settings checked at load (CWE-20).
//
// Dependencies: standard library and internal/guardrail.
package node

import (
	"encoding/json"
	"log"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/guardrail"
)

// ForemanGuardrailConfig is the "foreman_guardrail" config object. Zero numbers mean the defaults (100 turns,
// 1,000,000 tokens, 20 side effects); max_side_effects -1 means none (read-only foreman work).
type ForemanGuardrailConfig struct {
	Enabled        bool   `json:"enabled"`
	MaxTurns       int    `json:"max_turns"`
	MaxTokens      int    `json:"max_tokens"`
	MaxSideEffects int    `json:"max_side_effects"`
	ApprovalAt     string `json:"approval_at"` // readonly | write | destructive (default destructive)
}

// profile checks the settings and builds the guardrail profile.
func (c *ForemanGuardrailConfig) profile() (guardrail.Profile, error) {
	p := guardrail.LockedDown()
	if c == nil {
		return p, nil
	}
	if c.MaxTurns != 0 {
		if c.MaxTurns < 1 || c.MaxTurns > 100_000 {
			return p, cfgErr("foreman_guardrail.max_turns must be 1..100000")
		}
		p.Budget.MaxTurns = uint64(c.MaxTurns)
	}
	if c.MaxTokens != 0 {
		if c.MaxTokens < 1 || c.MaxTokens > 1_000_000_000 {
			return p, cfgErr("foreman_guardrail.max_tokens must be 1..1000000000")
		}
		p.Budget.MaxTokens = uint64(c.MaxTokens)
	}
	switch n := c.MaxSideEffects; {
	case n == 0:
	case n == -1:
		p.Budget.MaxSideEffects = 0
	case n >= 1 && n <= 100_000:
		p.Budget.MaxSideEffects = uint64(n)
	default:
		return p, cfgErr("foreman_guardrail.max_side_effects must be -1 (none) or 1..100000")
	}
	if c.ApprovalAt != "" {
		l, err := guardrail.ParseLevel(c.ApprovalAt)
		if err != nil {
			return p, cfgErr("foreman_guardrail.approval_at must be readonly, write or destructive")
		}
		p.ApprovalAt = l
	}
	return p, nil
}

// foremanToolLevel is the node's own level of a foreman tool: write_file changes the project copy and run_tests
// runs the project's code on the gateway's runner; the rest only read.
func foremanToolLevel(name string) guardrail.Level {
	switch name {
	case "write_file", "run_tests":
		return guardrail.Write
	default:
		return guardrail.Readonly
	}
}

// foremanGuard starts the guardrail of one loop, or returns nil when the operator left it off.
func (n *Node) foremanGuard() *guardrail.Run {
	c := n.Cfg.ForemanGuardrail
	if c == nil || !c.Enabled {
		return nil
	}
	p, err := c.profile()
	if err != nil { // refused at load; a config built in code without load gets the locked-down profile
		p = guardrail.LockedDown()
	}
	return guardrail.NewRun(p)
}

// foremanGuardCheck decides one proposed call. It returns nil when the call may run, or the fixed error the model
// sees. Every decision is logged with its sequence number, verdict and chain hash (never the arguments).
func foremanGuardCheck(run *guardrail.Run, grantID, name string, args map[string]any) map[string]any {
	if run == nil {
		return nil
	}
	b, _ := json.Marshal(args)
	// SECURITY: the raw name goes to the guardrail, which refuses a name outside its strict alphabet (bad_tool_id);
	// the log line below carries only the sequence number, the fixed verdict code and hashes (CWE-117).
	v, e, err := run.Check(guardrail.Action{Kind: guardrail.KindTool, Tool: name, ToolLevel: foremanToolLevel(name),
		EstTokens: guardrail.EstimateTokens(string(b))}, uint64(time.Now().UnixMilli()))
	if err != nil {
		return map[string]any{"error": "guard_unavailable"}
	}
	log.Printf("foreman: grant %s guard seq=%d verdict=%s chain=%s", grantID, e.Seq, e.Verdict, e.ChainSHA256)
	switch {
	case v.Allowed():
		return nil
	case v.Code == "needs_approval":
		// SECURITY: unattended loop: nobody can approve, so the call is refused (fail closed).
		return map[string]any{"error": "guard_approval_required"}
	default:
		return map[string]any{"error": "guard_" + v.Code} // fixed reason code only (CWE-209)
	}
}
