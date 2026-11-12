package gateway

// selftrain_test.go -- tests of idle evaluation jobs and the score store (selftrain.go, selftrain_api.go; ADR-023
// slice S2c).
//
// What is covered: off by default; an eval is sent only to a routed node that opted in, reports idle and holds the
// needed trust level; the full flow with a node that answers correctly and one that answers wrongly; the wire body
// (no expected answers leave the gateway); one eval per model and environment per interval; refusals, aborted jobs,
// malformed results, a trust level lowered while the eval ran, a node that never answers, a node that went away;
// the admin pause switch and its persistence; a damaged score file; the graders; config ranges; API authorisation.
//
// Inputs: the package's fake node (loopback only, no model). SECURITY: these tests pin the fail-closed rules: strict
// types for the opt-in and the idle claim, node-reported results never trusted beyond their type, nothing stored but
// counts (CWE-20, CWE-807, CWE-636).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// evalNode is a fake node that records eval_job bodies and answers them with answer (nil result = never answers).
type evalNode struct {
	f      *fakeNode
	mu     sync.Mutex
	jobs   []Map
	answer func(body Map) Map
}

func (n *evalNode) handle(cmd Map) {
	if cmd["type"] != "eval_job" {
		return
	}
	body := cmd["eval_job"].(Map)
	n.mu.Lock()
	n.jobs = append(n.jobs, body)
	ans := n.answer
	n.mu.Unlock()
	go func() { // off the heartbeat loop, as a real node answers
		if res := ans(body); res != nil {
			res["command_id"] = cmd["command_id"]
			n.f.post("/v1/node/command_result", n.f.token, res)
		}
	}()
}

func (n *evalNode) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.jobs)
}

var optedIn = Map{"enabled": true, "kinds": []any{"eval"}, "preempt_s": 10}

// startEvalNode attaches a fake node. caps is its `self_training` capabilities record (nil = none), idle is the
// heartbeat's `idle_ready` value (nil = field absent).
func startEvalNode(t *testing.T, ae *attachEnv, caps Map, idle any, answer func(Map) Map) *evalNode {
	t.Helper()
	f := newFakeNode(t, ae)
	n := &evalNode{f: f, answer: answer}
	f.extraCaps = Map{"platform": samplePlatform()}
	if caps != nil {
		f.extraCaps["self_training"] = caps
	}
	if idle != nil {
		f.hbExtra = Map{"idle_ready": idle}
	}
	f.onCmd = n.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	return n
}

// stEnv is a gateway with self-training on and short timings. skew moves the store's clock forward.
func stEnv(t *testing.T, mod func(*Config)) (ae *attachEnv, s *selfTrainStore, skew *atomic.Int64) {
	t.Helper()
	ae = setupAttach(t, func(c *Config) {
		c.SelfTraining = true
		if mod != nil {
			mod(c)
		}
	})
	s = ae.gw.selftrain
	if s == nil {
		t.Fatal("self-training store missing")
	}
	skew = &atomic.Int64{}
	// Set before any node attaches, so no goroutine reads them while they change.
	s.peerGap, s.alivePoll = 20*time.Millisecond, 20*time.Millisecond
	s.now = func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	return
}

var (
	solveArith = regexp.MustCompile(`What is (\d+) ([+*-]) (\d+)\?`)
	solveRev   = regexp.MustCompile(`Write the letters of "([a-z]+)" in reverse order`)
	solveCount = regexp.MustCompile(`How many times does the letter "([a-z])" appear in "([a-z]+)"\?`)
	solveJSON  = regexp.MustCompile(`set to the number (\d+) and the key "ok"`)
	solveSum   = regexp.MustCompile(`sum\(range\((\d+), (\d+)\)\)`)
	solveMax   = regexp.MustCompile(`max\(\[(\d+), (\d+), (\d+)\]\)`)
)

// stSolve answers one eval prompt the way a correct model would, in the loose forms models use (a sentence, an
// equation, a code fence), so the graders are tested against realistic text.
func stSolve(prompt string) string {
	atoi := func(s string) int { n, _ := strconv.Atoi(s); return n }
	switch {
	case solveArith.MatchString(prompt):
		m := solveArith.FindStringSubmatch(prompt)
		a, b, r := atoi(m[1]), atoi(m[3]), 0
		switch m[2] {
		case "+":
			r = a + b
		case "*":
			r = a * b
		case "-":
			r = a - b
		}
		return fmt.Sprintf("%d %s %d = %d.", a, m[2], b, r)
	case solveRev.MatchString(prompt):
		w := []byte(solveRev.FindStringSubmatch(prompt)[1])
		for i, j := 0, len(w)-1; i < j; i, j = i+1, j-1 {
			w[i], w[j] = w[j], w[i]
		}
		return "The reversed word is: " + strings.ToUpper(string(w))
	case solveCount.MatchString(prompt):
		m := solveCount.FindStringSubmatch(prompt)
		return strconv.Itoa(strings.Count(m[2], m[1]))
	case solveJSON.MatchString(prompt):
		return "```json\n{\"n\": " + solveJSON.FindStringSubmatch(prompt)[1] + ", \"ok\": true}\n```"
	case solveSum.MatchString(prompt):
		m := solveSum.FindStringSubmatch(prompt)
		s := 0
		for i := atoi(m[1]); i < atoi(m[2]); i++ {
			s += i
		}
		return strconv.Itoa(s) + ".0"
	case solveMax.MatchString(prompt):
		m := solveMax.FindStringSubmatch(prompt)
		x, y, z := atoi(m[1]), atoi(m[2]), atoi(m[3])
		return strconv.Itoa(max(x, y, z) - min(x, y, z))
	}
	return "no idea"
}

// answerWith builds a well-formed eval result with solve applied to every prompt.
func answerWith(solve func(string) string) func(Map) Map {
	return func(body Map) Map {
		outs := []Map{}
		for _, t := range body["tasks"].([]any) {
			tm := t.(Map)
			outs = append(outs, Map{"id": tm["id"], "text": solve(tm["prompt"].(string))})
		}
		return Map{"ok": true, "eval": Map{"model_digest": body["model_digest"], "outputs": outs, "duration_ms": 12}}
	}
}

func stView(t *testing.T, ae *attachEnv, key string) Map {
	t.Helper()
	return mustStatus(t, ae.call("GET", "/v1/experimental/self-training", key, nil), 200, "self-training view").json
}

func stCounter(v Map, name string) float64 { return v["counters"].(Map)[name].(float64) }

func TestSelfTrainingOffByDefault(t *testing.T) {
	ae := setupAttach(t, nil)
	owner, _ := projectKey(t, ae.env)
	mustStatus(t, ae.call("GET", "/v1/experimental/self-training", owner, nil), 503, "off")
	mustStatus(t, ae.call("POST", "/v1/admin/self-training/pause", adminKey, nil), 503, "off, admin")
	n := startEvalNode(t, ae, optedIn, true, answerWith(stSolve))
	time.Sleep(200 * time.Millisecond)
	if n.count() != 0 {
		t.Fatal("a gateway with the feature off must never send an eval_job")
	}
}

func TestSelfTrainingEvalFlow(t *testing.T) {
	ae, _, skew := stEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	n := startEvalNode(t, ae, optedIn, true, answerWith(stSolve))
	waitUntil(t, "first score", func() bool { return stView(t, ae, owner)["total"].(float64) == 1 })

	// What went to the node: eight tasks of id and prompt only, a token cap, the loaded model's digest.
	n.mu.Lock()
	body := n.jobs[0]
	n.mu.Unlock()
	tasks := body["tasks"].([]any)
	if body["model_digest"] != strings.Repeat("a", 64) || body["max_tokens"] != float64(stMaxTokens) || len(tasks) != 8 {
		t.Fatalf("eval_job body: %v", body)
	}
	idRe := regexp.MustCompile(`^[a-z0-9_]{1,32}$`) // the node's pattern
	for _, x := range tasks {
		tm := x.(Map)
		// SECURITY: only id and prompt leave the gateway; an expected answer on the wire would let a node cheat.
		if len(tm) != 2 || !idRe.MatchString(tm["id"].(string)) || tm["prompt"] == "" || len(tm["prompt"].(string)) > 1000 {
			t.Fatalf("task on the wire: %v", tm)
		}
	}

	v := stView(t, ae, owner)
	row := v["scores"].([]any)[0].(Map)
	if row["model_digest"] != strings.Repeat("a", 64) || row["model"] != "m" || row["trust"] != "trusted" ||
		row["environment"] != "linux debian 12 amd64 (image p2p-node:go-dev-debian12)" ||
		row["runs"] != 1.0 || row["tasks"] != 8.0 || row["passed"] != 8.0 || row["pass_rate"] != 1.0 || row["last_passed"] != 8.0 {
		t.Fatalf("score row: %v", row)
	}
	cats := row["by_category"].(Map)
	for cat, want := range map[string]float64{"arith": 3, "string": 2, "json": 1, "code": 2} {
		c := cats[cat].(Map)
		if c["tasks"] != want || c["passed"] != want {
			t.Fatalf("category %s: %v", cat, c)
		}
	}
	if v["enabled"] != true || v["paused"] != false || v["score_trust"] != "trusted" || v["eval_hours"] != 24.0 ||
		stCounter(v, "sent") != 1 || stCounter(v, "completed") != 1 || v["in_flight"] != 0.0 {
		t.Fatalf("view: %v", v)
	}
	// SECURITY: the answer names no node (peer id, node name, key) and the file holds counts only.
	raw, err := os.ReadFile(filepath.Join(ae.gw.Cfg.WorkspaceDir, "selftrain", "scores.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{n.f.peer, "docker-live-node", "What is", "Answer with", "reversed word"} {
		if strings.Contains(string(raw), leak) || strings.Contains(fmt.Sprint(v), leak) {
			t.Fatalf("score store or view leaks %q", leak)
		}
	}
	if fi, _ := os.Stat(filepath.Join(ae.gw.Cfg.WorkspaceDir, "selftrain", "scores.json")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("score file mode %v", fi.Mode().Perm())
	}

	// The same model in the same environment is not measured again inside the interval, however idle the node is.
	time.Sleep(300 * time.Millisecond)
	if n.count() != 1 {
		t.Fatalf("want one eval inside the interval, got %d", n.count())
	}
	// After the interval it is, and the row adds up.
	skew.Store(int64(25 * time.Hour))
	waitUntil(t, "second eval", func() bool {
		rows := stView(t, ae, owner)["scores"].([]any)
		return len(rows) == 1 && rows[0].(Map)["runs"] == 2.0
	})
	if row := stView(t, ae, owner)["scores"].([]any)[0].(Map); row["tasks"] != 16.0 || row["passed"] != 16.0 {
		t.Fatalf("second run: %v", row)
	}
}

func TestSelfTrainingWrongAnswersScoreZero(t *testing.T) {
	ae, _, _ := stEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	// The stray number must be one no task can have as its answer: before 2026-11-12 it was 7, which is the right
	// answer to code_2 (max - min of three numbers from 10 to 99) about once in 200 runs, so the test failed then.
	// 1000 is above every task's range (largest: arith_1, at most 998).
	startEvalNode(t, ae, optedIn, true, answerWith(func(string) string { return "I am not sure, maybe 1000 or banana." }))
	waitUntil(t, "score", func() bool { return stView(t, ae, owner)["total"].(float64) == 1 })
	if row := stView(t, ae, owner)["scores"].([]any)[0].(Map); row["tasks"] != 8.0 || row["passed"] != 0.0 || row["pass_rate"] != 0.0 {
		t.Fatalf("a node that answers wrongly must score zero: %v", row)
	}
}

func TestSelfTrainingNotSentUnlessOptedInIdleAndTrusted(t *testing.T) {
	cases := map[string]struct {
		caps      Map
		idle      any
		nodeTrust string // GATEWAY_NODE_TRUST: the level enrolled nodes get
	}{
		"no self_training record":   {nil, true, "trusted"},
		"enabled false":             {Map{"enabled": false, "kinds": []any{"eval"}}, true, "trusted"},
		"enabled as a string":       {Map{"enabled": "true", "kinds": []any{"eval"}}, true, "trusted"},
		"kind eval not listed":      {Map{"enabled": true, "kinds": []any{"train"}}, true, "trusted"},
		"kinds not a list":          {Map{"enabled": true, "kinds": "eval"}, true, "trusted"},
		"idle_ready absent":         {optedIn, nil, "trusted"},
		"idle_ready false":          {optedIn, false, "trusted"},
		"idle_ready as a string":    {optedIn, "true", "trusted"},
		"idle_ready as a number":    {optedIn, 1, "trusted"},
		"public node, trusted need": {optedIn, true, "public"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ae, _, _ := stEnv(t, func(c *Config) { c.NodeTrust = tc.nodeTrust })
			n := startEvalNode(t, ae, tc.caps, tc.idle, answerWith(stSolve))
			waitUntil(t, "node routed", func() bool { return len(attachedNodes(ae.gw)) == 1 })
			time.Sleep(200 * time.Millisecond)
			if n.count() != 0 {
				t.Fatalf("%s: an eval_job was sent", name)
			}
		})
	}
}

func TestSelfTrainingPublicNodesWhenAllowed(t *testing.T) {
	ae, _, _ := stEnv(t, func(c *Config) { c.NodeTrust, c.SelfTrainingScoreTrust = "public", "public" })
	owner, _ := projectKey(t, ae.env)
	startEvalNode(t, ae, optedIn, true, answerWith(stSolve))
	waitUntil(t, "score", func() bool { return stView(t, ae, owner)["total"].(float64) == 1 })
	if row := stView(t, ae, owner)["scores"].([]any)[0].(Map); row["trust"] != "public" {
		t.Fatalf("the row must carry the node's trust level: %v", row)
	}
}

func TestSelfTrainingBadResultsAreNotBooked(t *testing.T) {
	good := answerWith(stSolve)
	mutate := func(f func(ev Map, outs []Map)) func(Map) Map {
		return func(body Map) Map {
			res := good(body)
			ev := res["eval"].(Map)
			f(ev, ev["outputs"].([]Map))
			return res
		}
	}
	cases := map[string]struct {
		answer  func(Map) Map
		counter string
	}{
		"another model's digest": {mutate(func(ev Map, _ []Map) { ev["model_digest"] = strings.Repeat("b", 64) }), "invalid"},
		"an output missing":      {mutate(func(ev Map, outs []Map) { ev["outputs"] = outs[1:] }), "invalid"},
		"a repeated id":          {mutate(func(_ Map, outs []Map) { outs[1]["id"] = outs[0]["id"] }), "invalid"},
		"an unknown id":          {mutate(func(_ Map, outs []Map) { outs[0]["id"] = "bonus_1" }), "invalid"},
		"an answer not text":     {mutate(func(_ Map, outs []Map) { outs[0]["text"] = 42 }), "invalid"},
		"outputs not a list":     {mutate(func(ev Map, _ []Map) { ev["outputs"] = "all correct" }), "invalid"},
		"no eval object":         {func(Map) Map { return Map{"ok": true} }, "invalid"},
		"refused: not idle": {func(Map) Map {
			return Map{"ok": false, "error": Map{"code": "resource_exhausted", "message": "not_idle"}}
		}, "refused"},
		"aborted: preempted": {func(Map) Map { return Map{"ok": false, "error": Map{"code": "aborted", "message": "preempted"}} }, "aborted"},
		"ok as a string":     {func(b Map) Map { r := good(b); r["ok"] = "true"; return r }, "refused"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ae, s, _ := stEnv(t, nil)
			s.peerGap = time.Hour // one attempt only
			owner, _ := projectKey(t, ae.env)
			n := startEvalNode(t, ae, optedIn, true, tc.answer)
			waitUntil(t, "result handled", func() bool { return stCounter(stView(t, ae, owner), tc.counter) == 1 })
			v := stView(t, ae, owner)
			if v["total"] != 0.0 || stCounter(v, "completed") != 0 || v["in_flight"] != 0.0 {
				t.Fatalf("%s: nothing may be booked: %v", name, v)
			}
			// The pause between evals of one node holds after a failure too: no hammering.
			time.Sleep(150 * time.Millisecond)
			if n.count() != 1 {
				t.Fatalf("%s: the node was asked %d times", name, n.count())
			}
		})
	}
}

func TestSelfTrainingAnswersAreCappedBeforeGrading(t *testing.T) {
	ae, _, _ := stEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	// The correct answer sits after 400 bytes of padding: beyond the cap, so it must not count.
	startEvalNode(t, ae, optedIn, true, answerWith(func(p string) string { return strings.Repeat("x ", 250) + stSolve(p) }))
	waitUntil(t, "score", func() bool { return stView(t, ae, owner)["total"].(float64) == 1 })
	if row := stView(t, ae, owner)["scores"].([]any)[0].(Map); row["passed"] != 0.0 {
		t.Fatalf("text beyond the answer cap was graded: %v", row)
	}
}

func TestSelfTrainingTrustLoweredWhileRunning(t *testing.T) {
	ae, s, _ := stEnv(t, nil)
	s.peerGap = time.Hour
	owner, _ := projectKey(t, ae.env)
	release := make(chan struct{})
	good := answerWith(stSolve)
	n := startEvalNode(t, ae, optedIn, true, func(b Map) Map { <-release; return good(b) })
	waitUntil(t, "eval sent", func() bool { return n.count() == 1 })
	attachedNodes(ae.gw)[0].SetTrust(TrustPublic) // an admin lowers the node while it works on the eval
	close(release)
	waitUntil(t, "result dropped", func() bool { return stCounter(stView(t, ae, owner), "invalid") == 1 })
	if v := stView(t, ae, owner); v["total"] != 0.0 {
		t.Fatalf("a score was booked under a trust level the node no longer holds: %v", v)
	}
}

func TestSelfTrainingNoAnswerFreesTheSlot(t *testing.T) {
	ae, s, _ := stEnv(t, nil)
	s.resultTimeout = 100 * time.Millisecond
	owner, _ := projectKey(t, ae.env)
	n := startEvalNode(t, ae, optedIn, true, func(Map) Map { return nil })
	waitUntil(t, "timeout counted", func() bool { return stCounter(stView(t, ae, owner), "timeouts") >= 1 })
	// The slot is free again: the node is asked once more after the pause, and nothing was booked.
	waitUntil(t, "asked again", func() bool { return n.count() >= 2 })
	if v := stView(t, ae, owner); v["total"] != 0.0 {
		t.Fatalf("nothing may be booked for an unanswered eval: %v", v)
	}
}

func TestSelfTrainingNodeGoneFreesTheSlot(t *testing.T) {
	ae, s, _ := stEnv(t, nil)
	s.peerGap = time.Hour
	owner, _ := projectKey(t, ae.env)
	n := startEvalNode(t, ae, optedIn, true, func(Map) Map { return nil })
	waitUntil(t, "eval sent", func() bool { return n.count() == 1 })
	if v := stView(t, ae, owner); v["in_flight"] != 1.0 {
		t.Fatalf("in flight: %v", v)
	}
	// The node attaches again as a new session; the old session's eval will never be answered. The result deadline
	// is still 20 minutes away, so only the liveness check can free the slot.
	n.f.shutdown()
	n.f.attach(enroll)
	waitUntil(t, "slot freed", func() bool { return stView(t, ae, owner)["in_flight"] == 0.0 })
}

func TestSelfTrainingPauseSwitch(t *testing.T) {
	ae, _, _ := stEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	// Authorisation: a key is needed to read, the admin role to switch.
	mustStatus(t, ae.call("GET", "/v1/experimental/self-training", "", nil), 401, "no key")
	mustStatus(t, ae.call("POST", "/v1/admin/self-training/pause", owner, nil), 403, "project key")
	mustStatus(t, ae.call("POST", "/v1/admin/self-training/pause", "", nil), 401, "no key, admin route")
	mustStatus(t, ae.call("DELETE", "/v1/experimental/self-training", owner, nil), 405, "method")
	mustStatus(t, ae.call("GET", "/v1/experimental/self-training?limit=0", owner, nil), 400, "limit")
	mustStatus(t, ae.call("GET", "/v1/experimental/self-training?limit=abc", owner, nil), 400, "limit text")

	mustStatus(t, ae.call("POST", "/v1/admin/self-training/pause", adminKey, nil), 200, "pause")
	if v := stView(t, ae, owner); v["paused"] != true {
		t.Fatalf("paused: %v", v)
	}
	n := startEvalNode(t, ae, optedIn, true, answerWith(stSolve))
	time.Sleep(200 * time.Millisecond)
	if n.count() != 0 {
		t.Fatal("a paused gateway must not send an eval_job")
	}
	raw, _ := os.ReadFile(filepath.Join(ae.gw.Cfg.WorkspaceDir, "selftrain", "scores.json"))
	if !strings.Contains(string(raw), `"paused":true`) {
		t.Fatalf("the pause must be persisted: %s", raw)
	}
	mustStatus(t, ae.call("POST", "/v1/admin/self-training/resume", adminKey, nil), 200, "resume")
	waitUntil(t, "eval after resume", func() bool { return stView(t, ae, owner)["total"].(float64) == 1 })
}

func TestSelfTrainingStoreRestartAndDamage(t *testing.T) {
	tmp := t.TempDir()
	mk := func() *Gateway {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
		cfg.AttachmentDir, cfg.WorkspaceDir = filepath.Join(tmp, "attachments"), filepath.Join(tmp, "workspaces")
		cfg.SelfTraining = true
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		return New(cfg)
	}
	gw := mk()
	if gw.initErr != nil {
		t.Fatal(gw.initErr)
	}
	s := gw.selftrain
	s.setPaused(true)
	s.mu.Lock()
	r := &stScore{ModelDigest: strings.Repeat("c", 64), Model: "qwen2.5:7b", Environment: "linux debian 12 amd64", Trust: "trusted",
		Runs: 2, Tasks: 16, Passed: 11, ByCategory: map[string]*stCat{"arith": {6, 6}}, LastTasks: 8, LastPassed: 5, FirstAt: 10, LastAt: 20}
	s.f.Scores = append(s.f.Scores, r,
		&stScore{ModelDigest: "not-a-digest", Trust: "trusted"},                               // dropped on load
		&stScore{ModelDigest: strings.Repeat("d", 64), Trust: "root", Tasks: 1},               // unknown trust level
		&stScore{ModelDigest: strings.Repeat("e", 64), Trust: "trusted", Tasks: 1, Passed: 2}) // more passed than asked
	s.mu.Unlock()
	gw.Close()

	gw2 := mk()
	if gw2.initErr != nil {
		t.Fatal(gw2.initErr)
	}
	v := gw2.selftrain.view(100)
	if v["paused"] != true || v["total"] != 1 {
		t.Fatalf("after restart: %v", v)
	}
	if row := v["scores"].([]Map)[0]; row["model"] != "qwen2.5:7b" || row["passed"] != 11 || row["runs"] != 2 {
		t.Fatalf("row after restart: %v", row)
	}
	gw2.Close()

	// A damaged file stops start-up: running on would forget the admin's pause.
	if err := os.WriteFile(filepath.Join(tmp, "workspaces", "selftrain", "scores.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	gw3 := mk()
	t.Cleanup(gw3.Close)
	if gw3.initErr == nil || !strings.Contains(gw3.initErr.Error(), "self-training") {
		t.Fatalf("a damaged score file must fail start-up: %v", gw3.initErr)
	}
}

func TestSelfTrainingConfig(t *testing.T) {
	base := func() Config {
		cfg := DefaultConfig()
		cfg.AdminKey, cfg.EnrollToken, cfg.SigningKey = adminKey, enroll, signKey
		return cfg
	}
	d := base()
	if d.SelfTraining || d.SelfTrainingScoreTrust != "trusted" || d.SelfTrainingEvalHours != 24 {
		t.Fatalf("defaults: %+v", d)
	}
	for _, h := range []int{0, 721, -1} {
		c := base()
		c.SelfTrainingEvalHours = h
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "SELF_TRAINING_EVAL_HOURS") {
			t.Fatalf("hours %d accepted: %v", h, err)
		}
	}
	for _, tr := range []string{"", "Trusted", "everyone", "admin"} {
		c := base()
		c.SelfTrainingScoreTrust = tr
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "SELF_TRAINING_SCORE_TRUST") {
			t.Fatalf("trust %q accepted: %v", tr, err)
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signKey,
		"GATEWAY_SELF_TRAINING": "true", "GATEWAY_SELF_TRAINING_SCORE_TRUST": "private", "GATEWAY_SELF_TRAINING_EVAL_HOURS": "6"}
	c, err := ConfigFromEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if !c.SelfTraining || c.SelfTrainingScoreTrust != "private" || c.SelfTrainingEvalHours != 6 {
		t.Fatalf("from env: %v %q %d", c.SelfTraining, c.SelfTrainingScoreTrust, c.SelfTrainingEvalHours)
	}
}

func TestSelfTrainingGraders(t *testing.T) {
	num := stIsNumber(579)
	for ans, want := range map[string]bool{
		"579": true, "579.": true, " 579\n": true, "123 + 456 = 579": true, "The answer is **579**.": true, "579.0": true,
		"": false, "580": false, "579 or 580": false, "5790": false, "57 9": false, "five hundred": false,
		"579 because 123 + 456": false, "99999999999999999999579": false, "-": false,
	} {
		if num(ans) != want {
			t.Errorf("number %q: want %v", ans, want)
		}
	}
	word := stIsWord("nomel")
	for ans, want := range map[string]bool{
		"nomel": true, "Nomel.": true, "The reversed word is: NOMEL": true, "`nomel`": true,
		"": false, "lemon": false, "nomel is lemon": false, "n o m e l": false, "nomels": false,
	} {
		if word(ans) != want {
			t.Errorf("word %q: want %v", ans, want)
		}
	}
	js := stIsJSON(42)
	for ans, want := range map[string]bool{
		`{"n": 42, "ok": true}`: true, " {\"ok\":true,\"n\":42}\n": true, "```json\n{\"n\": 42, \"ok\": true}\n```": true, "```\n{\"n\":42,\"ok\":true}\n```": true,
		"": false, `{"n": 43, "ok": true}`: false, `{"n": "42", "ok": true}`: false, `{"n": 42, "ok": "true"}`: false, `{"n": 42}`: false,
		`{"n": 42, "ok": true, "extra": 1}`: false, `Here you go: {"n": 42, "ok": true}`: false, `[42, true]`: false, `{"n": 42, "ok": true`: false,
	} {
		if js(ans) != want {
			t.Errorf("json %q: want %v", ans, want)
		}
	}
}

func TestSelfTrainingTasksAreFreshAndSolvable(t *testing.T) {
	idRe := regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	seen := map[string]bool{}
	for round := 0; round < 50; round++ {
		tasks := stMakeTasks()
		if len(tasks) != 8 {
			t.Fatalf("want 8 tasks, got %d", len(tasks))
		}
		ids := map[string]bool{}
		joined := ""
		for _, tk := range tasks {
			if !idRe.MatchString(tk.id) || ids[tk.id] || len(tk.prompt) > 1000 || !strings.HasPrefix(tk.id, tk.cat+"_") {
				t.Fatalf("task %+v", tk)
			}
			ids[tk.id] = true
			// Every task is answerable: the reference solver's answer passes its grader, a wrong answer does not.
			if !tk.grade(stSolve(tk.prompt)) {
				t.Fatalf("round %d: the correct answer to %q was graded wrong", round, tk.prompt)
			}
			if tk.grade("no idea") || tk.grade("") {
				t.Fatalf("round %d: a non-answer to %q was graded right", round, tk.prompt)
			}
			joined += tk.prompt
		}
		seen[joined] = true
	}
	// SECURITY: parameters are drawn fresh, so a node cannot answer from a table of earlier jobs (CWE-330).
	if len(seen) < 50 {
		t.Fatalf("only %d distinct jobs in 50 draws", len(seen))
	}
}
