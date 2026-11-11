package gateway

// selftrain_api.go -- HTTP routes of idle evaluation jobs (selftrain.go, ADR-023 slice S2c).
//
//	GET  /v1/experimental/self-training?limit=   settings, counters and stored scores (any key)
//	POST /v1/admin/self-training/pause           admin: stop sending idle evaluations (persisted)
//	POST /v1/admin/self-training/resume          admin: send them again
//
// SECURITY: every route needs a key (auth); pause and resume need the admin role, pass the key's rate limits and
// are written to the admin audit trail by the request wrapper like every /v1/admin change (NIST AC-6, AU-2). The
// answer holds model digests, cleaned model names, environment labels and counts: no node identity, no prompt, no
// answer text. `limit` is range-checked (CWE-20). 503 when the feature is off, so "off" differs from "empty".

import (
	"net/http"
	"strconv"
)

func isSelfTrainRoute(p string) bool {
	return p == "/v1/experimental/self-training" || p == "/v1/admin/self-training/pause" || p == "/v1/admin/self-training/resume"
}

func (g *Gateway) handleSelfTrain(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	p, m := r.URL.Path, r.Method
	admin := p != "/v1/experimental/self-training"
	k, e := g.auth(ip, r, admin) // SECURITY: the switch is admin-only (NIST AC-6)
	if e != nil {
		return e
	}
	if g.selftrain == nil {
		return newErr(503, "idle-time self-training is not enabled on this gateway", "service_unavailable")
	}
	switch {
	case !admin && m == http.MethodGet:
		limit := 100
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 1000 {
				return newErr(400, "limit must be 1 to 1000", "invalid_request")
			}
			limit = n
		}
		return ok(w, g.selftrain.view(limit))
	case admin && m == http.MethodPost:
		if e := g.enforce(k); e != nil {
			return e
		}
		paused := p == "/v1/admin/self-training/pause"
		g.selftrain.setPaused(paused)
		return ok(w, Map{"object": "self_training", "paused": paused})
	}
	return newErr(405, "method not allowed", "method_not_allowed")
}
