package gateway

// foreman_boards.go — NR-11 step 3: a foreman grant can work one task of a CRDT board (brainstorm/07 TN-3). The
// grant claims the task when it is issued (assignee = <grant id>@<board writer id>, status = doing, grant = the grant id) and
// records the outcome when the tools node reports: done keeps the claim, failed / stopped / budget and a revoke
// release it (assignee cleared, status open) so another orchestrator may claim it. On a shared board the claim and
// the outcome reach the other gateways through the hub (federation_boards.go), so two Dev-Orchestrators do not
// start the same task; a claim race settles on one winner within one exchange.
//
// Request: POST /v1/foreman/grants {..., "board_task": {"board": "<name>", "task": "<id>"}}.
//
// Security: board tasks are for admin keys only, since boards are admin data (NIST AC-3); the board and task must
// exist and the task must be unclaimed or held by one of this gateway's ended grants (409 task_claimed), so a grant never takes work another orchestrator holds
// (NIST AC-4); the node's summary is NOT copied to the board: it is model text and would carry prompt injection to
// every gateway sharing the board (OWASP LLM01) — only the fixed status word is written. Dependencies: none beyond
// fabric_boards.go.

import (
	"strings"
	"time"
)

// boardTaskRef names the board task a grant works.
type boardTaskRef struct {
	Board string `json:"board"`
	Task  string `json:"task"`
}

// foremanBoardTask reads the optional board_task field and checks the task can be claimed. nil, nil when absent.
func (g *Gateway) foremanBoardTask(b Map, k *APIKey) (*boardTaskRef, *apiErr) {
	v, has := b["board_task"]
	if !has {
		return nil, nil
	}
	m, okM := v.(map[string]any)
	if !okM || len(m) != 2 {
		return nil, newErr(400, "board_task must be {board, task}", "invalid_request")
	}
	ref := &boardTaskRef{}
	ref.Board, _ = m["board"].(string)
	ref.Task, _ = m["task"].(string)
	if !boardNameRe.MatchString(ref.Board) || !boardWhoRe.MatchString(ref.Task) {
		return nil, newErr(400, "board_task must be {board, task}", "invalid_request")
	}
	if k.Role != "admin" {
		return nil, newErr(403, "board tasks need an admin key", "forbidden") // SECURITY: boards are admin data
	}
	s := g.fabricBoards()
	if s == nil || s.loadErr != nil {
		return nil, newErr(404, "task boards are off on this gateway", "not_found")
	}
	s.mu.Lock()
	fb := s.boards[ref.Board]
	if fb == nil || !fb.B.Tasks.Contains(ref.Task) {
		s.mu.Unlock()
		return nil, newErr(404, "no such board task", "not_found")
	}
	holder, writer := fb.B.Get(ref.Task, "assignee"), s.writer
	s.mu.Unlock()
	// The board lock is released before the grant book is read: the report path takes them in the other order.
	if holder != "" && !g.staleBoardClaim(holder, writer) {
		return nil, newErr(409, "the task is already claimed", "task_claimed")
	}
	return ref, nil
}

// staleBoardClaim reports whether holder is a claim by one of THIS gateway's grants that has ended without a report
// (expired, revoked or forgotten). Claims by people or by other gateways' grants are never treated as stale here.
func (g *Gateway) staleBoardClaim(holder, writer string) bool {
	id, ok := strings.CutSuffix(holder, "@"+writer)
	if !ok || !foremanGrantRe.MatchString(id) {
		return false
	}
	foremen.mu.Lock()
	defer foremen.mu.Unlock()
	fg := foremen.grants[id]
	return fg == nil || fg.Revoked || !time.Now().Before(fg.Expires)
}

// boardClaimID is the assignee a grant writes: its id and this replica's writer id, so the owning gateway can tell
// its own ended grants from claims made elsewhere.
func (g *Gateway) boardClaimID(fg *foremanGrant) string {
	if s := g.fabricBoards(); s != nil {
		return fg.ID + "@" + s.writer
	}
	return fg.ID
}

// foremanBoardWrite sets fields of the grant's task (no-op without a board task or when boards went away).
func (g *Gateway) foremanBoardWrite(fg *foremanGrant, fields [][2]string) {
	if fg == nil || fg.BoardTask == nil {
		return
	}
	s := g.fabricBoards()
	if s == nil || s.loadErr != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fb := s.boards[fg.BoardTask.Board]
	if fb == nil || !fb.B.Tasks.Contains(fg.BoardTask.Task) {
		return
	}
	for _, f := range fields {
		fb.B.Set(fg.BoardTask.Task, f[0], f[1], s.clock.Now())
	}
	fb.Updated = time.Now().Unix()
	_ = s.saveLocked()
}

// foremanBoardClaim marks the task as taken by the grant.
func (g *Gateway) foremanBoardClaim(fg *foremanGrant) {
	g.foremanBoardWrite(fg, [][2]string{{"assignee", g.boardClaimID(fg)}, {"status", "doing"}, {"grant", fg.ID}})
}

// foremanBoardResult records the node's outcome; anything but done releases the task.
func (g *Gateway) foremanBoardResult(fg *foremanGrant, status string) {
	if status == "done" {
		g.foremanBoardWrite(fg, [][2]string{{"status", "done"}})
		return
	}
	g.foremanBoardWrite(fg, [][2]string{{"status", "open"}, {"assignee", ""}, {"last_result", status}})
}
