//go:build !windows

package node

// sandbox_session_test.go -- tests for forwarding process-session commands (sandbox_session.go).
//
// Security coverage: refused without a sandbox (deny by default); the node's mode and origin rule
// apply before anything reaches the runner, except close and stop, which end work in every mode;
// the runner receives the gateway's signed bytes unchanged; runner refusals keep only known codes
// and short texts; a session over a project copy is refused when workspace sync is off.

import (
	"net/http"
	"strings"
	"testing"
)

func sessionOpen(id, origin string) map[string]any {
	return cmd(id, "session_open", map[string]any{"session_id": "ses-1", "origin": origin, "wall_s": 600})
}

func sessionOp(id, op, origin string) map[string]any {
	return cmd(id, "session_op", map[string]any{"session_id": "ses-1", "op": op, "origin": origin, "proc_id": "p1"})
}

func TestSessionForwardsSignedEnvelopesAndRelaysAnswers(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	cycle(t, n)
	// The gateway learns this node forwards sessions.
	nf, _ := sub(gw.Caps, "sandbox")["node_features"].([]any)
	found := false
	for _, x := range nf {
		found = found || x == sessionsFeature
	}
	if !found {
		t.Fatalf("node_features = %v", nf)
	}
	open := gw.Envelope(sessionOpen("so1", ""), EnvOpts{})
	read := gw.Envelope(sessionOp("so2", "read", ""), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, open, read)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("so1") != nil && gw.Result("so2") != nil })
	if r := gw.Result("so1"); r["ok"] != true || str(sub(sub(r, "result"), "session"), "session_id") != "ses-1" {
		t.Fatalf("open result = %v", r)
	}
	if r := gw.Result("so2"); r["ok"] != true || str(sub(r, "result"), "data") != "hello\n" {
		t.Fatalf("read result = %v", r)
	}
	// SECURITY: the runner sees exactly the gateway's signed bytes, on the matching route.
	f.mu.Lock()
	got := append([]map[string]any{}, f.sessions...)
	f.mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("runner got %d session requests", len(got))
	}
	byPath := map[string]map[string]any{}
	for _, b := range got {
		byPath[str(b, "_path")] = sub(b, "envelope")
	}
	if str(byPath["/v1/sandbox/session/open"], "payload_b64") != open.PayloadB64 ||
		str(byPath["/v1/sandbox/session/op"], "signature_hex") != read.SignatureHex {
		t.Fatalf("forwarded envelopes = %v", byPath)
	}
}

func TestSessionPolicyBeforeForwarding(t *testing.T) {
	// No sandbox: both commands refused (deny by default).
	gw, _, n := setup(t)
	gw.Send(sessionOpen("sn1", ""), EnvOpts{})
	gw.Send(sessionOp("sn2", "close", ""), EnvOpts{})
	cycle(t, n)
	for _, id := range []string{"sn1", "sn2"} {
		if r := gw.Result(id); r["ok"] != false || errMsg(r) != "sandbox_disabled" {
			t.Fatalf("%s without a sandbox = %v", id, r)
		}
	}

	// ADMIN_ONLY: public work refused before the runner; close and stop still pass.
	gw, _, n = setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	n.Cfg.Mode = "ADMIN_ONLY"
	gw.Send(sessionOpen("sa1", "public"), EnvOpts{})
	gw.Send(sessionOp("sa2", "start", "public"), EnvOpts{})
	gw.Send(sessionOp("sa3", "write", ""), EnvOpts{})
	cycle(t, n)
	for _, id := range []string{"sa1", "sa2", "sa3"} {
		if r := gw.Result(id); r["ok"] != false || errMsg(r) != "origin_denied" {
			t.Fatalf("%s = %v", id, r)
		}
	}
	gw.Send(sessionOp("sa4", "stop", "public"), EnvOpts{})
	gw.Send(sessionOp("sa5", "close", "public"), EnvOpts{})
	gw.Send(sessionOp("sa6", "read", "admin"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("sa4") != nil && gw.Result("sa5") != nil && gw.Result("sa6") != nil })
	for _, id := range []string{"sa4", "sa5", "sa6"} {
		if r := gw.Result(id); r["ok"] != true {
			t.Fatalf("%s = %v", id, r)
		}
	}
	f.mu.Lock()
	reached := len(f.sessions)
	f.mu.Unlock()
	if reached != 3 {
		t.Fatalf("runner got %d session requests, want 3 (the refused ones must not reach it)", reached)
	}

	// DISABLED: nothing new starts, but a session can still be closed.
	gw, _, n = setup(t)
	n.Cfg.SandboxSocket = startRunner(t, &fakeRunner{})
	n.Cfg.Mode = "DISABLED"
	gw.Send(sessionOpen("sd1", ""), EnvOpts{})
	gw.Send(sessionOp("sd2", "start", ""), EnvOpts{})
	gw.Send(sessionOp("sd3", "close", ""), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("sd3") != nil })
	if gw.Result("sd1")["ok"] != false || gw.Result("sd2")["ok"] != false || gw.Result("sd3")["ok"] != true {
		t.Fatalf("DISABLED: %v %v %v", gw.Result("sd1"), gw.Result("sd2"), gw.Result("sd3"))
	}

	// A session over a project copy needs workspace sync on this node.
	gw, _, n = setup(t)
	n.Cfg.SandboxSocket = startRunner(t, &fakeRunner{})
	n.Workspaces = nil
	gw.Send(cmd("sw1", "session_open", map[string]any{"session_id": "ses-1",
		"workspace": map[string]any{"workspace_id": "prj-" + strings.Repeat("a", 32), "max_files": 10, "max_bytes": 1000}}), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("sw1"); r["ok"] != false || errCode(r) != "failed_precondition" {
		t.Fatalf("workspace session without sync = %v", r)
	}
}

func TestSessionRunnerRefusalsFailClosed(t *testing.T) {
	cases := []struct {
		name, wantCode, wantMsg string
		answer                  func(w http.ResponseWriter, path string)
	}{
		{"not_found passes through", "not_found", "the session ended (idle)", func(w http.ResponseWriter, _ string) {
			w.WriteHeader(404)
			writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "not_found", "message": "the session ended (idle)"}})
		}},
		{"unknown code becomes internal", "internal", "sandbox refused the command", func(w http.ResponseWriter, _ string) {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "rm -rf\n", "message": strings.Repeat("x", 300)}})
		}},
		{"too large", "internal", "sandbox answer too large", func(w http.ResponseWriter, _ string) {
			writeJSON(w, map[string]any{"ok": true, "result": map[string]any{"data": strings.Repeat("y", maxSessionAnswer)}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gw, _, n := setup(t)
			n.Cfg.SandboxSocket = startRunner(t, &fakeRunner{sessionAns: tc.answer})
			gw.Send(sessionOp("sr", "read", ""), EnvOpts{})
			cycle(t, n)
			waitFor(t, func() bool { return gw.Result("sr") != nil })
			r := gw.Result("sr")
			if r["ok"] != false || errCode(r) != tc.wantCode || errMsg(r) != tc.wantMsg {
				t.Fatalf("result = %v", r)
			}
		})
	}
}
