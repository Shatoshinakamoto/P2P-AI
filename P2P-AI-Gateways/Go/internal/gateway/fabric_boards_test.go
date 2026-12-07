package gateway

// fabric_boards_test.go — NR-11 step 2: task boards on a gateway (fabric_boards.go) and shared boards over the
// federation link (federation_boards.go). Covers: off by default, admin-only, closed edit shapes, persistence and a
// corrupt file failing closed; two trusted members converging through the hub, a claim race resolving the same way
// everywhere, unshared and public-member boards staying out, and forged or replayed envelopes refused.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/syncfabric"
)

func boardsLocal(c *Config)  { c.Fabric.Boards = "local" }
func boardsShared(c *Config) { c.Fabric.Boards = "shared" }

const boardsPath = "/v1/admin/fabric/boards"

func TestBoardsOffByDefaultAndAdminOnly(t *testing.T) {
	off := setup(t, nil)
	if r := off.call("GET", boardsPath, adminKey, nil); r.status != 404 {
		t.Fatalf("off: %d %s", r.status, r.text)
	}
	e := setup(t, boardsLocal)
	if r := e.call("GET", boardsPath, e.userKey(-1), nil); r.status != 403 {
		t.Fatalf("user key: %d", r.status)
	}
	if r := e.call("GET", boardsPath, "", nil); r.status != 401 {
		t.Fatalf("no key: %d", r.status)
	}
}

func TestBoardsLocalEditsAndShapes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "boards.json")
	e := setup(t, func(c *Config) { boardsLocal(c); c.Fabric.BoardsFile = file })
	post := func(body Map) resp { return e.call("POST", boardsPath+"/roadmap", adminKey, body) }
	if r := post(Map{"op": "set", "task": "t1", "field": "status", "value": "x"}); r.status != 404 {
		t.Fatalf("set on a missing board: %d", r.status)
	}
	if r := post(Map{"op": "add", "task": "t1", "title": "Write the <b>spec</b>"}); r.status != 200 {
		t.Fatalf("add: %d %s", r.status, r.text)
	}
	for _, body := range []Map{
		{"op": "set", "task": "t1", "field": "status", "value": "doing"},
		{"op": "claim", "task": "t1", "who": "orch-a"},
		{"op": "add", "task": "t2"},
		{"op": "remove", "task": "t2"},
	} {
		if r := post(body); r.status != 200 {
			t.Fatalf("%v: %d %s", body, r.status, r.text)
		}
	}
	for name, body := range map[string]Map{
		"unknown op":       {"op": "drop"},
		"unknown field":    {"op": "add", "task": "t3", "owner": "x"},
		"non-string":       {"op": "set", "task": "t1", "field": "status", "value": 3},
		"bad task id":      {"op": "add", "task": "../t"},
		"bad field name":   {"op": "set", "task": "t1", "field": "a b", "value": "x"},
		"missing task":     {"op": "set", "task": "nope", "field": "status", "value": "x"},
		"bad assignee":     {"op": "claim", "task": "t1", "who": "a\nb"},
		"value over 8 KiB": {"op": "set", "task": "t1", "field": "notes", "value": strings.Repeat("a", 8193)},
	} {
		if r := post(body); r.status != 400 {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
	if r := e.call("POST", boardsPath+"/Bad%20Name", adminKey, Map{"op": "add", "task": "t"}); r.status != 404 {
		t.Fatalf("bad board name: %d", r.status)
	}
	r := e.call("GET", boardsPath+"/roadmap", adminKey, nil)
	tasks, _ := r.json["tasks"].([]any)
	if r.status != 200 || len(tasks) != 1 {
		t.Fatalf("view: %d %s", r.status, r.text)
	}
	row := tasks[0].(Map)
	// SECURITY: board text comes back as a plain string, never interpreted (CWE-79 is the caller's to encode).
	if row["id"] != "t1" || row["title"] != "Write the <b>spec</b>" || row["status"] != "doing" || row["assignee"] != "orch-a" {
		t.Fatalf("row: %v", row)
	}
	if r := post(Map{"op": "delete"}); r.status != 200 {
		t.Fatalf("delete: %d", r.status)
	}
	post(Map{"op": "add", "task": "kept"})

	// Persistence: a new store reads the file back with the same writer id and board.
	// SECURITY: owner-only mode (CWE-732); POSIX modes do not apply on Windows (Go reports 0666 there).
	if st, err := os.Stat(file); err != nil || (!isWindows() && st.Mode().Perm() != 0o600) {
		t.Fatalf("boards file: %v %v", st, err)
	}
	s2 := newFabricBoardStore(file)
	if s2.loadErr != nil || s2.writer != e.gw.fabricBoards().writer || s2.boards["roadmap"] == nil ||
		!s2.boards["roadmap"].B.Tasks.Contains("kept") {
		t.Fatalf("reload: %v", s2.loadErr)
	}
	// A corrupt file fails closed: the routes answer 503 and the file is left alone.
	if err := os.WriteFile(file, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := setup(t, func(c *Config) { boardsLocal(c); c.Fabric.BoardsFile = file })
	if r := bad.call("GET", boardsPath, adminKey, nil); r.status != 503 {
		t.Fatalf("corrupt file: %d", r.status)
	}
	if raw, _ := os.ReadFile(file); string(raw) != "{not json" {
		t.Fatal("a corrupt boards file was overwritten")
	}
}

// boardsMember is a member gateway with boards shared, connected and approved at lvl.
func boardsMember(t *testing.T, he *hubEnv, label, lvl string) *memberGW {
	t.Helper()
	mg := he.realMemberWith(t, he.token(t, label), boardsShared)
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("%s connect: %v", label, err)
	}
	beatMember(t, mg)
	he.approve(t, mg.m.memberID, lvl)
	return mg
}

// syncNow lifts both rate gates and runs one heartbeat (which runs syncBoards).
func syncNow(t *testing.T, he *hubEnv, mg *memberGW) {
	t.Helper()
	ms := mg.gw.fabricBoards()
	ms.mu.Lock()
	ms.nextSync = time.Time{}
	ms.mu.Unlock()
	if hs := he.gw.fabricBoards(); hs != nil { // nil when the hub keeps boards off
		hs.mu.Lock()
		delete(hs.memberCall, mg.m.memberID)
		hs.mu.Unlock()
	}
	beatMember(t, mg)
}

func boardRows(t *testing.T, e *env, name string) map[string]Map {
	t.Helper()
	r := e.call("GET", boardsPath+"/"+name, adminKey, nil)
	if r.status != 200 {
		t.Fatalf("view %s: %d %s", name, r.status, r.text)
	}
	out := map[string]Map{}
	for _, x := range r.json["tasks"].([]any) {
		row := x.(Map)
		out[row["id"].(string)] = row
	}
	return out
}

func TestSharedBoardsConvergeThroughTheHub(t *testing.T) {
	he := newHubEnv(t, boardsShared)
	a := boardsMember(t, he, "orch-a", "trusted")
	b := boardsMember(t, he, "orch-b", "trusted")
	edit := func(mg *memberGW, body Map) {
		t.Helper()
		if r := mg.call("POST", boardsPath+"/roadmap", adminKey, body); r.status != 200 {
			t.Fatalf("%v: %d %s", body, r.status, r.text)
		}
	}
	edit(a, Map{"op": "add", "task": "spec", "title": "Write the spec"})
	edit(a, Map{"op": "add", "task": "private-note"})
	edit(b, Map{"op": "add", "task": "tests", "title": "Add tests"})
	// Nothing travels before an admin shares the board (NIST AC-4).
	syncNow(t, he, a)
	if he.gw.fabricBoards().boards["roadmap"] != nil {
		t.Fatal("an unshared board reached the hub")
	}
	edit(a, Map{"op": "share"})
	edit(b, Map{"op": "share"})
	syncNow(t, he, a) // hub learns a's board
	syncNow(t, he, b) // b gets a's tasks, hub gets b's
	syncNow(t, he, a) // a gets b's tasks
	ra, rb := boardRows(t, a.env, "roadmap"), boardRows(t, b.env, "roadmap")
	for _, rows := range []map[string]Map{ra, rb} {
		if rows["spec"]["title"] != "Write the spec" || rows["tests"]["title"] != "Add tests" || rows["private-note"] == nil {
			t.Fatalf("not converged: a=%v b=%v", ra, rb)
		}
	}
	// Claim race: both claim "spec" offline; after one round each, both agree on the same winner.
	edit(a, Map{"op": "claim", "task": "spec", "who": "orch-a"})
	edit(b, Map{"op": "claim", "task": "spec", "who": "orch-b"})
	for i := 0; i < 2; i++ {
		syncNow(t, he, a)
		syncNow(t, he, b)
	}
	wa, wb := boardRows(t, a.env, "roadmap")["spec"]["assignee"], boardRows(t, b.env, "roadmap")["spec"]["assignee"]
	if wa != wb || (wa != "orch-a" && wa != "orch-b") {
		t.Fatalf("claim race: a sees %v, b sees %v", wa, wb)
	}
	da := a.gw.fabricBoards().boards["roadmap"].B.Digest()
	if da != b.gw.fabricBoards().boards["roadmap"].B.Digest() || da != he.gw.fabricBoards().boards["roadmap"].B.Digest() {
		t.Fatal("replicas differ after the race settled")
	}
	// A quiet round sends digests only (no envelope) once everyone agrees.
	ms := a.gw.fabricBoards()
	seqBefore := ms.seq
	syncNow(t, he, a)
	if ms.seq != seqBefore {
		t.Fatal("an unchanged board was sent again")
	}
}

func TestSharedBoardsRefusals(t *testing.T) {
	he := newHubEnv(t, boardsShared)
	pub := boardsMember(t, he, "public-gw", "public")
	if r := pub.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "add", "task": "x"}); r.status != 200 {
		t.Fatal(r.text)
	}
	pub.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "share"})
	syncNow(t, he, pub)
	if he.gw.fabricBoards().boards["roadmap"] != nil {
		t.Fatal("a public member's board reached the hub")
	}
	// The hub's own unshared board of the same name is neither sent nor changed.
	he.call("POST", boardsPath+"/secret", adminKey, Map{"op": "add", "task": "hub-only"})
	a := boardsMember(t, he, "orch-a", "trusted")
	a.call("POST", boardsPath+"/secret", adminKey, Map{"op": "add", "task": "from-a"})
	a.call("POST", boardsPath+"/secret", adminKey, Map{"op": "share"})
	syncNow(t, he, a)
	hb := he.gw.fabricBoards().boards["secret"].B
	if hb.Tasks.Contains("from-a") || boardRows(t, a.env, "secret")["hub-only"] != nil {
		t.Fatal("the hub's unshared board was changed or sent")
	}

	// Raw protocol: a forged writer, a wrong key and a replayed sequence are refused.
	hs := he.gw.fabricBoards()
	mid := a.m.memberID
	a.m.mu.Lock()
	tok := a.m.session
	a.m.mu.Unlock()
	board := syncfabric.NewBoard()
	board.AddTask("forged", "x@1")
	callHub := func(env *boardEnvWire) Map {
		t.Helper()
		hs.mu.Lock()
		delete(hs.memberCall, mid)
		hs.mu.Unlock()
		st, data, err := a.m.call(context.Background(), "/v1/member/boards", tok,
			Map{"boards": []boardItemWire{{Name: "open", Envelope: env}}}, fedBoardsMaxBody)
		if err != nil || st != 200 {
			t.Fatalf("raw call: %d %v %s", st, err, data)
		}
		return nil
	}
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	wrongKey, _ := sealBoard(board, "open", mid, nextSeq(0)+1000, otherPriv)
	callHub(wrongKey)
	otherWriter, _ := sealBoard(board, "open", "0123456789abcdef0123456789abcdef01234567", nextSeq(0)+2000, a.m.priv)
	callHub(otherWriter)
	wrongTopic, _ := sealBoard(board, "other", mid, nextSeq(0)+3000, a.m.priv)
	callHub(wrongTopic)
	if hs.boards["open"] != nil {
		t.Fatal("a forged board reached the hub")
	}
	good, _ := sealBoard(board, "open", mid, nextSeq(0)+4000, a.m.priv)
	callHub(good)
	if hs.boards["open"] == nil || !hs.boards["open"].B.Tasks.Contains("forged") {
		t.Fatal("a valid raw board was refused")
	}
	// Replay of an older (lower) sequence with new content is refused.
	board.AddTask("replayed", "x@2")
	old, _ := sealBoard(board, "open", mid, nextSeq(0)+10, a.m.priv)
	callHub(old)
	if hs.boards["open"].B.Tasks.Contains("replayed") {
		t.Fatal("a replayed sequence was accepted")
	}
	// The gate: a second call within 5 s is refused with 429.
	hs.mu.Lock()
	delete(hs.memberCall, mid)
	hs.mu.Unlock()
	st, _, _ := a.m.call(context.Background(), "/v1/member/boards", tok, Map{"boards": []any{}}, fedBoardsMaxBody)
	st2, _, _ := a.m.call(context.Background(), "/v1/member/boards", tok, Map{"boards": []any{}}, fedBoardsMaxBody)
	if st != 200 || st2 != 429 {
		t.Fatalf("rate gate: %d then %d", st, st2)
	}
}

func TestSharedBoardsOffOnEitherSide(t *testing.T) {
	he := newHubEnv(t, nil) // hub without boards: no feature, member never calls
	a := boardsMember(t, he, "orch-a", "trusted")
	a.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "add", "task": "x"})
	a.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "share"})
	syncNow(t, he, a)
	if a.m.hubBoards || a.gw.fabricBoards().syncs != 0 {
		t.Fatal("member synced with a hub that does not share boards")
	}
	he2 := newHubEnv(t, boardsShared)
	local := he2.realMemberWith(t, he2.token(t, "local"), boardsLocal) // member keeps boards local
	if err := local.m.connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	local.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "add", "task": "x"})
	local.call("POST", boardsPath+"/roadmap", adminKey, Map{"op": "share"})
	beatMember(t, local)
	if he2.gw.fabricBoards().boards["roadmap"] != nil {
		t.Fatal("a member in local mode sent a board")
	}
}

// TestSharedBoardsPastTheEighthSync: a member with more shared boards than one call carries (8) rotates the window,
// so every board reaches the hub within ceil(n/8) calls (fixes the old "first 8 by name only" limit).
func TestSharedBoardsPastTheEighthSync(t *testing.T) {
	he := newHubEnv(t, boardsShared)
	a := boardsMember(t, he, "orch-a", "trusted")
	const n = 19
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("b%02d", i)
		for _, body := range []Map{{"op": "add", "task": "t1"}, {"op": "share"}} {
			if r := a.call("POST", boardsPath+"/"+name, adminKey, body); r.status != 200 {
				t.Fatalf("%s %v: %d %s", name, body, r.status, r.text)
			}
		}
	}
	for i := 0; i < (n+maxBoardsPerCall-1)/maxBoardsPerCall; i++ {
		syncNow(t, he, a)
	}
	hs := he.gw.fabricBoards()
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("b%02d", i)
		if hs.boards[name] == nil {
			t.Fatalf("board %s never reached the hub after %d calls", name, (n+maxBoardsPerCall-1)/maxBoardsPerCall)
		}
	}
}
