// schedules_api.go -- the HTTP routes of scheduled prompts (ADR-059 phase SF1):
//
//	POST   /v1/schedules                          create                                      (API key)
//	GET    /v1/schedules                          this key's schedules, text included         (API key)
//	GET    /v1/schedules/{id}                     one schedule                                (owner)
//	PATCH  /v1/schedules/{id}                     pause/resume or change                      (owner)
//	DELETE /v1/schedules/{id}                     delete with its inbox                       (owner)
//	POST   /v1/schedules/{id}/run                 run now (counts toward the caps)            (owner)
//	GET    /v1/schedules/{id}/results             the inbox, newest first, ?after=&limit=     (owner)
//	DELETE /v1/schedules/{id}/results/{rid}       remove one answer once the app saved it     (owner)
//	GET    /v1/schedules/projects/{pid}/auto      is scheduled Auto on for this project       (project member)
//	PUT    /v1/schedules/projects/{pid}/auto      {"on": bool}: the project owner's opt-in    (project owner)
//	GET    /v1/admin/schedules/stats              counts and states only                      (admin key)
//	POST   /v1/admin/schedules/pause-all          kill switch: {"paused": true|false}         (admin key)
//
// Inputs: untrusted JSON and path ids. Outputs: schedule views (the owner's own text) and admin counts.
//
// Security controls:
//   - Every keyed route checks the key and GATEWAY_SCHEDULES (deny by default, NIST AC-3, CM-7). Account tokens
//     cannot use these routes (accountRouteScope lists none of them).
//   - Object-level checks: another key's schedule or answer answers 404, like an unknown id (CWE-639, OWASP API1).
//   - Closed field sets, length caps and range checks on every field (CWE-20); repeat rules in schedule_rules.go.
//   - Plan and Auto kinds need agent runs and a role in the project; Auto needs GATEWAY_SCHEDULE_AUTO, an editor
//     role and the project owner's opt-in (S1; OWASP LLM06, NIST AC-6).
//   - Creating, deleting, opt-ins and the kill switch are written to the audit trail with ids only (NIST AU-2,
//     AU-12; CWE-532). Admin stats never carry prompt or answer text or key ids.
//
// Dependencies: Go standard library only.
package gateway

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// scheduleRoute serves /v1/schedules and the two admin routes. handled is false for other paths.
func (g *Gateway) scheduleRoute(w http.ResponseWriter, r *http.Request, ip string) (bool, *apiErr) {
	p, m := r.URL.Path, r.Method
	if strings.HasPrefix(p, "/v1/admin/schedules/") {
		k, e := g.auth(ip, r, true)
		if e != nil {
			return true, e
		}
		if g.scheds == nil {
			return true, newErr(404, "schedules are off on this gateway (GATEWAY_SCHEDULES)", "schedules_off")
		}
		switch {
		case p == "/v1/admin/schedules/stats" && m == http.MethodGet:
			return true, ok(w, g.scheds.stats())
		case p == "/v1/admin/schedules/pause-all" && m == http.MethodPost:
			return true, g.schedulePauseAll(w, r, k, ip)
		case p == "/v1/admin/schedules/stats" || p == "/v1/admin/schedules/pause-all":
			return true, newErr(405, "method not allowed", "method_not_allowed")
		}
		return true, newErr(404, "not found", "not_found")
	}
	if p != "/v1/schedules" && !strings.HasPrefix(p, "/v1/schedules/") {
		return false, nil
	}
	k, e := g.auth(ip, r, false)
	if e != nil {
		return true, e
	}
	if g.scheds == nil {
		return true, newErr(404, "schedules are off on this gateway (GATEWAY_SCHEDULES)", "schedules_off")
	}
	if !g.schedulesAllowed(k) {
		return true, newErr(403, "this gateway does not offer schedules to this key (GATEWAY_SCHEDULES)", "schedules_not_allowed")
	}
	if p == "/v1/schedules" {
		switch m {
		case http.MethodGet:
			return true, g.scheduleList(w, k)
		case http.MethodPost:
			return true, g.scheduleCreate(w, r, k, ip)
		}
		return true, newErr(405, "method not allowed", "method_not_allowed")
	}
	parts := strings.Split(strings.TrimPrefix(p, "/v1/schedules/"), "/")
	if len(parts) == 3 && parts[0] == "projects" && parts[2] == "auto" {
		return true, g.scheduleAutoRoute(w, r, k, ip, parts[1])
	}
	id := parts[0]
	s := g.scheds
	s.mu.Lock()
	sc, err := s.getLocked(k.ID, id)
	s.mu.Unlock()
	if err != nil || len(parts) > 3 {
		return true, newErr(404, "no such schedule", "not_found")
	}
	switch {
	case len(parts) == 1 && m == http.MethodGet:
		return true, g.scheduleView(w, sc)
	case len(parts) == 1 && m == http.MethodPatch:
		return true, g.schedulePatch(w, r, k, sc)
	case len(parts) == 1 && m == http.MethodDelete:
		s.mu.Lock()
		if s.byID[sc.ID] == sc {
			s.removeLocked(sc)
		}
		s.mu.Unlock()
		g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "DELETE", Path: "/v1/schedules/" + sc.ID, KeyID: k.ID, IP: ip, Status: 200})
		return true, ok(w, Map{"object": "schedule", "id": sc.ID, "deleted": true})
	case len(parts) == 2 && parts[1] == "run" && m == http.MethodPost:
		return true, g.scheduleRunNow(w, sc)
	case len(parts) == 2 && parts[1] == "results" && m == http.MethodGet:
		return true, g.scheduleResults(w, r, sc)
	case len(parts) == 3 && parts[1] == "results" && m == http.MethodDelete:
		rid := parts[2]
		s.mu.Lock()
		found := false
		if resultIDRe.MatchString(rid) {
			for i, x := range sc.Results {
				if x.ID == rid {
					s.inboxBytes -= x.Size
					sc.Results = append(sc.Results[:i:i], sc.Results[i+1:]...)
					found = true
					break
				}
			}
		}
		if found {
			s.saveKeyLocked(sc.KeyID)
		}
		s.mu.Unlock()
		if !found {
			return true, newErr(404, "no such answer", "not_found")
		}
		return true, ok(w, Map{"object": "schedule.result", "id": rid, "deleted": true})
	}
	return true, newErr(405, "method not allowed", "method_not_allowed")
}

// scheduleFields is what create and change accept (closed set, CWE-20).
var scheduleFields = map[string]bool{"title": true, "prompt": true, "instructions": true, "model": true, "repeat": true,
	"kind": true, "project_id": true, "trust": true, "temperature": true, "max_tokens": true, "state": true}

// applyScheduleBody checks body and applies it to sc and t. creating allows kind and project_id; changing allows
// state. It returns a 400 for anything not allowed.
func (g *Gateway) applyScheduleBody(k *APIKey, body Map, sc *schedule, t *scheduleText, creating bool) *apiErr {
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	for key := range body {
		if !scheduleFields[key] || (creating && key == "state") || (!creating && (key == "kind" || key == "project_id")) {
			return bad("unknown or unchangeable field " + safeField(key))
		}
	}
	str := func(key string, max int, into *string) *apiErr {
		v, present := body[key]
		if !present {
			return nil
		}
		s, isStr := v.(string)
		if !isStr || len(s) > max || !utf8.ValidString(s) {
			return bad(key + " must be text of at most " + strconv.Itoa(max) + " bytes")
		}
		*into = s
		return nil
	}
	if e := str("title", scheduleMaxTitleBytes, &t.Title); e != nil {
		return e
	}
	if e := str("prompt", scheduleMaxTextBytes, &t.Prompt); e != nil {
		return e
	}
	if e := str("instructions", scheduleMaxTextBytes, &t.Instructions); e != nil {
		return e
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return bad("prompt is required")
	}
	if len(t.Title)+len(t.Prompt)+len(t.Instructions) > scheduleMaxTextBytes {
		return bad("title, prompt and instructions together may be at most 16 KiB")
	}
	if strings.ContainsRune(t.Title, '\n') {
		return bad("title must be one line")
	}
	if v, present := body["model"]; present || creating {
		model, _ := v.(string)
		if !modelNameRe.MatchString(model) {
			return bad("model must be a model name")
		}
		if !k.MayUse(model) {
			return errModelNotFound() // SECURITY: same answer as an unknown model (CWE-639)
		}
		sc.Model = model
	}
	if creating {
		sc.Kind = scheduleKindAsk
		if v, present := body["kind"]; present {
			kind, _ := v.(string)
			if kind != scheduleKindAsk && kind != scheduleKindPlan && kind != scheduleKindAuto {
				return bad(`kind must be "ask", "plan" or "auto"`)
			}
			sc.Kind = kind
		}
		pid, _ := body["project_id"].(string)
		if sc.Kind == scheduleKindAsk && body["project_id"] != nil {
			return bad("project_id is for plan and auto schedules")
		}
		if sc.Kind != scheduleKindAsk {
			if pid == "" {
				return bad("plan and auto schedules need project_id")
			}
			sc.ProjectID = pid
			// SECURITY: the same checks a run repeats every time, so a schedule that could never run is refused now.
			switch g.scheduleAccess(sc, k) {
			case "":
			case "agent_runs_off":
				return newErr(409, "agent runs are off on this gateway", "agent_runs_off")
			case "auto_not_allowed":
				return newErr(403, "this gateway does not run scheduled Auto runs (GATEWAY_SCHEDULE_AUTO)", "auto_not_allowed")
			case "auto_not_opted_in":
				return newErr(403, "the project's owner has not turned on scheduled Auto runs for it", "auto_not_opted_in")
			default:
				return projectErr(errProjectNotFound)
			}
		}
	}
	if v, present := body["trust"]; present || creating {
		tr := scheduleTrustTrusted
		if present {
			tr, _ = v.(string)
		}
		switch tr {
		case scheduleTrustTrusted, scheduleTrustOwn, scheduleTrustKey, scheduleTrustAny:
		default:
			return bad(`trust must be "trusted", "own", "key" or "any"`)
		}
		sc.Trust = tr
	}
	if v, present := body["temperature"]; present {
		if v == nil {
			sc.Temperature = nil
		} else {
			f, isNum := v.(float64)
			if !isNum || math.IsNaN(f) || f < 0 || f > 2 {
				return bad("temperature must be a number from 0 to 2")
			}
			sc.Temperature = &f
		}
	}
	if v, present := body["max_tokens"]; present {
		f, isNum := v.(float64)
		if !isNum || f != math.Trunc(f) || f < 1 || f > scheduleMaxTokens {
			return bad("max_tokens must be a whole number from 1 to 4096")
		}
		sc.MaxTokens = int(f)
	}
	now := time.Now()
	if v, present := body["repeat"]; present || creating {
		rep, err := parseScheduleRepeat(v, now)
		if err != nil {
			return bad(err.Error())
		}
		sc.Repeat = rep
		next, _ := rep.next(now)
		sc.NextRun = next.Unix()
		if sc.State == scheduleDone {
			sc.State = scheduleActive
		}
	}
	if v, present := body["state"]; present {
		st, _ := v.(string)
		switch st {
		case scheduleActive:
			if sc.NextRun == 0 {
				next, more := sc.Repeat.next(now)
				if !more {
					return newErr(409, "this schedule has no future run; give it a new repeat rule", "schedule_done")
				}
				sc.NextRun = next.Unix()
			}
			sc.State, sc.PausedWhy = scheduleActive, ""
		case schedulePaused:
			sc.State, sc.PausedWhy = schedulePaused, "paused_by_owner"
		default:
			return bad(`state must be "active" or "paused"`)
		}
	}
	return nil
}

// scheduleCreate serves POST /v1/schedules.
func (g *Gateway) scheduleCreate(w http.ResponseWriter, r *http.Request, k *APIKey, ip string) *apiErr {
	body, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	now := time.Now().Unix()
	sc := &schedule{State: scheduleActive, CreatedAt: now, UpdatedAt: now}
	t := &scheduleText{}
	if e := g.applyScheduleBody(k, body, sc, t, true); e != nil {
		return e
	}
	if err := g.scheds.create(k.ID, sc, t, g.Cfg.ScheduleMaxPerKey); err != nil {
		if strings.HasPrefix(err.Error(), "too many") || strings.HasPrefix(err.Error(), "this gateway") {
			return newErr(429, err.Error(), "schedule_limit")
		}
		return newErr(500, "the schedule could not be stored", "server_error")
	}
	g.auditAdd(auditEvent{At: now, Kind: "change", Method: "POST", Path: "/v1/schedules/" + sc.ID, KeyID: k.ID, IP: ip, Status: 200})
	return g.scheduleView(w, sc)
}

// schedulePatch serves PATCH /v1/schedules/{id}: the change is checked on a copy, then applied.
func (g *Gateway) schedulePatch(w http.ResponseWriter, r *http.Request, k *APIKey, sc *schedule) *apiErr {
	body, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	s := g.scheds
	s.mu.Lock()
	t, err := s.text(sc)
	cp := *sc
	if cp.Repeat != nil {
		rc := *cp.Repeat
		cp.Repeat = &rc
	}
	s.mu.Unlock()
	if err != nil {
		return newErr(500, "the schedule could not be read", "server_error")
	}
	if e := g.applyScheduleBody(k, body, &cp, t, false); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID[sc.ID] != sc {
		return newErr(404, "no such schedule", "not_found")
	}
	if err := s.setText(&cp, t); err != nil {
		return newErr(500, "the schedule could not be stored", "server_error")
	}
	sc.Model, sc.Trust, sc.Repeat, sc.Temperature, sc.MaxTokens = cp.Model, cp.Trust, cp.Repeat, cp.Temperature, cp.MaxTokens
	sc.State, sc.PausedWhy, sc.NextRun = cp.State, cp.PausedWhy, cp.NextRun
	sc.Sealed, sc.Plain = cp.Sealed, cp.Plain
	sc.UpdatedAt = time.Now().Unix()
	s.saveKeyLocked(sc.KeyID)
	return ok(w, s.viewLocked(sc))
}

// scheduleRunNow serves POST /v1/schedules/{id}/run: one run in the background, at most every 10 minutes.
func (g *Gateway) scheduleRunNow(w http.ResponseWriter, sc *schedule) *apiErr {
	s := g.scheds
	s.mu.Lock()
	now := s.now()
	switch {
	case sc.inflight:
		s.mu.Unlock()
		return newErr(409, "this schedule is running now", "schedule_running")
	case sc.LastManual > 0 && now.Unix()-sc.LastManual < int64(scheduleRunNowGap.Seconds()):
		s.mu.Unlock()
		e := newErr(429, "Run now works at most every 10 minutes per schedule", "rate_limited")
		e.retry = float64(sc.LastManual + int64(scheduleRunNowGap.Seconds()) - now.Unix())
		return e
	case s.running >= scheduleMaxParallel || s.closed:
		s.mu.Unlock()
		e := newErr(503, "the gateway is running the most scheduled prompts it allows; retry shortly", "busy")
		e.retry = 30
		return e
	case s.gw.PausedAll:
		s.mu.Unlock()
		return newErr(409, "an admin paused every schedule on this gateway", "schedules_paused")
	}
	sc.inflight = true
	sc.LastManual = now.Unix() // set now so a second click is refused at once
	s.running++
	s.wg.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.wg.Done()
		s.runOne(sc, true)
	}()
	return ok(w, Map{"object": "schedule.run", "id": sc.ID, "started": true})
}

// scheduleList serves GET /v1/schedules.
func (g *Gateway) scheduleList(w http.ResponseWriter, k *APIKey) *apiErr {
	s := g.scheds
	s.mu.Lock()
	defer s.mu.Unlock()
	data := []any{}
	if d := s.keys[k.ID]; d != nil {
		for _, sc := range d.Schedules {
			data = append(data, s.viewLocked(sc))
		}
	}
	return ok(w, Map{"object": "list", "data": data, "max": g.Cfg.ScheduleMaxPerKey, "auto_allowed": g.Cfg.ScheduleAuto})
}

func (g *Gateway) scheduleView(w http.ResponseWriter, sc *schedule) *apiErr {
	s := g.scheds
	s.mu.Lock()
	defer s.mu.Unlock()
	return ok(w, s.viewLocked(sc))
}

// viewLocked is the owner's view of a schedule. Caller holds s.mu.
func (s *scheduleStore) viewLocked(sc *schedule) Map {
	v := Map{"object": "schedule", "id": sc.ID, "kind": sc.Kind, "model": sc.Model, "trust": sc.Trust, "repeat": sc.Repeat,
		"state": sc.State, "next_run": sc.NextRun, "last_run": sc.LastRun, "runs": sc.Runs, "created_at": sc.CreatedAt,
		"updated_at": sc.UpdatedAt, "results_waiting": len(sc.Results), "running": sc.inflight, "retrying": sc.Retrying}
	if sc.ProjectID != "" {
		v["project_id"] = sc.ProjectID
	}
	if sc.PausedWhy != "" {
		v["paused_reason"] = sc.PausedWhy
	}
	if sc.Temperature != nil {
		v["temperature"] = *sc.Temperature
	}
	if sc.MaxTokens > 0 {
		v["max_tokens"] = sc.MaxTokens
	}
	v["storage"] = "sealed"
	if s.aead == nil {
		v["storage"] = "plain"
	}
	if t, err := s.text(sc); err == nil {
		v["title"], v["prompt"], v["instructions"] = t.Title, t.Prompt, t.Instructions
	}
	return v
}

// scheduleResults serves GET /v1/schedules/{id}/results: newest first; ?after=<rid> continues below that answer.
func (g *Gateway) scheduleResults(w http.ResponseWriter, r *http.Request, sc *schedule) *apiErr {
	q := r.URL.Query()
	limit := 20
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > scheduleMaxResults {
			return newErr(400, "limit must be a whole number from 1 to 50", "invalid_request")
		}
		limit = n
	}
	after := q.Get("after")
	if after != "" && !resultIDRe.MatchString(after) {
		return newErr(400, "after must be an answer id", "invalid_request")
	}
	s := g.scheds
	s.mu.Lock()
	defer s.mu.Unlock()
	data := []any{}
	skipping := after != ""
	for i := len(sc.Results) - 1; i >= 0 && len(data) < limit; i-- {
		x := sc.Results[i]
		if skipping {
			skipping = x.ID != after
			continue
		}
		text, err := s.resultText(sc, x)
		if err != nil {
			text = ""
		}
		v := Map{"object": "schedule.result", "id": x.ID, "at": x.At, "status": x.Status, "model": x.Model, "text": text,
			"tokens": x.Tokens}
		for key, val := range map[string]string{"reason": x.Reason, "held": x.Held, "run_id": x.RunID, "job_id": x.JobID} {
			if val != "" {
				v[key] = val
			}
		}
		if x.Writes > 0 {
			v["writes"] = x.Writes
		}
		data = append(data, v)
	}
	return ok(w, Map{"object": "list", "schedule": sc.ID, "data": data, "total": len(sc.Results)})
}

// scheduleAutoRoute serves GET/PUT /v1/schedules/projects/{pid}/auto: the owner's opt-in to scheduled Auto runs.
func (g *Gateway) scheduleAutoRoute(w http.ResponseWriter, r *http.Request, k *APIKey, ip, pid string) *apiErr {
	if g.projects == nil {
		return newErr(409, "projects are off on this gateway", "agent_runs_off")
	}
	_, role, err := g.projects.Get(k.ID, pid)
	if err != nil {
		return projectErr(err)
	}
	s := g.scheds
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		o, on := s.gw.Auto[pid]
		s.mu.Unlock()
		v := Map{"object": "schedule.auto", "project_id": pid, "on": on, "gateway_allows": g.Cfg.ScheduleAuto}
		if on {
			v["at"] = o.At
		}
		return ok(w, v)
	case http.MethodPut:
	default:
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	// SECURITY: only the project's owner decides whether files may change without a person (S1; NIST AC-6).
	if role != roleOwner {
		return projectErr(errForbiddenRole)
	}
	body, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	on, isBool := body["on"].(bool)
	if !isBool || len(body) != 1 {
		return newErr(400, `the body must be {"on": true} or {"on": false}`, "invalid_request")
	}
	if on && !g.Cfg.ScheduleAuto {
		return newErr(403, "this gateway does not run scheduled Auto runs (GATEWAY_SCHEDULE_AUTO)", "auto_not_allowed")
	}
	s.mu.Lock()
	if on {
		s.gw.Auto[pid] = scheduleAutoOptIn{By: k.ID, At: time.Now().Unix()}
	} else {
		delete(s.gw.Auto, pid)
	}
	err = s.saveGatewayLocked()
	s.mu.Unlock()
	if err != nil {
		return newErr(500, "the setting could not be stored", "server_error")
	}
	g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "PUT", Path: "/v1/schedules/projects/" + pid + "/auto", KeyID: k.ID, IP: ip, Status: 200})
	return ok(w, Map{"object": "schedule.auto", "project_id": pid, "on": on, "gateway_allows": g.Cfg.ScheduleAuto})
}

// schedulePauseAll serves the admin kill switch.
func (g *Gateway) schedulePauseAll(w http.ResponseWriter, r *http.Request, k *APIKey, ip string) *apiErr {
	paused := true
	if r.ContentLength != 0 {
		body, e := g.readBody(w, r)
		if e != nil {
			return e
		}
		if v, present := body["paused"]; present {
			b, isBool := v.(bool)
			if !isBool || len(body) != 1 {
				return newErr(400, `the body must be {"paused": true} or {"paused": false}`, "invalid_request")
			}
			paused = b
		} else if len(body) != 0 {
			return newErr(400, `the body must be {"paused": true} or {"paused": false}`, "invalid_request")
		}
	}
	s := g.scheds
	s.mu.Lock()
	s.gw.PausedAll = paused
	err := s.saveGatewayLocked()
	s.mu.Unlock()
	if err != nil {
		return newErr(500, "the switch could not be stored", "server_error")
	}
	g.auditAdd(auditEvent{At: time.Now().Unix(), Kind: "change", Method: "POST", Path: "/v1/admin/schedules/pause-all", KeyID: k.ID, IP: ip, Status: 200})
	return ok(w, Map{"object": "schedules.switch", "paused_all": paused})
}
