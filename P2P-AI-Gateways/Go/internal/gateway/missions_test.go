package gateway

// Tests of the experimental missions (slice X3, ADR-022): off by default, toggles, caps,
// re-authorisation, proposals, restart, kill switch and the parsers.

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// missionEnv is a gateway with Auto Improve on and a model that is replaced by a script.
func missionEnv(t *testing.T, mod func(*Config)) *env {
	t.Helper()
	setVar(t, &missionTick, time.Hour) // cycles are started by the test, not by the clock
	e := setup(t, func(c *Config) {
		c.AutoImprove, c.KeyRateRPS, c.KeyRateBurst = true, 1000, 1000
		if mod != nil {
			mod(c)
		}
	})
	if e.gw.missions != nil {
		e.gw.missions.askFormat = nil // tests script the plain call; the constrained one is set where it is tested
	}
	return e
}

// script plays the model of a mission: each call returns the next answer.
type missionScript struct {
	mu      sync.Mutex
	answers []string
	tokens  int
	calls   int
	need    Trust
	onAsk   func(model string)
}

func (s *missionScript) ask(_ context.Context, _ *APIKey, need Trust, model string, _ []Map) (string, int, *apiErr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.onAsk != nil {
		s.onAsk(model)
	}
	s.calls++
	s.need = need
	if len(s.answers) == 0 {
		return "", 0, newErr(503, "no capacity", "no_capacity")
	}
	a := s.answers[0]
	s.answers = s.answers[1:]
	return a, s.tokens, nil
}

const goodAnswer = `Sure! {"proposals":[
 {"title":"Add a CLI quick start","kind":"feature","rationale":"Newcomers need one command.","effort":"small","steps":["write docs","add example"],"sources":["https://example.com/docs"]},
 {"title":"Support a CI webhook","kind":"integration","rationale":"CI can trigger runs.","effort":"medium"}]}`

// runCycleNow makes a mission due, runs the clock once and waits for the cycle to end.
func runCycleNow(t *testing.T, e *env, id string) {
	t.Helper()
	s := e.gw.missions
	s.mu.Lock()
	s.byID[id].NextAt = 0
	s.mu.Unlock()
	s.dueCycles()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		busy := s.byID[id].inflight
		s.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("cycle did not finish")
}

// startMission switches the project on and starts a mission as owner; returns the mission id.
func startMission(t *testing.T, e *env, key, pid string, extra Map) string {
	t.Helper()
	mustStatus(t, e.call("PUT", "/v1/projects/"+pid+"/experimental", key, Map{"auto_improve": true}), 200, "toggle")
	body := Map{"project_id": pid, "kind": "improve", "goal": "grow adoption among self-hosters", "model": "m"}
	for k, v := range extra {
		body[k] = v
	}
	r := mustStatus(t, e.call("POST", "/v1/missions", key, body), 202, "start")
	return r.json["id"].(string)
}

func missionState(t *testing.T, e *env, key, id string) Map {
	t.Helper()
	return mustStatus(t, e.call("GET", "/v1/missions/"+id, key, nil), 200, "get").json
}

func TestMissionsOffByDefault(t *testing.T) {
	e := setup(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	r := mustStatus(t, e.call("GET", "/v1/experimental", owner, nil), 200, "overview")
	if r.json["auto_improve"].(Map)["available"] != false || r.json["autopilot"].(Map)["available"] != false {
		t.Fatalf("features must be unavailable: %s", r.text)
	}
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve"}), 503, "create")
	mustStatus(t, e.call("PUT", "/v1/projects/"+pid+"/experimental", owner, Map{"auto_improve": true}), 503, "toggle")
	mustStatus(t, e.call("GET", "/v1/experimental", "", nil), 401, "no key")
}

func TestMissionsConfigCaps(t *testing.T) {
	for _, mod := range []func(*Config){
		func(c *Config) { c.MissionMaxActive = 0 },
		func(c *Config) { c.MissionMaxPerKey = 9 },
		func(c *Config) { c.MissionMinCycleS = 10 },
		func(c *Config) { c.MissionTokensPerDay = -1 },
		func(c *Config) { c.MissionMaxHours = 100000 },
	} {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
		mod(&cfg)
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "MISSION") {
			t.Fatalf("out-of-range cap accepted: %v", err)
		}
	}
}

func TestMissionToggleAndAccess(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	viewer, viewerID := projectKey(t, e)
	editor, editorID := projectKey(t, e)
	stranger, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer", editorID: "editor"}}), 200, "members")
	url := "/v1/projects/" + pid + "/experimental"
	// Off until the owner says so.
	if r := mustStatus(t, e.call("GET", url, viewer, nil), 200, "get"); r.json["auto_improve"] != false || r.json["resource_scope"] != "own" {
		t.Fatalf("default flags: %s", r.text)
	}
	body := Map{"project_id": pid, "kind": "improve", "goal": "find integrations", "model": "m"}
	mustStatus(t, e.call("POST", "/v1/missions", owner, body), 403, "start before toggle")
	// Only the owner flips it.
	mustStatus(t, e.call("PUT", url, editor, Map{"auto_improve": true}), 403, "editor toggle")
	mustStatus(t, e.call("PUT", url, stranger, Map{"auto_improve": true}), 404, "stranger toggle")
	mustStatus(t, e.call("PUT", url, owner, Map{"auto_improve": "yes"}), 400, "bad type")
	mustStatus(t, e.call("PUT", url, owner, Map{"auto_improve": true, "resource_scope": "everyone"}), 400, "bad scope")
	mustStatus(t, e.call("PUT", url, owner, Map{"auto_improve": true, "extra": 1}), 400, "unknown field")
	mustStatus(t, e.call("PUT", url, owner, Map{"autopilot": true}), 400, "autopilot not available")
	mustStatus(t, e.call("PUT", url, owner, Map{"auto_improve": true}), 200, "owner toggle")
	// A viewer or stranger cannot start one; an editor can.
	mustStatus(t, e.call("POST", "/v1/missions", viewer, body), 403, "viewer start")
	mustStatus(t, e.call("POST", "/v1/missions", stranger, body), 404, "stranger start")
	bad := Map{"project_id": pid, "kind": "autopilot", "goal": "finish it", "model": "m"}
	mustStatus(t, e.call("POST", "/v1/missions", owner, bad), 400, "autopilot kind")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "x", "model": "m"}), 400, "short goal")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "ok goal\u0000", "model": "m"}), 400, "control char")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "good goal", "model": "m", "interval_s": 5}), 400, "interval below the cap")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "good goal", "model": "m", "max_cycles": 9999}), 400, "cycles above the cap")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "good goal", "model": "m", "max_hours": 1, "max_minutes": 61}), 400, "minutes above max_hours*60")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "good goal", "model": "m", "max_minutes": 0}), 400, "zero minutes")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "good goal", "model": "m", "max_minutes": 1.5}), 400, "fractional minutes")
	r := mustStatus(t, e.call("POST", "/v1/missions", editor, body), 202, "editor start")
	id := r.json["id"].(string)
	// One per project, visible to the delegate and the owner, hidden from others.
	mustStatus(t, e.call("POST", "/v1/missions", owner, body), 409, "second mission")
	mustStatus(t, e.call("GET", "/v1/missions/"+id, owner, nil), 200, "owner sees")
	mustStatus(t, e.call("GET", "/v1/missions/"+id, viewer, nil), 404, "viewer hidden")
	mustStatus(t, e.call("GET", "/v1/missions/"+id, stranger, nil), 404, "stranger hidden")
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/stop", viewer, nil), 404, "viewer cannot stop")
	if l := mustStatus(t, e.call("GET", "/v1/missions", viewer, nil), 200, "list").json["data"].([]any); len(l) != 0 {
		t.Fatalf("a viewer must not list others' missions: %v", l)
	}
	// Switching the toggle off stops it at once.
	mustStatus(t, e.call("PUT", url, owner, Map{"auto_improve": false}), 200, "off")
	if m := missionState(t, e, owner, id); m["state"] != "stopped" || m["reason"] != "project_toggle_off" {
		t.Fatalf("toggle off must stop: %v", m)
	}
}

func TestMissionCycleStoresProposals(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	sc := &missionScript{answers: []string{goodAnswer, goodAnswer, goodAnswer}, tokens: 100}
	e.gw.missions.ask = sc.ask
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	m := missionState(t, e, owner, id)
	if m["cycle"] != float64(1) || m["state"] != "running" || m["tokens"] != float64(100) || m["proposals_created"] != float64(2) {
		t.Fatalf("after one cycle: %v", m)
	}
	if sc.need != TrustTrusted {
		t.Fatalf("scope own must need trusted nodes, got %v", sc.need)
	}
	props := mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/proposals", owner, nil), 200, "proposals").json["data"].([]any)
	if len(props) != 2 {
		t.Fatalf("want 2 proposals: %v", props)
	}
	// The same ideas again are not stored twice.
	runCycleNow(t, e, id)
	if m := missionState(t, e, owner, id); m["cycle"] != float64(2) || m["proposals_created"] != float64(2) {
		t.Fatalf("duplicates must be skipped: %v", m)
	}
	// Triage: editors decide, strangers cannot see.
	pr := props[0].(map[string]any)
	pu := "/v1/projects/" + pid + "/proposals/" + pr["id"].(string)
	stranger, _ := projectKey(t, e)
	mustStatus(t, e.call("POST", pu+"/accept", stranger, nil), 404, "stranger")
	if r := mustStatus(t, e.call("POST", pu+"/accept", owner, nil), 200, "accept"); r.json["state"] != "accepted" {
		t.Fatalf("accept: %s", r.text)
	}
	mustStatus(t, e.call("POST", pu+"/snooze", owner, Map{"days": 0}), 400, "snooze days")
	if r := mustStatus(t, e.call("POST", pu+"/snooze", owner, Map{"days": 3}), 200, "snooze"); r.json["state"] != "snoozed" {
		t.Fatalf("snooze: %s", r.text)
	}
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/proposals/prp_0000000000000000/dismiss", owner, nil), 404, "unknown proposal")
	st := mustStatus(t, e.call("GET", "/v1/missions/stats", owner, nil), 200, "stats").json
	if st["cycles"] != float64(2) || st["tokens"] != float64(200) || st["tokens_today"] != float64(200) {
		t.Fatalf("stats: %v", st)
	}
	ev := mustStatus(t, e.call("GET", "/v1/missions/"+id+"/events?after=1", owner, nil), 200, "events").json["data"].([]any)
	if len(ev) == 0 {
		t.Fatal("expected events after seq 1")
	}
	// Scope public is an explicit owner choice and changes the trust the cycle asks for.
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/stop", owner, nil), 200, "stop")
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/stop", owner, nil), 409, "stop twice")
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/resume", owner, nil), 409, "resume stopped")
}

func TestMissionPublicScopeNeedsOptIn(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	mustStatus(t, e.call("PUT", "/v1/projects/"+pid+"/experimental", owner, Map{"auto_improve": true, "resource_scope": "public"}), 200, "scope")
	sc := &missionScript{answers: []string{goodAnswer}}
	e.gw.missions.ask = sc.ask
	e.gw.Cfg.DefaultMinTrust = "public"
	e.gw.Keys.SetDefaultMinTrust(TrustPublic)
	r := mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "find users", "model": "m"}), 202, "start")
	runCycleNow(t, e, r.json["id"].(string))
	if sc.need != TrustPublic {
		t.Fatalf("public scope with a public-level key should ask for public nodes, got %v", sc.need)
	}
}

func TestMissionFailuresPauseAndResume(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	sc := &missionScript{answers: []string{"no json here", `{"proposals":[{"title":"x","kind":"bogus"}]}`, "{broken"}}
	e.gw.missions.ask = sc.ask
	id := startMission(t, e, owner, pid, nil)
	for i := 0; i < 3; i++ {
		runCycleNow(t, e, id)
	}
	if m := missionState(t, e, owner, id); m["state"] != "paused" || m["reason"] != "model_errors" || m["cycle"] != float64(0) {
		t.Fatalf("three failed cycles must pause: %v", m)
	}
	// Resume works for the delegate, and a good answer is stored.
	sc.mu.Lock()
	sc.answers = []string{goodAnswer}
	sc.mu.Unlock()
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/resume", owner, nil), 200, "resume")
	runCycleNow(t, e, id)
	if m := missionState(t, e, owner, id); m["state"] != "running" || m["cycle"] != float64(1) {
		t.Fatalf("after resume: %v", m)
	}
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/pause", owner, nil), 200, "pause")
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/pause", owner, nil), 409, "pause twice")
}

func TestMissionCaps(t *testing.T) {
	e := missionEnv(t, func(c *Config) { c.MissionTokensPerDay, c.MissionMaxCycles = 1000, 2 })
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	sc := &missionScript{answers: []string{goodAnswer, goodAnswer, goodAnswer}, tokens: 1500}
	e.gw.missions.ask = sc.ask
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id) // uses 1500 tokens, over the day's 1000
	runCycleNow(t, e, id)
	m := missionState(t, e, owner, id)
	if m["state"] != "paused" || m["reason"] != "daily_tokens" || sc.calls != 1 {
		t.Fatalf("the daily token cap must pause before the next model call: %v calls=%d", m, sc.calls)
	}
	// A new day lifts it; the cycle cap then completes the mission.
	e.gw.missions.mu.Lock()
	e.gw.missions.f.Usage = map[string]*dayUsage{}
	e.gw.missions.mu.Unlock()
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/resume", owner, nil), 200, "resume")
	runCycleNow(t, e, id)
	mustStatus(t, e.call("POST", "/v1/missions/"+id+"/resume", owner, nil), 409, "resume while paused by the cap on tokens again or running")
}

func TestMissionCycleCapCompletes(t *testing.T) {
	e := missionEnv(t, func(c *Config) { c.MissionMaxCycles = 1 })
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	e.gw.missions.ask = (&missionScript{answers: []string{goodAnswer, goodAnswer}}).ask
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	runCycleNow(t, e, id)
	if m := missionState(t, e, owner, id); m["state"] != "completed" || m["reason"] != "max_cycles" {
		t.Fatalf("cycle cap: %v", m)
	}
}

func TestMissionLimitsActive(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	p1, p2 := newProject(t, e, owner, "A"), newProject(t, e, owner, "B")
	startMission(t, e, owner, p1, nil)
	mustStatus(t, e.call("PUT", "/v1/projects/"+p2+"/experimental", owner, Map{"auto_improve": true}), 200, "toggle")
	r := mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": p2, "kind": "improve", "goal": "second one", "model": "m"}), 429, "per-key cap")
	if r.json["error"].(map[string]any)["code"] != "mission_limit" {
		t.Fatalf("code: %s", r.text)
	}
}

func TestMissionStopsWhenAccessIsLost(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	editor, editorID := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{editorID: "editor"}}), 200, "member")
	sc := &missionScript{answers: []string{goodAnswer, goodAnswer}}
	e.gw.missions.ask = sc.ask
	mustStatus(t, e.call("PUT", "/v1/projects/"+pid+"/experimental", owner, Map{"auto_improve": true}), 200, "toggle")
	r := mustStatus(t, e.call("POST", "/v1/missions", editor, Map{"project_id": pid, "kind": "improve", "goal": "grow the project", "model": "m"}), 202, "start")
	id := r.json["id"].(string)
	// The owner removes the editor: the next cycle must stop without a model call.
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{editorID: nil}}), 200, "remove")
	runCycleNow(t, e, id)
	if m := missionState(t, e, owner, id); m["state"] != "stopped" || m["reason"] != "access_lost" || sc.calls != 0 {
		t.Fatalf("lost access: %v calls=%d", m, sc.calls)
	}
	// A revoked key stops its mission too.
	id2 := startMission(t, e, owner, pid, nil)
	var ownerID string
	for _, k := range e.gw.Keys.List() {
		if k["name"] == "member" {
			ownerID, _ = k["id"].(string)
			if e.gw.projects != nil {
				if _, role, err := e.gw.projects.Get(ownerID, pid); err == nil && role == roleOwner {
					break
				}
			}
		}
	}
	if !e.gw.Keys.Delete(ownerID) {
		t.Fatal("could not delete the key")
	}
	runCycleNow(t, e, id2)
	if m := missionState(t, e, adminKey, id2); m["state"] != "stopped" || m["reason"] != "key_revoked" {
		t.Fatalf("revoked key: %v", m)
	}
	if sc.calls != 0 {
		t.Fatalf("no model call may happen without access: %d", sc.calls)
	}
}

func TestMissionKillSwitch(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	id := startMission(t, e, owner, pid, nil)
	mustStatus(t, e.call("POST", "/v1/admin/experimental/disable", owner, nil), 403, "user key")
	if r := mustStatus(t, e.call("POST", "/v1/admin/experimental/disable", adminKey, nil), 200, "kill"); r.json["stopped"] != float64(1) {
		t.Fatalf("kill: %s", r.text)
	}
	if m := missionState(t, e, owner, id); m["state"] != "stopped" || m["reason"] != "admin_kill" {
		t.Fatalf("after kill: %v", m)
	}
	r := mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "new one", "model": "m"}), 403, "start after kill")
	if r.json["error"].(map[string]any)["code"] != "experimental_disabled" {
		t.Fatalf("code: %s", r.text)
	}
	mustStatus(t, e.call("POST", "/v1/admin/experimental/enable", adminKey, nil), 200, "enable")
	mustStatus(t, e.call("POST", "/v1/missions", owner, Map{"project_id": pid, "kind": "improve", "goal": "new one", "model": "m"}), 202, "start after enable")
}

func TestMissionRestartPausesAndKeepsKill(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	id := startMission(t, e, owner, pid, nil)
	mustStatus(t, e.call("POST", "/v1/admin/experimental/disable", adminKey, nil), 200, "kill")
	mustStatus(t, e.call("POST", "/v1/admin/experimental/enable", adminKey, nil), 200, "enable")
	id2 := startMission(t, e, owner, pid, nil)
	_ = id
	s := e.gw.missions
	s.mu.Lock()
	s.saveLocked()
	s.mu.Unlock()
	s2 := &missionStore{g: e.gw, path: s.path, byID: map[string]*mission{}}
	if err := s2.load(); err != nil {
		t.Fatal(err)
	}
	if m := s2.byID[id2]; m == nil || m.State != missionPaused || m.Reason != "gateway_restart" {
		t.Fatalf("a running mission must come back paused: %+v", m)
	}
	// A kill switch survives a restart.
	s.mu.Lock()
	s.f.Disabled = true
	s.saveLocked()
	s.mu.Unlock()
	s3 := &missionStore{g: e.gw, path: s.path, byID: map[string]*mission{}}
	if err := s3.load(); err != nil || !s3.f.Disabled {
		t.Fatalf("kill switch lost: %v", err)
	}
}

func TestMissionDamagedFileRefusesToStart(t *testing.T) {
	e := missionEnv(t, nil)
	s := &missionStore{g: e.gw, path: e.gw.missions.path, byID: map[string]*mission{}}
	if err := writeFileAtomic(s.path, []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if err := s.load(); err == nil {
		t.Fatal("a damaged missions file must be an error")
	}
}

func TestMissionsDeletedWithProject(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	e.gw.missions.ask = (&missionScript{answers: []string{goodAnswer}}).ask
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "delete project")
	mustStatus(t, e.call("GET", "/v1/missions/"+id, owner, nil), 404, "mission gone")
	e.gw.missions.mu.Lock()
	n := len(e.gw.missions.f.Props[pid]) + len(e.gw.missions.f.Flags)
	e.gw.missions.mu.Unlock()
	if n != 0 {
		t.Fatalf("project data left behind: %d", n)
	}
}

func TestParseProposals(t *testing.T) {
	long := strings.Repeat("a", 5000)
	cases := []struct {
		name, in, err string
		n             int
	}{
		{"fenced", "```json\n" + goodAnswer + "\n```", "", 2},
		{"no json", "I cannot help", "no_json", 0},
		{"broken", `{"proposals":[}`, "bad_json", 0},
		{"wrong type", `{"proposals":"many"}`, "bad_json", 0},
		{"empty", `{"proposals":[]}`, "no_proposals", 0},
		{"bad kind dropped", `{"proposals":[{"title":"Good title","kind":"rm -rf"}]}`, "no_proposals", 0},
		{"short title dropped", `{"proposals":[{"title":"ab","kind":"feature"}]}`, "no_proposals", 0},
	}
	for _, c := range cases {
		got, err := parseProposals(c.in)
		if err != c.err || len(got) != c.n {
			t.Errorf("%s: got %d %q want %d %q", c.name, len(got), err, c.n, c.err)
		}
	}
	// Bounds and cleaning.
	var b strings.Builder
	b.WriteString(`{"proposals":[`)
	for i := 0; i < 15; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"title":"Idea number ` + itoa(i) + `\u0007\n x","kind":"Feature","rationale":"` + long + `","effort":"huge","steps":["1","2","3","4","5","6"],"sources":["http://insecure.example","https://ok.example/a b","https://ok.example/doc","javascript:alert(1)"]}`)
	}
	b.WriteString(`]}`)
	got, err := parseProposals(b.String())
	if err != "" || len(got) != proposalsPerCycle {
		t.Fatalf("cap per cycle: %d %q", len(got), err)
	}
	p := got[0]
	if strings.ContainsAny(p.Title, "\a\n") || len([]rune(p.Rationale)) != 600 || p.Effort != "medium" || len(p.Steps) != 5 ||
		len(p.Sources) != 1 || p.Sources[0] != "https://ok.example/doc" || p.Kind != "feature" {
		t.Fatalf("cleaning: %+v", p)
	}
}

func TestCleanText(t *testing.T) {
	if got := cleanText("  a\x00b\r\n\tc\u202ed  ", 50); got != "ab cd" {
		t.Fatalf("got %q", got)
	}
	if got := cleanText(strings.Repeat("é", 100), 10); len([]rune(got)) != 10 {
		t.Fatalf("rune cap: %d", len([]rune(got)))
	}
	if got := cleanText("bad\xffutf8", 50); got != "badutf8" {
		t.Fatalf("utf8: %q", got)
	}
}

func TestMissionMetrics(t *testing.T) {
	e := missionEnv(t, func(c *Config) { c.MetricsToken = metricsToken })
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	e.gw.missions.ask = (&missionScript{answers: []string{goodAnswer}, tokens: 50}).ask
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	txt := e.call("GET", "/metrics", metricsToken, nil).text
	if metricValue(t, txt, `p2p_gateway_missions{kind="improve",state="running"}`) != 1 ||
		metricValue(t, txt, "p2p_gateway_mission_tokens_total") != 50 ||
		metricValue(t, txt, `p2p_gateway_proposals{state="new"}`) != 2 ||
		metricValue(t, txt, "p2p_gateway_experimental_disabled") != 0 {
		t.Fatalf("mission metrics missing or wrong:\n%s", txt)
	}
	if strings.Contains(txt, id) {
		t.Fatal("a mission id leaked into the metrics")
	}
}

// TestMissionEventChain: events are hash-chained; an edited or removed event breaks verification, trimming does not.
func TestMissionEventChain(t *testing.T) {
	s := &missionStore{}
	m := &mission{ID: "msn_x"}
	for i := 0; i < 5; i++ {
		s.eventLocked(m, "note", "event "+itoa(i))
	}
	if !verifyEvents(m) || len(m.EventHead) != 64 || m.Events[4].Hash != m.EventHead {
		t.Fatalf("a fresh chain must verify: head=%q", m.EventHead)
	}
	// An edited text, a removed event and a changed head are each detected.
	edited := *m
	edited.Events = append([]missionEvent{}, m.Events...)
	edited.Events[2].Text = "something else"
	removed := *m
	removed.Events = append(append([]missionEvent{}, m.Events[:2]...), m.Events[3:]...)
	truncated := *m
	truncated.Events = append([]missionEvent{}, m.Events[:4]...)
	if verifyEvents(&edited) || verifyEvents(&removed) || verifyEvents(&truncated) {
		t.Fatal("an edited, removed or cut-off event must break the chain")
	}
	// Trimming to the newest missionMaxEvents keeps the chain verifiable through EventBase.
	for i := 0; i < missionMaxEvents+10; i++ {
		s.eventLocked(m, "note", "more")
	}
	if len(m.Events) != missionMaxEvents || m.EventBase == "" || !verifyEvents(m) {
		t.Fatalf("a trimmed chain must verify: kept=%d base=%q", len(m.Events), m.EventBase)
	}
	// Events stored before the chain existed (no hash) are accepted at the start only.
	legacy := &mission{ID: "msn_old", Seq: 1, Events: []missionEvent{{Seq: 1, Type: "state", Text: "running"}}}
	s.eventLocked(legacy, "note", "first chained")
	if !verifyEvents(legacy) {
		t.Fatal("legacy events followed by chained ones must verify")
	}
	legacy.Events = append(legacy.Events, missionEvent{Seq: 3, Type: "note", Text: "slipped in without a hash"})
	if verifyEvents(legacy) {
		t.Fatal("an unhashed event after the chain started must be a break")
	}
}

// TestWallClockSpent checks the finer minute limit and that the smaller of the two limits wins.
func TestWallClockSpent(t *testing.T) {
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).Unix() }
	cases := []struct {
		m    mission
		want string
	}{
		{mission{MaxHours: 2, StartedAt: ago(30 * time.Minute)}, ""},
		{mission{MaxHours: 2, MaxMinutes: 20, StartedAt: ago(30 * time.Minute)}, "max_minutes"},
		{mission{MaxHours: 2, MaxMinutes: 40, StartedAt: ago(30 * time.Minute)}, ""},
		{mission{MaxHours: 1, StartedAt: ago(61 * time.Minute)}, "max_hours"},
		{mission{MaxHours: 1, MaxMinutes: 60, StartedAt: ago(61 * time.Minute)}, "max_hours"}, // equal limits: hour reason
	}
	for i, c := range cases {
		if got := wallClockSpent(&c.m); got != c.want {
			t.Errorf("case %d: got %q want %q", i, got, c.want)
		}
	}
}

// TestMissionMinuteLimitStops starts a mission whose minute limit has already passed and checks it stops with
// the reason "max_minutes" at its next step, and that the limit is shown to the caller.
func TestMissionMinuteLimitStops(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	e.gw.missions.ask = (&missionScript{answers: []string{goodAnswer}}).ask
	id := startMission(t, e, owner, pid, Map{"max_minutes": 5})
	if m := missionState(t, e, owner, id); m["max_minutes"] != float64(5) {
		t.Fatalf("max_minutes not shown: %v", m["max_minutes"])
	}
	e.gw.missions.mu.Lock()
	e.gw.missions.byID[id].StartedAt = time.Now().Add(-6 * time.Minute).Unix()
	e.gw.missions.mu.Unlock()
	runCycleNow(t, e, id)
	if m := missionState(t, e, owner, id); m["state"] != "stopped" || m["reason"] != "max_minutes" {
		t.Fatalf("minute limit: %v", m)
	}
}
