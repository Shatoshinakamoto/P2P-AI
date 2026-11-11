// missions_rollback.go -- Autopilot keeps the best state of the project copy and goes back to it (EXPERIMENTAL, ADR-022).
//
// Purpose: a small model often breaks code that already worked while fixing something else, and every later attempt
// then starts from a worse tree. With GATEWAY_AUTOPILOT_ROLLBACK (default true) the mission saves a snapshot of the
// node's project copy each time its checks reach a new best failure score, and when an attempt makes the score worse
// it restores that snapshot before planning again (the "keep the best, revert the rest" loop of search-based repair).
// It uses the workspace snapshot tools of fs-workspace 1.3.0 (docs/features/workspace-snapshots.md).
//
// Inputs / trust boundary: tool answers from the node holding the copy (untrusted: only the snapshot id, the
// manifest digest and an error code are read, each checked against a strict pattern).
// Security controls:
//   - no new content: a restore only brings back a tree made of writes that were each approved before (by a person or
//     by the owner's Auto-approve choice), so it is done without a new approval; it runs only between agent runs
//     (the mission has one run at a time and step 2 starts only after that run ended), so no approval of the same
//     copy can be waiting (NIST AC-3, CM-3);
//   - every save, restore and failure is a mission event with the snapshot id and manifest digest, in the
//     tamper-evident event log (NIST AU-2, AU-9);
//   - bounded: one snapshot per mission (the old one is dropped before a new one is saved), dropped when the mission
//     leaves the running state, so a mission never holds more than one of the copy's 4 slots (CWE-770);
//   - fail safe: a node without the tools (tool_unavailable) or any failed call only turns the feature off for this
//     mission or skips one step; the mission itself goes on as before.
//
// Dependencies: standard library only; the transport is execWorkspaceTool (node_workspace_tools.go).
package gateway

import (
	"context"
	"regexp"
	"time"
)

var (
	snapIDRe   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	snapShaRe  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	snapCodeRe = regexp.MustCompile(`^[a-z_]{1,40}$`)
)

// missionSnapTool calls one snapshot tool on the mission's project copy. It returns the structured answer, or "" and
// an error code (a fixed gateway code, or the tool's own code when it matches snapCodeRe; never free text).
type missionSnapTool func(ctx context.Context, m *mission, key *APIKey, need Trust, pr *Project, tool string, args Map) (Map, string)

// snapToolCall is the production missionSnapTool.
func (g *Gateway) snapToolCall(ctx context.Context, m *mission, key *APIKey, need Trust, pr *Project, tool string, args Map) (Map, string) {
	t, known := workspaceTools[tool]
	if !known {
		return nil, "tool_unavailable"
	}
	res, e := g.execWorkspaceTool(&toolCall{ctx: ctx, pr: pr, keyID: key.ID, key: key, need: need, tool: t, args: args,
		timeout: 2 * time.Minute}, "mission "+m.ID)
	if e != nil {
		return nil, e.code
	}
	st, _ := res["structured"].(Map)
	if res["is_error"] == true || st == nil {
		code, _ := st["code"].(string)
		if !snapCodeRe.MatchString(code) {
			code = "tool_error"
		}
		return nil, code
	}
	return st, ""
}

// snapCode returns code when it is a short lower-case code, else "tool_error" (for events; CWE-117).
func snapCode(code string) string {
	if snapCodeRe.MatchString(code) {
		return code
	}
	return "tool_error"
}

// short returns the first 12 characters of a digest for an event line.
func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// rollback runs after the acceptance checks of a cycle and before they are scored (autopilotCycle step 2). On a new
// best failure score it saves a snapshot of the copy; when the score is worse than the best and a snapshot exists it
// restores it and returns the results of that best state, so the plan works from the best tree. Otherwise it returns
// results unchanged. The caller must not hold the store lock (tool calls take time).
func (s *missionStore) rollback(ctx context.Context, m *mission, key *APIKey, need Trust, pr *Project, results []checkResult) []checkResult {
	if s.snapTool == nil || !s.g.Cfg.AutopilotRollback || len(results) == 0 {
		return results
	}
	passed := 0
	for _, r := range results {
		if r.Error != "" {
			return results // a check that could not run is handled (fail closed) by the caller
		}
		if r.Passed {
			passed++
		}
	}
	if passed == len(results) {
		return results // finished: the snapshot is dropped when the mission ends
	}
	score := failScore(results)
	s.mu.Lock()
	best, snap, off := m.BestFail, m.BestSnap, m.noRollback
	bestChecks := append([]checkResult(nil), m.BestChecks...)
	m.newBest = false
	// Best-of-N: a candidate that only equals the best is undone too, so the next candidate starts from the best state.
	again := s.moreCandidatesLocked(m)
	s.mu.Unlock()
	if off {
		return results
	}
	switch {
	case best == 0 || score+1 < best:
		// A new best: keep exactly this tree. The old snapshot is dropped first so the mission holds one slot.
		if snap != "" {
			s.snapTool(ctx, m, key, need, pr, "workspace_snapshot_drop", Map{"snapshot_id": snap})
		}
		st, code := s.snapTool(ctx, m, key, need, pr, "workspace_snapshot", Map{"label": "autopilot " + m.ID + " best"})
		id, _ := st["snapshot_id"].(string)
		sha, _ := st["manifest_sha256"].(string)
		s.mu.Lock()
		defer s.mu.Unlock()
		m.BestSnap, m.BestChecks = "", nil
		switch {
		case code == "tool_unavailable":
			m.noRollback = true
			s.eventLocked(m, "rollback_unavailable", "the node holding the copy has no snapshot tools; going on without rollback")
		case code != "":
			s.eventLocked(m, "snapshot_failed", snapCode(code))
		case !snapIDRe.MatchString(id) || !snapShaRe.MatchString(sha):
			s.eventLocked(m, "snapshot_failed", "invalid_answer")
		default:
			m.BestSnap, m.BestChecks, m.newBest = id, append([]checkResult(nil), results...), true
			s.eventLocked(m, "snapshot_saved", "best so far ("+itoa(score)+"): snapshot "+id+", manifest "+short(sha))
		}
		return results
	case (score+1 > best || (score+1 == best && again)) && snap != "" && len(bestChecks) == len(results):
		// Worse than the best: go back to the best tree before planning again.
		st, code := s.snapTool(ctx, m, key, need, pr, "workspace_restore", Map{"snapshot_id": snap})
		sha, _ := st["manifest_sha256"].(string)
		s.mu.Lock()
		defer s.mu.Unlock()
		if code != "" || !snapShaRe.MatchString(sha) {
			// The snapshot may be gone (the node drops them when a new project version is materialized).
			m.BestSnap, m.BestChecks = "", nil
			if code == "tool_unavailable" {
				m.noRollback = true
			}
			if code == "" {
				code = "invalid_answer"
			}
			s.eventLocked(m, "rollback_failed", snapCode(code))
			return results
		}
		if m.annotate && len(m.Attempts) > 0 {
			// The measured outcome of the attempt that was undone (the scoring step then sees the best state).
			m.annotate = false
			m.Attempts[len(m.Attempts)-1] += outcomeNote(results, score, best) + " (undone: the copy was restored to the best state)"
		}
		why := "the last attempt made it worse (" + itoa(score) + " vs best " + itoa(best-1) + ")"
		if score+1 == best {
			why = "the last candidate was no better (" + itoa(score) + ")"
		}
		s.eventLocked(m, "rolled_back", why+"; restored snapshot "+snap+", manifest "+short(sha))
		return bestChecks
	}
	return results
}

// dropMissionSnapshot removes the mission's snapshot when it stops running (called by endLocked in a goroutine).
// Failures are only logged by the tool layer: a snapshot left behind is removed by the node at the next refresh.
func (s *missionStore) dropMissionSnapshot(m *mission, keyID, projectID, snap string, scope string) {
	g := s.g
	if s.snapTool == nil || g == nil || g.projects == nil {
		return
	}
	key := g.Keys.lookup(keyID)
	if key == nil {
		return
	}
	pr, _, err := g.projects.Get(keyID, projectID)
	if err != nil {
		return
	}
	need := g.Keys.TrustOf(key)
	if scope != scopePublic {
		need = stricterTrust(need, TrustTrusted)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s.snapTool(ctx, m, key, need, pr, "workspace_snapshot_drop", Map{"snapshot_id": snap})
}
