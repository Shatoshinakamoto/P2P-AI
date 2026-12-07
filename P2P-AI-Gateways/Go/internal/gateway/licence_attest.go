package gateway

// licence_attest.go -- LIC-7b: licence attestations from nodes the operator trusts.
//
// Purpose: the catalogue's licence is the routing authority (docs/features/licence-routing.md), and a node's own
// licence report (LIC-7 `licence_advisory`) is shown but never routes, because a contributor node can report
// anything. Some operators run their own nodes and would rather route a model whose catalogue entry has no
// licence by what their own NEXUS backend detected in the file. GATEWAY_LICENCE_ATTESTERS lists those nodes' peer
// ids; a report from one of them, bound to the catalogue's pinned digest, fills the MISSING catalogue licence.
//
// How it works:
//   - Recording: node_model_info.go calls recordLicenceAttestation after a FRESH model_info answer (never a cached
//     one, which another node may have given). It is kept only when the peer is on the list, the catalogue pins a
//     digest for the model, the node's loaded digest equals that pin (checked before the command is sent), and the
//     advisory names one registry id with no conflict (not `unknown`, not `composite`).
//   - Use: licenceReasonLocked asks attestedLicence when the catalogue declares no licence. With none on record it
//     starts one bounded background collection (collectLicenceAttestation) and the request is decided as `unknown`
//     (fail closed); a later request uses the attestation.
//   - A catalogue declaration always wins; an attestation never widens a declared licence. Attestations expire
//     (licenceAttestTTL) and are dropped when the pin changes (keyed by digest).
//
// Inputs / trust boundaries: GATEWAY_LICENCE_ATTESTERS (operator, validated at start: at most 16 40-hex ids);
// node command results (untrusted, already reduced by sanitizeModelInfo / sanitizeLicenceHint).
//
// Security controls:
//   - NIST AC-3 / CWE-863 / CWE-345: off unless the operator names nodes; only those nodes count; deny by default
//     (no attestation = unknown).
//   - CWE-494: bound to the catalogue's pinned digest; an unpinned model is never attested.
//   - CWE-400 / CWE-770: bounded store, one collection per model at a time, at most one per licenceAttestRetry,
//     bounded wait per collection.
//   - NIST AU-2: every recorded attestation is written to the audit trail (kind "licence", subject = peer id).
//
// Dependencies: standard library and this package's node attach code only.

import (
	"context"
	"sync"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

const (
	// licenceAttestTTL is how long an attestation counts; the node is asked again after it.
	licenceAttestTTL = 24 * time.Hour
	// licenceAttestRetry is the shortest gap between two collections for one model.
	licenceAttestRetry = time.Minute
	// licenceAttestMax bounds the store (CWE-770).
	licenceAttestMax = 1024
	// licenceAttestWait bounds one background collection.
	licenceAttestWait = 2 * time.Minute
	// licenceAttestMaxPeers is the most attester ids GATEWAY_LICENCE_ATTESTERS may list.
	licenceAttestMaxPeers = 16
)

// licenceAttestation is one trusted node's licence report for one pinned digest.
type licenceAttestation struct {
	ID   string    // registry licence id
	Peer string    // the attesting node's peer id (40 hex)
	At   time.Time // when it was recorded
}

// licenceAttestStore holds attestations by pinned digest and the collection bookkeeping.
type licenceAttestStore struct {
	mu       sync.Mutex
	byDigest map[string]licenceAttestation
	lastTry  map[string]time.Time // model -> start of the last collection
	running  map[string]bool      // model -> a collection is in flight
}

// isLicenceAttester reports whether peer is on GATEWAY_LICENCE_ATTESTERS.
func (g *Gateway) isLicenceAttester(peer string) bool {
	for _, p := range g.Cfg.LicenceAttesters {
		if p == peer {
			return true
		}
	}
	return false
}

// recordLicenceAttestation keeps a trusted node's licence report for model (see the file header for the rules).
//
//   - model: the catalogue model name; pin: the catalogue's pinned digest ("" = unpinned: nothing recorded);
//     digest: the node's loaded digest, already normalised and already checked against pin by the caller;
//     peer: the answering node; meta: the sanitized model_info record.
//
// SECURITY: every condition must hold or nothing is recorded (CWE-345, CWE-494, CWE-863).
func (g *Gateway) recordLicenceAttestation(model, pin, digest, peer string, meta Map) {
	if len(g.Cfg.LicenceAttesters) == 0 || pin == "" || digest != pin || !g.isLicenceAttester(peer) {
		return
	}
	adv, isMap := meta["licence_advisory"].(Map)
	if !isMap {
		return
	}
	id, _ := adv["id"].(string)
	if conflict, _ := adv["conflict"].(bool); conflict || id == "unknown" || id == "composite" || !licence.IsKnownId(id) {
		return
	}
	now := time.Now()
	st := &g.licenceAttest
	st.mu.Lock()
	if st.byDigest == nil {
		st.byDigest = map[string]licenceAttestation{}
	}
	if len(st.byDigest) >= licenceAttestMax {
		for d, a := range st.byDigest {
			if now.Sub(a.At) > licenceAttestTTL {
				delete(st.byDigest, d)
			}
		}
		if len(st.byDigest) >= licenceAttestMax {
			st.byDigest = map[string]licenceAttestation{} // SECURITY: hard bound, never growth (CWE-770)
		}
	}
	prev, had := st.byDigest[pin]
	st.byDigest[pin] = licenceAttestation{ID: id, Peer: peer, At: now}
	st.mu.Unlock()
	if !had || prev.ID != id || prev.Peer != peer {
		// NIST AU-2: who attested which licence; the path carries the registry id only (allow-listed, no paths).
		g.auditAdd(auditEvent{At: now.Unix(), Kind: "licence", Path: "licence-attested:" + id, Subject: peer})
	}
}

// attestedLicence returns the live attestation's licence id for model's pinned digest, or "".
func (g *Gateway) attestedLicence(model string) string {
	if len(g.Cfg.LicenceAttesters) == 0 {
		return ""
	}
	pin := pinOf(g, model)
	if pin == "" {
		return ""
	}
	st := &g.licenceAttest
	st.mu.Lock()
	defer st.mu.Unlock()
	a, ok := st.byDigest[pin]
	if !ok || time.Since(a.At) > licenceAttestTTL {
		return ""
	}
	return a.ID
}

// startLicenceAttestation starts one background collection for model when attesters are configured, the model
// is pinned, none is running and the last one began at least licenceAttestRetry ago. Safe to call with plan()'s
// locks held: it only takes the store's own lock and starts a goroutine.
func (g *Gateway) startLicenceAttestation(model string) {
	if len(g.Cfg.LicenceAttesters) == 0 || g.attach == nil || pinOf(g, model) == "" {
		return
	}
	st := &g.licenceAttest
	st.mu.Lock()
	if st.running == nil {
		st.running, st.lastTry = map[string]bool{}, map[string]time.Time{}
	}
	if st.running[model] || time.Since(st.lastTry[model]) < licenceAttestRetry || len(st.running) >= licenceAttestMaxPeers {
		st.mu.Unlock()
		return
	}
	if _, known := st.lastTry[model]; !known && len(st.lastTry) >= licenceAttestMax {
		// SECURITY (ADR-053, CWE-770): bounded pacing state is never cleared, which would let every model be retried
		// at once. Entries past the retry pause no longer pace anything and go first; then the oldest eighth.
		for k, t := range st.lastTry {
			if time.Since(t) >= licenceAttestRetry {
				delete(st.lastTry, k)
			}
		}
		if len(st.lastTry) >= licenceAttestMax {
			evictOldest(st.lastTry, func(t time.Time) float64 { return float64(t.UnixNano()) })
		}
	}
	st.running[model], st.lastTry[model] = true, time.Now()
	st.mu.Unlock()
	go func() {
		defer func() {
			st.mu.Lock()
			delete(st.running, model)
			st.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), licenceAttestWait)
		defer cancel()
		g.collectLicenceAttestation(ctx, model)
	}()
}

// collectLicenceAttestation asks the attester nodes that serve model (attached, model_info_v1, not a federation
// member) for a fresh model_info, one after another, until one attestation is recorded.
func (g *Gateway) collectLicenceAttestation(ctx context.Context, model string) {
	// SECURITY: the operator's own nodes are asked at the highest trust level they hold; the list is the
	// routing candidate list, so an unapproved or offline node is never asked (NIST AC-4).
	for _, n := range g.Reg.Candidates(model, 0, TrustPublic) {
		if ctx.Err() != nil || g.attestedLicence(model) != "" {
			return
		}
		if !n.Attached || !n.ModelInfo || n.fedMember != "" || !g.isLicenceAttester(n.attachPeer) {
			continue
		}
		g.attach.modelInfoFrom(ctx, n, model, false)
	}
}
