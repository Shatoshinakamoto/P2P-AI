// advert_role.go (node) — ADR-039 M0: the optional advert fields `role`, `open_slots` and `offers.sandbox_os`, checked with
// the same rules as the protocol reference (decentralized/protocol/src/advert.ts checkRole / checkOffers).
//
// Inputs: one advert body already parsed by verifyAdvert (untrusted JSON, numbers as int64).
// Outputs: whether the fields are well formed, and whether the record is a dev-orchestrator.
// Trust boundary: directory records come from strangers; the fields sit inside the signed body, so a directory cannot
// change them without breaking the signature (CWE-345), but the signer itself is untrusted.
//
// Security controls:
//   - closed value sets and integer caps for every slot pool (CWE-20, CWE-400);
//   - open_slots only with role "dev-orchestrator", and a dev-orchestrator never offers federation or client access,
//     so one record cannot pass as both a private hub and a public gateway (NIST AC-6);
//   - discovery auto-join skips dev-orchestrators: a node helps one only by the owner's opt-in (help_dev_orchestrators, later phase).
//
// Dependencies: standard library only.
package node

// advertSlotCaps holds the most free places each dev-orchestrator slot pool may announce (ADR-039 section 4.2).
var advertSlotCaps = map[string]int64{
	"big_nexus": 10, "big_ollama": 5, "medium_nexus": 20, "medium_ollama": 10, "small_nexus": 40, "small_ollama": 20,
	"swarm_big": 5, "swarm_medium": 10, "swarm_small": 20, // up to half of each Nexus pool (ADR-039 O9)
	"tools_linux": 3, "tools_windows": 3, "tools_mac": 3, "tools_universal": 3, // 3 per sandbox OS (ADR-039 O4)
}

// advertSandboxOS is the closed set for offers.sandbox_os.
var advertSandboxOS = map[string]bool{"linux": true, "windows": true, "mac": true, "universal": true}

// advertRoleOK checks role and open_slots on a parsed advert body.
//
// Returns orch (the record is a dev-orchestrator) and ok (both fields are well formed). Preconditions: m is the
// whole top-level object of a record whose field names were already checked against the allow-list.
// Security: see the file header; any doubt fails closed (ok false).
func advertRoleOK(m map[string]any) (orch bool, ok bool) {
	rv, hasRole := m["role"]
	_, hasSlots := m["open_slots"]
	if hasRole {
		r, isStr := rv.(string)
		if !isStr || (r != "gateway" && r != "dev-orchestrator") {
			return false, false
		}
		orch = r == "dev-orchestrator"
	}
	if !orch {
		return false, !hasSlots
	}
	// SECURITY: a dev-orchestrator is private: no federation offer, no hub, no client access (NIST AC-6).
	if pub, _ := m["offers_public"].(bool); pub {
		return true, false
	}
	if hu, _ := m["hub_url"].(string); hu != "" {
		return true, false
	}
	if hk, _ := m["hub_public_key"].(string); hk != "" {
		return true, false
	}
	if _, has := m["client_access"]; has {
		return true, false
	}
	slots, isMap := m["open_slots"].(map[string]any)
	if !isMap || len(slots) != len(advertSlotCaps) {
		return true, false
	}
	n := map[string]int64{}
	for k, max := range advertSlotCaps {
		v, isInt := slots[k].(int64)
		if !isInt || v < 0 || v > max {
			return true, false
		}
		n[k] = v
	}
	// swarm entry places are part of their Nexus pool, so never more free than the pool itself
	if n["swarm_big"] > n["big_nexus"] || n["swarm_medium"] > n["medium_nexus"] || n["swarm_small"] > n["small_nexus"] {
		return true, false
	}
	return true, true
}

// advertOffersOK checks the optional offers object: the key "sandbox" (a boolean) and optionally "sandbox_os", 1-4
// distinct values of advertSandboxOS, allowed only with sandbox true. SECURITY: closed key set and types (CWE-20);
// a signed hint, never a right. Returns the sandbox flag and whether the object is well formed.
func advertOffersOK(v any) (sandbox bool, ok bool) {
	o, isMap := v.(map[string]any)
	if !isMap || len(o) < 1 || len(o) > 2 {
		return false, false
	}
	sb, isBool := o["sandbox"].(bool)
	if !isBool {
		return false, false
	}
	osv, hasOS := o["sandbox_os"]
	if len(o) == 2 && !hasOS {
		return false, false
	}
	if !hasOS {
		return sb, true
	}
	list, isList := osv.([]any)
	if !sb || !isList || len(list) < 1 || len(list) > len(advertSandboxOS) {
		return false, false
	}
	seen := map[string]bool{}
	for _, e := range list {
		s, isStr := e.(string)
		if !isStr || !advertSandboxOS[s] || seen[s] {
			return false, false
		}
		seen[s] = true
	}
	return sb, true
}
