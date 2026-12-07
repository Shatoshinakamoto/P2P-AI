package gateway

// fabric_boards.go — NR-11 step 2: CRDT task boards on a gateway (brainstorm/07 L3, TN-3). A board is a
// syncfabric.Board: task membership is an observed-remove set and every field (title, status, notes, assignee) is a
// last-writer-wins register stamped with this gateway's hybrid logical clock, so replicas that edit offline merge to
// the same state in any order. Boards marked shared also travel over the federation link (federation_boards.go).
//
// Switch: GATEWAY_FABRIC_BOARDS=off|local|shared (default off: no routes, no file). GATEWAY_FABRIC_BOARDS_FILE keeps
// the boards across restarts (mode 0600, atomic replace).
//
// Routes (admin key; under /v1/admin, so adminGuard denies everyone else before routing):
//
//	GET  /v1/admin/fabric/boards          list: name, shared, task count, last change, last federation sync
//	GET  /v1/admin/fabric/boards/{name}   one board: live tasks and their fields
//	POST /v1/admin/fabric/boards/{name}   {op: add|set|claim|remove|share|unshare|delete, task, field, value, who}
//
// Security: deny by default (off unless switched on; admin-only, NIST AC-3); closed request shapes, a name
// allow-list and the board caps (CWE-20, CWE-400: 64 boards, 256 KiB per encoded board, 4,096 tasks, 32 fields per
// task, 8 KiB per value); sharing is opt-in per board, so a board never leaves this gateway unless an admin shares
// it (NIST AC-4, CWE-359); a corrupt boards file fails closed (the routes answer 503) instead of starting empty and
// overwriting it. Board text is untrusted data: it is returned as JSON strings and must be framed as notes if it
// ever reaches a prompt (OWASP LLM01). Dependencies: internal/syncfabric, Go standard library.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/syncfabric"
)

const (
	maxFabricBoards  = 64       // boards per gateway (CWE-400)
	maxBoardBody     = 16 << 10 // one admin edit (a value is at most 8 KiB)
	boardClockDrift  = 60_000   // ms a remote stamp may be ahead of this clock
	boardsFileFormat = 1
)

// boardNameRe is the allow-list for board names (also the topic suffix on the federation link).
var boardNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// fabricBoard is one board and its sharing state.
type fabricBoard struct {
	B         *syncfabric.Board `json:"board"`
	Shared    bool              `json:"shared"`
	Updated   int64             `json:"updated"`              // unix seconds of the last change
	HubDigest string            `json:"hub_digest,omitempty"` // member: the hub's digest after the last sync
	LastSync  int64             `json:"last_sync,omitempty"`  // member/hub: unix seconds of the last exchange
	Remote    bool              `json:"remote,omitempty"`     // hub: created by a member's push
}

// fabricBoardStore holds a gateway's boards. Member and hub sync state live here too (federation_boards.go).
type fabricBoardStore struct {
	mu      sync.Mutex
	file    string
	writer  string // random id of this replica: the HLC node id and the OR-Set tag prefix
	clock   *syncfabric.Clock
	boards  map[string]*fabricBoard
	loadErr error
	// member side (federation_boards.go)
	nextSync time.Time
	seq      uint64 // last envelope sequence sent
	hubSeq   uint64 // last hub sequence accepted this session
	hubSess  string // session the hub sequence belongs to
	offSess  string // session in which the hub said it does not share boards
	syncs    int64
	refusals int64
	// hub side
	memberSeq  map[string]uint64
	memberCall map[string]time.Time
	outSeq     uint64
	// member side: index of the first shared board in the next call's window, so boards past the eighth sync too
	rotate int
}

// boardsFile is the on-disk form.
type boardsFile struct {
	Format int                     `json:"format"`
	Writer string                  `json:"writer"`
	Boards map[string]*fabricBoard `json:"boards"`
}

// boardsOn reports whether boards are switched on (local or shared).
func (g *Gateway) boardsOn() bool {
	return g.Cfg.Fabric.Boards == "local" || g.Cfg.Fabric.Boards == "shared"
}

// boardsShared reports whether GATEWAY_FABRIC_BOARDS=shared.
func (g *Gateway) boardsShared() bool { return g.Cfg.Fabric.Boards == "shared" }

// fabricBoards returns the store, creating it on first use (nil when boards are off).
func (g *Gateway) fabricBoards() *fabricBoardStore {
	if !g.boardsOn() {
		return nil
	}
	g.boardsOnce.Do(func() { g.boards = newFabricBoardStore(g.Cfg.Fabric.BoardsFile) })
	return g.boards
}

// newFabricBoardStore loads file (when set) or starts empty with a fresh writer id.
func newFabricBoardStore(file string) *fabricBoardStore {
	s := &fabricBoardStore{file: file, boards: map[string]*fabricBoard{}, memberSeq: map[string]uint64{},
		memberCall: map[string]time.Time{}}
	if file != "" {
		raw, err := os.ReadFile(file)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			s.loadErr = err
		default:
			s.loadErr = s.decodeFile(raw)
		}
	}
	if s.writer == "" {
		var b [8]byte
		_, _ = rand.Read(b[:]) // SECURITY: CSPRNG, so two replicas never share a writer id by accident
		s.writer = "w-" + hex.EncodeToString(b[:])
	}
	s.clock, _ = syncfabric.NewClock(s.writer, func() int64 { return time.Now().UnixMilli() }, boardClockDrift)
	return s
}

// decodeFile reads the saved boards with every check a remote board gets.
func (s *fabricBoardStore) decodeFile(raw []byte) error {
	var f struct {
		Format int                        `json:"format"`
		Writer string                     `json:"writer"`
		Boards map[string]json.RawMessage `json:"boards"`
	}
	if json.Unmarshal(raw, &f) != nil || f.Format != boardsFileFormat || !strings.HasPrefix(f.Writer, "w-") ||
		len(f.Writer) != 18 || len(f.Boards) > maxFabricBoards {
		return errors.New("boards file is not in the expected format")
	}
	s.writer = f.Writer
	maxWall := time.Now().UnixMilli() + boardClockDrift
	for name, rb := range f.Boards {
		var fb struct {
			Board     json.RawMessage `json:"board"`
			Shared    bool            `json:"shared"`
			Updated   int64           `json:"updated"`
			HubDigest string          `json:"hub_digest"`
			LastSync  int64           `json:"last_sync"`
			Remote    bool            `json:"remote"`
		}
		if !boardNameRe.MatchString(name) || json.Unmarshal(rb, &fb) != nil {
			return errors.New("boards file holds a bad board")
		}
		in, err := syncfabric.DecodeBoard(fb.Board)
		if err != nil {
			return errors.New("boards file holds a bad board")
		}
		b := syncfabric.NewBoard()
		b.MergeChecked(in, maxWall)
		s.boards[name] = &fabricBoard{B: b, Shared: fb.Shared, Updated: fb.Updated, HubDigest: fb.HubDigest,
			LastSync: fb.LastSync, Remote: fb.Remote}
	}
	return nil
}

// saveLocked writes the boards file (no-op without a file). Called with s.mu held.
func (s *fabricBoardStore) saveLocked() error {
	if s.file == "" {
		return nil
	}
	raw, err := json.Marshal(boardsFile{Format: boardsFileFormat, Writer: s.writer, Boards: s.boards})
	if err != nil {
		return err
	}
	return writeFileAtomic(s.file, raw) // SECURITY: 0600 temp file, then rename (CWE-377, CWE-732)
}

// cloneBoard copies b through its canonical encoding (used to undo an edit that broke a cap).
func cloneBoard(b *syncfabric.Board) *syncfabric.Board {
	raw, err := b.Encode()
	if err != nil {
		return syncfabric.NewBoard()
	}
	c, err := syncfabric.DecodeBoard(raw)
	if err != nil {
		return syncfabric.NewBoard()
	}
	return c
}

// boardView is the admin view of one board: live tasks with their fields, as plain strings.
func boardView(name string, fb *fabricBoard) Map {
	return Map{"name": name, "shared": fb.Shared, "updated": fb.Updated, "last_sync": fb.LastSync,
		"remote": fb.Remote, "tasks": fb.B.Snapshot(), "digest": fb.B.Digest()}
}

// handleFabricBoards serves the admin board routes. The caller (adminGuard) has checked the admin key.
func (g *Gateway) handleFabricBoards(w http.ResponseWriter, r *http.Request) *apiErr {
	s := g.fabricBoards()
	if s == nil {
		return newErr(404, "task boards are off on this gateway", "not_found")
	}
	if s.loadErr != nil {
		// SECURITY: fail closed; never start empty over a file that could not be read (it would be overwritten).
		return newErr(503, "the boards file could not be read; fix or move it and restart", "boards_unavailable")
	}
	p := r.URL.Path
	if p == "/v1/admin/fabric/boards" {
		if r.Method != http.MethodGet {
			return newErr(405, "method not allowed", "method_not_allowed")
		}
		s.mu.Lock()
		out := make([]Map, 0, len(s.boards))
		for name, fb := range s.boards {
			out = append(out, Map{"name": name, "shared": fb.Shared, "tasks": len(fb.B.Tasks.Elements()),
				"updated": fb.Updated, "last_sync": fb.LastSync, "remote": fb.Remote})
		}
		st := Map{"mode": g.Cfg.Fabric.Boards, "writer": s.writer, "syncs": s.syncs, "refusals": s.refusals}
		s.mu.Unlock()
		sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) < out[j]["name"].(string) })
		send(w, 200, Map{"boards": out, "status": st}, nil)
		return nil
	}
	name := strings.TrimPrefix(p, "/v1/admin/fabric/boards/")
	if !boardNameRe.MatchString(name) {
		return newErr(404, "not found", "not_found")
	}
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		defer s.mu.Unlock()
		fb := s.boards[name]
		if fb == nil {
			return newErr(404, "no such board", "not_found")
		}
		send(w, 200, boardView(name, fb), nil)
		return nil
	case http.MethodPost:
		b, e := g.readBodyLimit(w, r, maxBoardBody)
		if e != nil {
			return e
		}
		view, e := s.edit(name, b)
		if e != nil {
			return e
		}
		send(w, 200, view, nil)
		return nil
	}
	return newErr(405, "method not allowed", "method_not_allowed")
}

// boardOpFields is the closed request shape of each op (op itself is always allowed).
var boardOpFields = map[string]map[string]bool{
	"add":     {"task": true, "title": true},
	"set":     {"task": true, "field": true, "value": true},
	"claim":   {"task": true, "who": true},
	"remove":  {"task": true},
	"share":   {},
	"unshare": {},
	"delete":  {},
}

// edit applies one admin edit to board name and returns the board view.
//
// Security: unknown ops and unknown or mistyped fields are refused (CWE-20); an edit that would break the encoded
// size cap is undone (CWE-400); "add" is the only op that creates a board, within the board-count cap.
func (s *fabricBoardStore) edit(name string, b Map) (Map, *apiErr) {
	op, _ := b["op"].(string)
	allowed, okOp := boardOpFields[op]
	if !okOp {
		return nil, newErr(400, "op must be add, set, claim, remove, share, unshare or delete", "invalid_request")
	}
	str := map[string]string{}
	for k, v := range b {
		if k == "op" {
			continue
		}
		sv, isStr := v.(string)
		if !allowed[k] || !isStr {
			return nil, newErr(400, "unknown or non-string field: "+safeField(k), "invalid_request")
		}
		str[k] = sv
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fb := s.boards[name]
	created := false
	if fb == nil {
		if op != "add" {
			return nil, newErr(404, "no such board", "not_found")
		}
		if len(s.boards) >= maxFabricBoards {
			return nil, newErr(409, "this gateway already has the most boards it keeps", "too_many_boards")
		}
		fb = &fabricBoard{B: syncfabric.NewBoard()}
		s.boards[name] = fb
		created = true
	}
	before := cloneBoard(fb.B)
	wasShared := fb.Shared
	ok := true
	switch op {
	case "add":
		ts := s.clock.Now()
		ok = fb.B.AddTask(str["task"], s.writer+"@"+stampTag(ts))
		if ok && str["title"] != "" {
			ok = fb.B.Set(str["task"], "title", str["title"], s.clock.Now())
		}
	case "set":
		ok = fb.B.Tasks.Contains(str["task"]) && fb.B.Set(str["task"], str["field"], str["value"], s.clock.Now())
	case "claim":
		ok = fb.B.Tasks.Contains(str["task"]) && boardWhoRe.MatchString(str["who"]) &&
			fb.B.Claim(str["task"], str["who"], s.clock.Now())
	case "remove":
		ok = fb.B.Tasks.Contains(str["task"])
		if ok {
			fb.B.RemoveTask(str["task"])
		}
	case "share":
		fb.Shared = true
	case "unshare":
		fb.Shared, fb.HubDigest = false, ""
	case "delete":
		if fb.Shared {
			return nil, newErr(409, "unshare the board before deleting it (a shared board comes back from the hub)", "board_shared")
		}
		delete(s.boards, name)
		if err := s.saveLocked(); err != nil {
			return nil, newErr(500, "could not save the boards", "save_failed")
		}
		return Map{"name": name, "deleted": true}, nil
	}
	if !ok {
		if created {
			delete(s.boards, name) // a refused first edit leaves no empty board behind
		}
		fb.B = before
		return nil, newErr(400, "the edit was refused: bad task id or field name, a missing task, a cap, or a value over 8 KiB", "invalid_request")
	}
	if _, err := fb.B.Encode(); err != nil {
		fb.B, fb.Shared = before, wasShared
		return nil, newErr(413, "the board would be larger than 256 KiB", "board_too_large")
	}
	fb.Updated = time.Now().Unix()
	if err := s.saveLocked(); err != nil {
		return nil, newErr(500, "could not save the boards", "save_failed")
	}
	return boardView(name, fb), nil
}

// boardWhoRe is the allow-list for an assignee (a node, gateway or person id).
var boardWhoRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

// stampTag renders an HLC reading for an OR-Set tag.
func stampTag(ts syncfabric.Timestamp) string {
	b, _ := json.Marshal([]any{ts.Wall, ts.Logical})
	return string(b)
}
