package node

// phase_hints.go — P11-5 and P11-7 (arena-nexus-engine P2P-AI/09-agent-locality-exact-decoding-escalation-and-credit.md
// sections 4 and 7): two owner-declared hints a Go node can send with its capabilities, so a gateway with
// GATEWAY_PHASE_ROUTING=on can send each request to the node whose decoding suits it.
//
//   - power_mode "eco": the owner has capped this GPU's power (with the vendor's own tool, outside P2P-AI). Decode is
//     limited by memory bandwidth and barely slows down, while prefill slows more, so the gateway prefers this node
//     for decode-heavy work (short prompts) and puts it last for long uncached prompts. Published measurements: about
//     25 % less energy per token for a 3-6 % decode loss at a ~70 % cap.
//   - draftless_spec: the exact, model-free speed-ups the owner turned on and measured for this node's engine:
//     "ngram" / "prompt_lookup" (draft tokens copied from the prompt), "mtp" (the model's own multi-token heads),
//     "grammar_jump" (constrained decoding that skips schema-fixed tokens of tool calls). The gateway prefers such a
//     node for copy-heavy agent steps (the step after a read_file) and for tool-calling requests.
//
// Inputs: config power_mode, draftless_spec (owner-written). Output: capabilities power_mode, draftless_spec.
// Security controls:
//   - The node never changes GPU power limits or engine flags itself: that needs administrator rights and the owner's
//     yes (nexus-engine docs/security/gpu-safety-rules.md). These are declarations only.
//   - Allow-listed values, bounded list, duplicates refused at start (fail closed, CWE-20, NIST CM-6).
//   - A hint only reorders nodes inside a tier at the gateway, after every trust and licence filter, so a false hint
//     grants nothing; the gateway's own timing (fit routing, NR-15) still measures the node (NIST AC-4).
// Dependencies: standard library only.

import "sort"

const powerModeEco = "eco"

// draftlessModes is the allow-list for draftless_spec.
var draftlessModes = map[string]bool{"ngram": true, "prompt_lookup": true, "mtp": true, "grammar_jump": true}

// validatePhaseHints checks power_mode and draftless_spec and sorts the list.
func validatePhaseHints(c *Config) error {
	switch c.PowerMode {
	case "", powerModeEco:
	default:
		return cfgErr("power_mode must be empty or \"eco\"")
	}
	if len(c.DraftlessSpec) > len(draftlessModes) {
		return cfgErr("draftless_spec takes at most %d entries", len(draftlessModes))
	}
	seen := map[string]bool{}
	for _, m := range c.DraftlessSpec {
		if !draftlessModes[m] || seen[m] {
			return cfgErr("draftless_spec entries must be distinct values of ngram, prompt_lookup, mtp, grammar_jump")
		}
		seen[m] = true
	}
	sort.Strings(c.DraftlessSpec)
	return nil
}

// phaseHintsWire adds the hints to caps (nothing when none is set, so older gateways see no change).
func phaseHintsWire(c *Config, caps map[string]any) {
	if c.PowerMode == powerModeEco {
		caps["power_mode"] = powerModeEco
	}
	if len(c.DraftlessSpec) > 0 {
		caps["draftless_spec"] = append([]string(nil), c.DraftlessSpec...)
	}
}
