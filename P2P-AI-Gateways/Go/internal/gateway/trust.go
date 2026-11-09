package gateway

// trust.go -- trust levels: which nodes may see which requests (docs/public-network.md
// section 2, docs/features/gateway-trust-levels.md, SPEC.md section 9).
//
// Purpose: once strangers can run nodes, a prompt can reach a machine the operator does not
// control. Every node has a level and every request needs one:
//
//	private  > trusted > public
//
// A node may serve a request only if its level is equal to or higher than the request's.
//
// Where the levels come from (never from the node itself):
//   - node: the static GATEWAY_OLLAMA_URL node is private; a node that enrolls over HTTP or
//     attaches without an approval level gets GATEWAY_NODE_TRUST (trusted or public); an
//     approval (POST /v1/admin/nodes/approve) can carry a level; an admin can change one
//     node with POST /v1/admin/nodes/{id}/trust.
//   - request: the API key's min_trust (default GATEWAY_DEFAULT_MIN_TRUST), raised (never
//     lowered) for one request by the X-P2P-Trust header.
//
// Inputs and trust boundaries: the header value and the admin body are client text; they
// are checked against an exact allow-list. Stored levels (state file, Redis, approvals file)
// are re-checked when read.
//
// Security controls:
//   - CWE-807 / CWE-639: a node's level is never taken from anything the node sends.
//   - NIST AC-4 (information flow): Registry.Candidates and Registry.Distributed take the
//     required level as an argument, so every routing stage (finals, tiered drafts, failover,
//     the distributed cluster, embeddings) is planned from filtered lists.
//   - NIST SC-24 / CWE-636: when no node at the level is online the request fails with 503
//     no_eligible_node; the gateway never falls back to a lower level.
//   - CWE-20: exact, case-sensitive allow-list ("Private" is refused, not mapped).
//   - CWE-1188: the zero value of Trust is public, the lowest level, so a node record that was
//     built without a level can never serve a request that needs more.
//
// Dependencies: Go standard library only.

import (
	"log"
	"net/http"
)

// Trust is a trust level. The zero value is TrustPublic (the least trusted level), so a node
// whose level was never set cannot meet a stricter requirement (fail closed).
type Trust uint32

const (
	TrustPublic  Trust = iota // anyone who enrolled; prompts may be read by strangers
	TrustTrusted              // a contributor the operator knows
	TrustPrivate              // the gateway operator's own node
)

// trustNames is the exact allow-list, in ascending order of trust.
var trustNames = [...]string{TrustPublic: "public", TrustTrusted: "trusted", TrustPrivate: "private"}

// String returns the level's wire name. An out-of-range value prints as "public", the level
// it is treated as everywhere else.
func (t Trust) String() string {
	if t > TrustPrivate {
		return trustNames[TrustPublic]
	}
	return trustNames[t]
}

// ParseTrust maps an exact level name to its Trust. ok is false for anything else, including
// different letter case and surrounding spaces.
//
// SECURITY: exact allow-list (CWE-20); a typo must be an error, never a weaker level.
func ParseTrust(s string) (t Trust, ok bool) {
	for i, n := range trustNames {
		if s == n {
			return Trust(i), true
		}
	}
	return TrustPublic, false
}

// Meets reports whether a node at level t may serve a request that needs required.
func (t Trust) Meets(required Trust) bool {
	if t > TrustPrivate { // never produced by SetTrust; treat as public (fail closed)
		t = TrustPublic
	}
	return t >= required
}

// stricterTrust returns the higher of two levels (used so a header can raise, never lower).
func stricterTrust(a, b Trust) Trust {
	if b > a && b <= TrustPrivate {
		return b
	}
	return a
}

// Trust returns the node's level. The level is an atomic value, so callers do not need the
// registry lock (it is read by routing under Registry.mu and by the workspace copy under the
// attachment lock; an atomic avoids nesting those locks).
func (n *Node) Trust() Trust { return Trust(n.trust.Load()) }

// SetTrust sets the node's level. Callers are the gateway (registration, approvals, Redis
// sync) and the admin endpoint; never a node. An out-of-range value stores public.
func (n *Node) SetTrust(t Trust) {
	if t > TrustPrivate {
		t = TrustPublic
	}
	n.trust.Store(uint32(t))
}

// requiredTrust is the level one request needs: the key's min_trust, raised by an
// X-P2P-Trust header when the header asks for more. A lower header value is ignored.
//
// SECURITY: an unknown value, or the header sent more than once, is a 400 rather than being
// ignored, so a client that asked for "private" with a typo, or a proxy that appended a second
// value, does not get routing it did not intend (CWE-20). The answer does not echo the value.
func (g *Gateway) requiredTrust(r *http.Request, key *APIKey) (Trust, *apiErr) {
	need := g.Keys.TrustOf(key)
	vals := r.Header.Values("X-P2P-Trust")
	if len(vals) == 0 || (len(vals) == 1 && vals[0] == "") {
		return need, nil
	}
	if len(vals) > 1 {
		return need, newErr(400, "X-P2P-Trust must be private, trusted or public", "invalid_request")
	}
	t, ok := ParseTrust(vals[0])
	if !ok {
		return need, newErr(400, "X-P2P-Trust must be private, trusted or public", "invalid_request")
	}
	return stricterTrust(need, t), nil
}

// errNoEligibleNode is the 503 for "nodes could serve this, but none at the required level".
func errNoEligibleNode() *apiErr {
	e := newErr(503, "no node at the required trust level is available", "no_eligible_node")
	e.retry = 2
	return e
}

// SetNodeTrust changes node id's level and reports the node's name and previous level.
// found is false when this replica does not know the node. In shared mode (GATEWAY_REDIS_URL)
// the level of an HTTP-registered node is written to Redis first (P:nodetrust), so every
// replica routes by it after its next sync, and nothing changes here if Redis refuses
// (fail closed: a change only some replicas know would make routing depend on which replica
// a request reaches). Replica-local nodes (the static node, attached nodes) change in memory.
//
// A change lasts as long as the node's registration: a node that registers or attaches
// again starts from GATEWAY_NODE_TRUST (or its approval's level) again.
func (r *Registry) SetNodeTrust(id string, t Trust) (name string, from Trust, found bool, err error) {
	r.mu.Lock()
	n, s := r.Nodes[id], r.shared
	r.mu.Unlock()
	if n == nil {
		return "", TrustPublic, false, nil
	}
	if s != nil && !n.IsStatic && !n.Attached {
		ok, err := s.SetNodeTrust(id, t)
		if err != nil {
			return "", TrustPublic, false, err
		}
		if !ok {
			return "", TrustPublic, false, nil // removed or re-registered through another replica
		}
	}
	from = n.Trust()
	n.SetTrust(t)
	return n.Name, from, true, nil
}

// setNodeTrust handles POST /v1/admin/nodes/{id}/trust with body {"trust": "<level>"}. The
// caller has checked the admin key. Answers {id, name, trust}; 400 for a level that is not
// exactly private, trusted or public; 404 for an unknown node; 503 when Redis cannot store it.
//
// SECURITY: admin only (NIST AC-3, AC-6); every change is logged with the admin key id and
// gateway-validated values only (NIST AU-2, AU-3; the name is quoted, CWE-117).
func (g *Gateway) setNodeTrust(w http.ResponseWriter, id string, b Map, adminID string) *apiErr {
	str, _ := b["trust"].(string)
	t, ok := ParseTrust(str)
	if !ok {
		return newErr(400, "trust must be private, trusted or public", "invalid_request")
	}
	name, from, found, err := g.Reg.SetNodeTrust(id, t)
	if err != nil {
		return sharedUnavailable(err)
	}
	if !found {
		return newErr(404, "node not found", "not_found")
	}
	log.Printf("gateway: node trust changed: node_id=%s name=%q from=%s to=%s by=%s", id, name, from, t, adminID)
	send(w, 200, Map{"id": id, "name": name, "trust": t.String()}, nil)
	return nil
}
