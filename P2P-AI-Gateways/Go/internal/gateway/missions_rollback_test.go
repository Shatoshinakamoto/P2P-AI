// missions_rollback_test.go -- tests of Autopilot rollback to the best snapshot (missions_rollback.go).
//
// Covers: a new best saves a snapshot (dropping the old one first); a worse attempt restores it and hands back the best
// results with the attempt marked undone; equal scores, errors and the setting off do nothing; a node without the
// tools turns rollback off; a failed restore forgets the snapshot; the snapshot is dropped when the mission ends.
package gateway

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSnaps struct {
	mu    sync.Mutex
	calls []string
	codes map[string]string // tool -> error code to answer
	n     int
	done  chan string
}

func (f *fakeSnaps) call(_ context.Context, _ *mission, _ *APIKey, _ Trust, _ *Project, tool string, args Map) (Map, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, _ := args["snapshot_id"].(string)
	f.calls = append(f.calls, tool+":"+id)
	if f.done != nil {
		f.done <- tool + ":" + id
	}
	if c := f.codes[tool]; c != "" {
		return nil, c
	}
	f.n++
	sha := strings.Repeat("ab", 32)
	switch tool {
	case "workspace_snapshot":
		return Map{"snapshot_id": strings.Repeat("0", 15) + itoa(f.n), "manifest_sha256": sha}, ""
	case "workspace_restore":
		return Map{"snapshot_id": id, "manifest_sha256": sha}, ""
	}
	return Map{}, ""
}

func failing(n int) []checkResult {
	return []checkResult{{ID: "unit", ExitCode: 1, Tests: &testSummary{Failed: n}}}
}

func TestAutopilotRollback(t *testing.T) {
	x := apSetup(t)
	s := x.gw.missions
	f := &fakeSnaps{codes: map[string]string{}}
	s.snapTool = f.call
	x.gw.Cfg.AutopilotRollback = true
	m := &mission{ID: "msn_rb", State: missionRunning, Attempts: []string{"tried X"}}
	ctx := context.Background()
	score := func(rs []checkResult) { // what the scoring step does with the returned results
		if sc := failScore(rs); m.BestFail == 0 || sc+1 < m.BestFail {
			m.BestFail = sc + 1
		}
	}

	// 1. First result is the best so far: saved.
	score(s.rollback(ctx, m, nil, TrustTrusted, nil, failing(3)))
	first := m.BestSnap
	if !snapIDRe.MatchString(first) || len(m.BestChecks) != 1 || f.calls[0] != "workspace_snapshot:" {
		t.Fatalf("save: snap %q calls %v", first, f.calls)
	}
	// 2. Better: the old snapshot is dropped before the new one is saved.
	score(s.rollback(ctx, m, nil, TrustTrusted, nil, failing(1)))
	if m.BestSnap == first || f.calls[1] != "workspace_snapshot_drop:"+first || f.calls[2] != "workspace_snapshot:" {
		t.Fatalf("new best: %v", f.calls)
	}
	// 3. Equal: nothing.
	n := len(f.calls)
	s.rollback(ctx, m, nil, TrustTrusted, nil, failing(1))
	if len(f.calls) != n {
		t.Fatalf("equal score must not touch snapshots: %v", f.calls[n:])
	}
	// 4. Worse: restored, the best results come back, the attempt is marked undone.
	m.annotate = true
	got := s.rollback(ctx, m, nil, TrustTrusted, nil, failing(4))
	if f.calls[n] != "workspace_restore:"+m.BestSnap || failScore(got) != failScore(failing(1)) || !strings.Contains(m.Attempts[0], "undone") || m.annotate {
		t.Fatalf("restore: calls %v score %d attempts %q", f.calls[n:], failScore(got), m.Attempts)
	}
	// 5. A check error, or the setting off: nothing.
	n = len(f.calls)
	s.rollback(ctx, m, nil, TrustTrusted, nil, []checkResult{{ID: "unit", Error: "timeout"}})
	x.gw.Cfg.AutopilotRollback = false
	s.rollback(ctx, m, nil, TrustTrusted, nil, failing(9))
	x.gw.Cfg.AutopilotRollback = true
	if len(f.calls) != n {
		t.Fatalf("no calls expected: %v", f.calls[n:])
	}
	// 6. A failed restore forgets the snapshot (the node may have dropped it after a commit).
	f.codes["workspace_restore"] = "not_found"
	got = s.rollback(ctx, m, nil, TrustTrusted, nil, failing(6))
	if m.BestSnap != "" || failScore(got) != failScore(failing(6)) {
		t.Fatalf("failed restore: snap %q score %d", m.BestSnap, failScore(got))
	}
	// 7. A node without the tools turns rollback off for the mission.
	m2 := &mission{ID: "msn_rb2", State: missionRunning}
	f.codes["workspace_snapshot"] = "tool_unavailable"
	s.rollback(ctx, m2, nil, TrustTrusted, nil, failing(2))
	n = len(f.calls)
	s.rollback(ctx, m2, nil, TrustTrusted, nil, failing(1))
	if !m2.noRollback || len(f.calls) != n {
		t.Fatalf("unavailable: off=%v calls %v", m2.noRollback, f.calls[n:])
	}
	types := map[string]bool{}
	for _, ev := range append(m.Events, m2.Events...) {
		types[ev.Type] = true
	}
	for _, want := range []string{"snapshot_saved", "rolled_back", "rollback_failed", "rollback_unavailable"} {
		if !types[want] {
			t.Fatalf("missing event %s: %v", want, types)
		}
	}
}

func TestAutopilotRollbackDropsOnEnd(t *testing.T) {
	x := apSetup(t)
	s := x.gw.missions
	f := &fakeSnaps{codes: map[string]string{}, done: make(chan string, 4)}
	s.snapTool = f.call
	id := x.start(t)
	s.mu.Lock()
	m := s.byID[id]
	m.BestSnap = "00000000000000aa"
	s.endLocked(m, missionStopped, "owner_stop")
	left := m.BestSnap
	s.mu.Unlock()
	select {
	case c := <-f.done:
		if c != "workspace_snapshot_drop:00000000000000aa" || left != "" {
			t.Fatalf("drop: %q left %q", c, left)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the snapshot was not dropped when the mission ended")
	}
}

// TestBrokenTestsRankWorst checks that a tests check whose module could not be imported (eval round 5: a file
// written on one line, a file holding a placeholder) ranks worse than any honest failure, so rollback undoes it.
func TestBrokenTestsRankWorst(t *testing.T) {
	broken := []checkResult{{ID: "unit", ExitCode: 1, Tests: &testSummary{Failed: 1, Total: 1},
		Stderr: "ERROR: test_shop (unittest.loader._FailedTest.test_shop)\n  File \"report.py\", line 1\nSyntaxError: invalid syntax\n"}}
	collect := []checkResult{{ID: "unit", ExitCode: 2, Stdout: "==== ERRORS ====\n___ ERROR collecting test_config.py ___\n"}}
	for name, rs := range map[string][]checkResult{"unittest import error": broken, "pytest collection error": collect} {
		if !testsDidNotLoad(rs[0]) {
			t.Fatalf("%s: not seen as a load error", name)
		}
		if failScore(rs) <= failScore(failing(998)) {
			t.Fatalf("%s: scored %d, not worse than many honest failures %d", name, failScore(rs), failScore(failing(998)))
		}
		if failScore(rs) >= failScore(append(failing(1), failing(1)...)) {
			t.Fatalf("%s: one broken check must still rank better than two failing checks", name)
		}
	}
	// An assertion that merely mentions the word stays an ordinary failure, and a passed check is never a load error.
	plain := checkResult{ID: "unit", ExitCode: 1, Tests: &testSummary{Failed: 1}, Stderr: "AssertionError: 'SyntaxError: x' != 'y'\n"}
	if testsDidNotLoad(plain) || testsDidNotLoad(checkResult{Passed: true, Stderr: "\nSyntaxError: x"}) {
		t.Fatal("false load error")
	}

	// The rollback scenario: best is two honest failures; an attempt then breaks the import; the best is restored.
	x := apSetup(t)
	s := x.gw.missions
	f := &fakeSnaps{codes: map[string]string{}}
	s.snapTool = f.call
	x.gw.Cfg.AutopilotRollback = true
	m := &mission{ID: "msn_rb2", State: missionRunning}
	ctx := context.Background()
	s.rollback(ctx, m, nil, TrustTrusted, nil, failing(2))
	m.BestFail = failScore(failing(2)) + 1
	got := s.rollback(ctx, m, nil, TrustTrusted, nil, broken)
	if f.calls[len(f.calls)-1] != "workspace_restore:"+m.BestSnap || failScore(got) != failScore(failing(2)) {
		t.Fatalf("broken import not rolled back: calls %v score %d", f.calls, failScore(got))
	}
}
