// missions_best_of_n.go -- best-of-N attempts for small models (EXPERIMENTAL, part of ADR-022).
//
// Purpose: a model under 8 billion parameters often gets a task right on one try out of several. With
// GATEWAY_AUTOPILOT_BEST_OF_N (default 3, 1 = off) a task whose agent run did not reach a new best check score is
// tried again, up to N runs in all, each from the best state of the copy (rollback restores it first, so the
// candidates are independent) and each at a slightly higher temperature for variety. The best candidate is the one
// rollback keeps; the planner moves on once a candidate improves the score or the N tries are used. This is the
// sequential form of best-of-N sampling with a verifier (the acceptance checks are the verifier), as in
// test-time-compute studies of code models; it fits the mission's rule of one agent run at a time.
//
// Inputs / trust boundary: none new; it only changes which task the next run gets and its temperature.
// Security controls: every candidate is an ordinary agent run: same tools, approvals, Auto-approve guard, caps on
// steps, tool calls, time, cycles and daily tokens (CWE-770); N is bounded 1..4 by configuration. Candidates need
// rollback (a snapshot of the best state), so they never stack on a broken tree; without it the feature is off.
// Dependencies: standard library only.
package gateway

// candidateTemps is the temperature of candidate k (0 = the first run, which keeps the small-model default of 0).
var candidateTemps = []float64{0, 0.3, 0.6, 0.9}

// bestOfN returns how many runs a task of this mission may get: the configured N for a model under 8B parameters
// with rollback on, else 1.
func (g *Gateway) bestOfN(m *mission) int {
	if !g.Cfg.AutopilotRollback || g.Cfg.AutopilotBestOfN < 2 || !g.isSmallModel(workModel(m, m.Escalations)) {
		return 1
	}
	return min(g.Cfg.AutopilotBestOfN, len(candidateTemps))
}

// moreCandidatesLocked reports whether the task of the run that just ended should get another candidate: best-of-N
// is on, the run did not reach a new best, the tree is a known best state and tries are left. Caller holds the lock.
func (s *missionStore) moreCandidatesLocked(m *mission) bool {
	return m.LastTask != "" && m.BestSnap != "" && !m.newBest && m.Candidate+1 < s.g.bestOfN(m)
}

// retryCandidateLocked puts the last task back on the board for its next candidate. It returns false when there is
// no such task (then the mission plans as before). Caller holds the lock.
func (s *missionStore) retryCandidateLocked(m *mission) bool {
	for i := range m.Tasks {
		t := &m.Tasks[i]
		if t.ID == m.LastTask && (t.State == "done" || t.State == "noop" || t.State == "failed") {
			if t.State == "done" {
				m.TasksRetried++ // undone by the rollback, so no longer done; counted so the drop is explained
			}
			t.State = "todo"
			m.Candidate++
			s.eventLocked(m, "candidate", "trying the task again from the best state (candidate "+itoa(m.Candidate+1)+" of "+itoa(s.g.bestOfN(m))+")")
			return true
		}
	}
	return false
}
