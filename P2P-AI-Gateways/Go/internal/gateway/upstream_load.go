// upstream_load.go - ADR-039 M2: the Go gateway reads what an attached node says it can take from this gateway.
//
// Purpose: since ADR-039 M1 a Go node can serve several gateways (and later Dev-Orchestrators) at once. Its heartbeat
// to each one says, for that upstream only, how many jobs it could start now (`available_slots`), how many of this
// upstream's jobs wait in its queue (`queued`) and whether this upstream is a standby one right now (`standby`, main
// first mode while the node's main upstream is busy). See P2P-AI-Nodes/spec/NODE-SPEC.md section 3.4 and
// docs/features/multi-upstream-nodes.md. Without this file the gateway kept sending work to a node that had already
// given its slots to another gateway; the node then queued or refused the jobs.
//
// Inputs: the heartbeat `status` object of an attached node (node_attach.go heartbeat), after the session token was
// checked. Outputs: an upstreamLoad record kept on the peer and copied to its registry entry (Registry.SetUpstreamLoad),
// which the scheduler (scheduler.go excludeReason, Saturated) and the model catalog (api_models.go catalogFor) read.
//
// Trust boundary: everything here is a node claim. SECURITY: the claims can only make a node take LESS work from this
// gateway (fewer slots, or none while on standby); they never raise a limit the gateway or the node's capabilities set,
// never change trust, approval or which models it may serve (NIST AC-6, CWE-807). Each field is parsed strictly
// (integral numbers in a fixed range, the JSON value true only for standby); anything else means "not reported" and
// the node is routed as before M2 (CWE-20). A node that lies to get more work gains nothing: its own job limit and the
// gateway's GATEWAY_NODE_MAX_INFLIGHT still apply, and a node that lies to get less work only hurts itself.
//
// Dependencies: standard library only.
package gateway

import "math"

// maxUpstreamLoadCount bounds the slot and queue counts a node may report (CWE-20, CWE-400). The node's own
// max_concurrent_jobs is far lower; anything above this is treated as not reported.
const maxUpstreamLoadCount = 1 << 16

// upstreamLoad is one heartbeat's view of what the node can take from this gateway.
//
// Known is false until a heartbeat carries a valid available_slots; older nodes and non-Go nodes never send it, and
// then the scheduler ignores the record entirely (backward compatible). InflightAtBeat is the gateway's own in-flight
// count for the node when the heartbeat arrived: the node's free slots already account for those jobs, so the limit
// the scheduler applies is InflightAtBeat + Available (see Registry.SetUpstreamLoad).
type upstreamLoad struct {
	Known     bool
	Available int
	Queued    int
	Standby   bool
}

// countClaim reads a non-negative integral JSON number below maxUpstreamLoadCount.
//
// Returns the value and true, or 0 and false for anything else (missing, string, bool, fractional, NaN, negative, too
// large). SECURITY: strict allow-list parsing of an untrusted field (CWE-20, ASVS V5.1.3).
func countClaim(v any) (int, bool) {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f >= maxUpstreamLoadCount || f != math.Trunc(f) {
		return 0, false
	}
	return int(f), true
}

// parseUpstreamLoad reads available_slots, queued and standby from a heartbeat status object.
//
// st is the decoded `status` map (may be nil). The record is Known only when available_slots is valid; queued
// defaults to 0 and standby to false when missing or malformed. SECURITY: standby counts only as the JSON value true
// (a string "true" or 1 does not), and a malformed available_slots leaves the whole record unknown, so a broken or
// hostile value can never stop or widen routing by itself; it only falls back to the pre-M2 behaviour (CWE-20).
func parseUpstreamLoad(st Map) upstreamLoad {
	avail, ok := countClaim(st["available_slots"])
	if !ok {
		return upstreamLoad{}
	}
	queued, _ := countClaim(st["queued"])
	standby, isBool := st["standby"].(bool)
	return upstreamLoad{Known: true, Available: avail, Queued: queued, Standby: isBool && standby}
}

// SetUpstreamLoad stores a node's latest upstream load on its registry entry.
//
// n must be a node from this registry (attached nodes only; HTTP nodes never report this). The slot limit is the
// gateway's in-flight count for n now plus the free slots the node reported: the node counted the jobs it already
// runs for this gateway, so new work is allowed only into the slots it said are free. An unknown record clears the
// limit. SECURITY: the stored values only narrow routing (excludeReason); see the file header (NIST AC-6).
func (r *Registry) SetUpstreamLoad(n *Node, ld upstreamLoad) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !ld.Known {
		n.upSlotLimit, n.upStandby, n.upQueued, n.upKnown = 0, false, 0, false
		return
	}
	n.upKnown, n.upStandby, n.upQueued = true, ld.Standby, ld.Queued
	n.upSlotLimit = n.Inflight + ld.Available
}

// upstreamReasonLocked says why the node's own upstream report keeps it from new work now ("" = it does not).
// Caller holds r.mu.
func upstreamReasonLocked(n *Node) string {
	switch {
	case !n.upKnown:
		return ""
	case n.upStandby:
		return "node is on standby: its main upstream is busy (ADR-039 main-first)"
	case n.Inflight >= n.upSlotLimit:
		return "node has no free slot for this gateway (available_slots)"
	}
	return ""
}

// upstreamStatusLocked adds the node's upstream report to its admin status record (nil when none was reported).
// Caller holds r.mu. SECURITY: /v1/status needs the admin key; these are counts only, no other upstream is named
// (CWE-200).
func upstreamStatusLocked(n *Node) Map {
	if !n.upKnown {
		return nil
	}
	return Map{"standby": n.upStandby, "available_slots": max(0, n.upSlotLimit-n.Inflight), "queued": n.upQueued}
}

// SetOrchState sets a Dev-Orchestrator slot node's routing state (orchestrator_slots.go, ADR-039 M3b-M3d): hold is why
// it gets no model work yet ("" = none) and overflow that it is ranked after every slot holder.
func (r *Registry) SetOrchState(n *Node, hold string, overflow bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n.orchHold, n.orchOverflow = hold, overflow
}
