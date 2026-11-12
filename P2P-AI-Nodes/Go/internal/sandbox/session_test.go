//go:build linux

package sandbox

// session_test.go -- tests for process sessions (session.go) and their socket routes.
//
// Security coverage: a session refuses steps, collect, out-of-range timers and is off when the
// operator says so; it holds the runner (no job or second session beside it); every operation
// needs its own gateway signature (replay, foreign key, wrong type refused); argv is validated
// like a job step (NUL refused, no shell); process count, read, write and wait sizes are bounded;
// a process that ignores its input cannot hold a write; idle, wall and cancel close the session,
// kill its processes, delete its workspace and run the integrity check.

import (
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

func TestParseSession(t *testing.T) {
	lim := DefaultLimits()
	ok := map[string]any{"session_id": "ses-1", "wall_s": 120.0, "idle_s": 60.0, "env": map[string]any{"A": "b"},
		"files": []any{file(t, "run.sh", []byte("echo hi\n"))}}
	j, err := ParseSession(ok, lim)
	if err != nil || j.JobID != "ses-1" || j.WallS != 120 || j.IdleS != 60 || len(j.Files) != 1 || len(j.Steps) != 0 {
		t.Fatalf("valid session: %v %+v", err, j)
	}
	if j, _ := ParseSession(map[string]any{"session_id": "ses-2"}, lim); j == nil || j.WallS != 600 || j.IdleS != sessionIdleDefaultS {
		t.Fatalf("defaults: %+v", j)
	}
	bad := []map[string]any{
		{"job_id": "ses-1"},                   // a job id is not a session id
		{"session_id": "../x"},                // CWE-22 shaped id
		{"session_id": "s", "wall_s": 1801.0}, // above MaxSessionS
		{"session_id": "s", "idle_s": 5.0},    // below the idle floor
		{"session_id": "s", "idle_s": 601.0},  // above the idle ceiling
		{"session_id": "s", "steps": steps([]string{"true"})},
		{"session_id": "s", "collect": []any{"o"}},
		{"session_id": "s", "env": map[string]any{"LD_PRELOAD": "/x.so"}}, // CWE-427
	}
	for i, b := range bad {
		if _, err := ParseSession(b, lim); err == nil {
			t.Fatalf("bad session %d accepted: %v", i, b)
		}
	}
	// SECURITY: sessions off on this runner (P2P_SANDBOX_MAX_SESSION_S=0): refused, fail closed.
	off := lim
	off.MaxSessionS = 0
	if _, err := ParseSession(map[string]any{"session_id": "s"}, off); err == nil {
		t.Fatal("session accepted with sessions off")
	}
	// A job still needs steps.
	if _, err := ParseJob(map[string]any{"job_id": "j"}, lim); err == nil {
		t.Fatal("job without steps accepted")
	}
}

func TestRingKeepsNewestOutput(t *testing.T) {
	r := newRing(8)
	_, _ = r.Write([]byte("abcdef"))
	data, from, next, dropped, total, _ := r.read(0, 100)
	if string(data) != "abcdef" || from != 0 || next != 6 || dropped != 0 || total != 6 {
		t.Fatalf("first read: %q %d %d %d %d", data, from, next, dropped, total)
	}
	_, _ = r.Write([]byte("ghijklmnop")) // 16 written, ring keeps 8
	data, from, next, dropped, _, _ = r.read(2, 100)
	if string(data) != "ijklmnop" || from != 8 || next != 16 || dropped != 6 {
		t.Fatalf("after wrap: %q from %d next %d dropped %d", data, from, next, dropped)
	}
	// Past the end reads nothing from the end; a small max_bytes moves forward.
	if data, from, _, _, _, _ = r.read(99, 4); len(data) != 0 || from != 16 {
		t.Fatalf("past end: %q %d", data, from)
	}
	if data, _, next, _, _, _ = r.read(8, 3); string(data) != "ijk" || next != 11 {
		t.Fatalf("small read: %q %d", data, next)
	}
	// Many small writes stay bounded (compaction) and keep the newest bytes.
	for i := 0; i < 1000; i++ {
		_, _ = r.Write([]byte("xy"))
	}
	if len(r.buf) > 16 {
		t.Fatalf("ring grew to %d bytes", len(r.buf))
	}
	// A read never ends inside a UTF-8 sequence, and always moves at least one byte.
	u := newRing(64)
	_, _ = u.Write([]byte("aé€z"))
	if data, _, next, _, _, _ = u.read(0, 2); string(data) != "a" || next != 1 {
		t.Fatalf("utf8 cut: %q %d", data, next)
	}
	if data, _, _, _, _, _ = u.read(1, 1); len(data) != 1 {
		t.Fatalf("one-byte read made no progress: %q", data)
	}
}

// sessionEnv signs a session command for the test gateway.
func sessionCmd(g *gw, cid, typ string, body map[string]any) *node.Envelope {
	return g.envelope(map[string]any{"command_id": cid, "type": typ, typ: body}, g.id)
}

func TestServerSession(t *testing.T) {
	g := newGW()
	r := newRunner(t)
	srv := &Server{Runner: r, Verifier: node.NewEnvelopeVerifier(g.id, g.pub), Network: "none"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	openURL, opURL := ts.URL+"/v1/sandbox/session/open", ts.URL+"/v1/sandbox/session/op"
	n := 0
	op := func(sid, o string, extra map[string]any) (int, map[string]any) {
		t.Helper()
		n++
		body := map[string]any{"session_id": sid, "op": o}
		for k, v := range extra {
			body[k] = v
		}
		return postTo(t, opURL, sessionCmd(g, "op"+strings.Repeat("x", n%3)+time.Now().Format("150405.000000"), "session_op", body))
	}
	result := func(st int, m map[string]any) map[string]any {
		t.Helper()
		if st != 200 || m["ok"] != true {
			t.Fatalf("op failed: %d %v", st, m)
		}
		return m["result"].(map[string]any)
	}
	code := func(m map[string]any) string {
		e, _ := m["error"].(map[string]any)
		c, _ := e["code"].(string)
		return c
	}

	if f := srv.Info()["features"].([]string); f[len(f)-1] != SessionFeature {
		t.Fatalf("features: %v", f)
	}
	st, m := postTo(t, openURL, sessionCmd(g, "o1", "session_open", map[string]any{"session_id": "ses-api",
		"files": []any{file(t, "greet.sh", []byte("#!/bin/sh\necho hello-from-file\n"))}}))
	if st != 200 || m["session"].(map[string]any)["session_id"] != "ses-api" {
		t.Fatalf("open: %d %v", st, m)
	}
	// SECURITY: the session holds the runner: no second session and no job beside it.
	if st, _ := postTo(t, openURL, sessionCmd(g, "o2", "session_open", map[string]any{"session_id": "ses-two"})); st != 429 {
		t.Fatalf("second session: %d", st)
	}
	if st, _ := post(t, ts.URL, sessionCmd(g, "j1", "run_job", map[string]any{"job_id": "run-x", "steps": steps([]string{"true"})})); st != 429 {
		t.Fatalf("job beside a session: %d", st)
	}

	// An interactive process: write a line, read it back, close its input, it ends.
	p1 := result(op("ses-api", "start", map[string]any{"argv": []any{"cat"}}))["proc"].(map[string]any)
	if p1["proc_id"] != "p1" || p1["state"] != "running" || p1["stdin_open"] != true {
		t.Fatalf("start: %v", p1)
	}
	if w := result(op("ses-api", "write", map[string]any{"proc_id": "p1", "data": "hello\n"})); w["written"] != 6.0 {
		t.Fatalf("write: %v", w)
	}
	rd := result(op("ses-api", "read", map[string]any{"proc_id": "p1", "wait_ms": 3000.0}))
	if rd["data"] != "hello\n" || rd["next_offset"] != 6.0 || rd["eof"] != false {
		t.Fatalf("read: %v", rd)
	}
	result(op("ses-api", "write", map[string]any{"proc_id": "p1", "close_stdin": true}))
	deadline := time.Now().Add(5 * time.Second)
	for {
		rd = result(op("ses-api", "read", map[string]any{"proc_id": "p1", "offset": 6.0, "wait_ms": 500.0}))
		if rd["eof"] == true || time.Now().After(deadline) {
			break
		}
	}
	if p := rd["proc"].(map[string]any); rd["eof"] != true || p["state"] != "exited" || p["exit_code"] != 0.0 {
		t.Fatalf("after close_stdin: %v", rd)
	}
	// SECURITY: the workspace file runs as a script by its path, never through a shell string.
	result(op("ses-api", "start", map[string]any{"argv": []any{"sh", "greet.sh"}}))
	rd = result(op("ses-api", "read", map[string]any{"proc_id": "p2", "wait_ms": 3000.0}))
	if !strings.Contains(rd["data"].(string), "hello-from-file") {
		t.Fatalf("script output: %v", rd)
	}

	// A long-running process (a server stand-in), then stop: TERM ends it within the grace.
	result(op("ses-api", "start", map[string]any{"argv": []any{"sh", "-c", "echo ready; exec sleep 60"}}))
	rd = result(op("ses-api", "read", map[string]any{"proc_id": "p3", "wait_ms": 3000.0}))
	if rd["data"] != "ready\n" {
		t.Fatalf("server read: %v", rd)
	}
	began := time.Now()
	sp := result(op("ses-api", "stop", map[string]any{"proc_id": "p3"}))["proc"].(map[string]any)
	if sp["state"] != "stopped" || sp["signal"] != "terminated" || time.Since(began) > 3*time.Second {
		t.Fatalf("stop: %v after %v", sp, time.Since(began))
	}
	// A process that ignores TERM is killed after the grace period.
	result(op("ses-api", "start", map[string]any{"argv": []any{"sh", "-c", "trap '' TERM; echo up; while :; do sleep 1; done"}}))
	result(op("ses-api", "read", map[string]any{"proc_id": "p4", "wait_ms": 3000.0}))
	sp = result(op("ses-api", "stop", map[string]any{"proc_id": "p4"}))["proc"].(map[string]any)
	if sp["state"] != "stopped" || sp["signal"] != "killed" {
		t.Fatalf("stop of a TERM-ignoring process: %v", sp)
	}

	// SECURITY: at most three running processes (CWE-400).
	for i := 0; i < sessionMaxRunning; i++ {
		result(op("ses-api", "start", map[string]any{"argv": []any{"sleep", "60"}}))
	}
	if st, m := op("ses-api", "start", map[string]any{"argv": []any{"sleep", "60"}}); st != 429 || code(m) != "resource_exhausted" {
		t.Fatalf("fourth running process: %d %v", st, m)
	}
	// A process that does not read its input: a write times out instead of holding the runner.
	big := strings.Repeat("z", sessionWriteMax)
	full := false
	for i := 0; i < 40 && !full; i++ {
		w := result(op("ses-api", "write", map[string]any{"proc_id": "p5", "data": big}))
		full = w["stdin_full"] == true
	}
	if !full {
		t.Fatal("a process that never reads its input did not report stdin_full")
	}
	list := result(op("ses-api", "list", nil))
	if procs := list["procs"].([]any); len(procs) != 7 {
		t.Fatalf("list: %v", list)
	}

	// Hostile or malformed operations (one sleeper stopped first, so a start reaches its checks).
	result(op("ses-api", "stop", map[string]any{"proc_id": "p7"}))
	cases := []struct {
		o     string
		extra map[string]any
		st    int
		code  string
	}{
		{"start", map[string]any{"argv": []any{"echo", "a\x00b"}}, 400, "invalid_argument"},     // CWE-158
		{"start", map[string]any{"argv": []any{"ls"}, "cwd": "../.."}, 400, "invalid_argument"}, // CWE-22
		{"start", map[string]any{"argv": []any{"no-such-binary-xyz"}}, 400, "failed_precondition"},
		{"write", map[string]any{"proc_id": "p5", "data": big + "!"}, 400, "invalid_argument"},
		{"write", map[string]any{"proc_id": "p5", "data": 5.0}, 400, "invalid_argument"},
		{"write", map[string]any{"proc_id": "p1", "data": "x"}, 409, "failed_precondition"}, // input closed
		{"read", map[string]any{"proc_id": "p1", "max_bytes": 1e6}, 400, "invalid_argument"},
		{"read", map[string]any{"proc_id": "p1", "wait_ms": 60000.0}, 400, "invalid_argument"},
		{"read", map[string]any{"proc_id": "p99"}, 404, "not_found"},
		{"format_disk", nil, 400, "invalid_argument"},
	}
	for _, c := range cases {
		if st, m := op("ses-api", c.o, c.extra); st != c.st || code(m) != c.code {
			t.Fatalf("%s %v: %d %v, want %d %s", c.o, c.extra, st, m, c.st, c.code)
		}
	}
	if st, m := op("ses-other", "list", nil); st != 404 || code(m) != "not_found" {
		t.Fatalf("unknown session: %d %v", st, m)
	}
	// SECURITY: every operation needs its own gateway signature (CWE-345, CWE-294).
	env := sessionCmd(g, "rep", "session_op", map[string]any{"session_id": "ses-api", "op": "list"})
	if st, _ := postTo(t, opURL, env); st != 200 {
		t.Fatalf("signed list: %d", st)
	}
	if st, m := postTo(t, opURL, env); st != 403 || code(m) != "replay" {
		t.Fatalf("replayed op: %d %v", st, m)
	}
	other := newGW()
	if st, _ := postTo(t, opURL, sessionCmd(other, "f", "session_op", map[string]any{"session_id": "ses-api", "op": "close"})); st != 403 {
		t.Fatalf("foreign key op: %d", st)
	}
	if st, _ := postTo(t, opURL, sessionCmd(g, "t", "session_open", map[string]any{"session_id": "ses-api"})); st != 400 {
		t.Fatalf("session_open on /op: %d", st)
	}

	// Close: every process ends, the workspace is gone, the runner is free again.
	cl := result(op("ses-api", "close", nil))
	for _, x := range cl["procs"].([]any) {
		if p := x.(map[string]any); p["state"] == "running" {
			t.Fatalf("process still running after close: %v", p)
		}
	}
	if ents, _ := os.ReadDir(r.WorkRoot); len(ents) != 0 {
		t.Fatalf("workspace left after close: %v", ents)
	}
	if st, m := op("ses-api", "list", nil); st != 404 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "closed") {
		t.Fatalf("op after close: %d %v", st, m)
	}
	if st, m := post(t, ts.URL, sessionCmd(g, "j2", "run_job", map[string]any{"job_id": "run-y", "steps": steps([]string{"true"})})); st != 200 {
		t.Fatalf("job after the session: %d %v", st, m)
	}
}

// TestSessionTimersAndCancel checks idle, wall, cancel and early cancel close a session, run the
// integrity check and free the runner; and that a process past its timeout_s is killed.
func TestSessionTimersAndCancel(t *testing.T) {
	r := newRunner(t)
	var checks atomic.Int32 // the check runs on the session's own goroutine
	open := func(id string, wall, idle int) *Session {
		t.Helper()
		if !r.TryAcquire() {
			t.Fatal("runner busy")
		}
		s, err := r.OpenSession(&Job{JobID: id, WallS: wall, IdleS: idle, Env: map[string]string{}}, func() { checks.Add(1) })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	waitEnded := func(id, want string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if s, reason := r.Session(id); s == nil && reason != "" {
				if reason != want {
					t.Fatalf("%s ended by %s, want %s", id, reason, want)
				}
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("%s did not end", id)
	}
	s := open("ses-idle", 60, 1)
	if _, err := s.Op("start", map[string]any{"argv": []any{"sleep", "60"}}); err != nil {
		t.Fatal(err)
	}
	waitEnded("ses-idle", "idle")
	if s.final[0].State != "stopped" {
		t.Fatalf("process at idle close: %+v", s.final[0])
	}
	open("ses-wall", 1, 60)
	waitEnded("ses-wall", "wall")
	s = open("ses-cancel", 60, 60)
	if !r.Cancel("ses-cancel") {
		t.Fatal("cancel did not find the session")
	}
	waitEnded("ses-cancel", "cancelled")
	if c := checks.Load(); c != 3 {
		t.Fatalf("integrity check ran %d times, want 3", c)
	}
	// A cancel that overtakes its session_open: the session never opens.
	r.Cancel("ses-early")
	if !r.TryAcquire() {
		t.Fatal("runner busy")
	}
	if _, err := r.OpenSession(&Job{JobID: "ses-early", WallS: 60, IdleS: 60, Env: map[string]string{}}, nil); err != errSessionCancelled {
		t.Fatalf("early cancel: %v", err)
	}
	r.Release()
	// timeout_s kills a process that runs too long.
	s = open("ses-timeout", 60, 60)
	if _, err := s.Op("start", map[string]any{"argv": []any{"sleep", "60"}, "timeout_s": 1.0}); err != nil {
		t.Fatal(err)
	}
	res, err := s.Op("read", map[string]any{"proc_id": "p1", "wait_ms": 5000.0})
	if err != nil || res["proc"].(ProcInfo).State != "timed_out" {
		t.Fatalf("timed out process: %v %v", err, res)
	}
	s.Close()
	if s2, _ := r.Session("ses-timeout"); s2 != nil || !r.TryAcquire() {
		t.Fatal("runner not free after close")
	}
	r.Release()
}

func TestServerSessionAfterCheckStops(t *testing.T) {
	g := newGW()
	stopped := make(chan error, 1)
	srv := &Server{Runner: newRunner(t), Verifier: node.NewEnvelopeVerifier(g.id, g.pub),
		AfterJob: func() error { return os.ErrInvalid }, Fatal: func(err error) { stopped <- err }}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	if st, m := postTo(t, ts.URL+"/v1/sandbox/session/open", sessionCmd(g, "o", "session_open", map[string]any{"session_id": "ses-t"})); st != 200 {
		t.Fatalf("open: %d %v", st, m)
	}
	if st, m := postTo(t, ts.URL+"/v1/sandbox/session/op", sessionCmd(g, "c", "session_op", map[string]any{"session_id": "ses-t", "op": "close"})); st != 200 {
		t.Fatalf("close: %d %v", st, m)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Fatal was not called after a failed check at session close")
	}
}
