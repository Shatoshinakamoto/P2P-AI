// missions_plan_format.go -- constrained output for Autopilot plans (EXPERIMENTAL, part of ADR-022).
//
// Purpose: a small model often wraps its plan in prose or breaks the JSON, and every such answer costs a whole cycle
// ("bad_json", "no_json"). With GATEWAY_AUTOPILOT_PLAN_FORMAT (default true) the planning call carries the JSON Schema
// of a plan, and a node that knows the optional "format" field of run_inference (NODE-SPEC section 4; the Go and
// Python nodes) hands it to Ollama, which then can only produce text of that shape (structured outputs). Nodes that
// do not know the field ignore it, so the call still works there, unconstrained.
//
// Inputs / trust boundary: none from clients. The schema is the constant planFormat below. The model's answer stays
// untrusted: parseTasks still parses it strictly, bounds every field and caps the number of tasks (CWE-20).
// Security controls:
//   - the schema is fixed gateway data, small (well inside the node's 16 KiB / depth 8 bound) and never built from
//     project or request text, so nothing can make a node compile a hostile grammar (CWE-400, CWE-770);
//   - fail safe: when the constrained call fails, the plan is asked for once more without the schema and the mission
//     records "plan_format_fallback"; errors that a second call cannot change (no node, unknown model, a closed
//     request) are not retried, so a failing gateway is not asked twice (NIST SC-5);
//   - the setting only changes how the answer is produced, never what a plan may do: tools, approvals and caps of
//     the mission are unchanged.
//
// Dependencies: standard library only; the transport is completeOnceFormat (agent_runs_exec.go).
package gateway

import (
	"context"
	"log"
)

// planFormat is the JSON Schema of a plan: the shape planSystem asks for and parseTasks reads. Kept to keywords
// every structured-output grammar handles (type, properties, required, items); the task count and the text lengths
// are enforced by parseTasks, not by the grammar.
var planFormat = Map{
	"type": "object",
	"properties": Map{
		"tasks": Map{
			"type": "array",
			"items": Map{
				"type":       "object",
				"properties": Map{"title": Map{"type": "string"}, "detail": Map{"type": "string"}},
				"required":   []any{"title", "detail"},
			},
		},
	},
	"required": []any{"tasks"},
}

// planFormatFinal lists the error codes a second, unconstrained call cannot change.
var planFormatFinal = map[string]bool{"model_not_found": true, "no_capacity": true, "no_eligible_node": true, "client_closed": true}

// askPlan asks the model for a plan. With the setting on and the production seam present it sends planFormat; when
// that call fails for a reason a plain call may not share (for example a backend that rejects the schema), it asks
// once more without it. It returns the answer, the tokens of both calls, the error code of the failed constrained
// call ("" when there was none) and the error of the call whose answer is returned.
//
// Preconditions: the caller (autopilotCycle) has re-authorised the mission; key is the delegate, need its trust floor.
// SECURITY: fell is a short error code from this gateway, never model or node text, so it is safe in a mission event.
func (s *missionStore) askPlan(ctx context.Context, key *APIKey, need Trust, model string, msgs []Map) (text string, tokens int, fell string, e *apiErr) {
	return s.askShaped(ctx, key, need, model, msgs, planFormat, s.g.Cfg.AutopilotPlanFormat)
}

// askShaped is the shared constrained call of missions: with on true and the production seam present it sends format
// (a constant schema of this gateway: planFormat or improveFormat), and repeats the call once without it when the
// constrained call fails for a reason a plain call may not share. Returns as askPlan.
func (s *missionStore) askShaped(ctx context.Context, key *APIKey, need Trust, model string, msgs []Map, format Map, on bool) (text string, tokens int, fell string, e *apiErr) {
	if s.askFormat == nil || !on {
		text, tokens, e = s.ask(ctx, key, need, model, msgs)
		return text, tokens, "", e
	}
	text, tokens, e = s.askFormat(ctx, key, need, model, msgs, format)
	if e == nil || planFormatFinal[e.code] || ctx.Err() != nil {
		return text, tokens, "", e
	}
	fell = e.code
	// SECURITY: only the code is logged, never the prompt or the answer (CWE-532).
	log.Printf("missions: model call with a format failed (%s); asking once more without it", fell)
	text, more, e := s.ask(ctx, key, need, model, msgs)
	return text, tokens + more, fell, e
}
