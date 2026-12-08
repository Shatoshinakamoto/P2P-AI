package main

// mission_test.go — `p2pai mission` against an httptest gateway: start (body fields, acceptance file), list,
// events with --follow until completed, pause/resume/stop, and refusals of malformed ids before any request
// (CWE-22, CWE-74) and of terminal escapes in event text (CWE-150).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testMission = "msn_0123456789abcdef"

func fakeMissions(t *testing.T) (*httptest.Server, *[]string, *map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var paths []string
	var started map[string]any
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1/missions":
			json.NewDecoder(r.Body).Decode(&started)
			w.Write([]byte(`{"object":"mission","id":"` + testMission + `","state":"running"}`))
		case r.URL.Path == "/v1/missions":
			w.Write([]byte(`{"object":"list","data":[{"id":"` + testMission + `","kind":"autopilot","state":"running","goal":"fix \u001b[2Jtests"}]}`))
		case r.URL.Path == "/v1/missions/"+testMission+"/events":
			if r.URL.Query().Get("after") == "0" {
				w.Write([]byte(`{"object":"list","data":[{"seq":1,"at":1700000000,"type":"cycle","text":"ran \u001b[31mtests"}],"chain_ok":true}`))
			} else {
				w.Write([]byte(`{"object":"list","data":[],"chain_ok":true}`))
			}
		case r.URL.Path == "/v1/missions/"+testMission:
			polls++
			w.Write([]byte(`{"id":"` + testMission + `","state":"completed"}`))
		case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/v1/missions/"+testMission+"/"):
			w.Write([]byte(`{"id":"` + testMission + `","state":"paused"}`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"message":"no","code":"not_found"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &paths, &started
}

func TestMissionStartAndFollow(t *testing.T) {
	srv, paths, started := fakeMissions(t)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key}
	acc := filepath.Join(t.TempDir(), "acc.json")
	os.WriteFile(acc, []byte(`[{"id":"t","kind":"tests","framework":"go"}]`), 0o600)
	r := runCLI(t, env, "", "mission", "start", "-p", "proj1", "-m", "m", "--goal", "make tests pass",
		"--acceptance", acc, "--max-cycles", "3", "--follow")
	if r.code != 0 || !strings.HasPrefix(r.out, testMission+"\n") || !strings.Contains(r.out, "\tcycle\tran ") {
		t.Fatalf("start: %+v", r)
	}
	if strings.Contains(r.out, "\x1b") {
		t.Fatal("terminal escape printed")
	}
	s := *started
	if s["kind"] != "autopilot" || s["project_id"] != "proj1" || s["max_cycles"] != float64(3) || s["acceptance"] == nil {
		t.Fatalf("body: %v", s)
	}
	if !strings.Contains(r.err, "completed") {
		t.Fatalf("follow end: %q", r.err)
	}
	if !strings.Contains(strings.Join(*paths, ","), "GET /v1/missions/"+testMission+"/events") {
		t.Fatalf("paths: %v", *paths)
	}
}

func TestMissionCommands(t *testing.T) {
	srv, paths, _ := fakeMissions(t)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key}
	if r := runCLI(t, env, "", "mission", "list"); r.code != 0 || !strings.Contains(r.out, testMission+"\tautopilot\trunning\t") || strings.Contains(r.out, "\x1b") {
		t.Fatalf("list: %+v", r)
	}
	for _, sub := range []string{"pause", "resume", "stop"} {
		if r := runCLI(t, env, "", "mission", sub, testMission); r.code != 0 || r.out != testMission+"\tpaused\n" {
			t.Fatalf("%s: %+v", sub, r)
		}
	}
	n := len(*paths)
	// SECURITY: a malformed id is refused before any request (path injection, CWE-74).
	for _, bad := range []string{"../admin", "msn_XYZ", "msn_0123456789abcdef/../../x", ""} {
		if r := runCLI(t, env, "", "mission", "get", bad); r.code != 2 {
			t.Fatalf("bad id %q: %+v", bad, r)
		}
	}
	if len(*paths) != n {
		t.Fatalf("a bad id reached the gateway: %v", (*paths)[n:])
	}
	if r := runCLI(t, env, "", "mission", "start", "-p", "p", "-m", "m", "--goal", "x", "--kind", "improve", "--acceptance", "a.json"); r.code != 2 {
		t.Fatalf("acceptance on improve: %+v", r)
	}
	if r := runCLI(t, env, "", "mission", "start", "-p", "p", "-m", "m", "--goal", "x", "--max-cycles", "-1"); r.code != 2 {
		t.Fatalf("negative: %+v", r)
	}
}
