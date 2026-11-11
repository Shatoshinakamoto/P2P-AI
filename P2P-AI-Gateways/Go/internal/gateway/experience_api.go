package gateway

// experience_api.go -- HTTP routes of the experience store (experience.go, ADR-023 slice S1).
//
//	GET    /v1/experimental/experience?kind=&task_type=&limit=   list records (any key; records hold no project text)
//	POST   /v1/experimental/experience                           admin adds a `fact` {task_type?, environment?, model?, text}
//	DELETE /v1/experimental/experience/{id}                      admin removes one record
//
// SECURITY: every route needs a key (auth); writes need the admin role and pass the key's rate limits (enforce);
// query values are matched against fixed menus before use (CWE-20); the body is bounded (CWE-400); 503 when the
// feature is off, so a client can tell "off" from "empty" without the store existing.

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var expIDRe = regexp.MustCompile(`^/v1/experimental/experience/([0-9a-f]{64})$`)

func isExperienceRoute(p string) bool {
	return p == "/v1/experimental/experience" || expIDRe.MatchString(p)
}

func (g *Gateway) handleExperience(w http.ResponseWriter, r *http.Request, ip string) *apiErr {
	p, m := r.URL.Path, r.Method
	write := m != http.MethodGet
	k, e := g.auth(ip, r, write) // SECURITY: writes are admin-only (NIST AC-6)
	if e != nil {
		return e
	}
	if g.experience == nil {
		return newErr(503, "the experience store is not enabled on this gateway", "service_unavailable")
	}
	if write {
		if e := g.enforce(k); e != nil {
			return e
		}
	}
	switch {
	case p == "/v1/experimental/experience" && m == http.MethodGet:
		q := r.URL.Query()
		kind, tt := q.Get("kind"), q.Get("task_type")
		if (kind != "" && !expKinds[kind]) || (tt != "" && !expTaskTypes[tt]) {
			return newErr(400, "unknown kind or task_type", "invalid_request")
		}
		limit := 100
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 1000 {
				return newErr(400, "limit must be 1 to 1000", "invalid_request")
			}
			limit = n
		}
		recs, total := g.experience.list(kind, tt, limit)
		return ok(w, Map{"object": "list", "records": recs, "count": len(recs), "total": total, "summary": g.experience.counts()})
	case p == "/v1/experimental/experience" && m == http.MethodPost:
		body, e := g.readBodyLimit(w, r, 4<<10)
		if e != nil {
			return e
		}
		if kind, _ := body["kind"].(string); kind != "" && kind != "fact" {
			return newErr(400, "only kind \"fact\" can be added by hand", "invalid_request")
		}
		text, _ := body["text"].(string)
		tt, _ := body["task_type"].(string)
		env, _ := body["environment"].(string)
		model, _ := body["model"].(string)
		rec, e := g.experience.addFact(tt, env, model, text)
		if e != nil {
			return e
		}
		return ok(w, Map{"object": "experience.record", "record": rec})
	}
	if sm := expIDRe.FindStringSubmatch(p); sm != nil && m == http.MethodDelete {
		if !g.experience.remove(sm[1]) {
			return newErr(404, "no such record", "not_found")
		}
		return ok(w, Map{"deleted": sm[1]})
	}
	if strings.HasPrefix(p, "/v1/experimental/experience") {
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	return newErr(404, "not found", "not_found")
}
