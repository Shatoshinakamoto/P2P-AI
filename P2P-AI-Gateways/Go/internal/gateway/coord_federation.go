package gateway

// coord_federation.go — CWF-17 (nexus-engine docs/roadmap/COORDINATOR-WORKFLOWS-PLAN.md): coordinator queues across
// a federation, so threads at several sites wait for ONE scarce thing (the owner's PC) on the hub that owns it.
// Opt-in on both sides: GATEWAY_COORD_QUEUES=on plus GATEWAY_COORD_QUEUES_FEDERATION=on (default off).
//
//	user --GET  /v1/coord/hub/resources-->                 member --POST /v1/member/coord {op:list}--> hub
//	user --POST /v1/coord/hub/resources/{id}/join-->       member --{op:join, key_id, resource, units, note}--> hub
//	user --GET  /v1/coord/hub/tickets/{id}[/wait]-->       member --{op:view|wait, key_id, ticket, timeout_s}--> hub
//	user --POST /v1/coord/hub/tickets/{id}/renew, DELETE -->  member --{op:renew|release, ...}--> hub
//
// The hub keeps the ticket under the owner "fm:<member_id>:<key_id>"; the waiter wakes the moment a holder at any
// site releases (the hub's long poll, at most 25 s per call so it fits the member link's 30 s call timeout).
//
// Trust boundaries and controls:
//   - Hub side: only a live federation session of an approved member at trust "trusted" (NIST AC-3, AC-6); the
//     hub advertises coord_v1 only when its operator turned it on. Only resources an admin created with
//     "shared": true are listed or joinable (deny by default, NIST AC-4). Strict allow-listed body, 8 KiB cap,
//     key ids [A-Za-z0-9._-]{1,64} (no ':' so one member cannot reach into another's namespace, CWE-639), the
//     same unit/note checks as local joins (CWE-20, CWE-117), at most coordMaxPerMember live tickets and
//     coordMaxMemberWaits concurrent waits per member (CWE-770). A member's waiting ticket that it has not asked
//     about for coordRemoteIdle ends, so a member that left cannot block the queue.
//   - What a member says about its own users is believed only inside its namespace: a trusted member can act for
//     any of its keys, never for the hub's keys or another member's (accepted; members are approved by an admin).
//   - Member side: the caller's own key (user or admin) is required; the member forwards only its key id, never a
//     secret (CWE-522); answers from the hub are size-capped and must be JSON (CWE-20). Foreman grants cannot be
//     tied to hub tickets (they stay local, foreman.go).
//
// Dependencies: standard library only.

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	coordHubPrefix      = "/v1/coord/hub/"
	fedCoordFeature     = "coord_v1"
	coordRemoteIdle     = 5 * time.Minute
	coordMaxPerMember   = 64
	coordMaxMemberWaits = 32
	coordFedMaxWait     = 25 * time.Second // under fedCallTimeout (30 s) of the member's hub client
	coordFedMaxBody     = 8 << 10
	coordFedMaxAnswer   = 64 << 10
)

var coordKeyIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// coordRemoteOwner reports whether a ticket owner is a federation member's key ("fm:<member>:<key>").
func coordRemoteOwner(owner string) bool { return strings.HasPrefix(owner, "fm:") }

// coordMemberPrefix is "fm:<member>:" for a member owner ("" otherwise); key ids hold no ':', so the last ':' ends it.
func coordMemberPrefix(owner string) string {
	if !coordRemoteOwner(owner) {
		return ""
	}
	return owner[:strings.LastIndex(owner, ":")+1]
}

// coordFederationOn reports whether this gateway takes part in federated queues.
func (g *Gateway) coordFederationOn() bool {
	return g.coordQueuesOn() && g.Cfg.Fabric.CoordQueuesFederation == "on"
}

// ---- hub

// coordWaits counts concurrent member waits per member id (CWE-770).
var coordWaits = struct {
	sync.Mutex
	n map[string]int
}{n: map[string]int{}}

// hubCoordFeatures adds coord_v1 to the hello features when this hub shares queues.
func (h *fedHub) hubCoordFeatures(features []string) []string {
	if h.g.coordFederationOn() {
		return append(features, fedCoordFeature)
	}
	return features
}

// coord serves POST /v1/member/coord: one queue operation for one of the member's keys.
func (h *fedHub) coord(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	l, e := h.session(r, ip)
	if e != nil {
		return e
	}
	if !h.g.coordFederationOn() {
		return newErr(403, "this hub does not share coordinator queues", "coord_off")
	}
	h.mu.Lock()
	mem, known := h.members[l.memberID]
	h.mu.Unlock()
	if !known || mem.Status != "approved" || mem.Trust != "trusted" {
		return newErr(403, "only approved members at trust trusted join hub queues", "not_trusted")
	}
	body, e := h.g.readBodyLimit(w, r, coordFedMaxBody)
	if e != nil {
		return e
	}
	for key := range body {
		switch key {
		case "op", "key_id", "resource", "ticket", "units", "note", "timeout_s":
		default:
			return newErr(400, "unknown field", "invalid_request") // SECURITY: strict allow-list (CWE-20)
		}
	}
	op, _ := body["op"].(string)
	keyID, _ := body["key_id"].(string)
	if !coordKeyIDRe.MatchString(keyID) {
		return newErr(400, "key_id must be 1..64 of A-Z a-z 0-9 . _ -", "invalid_request")
	}
	owner := "fm:" + l.memberID + ":" + keyID // SECURITY: the member's own namespace only (CWE-639)
	b := h.g.coordBook()
	if b.loadErr != nil {
		return newErr(503, "the hub's coordinator queues are unavailable", "unavailable")
	}
	defer h.g.coordSave(b)
	now := time.Now()
	h.g.coordSweep(b, now)
	switch op {
	case "list":
		b.mu.Lock()
		out := []Map{}
		for _, cr := range b.resources {
			if cr.Shared {
				out = append(out, cr.view(false)) // counts only (CWE-200)
			}
		}
		b.mu.Unlock()
		sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
		return ok(w, Map{"object": "list", "data": out})
	case "join":
		id, _ := body["resource"].(string)
		units, okU := coordWhole(body, "units", 1, 1, coordMaxCapacity)
		note, okN := coordText(body["note"], coordMaxNote, false)
		if !coordResourceRe.MatchString(id) || !okU || !okN {
			return newErr(400, "resource id, units 1..64 and note at most 200 printable characters", "invalid_request")
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		cr := b.resources[id]
		if cr == nil || !cr.Shared {
			return newErr(404, "not found", "not_found") // SECURITY: unshared resources look missing (NIST AC-4)
		}
		t, e := b.joinLocked(cr, owner, units, note, now)
		if e != nil {
			return e
		}
		h.audit("coord_joined", l.memberID, Map{"resource": cr.ID, "units": units})
		send(w, http.StatusCreated, t.view(now, cr), nil)
		return nil
	case "view", "release", "renew", "wait":
		id, _ := body["ticket"].(string)
		timeout, okT := coordWhole(body, "timeout_s", 20, 0, int(coordFedMaxWait/time.Second))
		if !coordTicketRe.MatchString(id) || !okT {
			return newErr(400, "ticket id and timeout_s 0..25", "invalid_request")
		}
		if op == "wait" {
			coordWaits.Lock()
			if coordWaits.n[l.memberID] >= coordMaxMemberWaits {
				coordWaits.Unlock()
				e := newErr(429, "too many waits from this member", "rate_limit_exceeded")
				e.retry = 5
				return e
			}
			coordWaits.n[l.memberID]++
			coordWaits.Unlock()
			defer func() {
				coordWaits.Lock()
				coordWaits.n[l.memberID]--
				coordWaits.Unlock()
			}()
		}
		return h.g.coordTicketOp(w, r.Context(), b, owner, false, id, op, timeout, now)
	}
	return newErr(400, "op must be list, join, view, wait, renew or release", "invalid_request")
}

// ---- member

// coordHubProxy serves /v1/coord/hub/... for this gateway's keys by asking the hub. k passed handleCoord's checks.
func (g *Gateway) coordHubProxy(w http.ResponseWriter, r *http.Request, k *APIKey, rest string) *apiErr {
	m := g.fed
	if !g.coordFederationOn() || m == nil {
		return newErr(404, "this gateway does not use hub queues", "not_found")
	}
	m.mu.Lock()
	tok, connected, hubOn := m.session, m.state == "connected", m.hubCoord
	m.mu.Unlock()
	if !connected || tok == "" {
		return newErr(503, "the hub link is not connected; try again shortly", "unavailable")
	}
	if !hubOn {
		return newErr(404, "the hub does not share coordinator queues", "not_found")
	}
	if !coordKeyIDRe.MatchString(k.ID) {
		return newErr(403, "this key cannot use hub queues", "forbidden")
	}
	req := Map{"key_id": k.ID} // SECURITY: the key id only, never the secret (CWE-522)
	parts := strings.Split(rest, "/")
	switch {
	case rest == "resources" && r.Method == http.MethodGet:
		req["op"] = "list"
	case len(parts) == 3 && parts[0] == "resources" && parts[2] == "join" && r.Method == http.MethodPost:
		if !coordResourceRe.MatchString(parts[1]) {
			return newErr(404, "not found", "not_found")
		}
		body, e := g.readBodyLimit(w, r, coordFedMaxBody)
		if e != nil {
			return e
		}
		for key := range body {
			if key != "units" && key != "note" {
				return newErr(400, "unknown field", "invalid_request") // SECURITY: strict allow-list (CWE-20)
			}
		}
		req["op"], req["resource"] = "join", parts[1]
		if v, has := body["units"]; has {
			req["units"] = v
		}
		if v, has := body["note"]; has {
			req["note"] = v
		}
	case len(parts) >= 2 && parts[0] == "tickets" && coordTicketRe.MatchString(parts[1]):
		req["ticket"] = parts[1]
		action := strings.Join(parts[2:], "/")
		switch {
		case action == "" && r.Method == http.MethodGet:
			req["op"] = "view"
		case action == "" && r.Method == http.MethodDelete:
			req["op"] = "release"
		case action == "renew" && r.Method == http.MethodPost:
			req["op"] = "renew"
		case action == "wait" && r.Method == http.MethodGet:
			req["op"], req["timeout_s"] = "wait", 20
			if s := r.URL.Query().Get("timeout_s"); s != "" {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 || n > int(coordFedMaxWait/time.Second) {
					return newErr(400, "timeout_s must be 0..25 for hub queues", "invalid_request")
				}
				req["timeout_s"] = n
			}
		default:
			return newErr(405, "method not allowed", "method_not_allowed")
		}
	default:
		return newErr(404, "not found", "not_found")
	}
	st, data, err := m.call(r.Context(), "/v1/member/coord", tok, req, coordFedMaxAnswer)
	if err != nil {
		return newErr(502, "the hub did not answer", "hub_unreachable")
	}
	if st == 401 {
		return newErr(503, "the hub link is reconnecting; try again shortly", "unavailable")
	}
	var ans Map
	if json.Unmarshal(data, &ans) != nil { // SECURITY: only a JSON object is passed on (CWE-20)
		return newErr(502, "the hub answered something unexpected", "bad_hub_answer")
	}
	send(w, st, ans, nil)
	return nil
}

// noteCoordHello records whether the hub announced coord_v1. Caller holds m.mu.
func (m *fedMember) noteCoordHello(features []string) {
	m.hubCoord = slices.Contains(features, fedCoordFeature)
}
