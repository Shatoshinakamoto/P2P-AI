package gateway

// experience_test.go -- tests of the experience store (ADR-023 slice S1): task-type menu, identity and merging,
// expiry and cap, the tool-sequence extraction from an event log, run and mission observation, the API (off = 503,
// list for any key, admin-only facts with cleaning, size and credential checks, delete), config caps and a damaged
// file failing closed.

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTaskTypeOf(t *testing.T) {
	for _, tc := range []struct{ title, detail, want string }{
		{"Write tests for the parser", "", "test"},
		{"Fix the README typo", "", "docs"},
		{"Investigate why startup is slow", "", "research"},
		{"Add a --json flag", "and parse it", "code"},
		{"Document the API; add tests", "", "test"}, // test wins over docs
		{"", "", "code"},
		{"\x1btests\x07 please", "", "test"}, // control characters are cleaned before matching
	} {
		if got := taskTypeOf(tc.title, tc.detail); got != tc.want {
			t.Errorf("%q: got %s want %s", tc.title, got, tc.want)
		}
	}
}

func expStore(t *testing.T, mod func(*Config)) (*env, *experienceStore) {
	e := setup(t, func(c *Config) {
		c.Experience = true
		if mod != nil {
			mod(c)
		}
	})
	if e.gw.experience == nil {
		t.Fatal("store not opened")
	}
	return e, e.gw.experience
}

func TestExperienceIdentityMergeAndCap(t *testing.T) {
	_, s := expStore(t, func(c *Config) { c.ExperienceMaxRecords = 100 })
	rec := func(model string, tools ...any) *expRecord {
		return &expRecord{Kind: "recipe", TaskType: "test", Environment: "linux amd64 debian12", Model: model, Body: Map{"tools": tools}, OriginTrust: "trusted"}
	}
	a, err := s.add(rec("qwen2.5:7b", "read_file", "run_tests"), expEvidence{Seen: 1, Passed: 1})
	if err != nil || a.ID == "" || len(a.ID) != 64 {
		t.Fatalf("add: %v %+v", err, a)
	}
	b, _ := s.add(rec("qwen2.5:7b", "read_file", "run_tests"), expEvidence{Seen: 1, Failed: 1})
	if b.ID != a.ID || b.Evidence.Seen != 2 || b.Evidence.Passed != 1 || b.Evidence.Failed != 1 {
		t.Fatalf("same content must merge: %+v", b)
	}
	c, _ := s.add(rec("qwen2.5:3b", "read_file", "run_tests"), expEvidence{Seen: 1})
	if c.ID == a.ID {
		t.Fatal("a different model is a different record")
	}
	// Lower-trust origin sticks.
	low := rec("qwen2.5:7b", "read_file", "run_tests")
	low.OriginTrust = "public"
	d, _ := s.add(low, expEvidence{Seen: 1})
	if d.OriginTrust != "public" {
		t.Fatalf("origin must fall to the lowest level seen: %s", d.OriginTrust)
	}
	if _, err := s.add(&expRecord{Kind: "weights", TaskType: "test", Body: Map{}}, expEvidence{}); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if _, err := s.add(&expRecord{Kind: "route", TaskType: "deploy", Body: Map{}}, expEvidence{}); err == nil {
		t.Fatal("unknown task type accepted")
	}
	// Cap: 100 records; the ones with the least evidence go first.
	for i := 0; i < 120; i++ {
		s.add(rec("m", "t"+itoa(i)), expEvidence{Seen: 1})
	}
	if n := s.counts()["total"]; n != 100 {
		t.Fatalf("cap: %v", n)
	}
	if s.byID[a.ID] == nil {
		t.Fatal("the best-evidenced record was dropped")
	}
	// Expiry: a record not seen for 90 days is gone at the next change.
	s.now = func() time.Time { return time.Now().Add(91 * 24 * time.Hour) }
	s.add(rec("new", "x"), expEvidence{Seen: 1})
	if n := s.counts()["total"]; n != 1 {
		t.Fatalf("expiry: %v left", n)
	}
	// The file round-trips and a tampered record is dropped on load.
	s.close()
	b2, _ := os.ReadFile(s.path)
	var f expFile
	json.Unmarshal(b2, &f)
	f.Records[0].Body = Map{"tools": []any{"evil"}} // id no longer matches the content
	raw, _ := json.Marshal(f)
	os.WriteFile(s.path, raw, 0o600)
	s2 := &experienceStore{g: s.g, path: s.path, byID: map[string]*expRecord{}, now: time.Now}
	if err := s2.load(); err != nil || len(s2.f.Records) != 0 {
		t.Fatalf("tampered record must be dropped: %v %d", err, len(s2.f.Records))
	}
	os.WriteFile(s.path, []byte("{not json"), 0o600)
	if err := s2.load(); err == nil {
		t.Fatal("a damaged file must fail closed")
	}
}

func TestToolSequenceFromEvents(t *testing.T) {
	lines := []string{
		`{"sequence":1,"type":"run.created","payload":{}}`,
		`{"sequence":2,"type":"tool.completed","payload":{"tool":"read_file","step":1}}`,
		`{"sequence":3,"type":"tool.completed","payload":{"tool":"read_file","step":1}}`,
		`{"sequence":4,"type":"tool.failed","payload":{"tool":"write_file"}}`,
		`{"sequence":5,"type":"tool.completed","payload":{"tool":"Run Tests; rm -rf"}}`,
		`{"sequence":6,"type":"tool.completed","payload":{"tool":"run_tests"}}`,
		`{"sequence":7,"type":"not.listed","payload":{"tool":"x"}}`,
		`{"sequence":8,"type":"tool.completed","payload":{"tool":"replace_in_file"}}`,
		`{"sequence":9,"type":"tool.completed","payload":{"tool":"run_tests"}}`,
	}
	seq := toolSequenceFrom(bufio.NewReader(strings.NewReader(strings.Join(lines, "\n") + "\n")))
	want := []string{"read_file", "run_tests", "replace_in_file", "run_tests"}
	if strings.Join(seq, ",") != strings.Join(want, ",") {
		t.Fatalf("sequence %v", seq)
	}
	// Bounded: more than expMaxToolSteps distinct steps are cut.
	var many []string
	for i := 0; i < 40; i++ {
		many = append(many, `{"sequence":`+itoa(i+1)+`,"type":"tool.completed","payload":{"tool":"tool_`+itoa(i)+`"}}`)
	}
	if got := toolSequenceFrom(bufio.NewReader(strings.NewReader(strings.Join(many, "\n") + "\n"))); len(got) != expMaxToolSteps {
		t.Fatalf("bound: %d", len(got))
	}
	// A run with no log gives nil (no store, or no file).
	var none *agentStore
	if none.toolSequence("run_x") != nil {
		t.Fatal("nil store")
	}
}

func TestExperienceObservesRunsAndMissions(t *testing.T) {
	e, s := expStore(t, func(c *Config) { c.AgentRuns = true })
	if e.gw.agents == nil {
		t.Skip("agent runs store not available in this build of the tests")
	}
	// A fake event log for the run (the store reads only tool names from it).
	runID := "run_" + randHex(16)
	ev := []string{
		`{"sequence":1,"type":"tool.completed","payload":{"tool":"read_file"}}`,
		`{"sequence":2,"type":"tool.completed","payload":{"tool":"replace_in_file","path":"SECRET/path.py"}}`,
		`{"sequence":3,"type":"tool.completed","payload":{"tool":"run_tests"}}`,
	}
	if err := os.WriteFile(e.gw.agents.eventsPath(runID), []byte(strings.Join(ev, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &mission{ID: "msn_1", Kind: missionAutopilot, Environment: "linux amd64 debian12", Model: "qwen2.5:7b",
		Tasks: []missionTask{{ID: "t1", Title: "Fix the failing parser test in tests/test_parser.py", State: "done", RunID: runID}}}
	run := &agentRun{ID: runID, Model: "qwen2.5-coder:7b", Trust: "trusted", State: agentCompleted}
	s.observeRun(m, run, "done")
	recs, _ := s.list("", "", 0)
	if len(recs) != 2 {
		t.Fatalf("route + recipe expected: %+v", recs)
	}
	raw, _ := json.Marshal(recs)
	for _, forbidden := range []string{"parser", "SECRET", "test_parser", "msn_1", runID} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("project text or ids leaked into records: %s", forbidden)
		}
	}
	byKind := map[string]expRecord{}
	for _, r := range recs {
		byKind[r.Kind] = r
	}
	rt, rc := byKind["route"], byKind["recipe"]
	if rt.TaskType != "test" || rt.Model != "qwen2.5-coder:7b" || rt.OriginTrust != "trusted" || rt.Evidence.Passed != 1 || rt.Environment != "linux amd64 debian12" {
		t.Fatalf("route: %+v", rt)
	}
	if tools, _ := rc.Body["tools"].([]any); len(tools) != 3 || tools[0] != "read_file" || tools[2] != "run_tests" {
		t.Fatalf("recipe: %+v", rc.Body)
	}
	// The mission's checks pass: the recipe earns a pass through the run lookup.
	e.gw.agents.mu.Lock()
	e.gw.agents.runs[runID] = run
	e.gw.agents.mu.Unlock()
	s.observeMissionPassed(m, e.gw.agents.peek)
	recs, _ = s.list("recipe", "test", 0)
	if len(recs) != 1 || recs[0].Evidence.Passed != 2 {
		t.Fatalf("recipe must gain a pass: %+v", recs)
	}
	// A failed run of the same task type yields an antipattern and a failed route count, not a recipe.
	s.observeRun(m, run, "failed")
	recs, _ = s.list("antipattern", "", 0)
	if len(recs) != 1 || recs[0].Evidence.Failed != 1 {
		t.Fatalf("antipattern: %+v", recs)
	}
	recs, _ = s.list("route", "", 0)
	if len(recs) != 1 || recs[0].Evidence.Passed != 1 || recs[0].Evidence.Failed != 1 {
		t.Fatalf("route counts: %+v", recs)
	}
	// Other states and a nil store are ignored.
	s.observeRun(m, run, "noop")
	var none *experienceStore
	none.observeRun(m, run, "done")
	none.observeMissionPassed(m, nil)
}

func TestExperienceAPI(t *testing.T) {
	off := setup(t, nil)
	owner, _ := projectKey(t, off)
	mustStatus(t, off.call("GET", "/v1/experimental/experience", owner, nil), 503, "off")
	mustStatus(t, off.call("GET", "/v1/experimental/experience", "", nil), 401, "no key")

	e, s := expStore(t, nil)
	owner, _ = projectKey(t, e)
	r := mustStatus(t, e.call("GET", "/v1/experimental/experience", owner, nil), 200, "empty list")
	if r.json["count"] != 0.0 || r.json["summary"].(Map)["max_records"] != 5000.0 {
		t.Fatalf("empty: %s", r.text)
	}
	mustStatus(t, e.call("GET", "/v1/experimental/experience?kind=weights", owner, nil), 400, "bad kind")
	mustStatus(t, e.call("GET", "/v1/experimental/experience?limit=0", owner, nil), 400, "bad limit")
	// Facts: admin only, cleaned, capped, no credentials.
	mustStatus(t, e.call("POST", "/v1/experimental/experience", owner, Map{"text": "x"}), 403, "non-admin fact")
	r = mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"task_type": "test", "environment": "windows amd64", "model": "qwen2.5:7b",
		"text": "On Windows run pytest with  -p no:cacheprovider\x00 to avoid locked files"}), 200, "fact")
	rec := r.json["record"].(Map)
	if rec["kind"] != "fact" || rec["origin_trust"] != "private" || strings.Contains(rec["body"].(Map)["text"].(string), "\x00") || strings.Contains(rec["body"].(Map)["text"].(string), "  ") {
		t.Fatalf("fact: %s", r.text)
	}
	id := rec["id"].(string)
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": strings.Repeat("a", 401)}), 400, "too long")
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": ""}), 400, "empty")
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": "token ghp_" + strings.Repeat("A", 36) + " works"}), 400, "credential")
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": "ok", "task_type": "deploy"}), 400, "bad task type")
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": "ok", "kind": "recipe"}), 400, "only facts by hand")
	mustStatus(t, e.call("POST", "/v1/experimental/experience", adminKey, Map{"text": "ok", "model": "bad model name"}), 400, "bad model")
	// Any key lists; the filter works; delete is admin-only.
	r = mustStatus(t, e.call("GET", "/v1/experimental/experience?kind=fact&task_type=test", owner, nil), 200, "list")
	if r.json["count"] != 1.0 {
		t.Fatalf("list: %s", r.text)
	}
	mustStatus(t, e.call("DELETE", "/v1/experimental/experience/"+id, owner, nil), 403, "non-admin delete")
	mustStatus(t, e.call("DELETE", "/v1/experimental/experience/"+id, adminKey, nil), 200, "delete")
	mustStatus(t, e.call("DELETE", "/v1/experimental/experience/"+id, adminKey, nil), 404, "gone")
	mustStatus(t, e.call("PUT", "/v1/experimental/experience", adminKey, Map{}), 405, "method")
	if n := s.counts()["total"]; n != 0 {
		t.Fatalf("store after delete: %v", n)
	}
	// The overview route is untouched.
	mustStatus(t, e.call("GET", "/v1/experimental", owner, nil), 200, "overview")
}

func TestExperienceConfigCaps(t *testing.T) {
	for _, n := range []int{99, 100001} {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
		cfg.ExperienceMaxRecords = n
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "EXPERIENCE") {
			t.Fatalf("%d accepted: %v", n, err)
		}
	}
	// A damaged file fails start-up closed.
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "workspaces", "experience")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "experience.json"), []byte("{bad"), 0o600)
	cfg := DefaultConfig()
	cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
	cfg.AttachmentDir, cfg.WorkspaceDir = filepath.Join(tmp, "attachments"), filepath.Join(tmp, "workspaces")
	cfg.Experience = true
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	gw := New(cfg)
	t.Cleanup(gw.Close)
	if gw.initErr == nil || !strings.Contains(gw.initErr.Error(), "experience") {
		t.Fatalf("damaged store must fail start-up: %v", gw.initErr)
	}
}
