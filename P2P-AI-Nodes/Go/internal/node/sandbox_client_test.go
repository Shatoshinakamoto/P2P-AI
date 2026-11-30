//go:build !windows

package node

// sandbox_client_test.go -- run_job and cancel_run forwarding to a sandbox runner (sandbox_client.go).
//
// A fake runner listens on a Unix socket in a temp directory and records what the node sends.
// The tests check that the node forwards the gateway's signed envelope unchanged, relays the
// runner's evidence, applies its own deny-by-default and origin rules first, allows one job at a
// time, and fails closed with fixed codes when the runner is missing or misbehaves. For inputs by
// reference they check that the node downloads each input with the signed grant, verifies it, and
// passes its content to the runner in order, and refuses bad lists before any download.

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeRunner struct {
	mu        sync.Mutex
	envelopes []map[string]any
	release   chan struct{} // when non-nil, run requests block until it is closed
	answer    func(w http.ResponseWriter)
	cancels   []map[string]any // envelopes posted to /v1/sandbox/cancel
	cancelAns func(w http.ResponseWriter)
	inputs    [][]any // input_data of each run request (nil when absent)
	workspace []any   // workspace_files of each run request (nil when absent)
	// sessions are the bodies posted to the session routes (sandbox_session_test.go), with the
	// route under "_path"; sessionAns, when set, answers them.
	sessions   []map[string]any
	sessionAns func(w http.ResponseWriter, path string)
}

func (f *fakeRunner) got() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.envelopes...)
}

// startRunner serves f on a short Unix socket path (sun_path is about 108 bytes, so not t.TempDir).
func startRunner(t *testing.T, f *fakeRunner) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "sb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	startRunnerAt(t, f, sock)
	return sock
}

// startRunnerAt serves f on sock and returns a func that stops it.
func startRunnerAt(t *testing.T, f *fakeRunner, sock string) func() {
	t.Helper()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	return serveRunner(t, f, ln, func() { _ = os.Remove(sock) })
}

// startRunnerTCP serves f on a loopback TCP port, as a Windows runner does, and returns its address.
func startRunnerTCP(t *testing.T, f *fakeRunner) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveRunner(t, f, ln, func() {})
	return ln.Addr().String()
}

// serveRunner serves the fake runner on ln and returns a func that stops it.
func serveRunner(t *testing.T, f *fakeRunner, ln net.Listener, cleanup func()) func() {
	t.Helper()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/sandbox/info":
			writeJSON(w, map[string]any{"version": "0.1.0", "network": "none", "limits": map[string]any{"max_wall_s": 600}})
		case "/v1/sandbox/run":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			env, _ := body["envelope"].(map[string]any)
			f.envelopes = append(f.envelopes, env)
			in, _ := body["input_data"].([]any)
			f.inputs = append(f.inputs, in)
			f.workspace = append(f.workspace, body["workspace_files"])
			rel := f.release
			f.mu.Unlock()
			if rel != nil {
				<-rel
			}
			if f.answer != nil {
				f.answer(w)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "evidence": map[string]any{"job_id": "j1", "status": "succeeded"},
				"artifact_zip_b64": "UEsFBgAAAAAAAAAAAAAAAAAAAAAAAA=="})
		case "/v1/sandbox/cancel":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			env, _ := body["envelope"].(map[string]any)
			f.cancels = append(f.cancels, env)
			ans := f.cancelAns
			f.mu.Unlock()
			if ans != nil {
				ans(w)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "cancelled": true})
		case "/v1/sandbox/session/open", "/v1/sandbox/session/op":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			body["_path"] = r.URL.Path
			f.mu.Lock()
			f.sessions = append(f.sessions, body)
			ans := f.sessionAns
			f.mu.Unlock()
			if ans != nil {
				ans(w, r.URL.Path)
				return
			}
			if r.URL.Path == "/v1/sandbox/session/open" {
				writeJSON(w, map[string]any{"ok": true, "session": map[string]any{"session_id": "ses-1", "idle_s": 300}})
				return
			}
			writeJSON(w, map[string]any{"ok": true, "result": map[string]any{"data": "hello\n", "next_offset": 6}})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	stop := func() { _ = srv.Close(); cleanup() }
	t.Cleanup(stop)
	return stop
}

func runJob(id, origin string) map[string]any {
	return cmd(id, "run_job", map[string]any{"job_id": "j1", "origin": origin, "wall_s": 30,
		"steps": []any{map[string]any{"argv": []any{"true"}}}})
}

func TestRunJobForwardsSignedEnvelopeAndRelaysEvidence(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	cycle(t, n)
	// Capabilities carry the runner's own record, so the gateway can route run_job here.
	if sb := sub(gw.Caps, "sandbox"); str(sb, "network") != "none" {
		t.Fatalf("capabilities sandbox record = %v", gw.Caps["sandbox"])
	}
	c := runJob("rj1", "")
	env := gw.Envelope(c, EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("rj1") != nil })
	r := gw.Result("rj1")
	if r["ok"] != true {
		t.Fatalf("result = %v", r)
	}
	res := sub(r, "result")
	if str(sub(res, "evidence"), "status") != "succeeded" || str(res, "artifact_zip_b64") == "" {
		t.Fatalf("relayed result = %v", res)
	}
	// SECURITY: the runner must see exactly the gateway's signed bytes, so it can verify them.
	got := f.got()
	if len(got) != 1 || str(got[0], "payload_b64") != env.PayloadB64 || str(got[0], "signature_hex") != env.SignatureHex ||
		str(got[0], "nonce_hex") != env.NonceHex || str(got[0], "gateway_id") != env.GatewayID {
		t.Fatalf("forwarded envelope = %v, want %+v", got, env)
	}
}

func TestRunJobRefusedWithoutSandbox(t *testing.T) {
	gw, _, n := setup(t)
	gw.Send(runJob("rj0", ""), EnvOpts{})
	cycle(t, n)
	r := gw.Result("rj0")
	if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "sandbox_disabled" {
		t.Fatalf("result = %v", r)
	}
	if _, ok := gw.Caps["sandbox"]; ok {
		t.Fatal("capabilities must not advertise a sandbox that is not configured")
	}
}

func TestRunJobOriginPolicyAppliesBeforeForwarding(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	n.Cfg.Mode = "ADMIN_ONLY"
	gw.Send(runJob("rj2", "public"), EnvOpts{})
	cycle(t, n)
	r := gw.Result("rj2")
	if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "origin_denied" {
		t.Fatalf("result = %v", r)
	}
	if len(f.got()) != 0 {
		t.Fatal("a refused job reached the runner")
	}
	gw.Send(runJob("rj3", "admin"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("rj3") != nil })
	if gw.Result("rj3")["ok"] != true {
		t.Fatalf("admin origin result = %v", gw.Result("rj3"))
	}
}

func TestRunJobOneAtATime(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{release: make(chan struct{})}
	n.Cfg.SandboxSocket = startRunner(t, f)
	gw.Send(runJob("rjA", ""), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return len(f.got()) == 1 })
	gw.Send(runJob("rjB", ""), EnvOpts{})
	cycle(t, n)
	r := gw.Result("rjB")
	if r["ok"] != false || errCode(r) != "resource_exhausted" {
		t.Fatalf("second job result = %v", r)
	}
	close(f.release)
	waitFor(t, func() bool { return gw.Result("rjA") != nil })
	if gw.Result("rjA")["ok"] != true {
		t.Fatalf("first job result = %v", gw.Result("rjA"))
	}
	// The slot is free again once the first job has been relayed.
	waitFor(t, func() bool { return !n.sandboxBusy.Load() })
}

func TestRunJobRunnerFailuresFailClosed(t *testing.T) {
	cases := []struct {
		name     string
		answer   func(w http.ResponseWriter)
		wantCode string
		wantMsg  string
	}{
		{"refusal code passes through", func(w http.ResponseWriter) {
			w.WriteHeader(403)
			writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "replay", "message": "envelope refused"}})
		}, "replay", "envelope refused"},
		{"unknown code becomes internal", func(w http.ResponseWriter) {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "pwned\n", "message": "x"}})
		}, "internal", "x"},
		{"long message replaced", func(w http.ResponseWriter) {
			w.WriteHeader(400)
			writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "internal", "message": string(make([]byte, 500))}})
		}, "internal", "sandbox refused the job"},
		{"not JSON", func(w http.ResponseWriter) { _, _ = w.Write([]byte("<html>")) }, "internal", "sandbox answer invalid"},
		{"ok with error status", func(w http.ResponseWriter) {
			w.WriteHeader(500)
			writeJSON(w, map[string]any{"ok": true})
		}, "internal", "sandbox refused the job"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gw, _, n := setup(t)
			n.Cfg.SandboxSocket = startRunner(t, &fakeRunner{answer: tc.answer})
			gw.Send(runJob("rjf", ""), EnvOpts{})
			cycle(t, n)
			waitFor(t, func() bool { return gw.Result("rjf") != nil })
			r := gw.Result("rjf")
			if r["ok"] != false || errCode(r) != tc.wantCode || errMsg(r) != tc.wantMsg {
				t.Fatalf("result = %v", r)
			}
			if _, leaked := r["result"]; leaked {
				t.Fatal("a failed job must not carry a result")
			}
		})
	}
}

func TestRunJobUnreachableRunner(t *testing.T) {
	gw, _, n := setup(t)
	dir, _ := os.MkdirTemp("", "sb")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	n.Cfg.SandboxSocket = filepath.Join(dir, "missing.sock")
	gw.Send(runJob("rju", ""), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("rju") != nil })
	if r := gw.Result("rju"); r["ok"] != false || errCode(r) != "unavailable" {
		t.Fatalf("result = %v", r)
	}
}

func TestSandboxSocketConfigValidation(t *testing.T) {
	parse := func(sock string) (Config, error) {
		raw, _ := json.Marshal(map[string]any{"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1",
			"gateway_public_key_hex": hexStr(make([]byte, 32)), "sandbox_socket": sock})
		return ParseConfig(raw)
	}
	if c, err := parse("/run/p2p-sandbox/../p2p-sandbox/sandbox.sock"); err != nil || c.SandboxSocket != "/run/p2p-sandbox/sandbox.sock" {
		t.Fatalf("valid sandbox_socket: %v %q", err, c.SandboxSocket)
	}
	for _, bad := range []string{"relative.sock", "/" + strings.Repeat("a", 120)} {
		if _, err := parse(bad); err == nil {
			t.Fatalf("sandbox_socket %q accepted", bad)
		}
	}
}

func TestSandboxRecordFollowsTheRunner(t *testing.T) {
	gw, _, n := setup(t)
	dir, _ := os.MkdirTemp("", "sb")
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	n.Cfg.SandboxSocket = sock
	cycle(t, n) // registers before the runner is up: no sandbox record
	hasSandbox := func() bool {
		gw.mu.Lock()
		defer gw.mu.Unlock()
		_, ok := gw.Caps["sandbox"]
		return ok
	}
	if hasSandbox() {
		t.Fatal("sandbox advertised before the runner answered")
	}
	stop := startRunnerAt(t, &fakeRunner{}, sock)
	cycle(t, n) // within sandboxRecheck of the last check: nothing is re-sent yet
	if hasSandbox() {
		t.Fatal("capabilities re-sent before the recheck interval")
	}
	n.sandboxCheck.Store(1) // pretend the last check was long ago
	cycle(t, n)
	if !hasSandbox() {
		t.Fatal("runner came up but capabilities were not re-sent")
	}
	stop()
	n.sandboxCheck.Store(1)
	cycle(t, n)
	if hasSandbox() {
		t.Fatal("runner went away but the gateway still sees a sandbox")
	}
}

func cancelRun(id string) map[string]any {
	return cmd(id, "cancel_run", map[string]any{"job_id": "j1"})
}

func (f *fakeRunner) gotCancels() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.cancels...)
}

func TestCancelRunForwardsSignedEnvelope(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	// Accepted in every mode: a node switched to DISABLED can still stop a running job.
	n.Cfg.Mode = "DISABLED"
	env := gw.Envelope(cancelRun("cr1"), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("cr1") != nil })
	r := gw.Result("cr1")
	if r["ok"] != true || sub(r, "result")["cancelled"] != true {
		t.Fatalf("result = %v", r)
	}
	// SECURITY: the runner sees the gateway's signed bytes unchanged and decides itself.
	got := f.gotCancels()
	if len(got) != 1 || str(got[0], "payload_b64") != env.PayloadB64 || str(got[0], "signature_hex") != env.SignatureHex {
		t.Fatalf("forwarded cancel = %v", got)
	}
	if len(f.got()) != 0 {
		t.Fatal("a cancel_run must not be sent to /v1/sandbox/run")
	}
}

func TestCancelRunRefusedWithoutSandbox(t *testing.T) {
	gw, _, n := setup(t)
	gw.Send(cancelRun("cr0"), EnvOpts{})
	cycle(t, n)
	r := gw.Result("cr0")
	if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "sandbox_disabled" {
		t.Fatalf("result = %v", r)
	}
}

func TestCancelRunRunnerRefusalFailsClosed(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{cancelAns: func(w http.ResponseWriter) {
		w.WriteHeader(403)
		writeJSON(w, map[string]any{"ok": false, "error": map[string]any{"code": "replay", "message": "<script>raw</script>"}})
	}}
	n.Cfg.SandboxSocket = startRunner(t, f)
	gw.Send(cancelRun("cr2"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("cr2") != nil })
	r := gw.Result("cr2")
	// SECURITY: a known code passes through; the runner's own text does not (CWE-209).
	if r["ok"] != false || errCode(r) != "replay" || errMsg(r) != "sandbox refused the cancel" {
		t.Fatalf("result = %v", r)
	}
	// The forwarded call ends; the node is not left waiting.
	n.wg.Wait()
	if strings.Contains(errMsg(r), "script") {
		t.Fatal("runner text leaked into the result")
	}
}

// inputsJob is a run_job with inputs by reference and the given grant.
func inputsJob(id, grant string, inputs ...map[string]any) map[string]any {
	c := runJob(id, "")
	body := c["run_job"].(map[string]any)
	l := make([]any, 0, len(inputs))
	for _, in := range inputs {
		l = append(l, in)
	}
	body["inputs"], body["input_grant"] = l, grant
	return c
}

func TestRunJobInputsAreDownloadedAndSupplied(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	gw.mu.Lock()
	gw.Grant, gw.Files = testGrant, map[string][]byte{}
	gw.mu.Unlock()
	cycle(t, n)
	// The node tells the gateway it handles inputs by reference (and workspace snapshots, since
	// its workspace manager is on: sandbox_workspace_test.go; and process sessions).
	if nf, _ := sub(gw.Caps, "sandbox")["node_features"].([]any); len(nf) != 3 || nf[0] != runInputsFeature {
		t.Fatalf("node_features = %v", sub(gw.Caps, "sandbox")["node_features"])
	}
	a := serve(gw, "data/a.csv", "a,b\n1,2\n")
	b := serve(gw, "b.bin", "\x00\x01binary")
	empty := serve(gw, "empty.txt", "")
	env := gw.Envelope(inputsJob("ri1", testGrant, a, b, empty), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("ri1") != nil })
	if r := gw.Result("ri1"); r["ok"] != true {
		t.Fatalf("result = %v", r)
	}
	f.mu.Lock()
	got, envs := f.inputs, f.envelopes
	f.mu.Unlock()
	want := []string{"a,b\n1,2\n", "\x00\x01binary", ""}
	if len(got) != 1 || len(got[0]) != len(want) {
		t.Fatalf("input_data = %v", got)
	}
	for i, w := range want {
		if got[0][i] != base64.StdEncoding.EncodeToString([]byte(w)) {
			t.Errorf("input %d = %v", i, got[0][i])
		}
	}
	// The envelope still goes unchanged: the runner checks the content against it.
	if str(envs[0], "payload_b64") != env.PayloadB64 || str(envs[0], "signature_hex") != env.SignatureHex {
		t.Fatal("envelope changed")
	}
	// SECURITY: nothing is left in the temporary folder (CWE-459).
	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	// A job without inputs sends no input_data.
	gw.Send(runJob("ri0", ""), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("ri0") != nil })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.inputs) != 2 || f.inputs[1] != nil {
		t.Fatalf("input_data for a job without inputs = %v", f.inputs)
	}
}

func TestRunJobInputsRefusedBeforeTheRunner(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	t.Setenv("TMPDIR", t.TempDir())
	gw.mu.Lock()
	gw.Grant, gw.Files = testGrant, map[string][]byte{}
	gw.mu.Unlock()
	good := serve(gw, "a.txt", "alpha")
	changed := serve(gw, "c.txt", "charlie")
	changed["sha256"] = digestOf([]byte("something else"))
	big := map[string]any{"path": "big", "sha256": digestOf(nil), "bytes": maxRunInputBytes + 1, "file_id": fileID("big")}
	many := []map[string]any{}
	for i := 0; i <= maxRunInputs; i++ {
		many = append(many, good)
	}
	cases := []struct {
		name, code string
		cmd        map[string]any
	}{
		{"bad grant", "invalid_argument", inputsJob("x1", "not-hex", good)},
		{"no grant", "invalid_argument", inputsJob("x2", "", good)},
		{"bad digest", "invalid_argument", inputsJob("x3", testGrant, map[string]any{"path": "a", "sha256": "zz", "bytes": 1, "file_id": fileID("a")})},
		{"bad id", "invalid_argument", inputsJob("x4", testGrant, map[string]any{"path": "a", "sha256": digestOf(nil), "bytes": 0, "file_id": "../../x"})},
		{"negative size", "invalid_argument", inputsJob("x5", testGrant, map[string]any{"path": "a", "sha256": digestOf(nil), "bytes": -1, "file_id": fileID("a")})},
		{"too large", "invalid_argument", inputsJob("x6", testGrant, big)},
		{"too many", "invalid_argument", inputsJob("x7", testGrant, many...)},
		{"content changed", "aborted", inputsJob("x8", testGrant, good, changed)},
		{"grant refused", "aborted", inputsJob("x9", strings.Repeat("b", 64), good)},
	}
	for _, c := range cases {
		gw.Send(c.cmd, EnvOpts{})
		cycle(t, n)
		id := str(c.cmd, "command_id")
		waitFor(t, func() bool { return gw.Result(id) != nil })
		if r := gw.Result(id); r["ok"] != false || errCode(r) != c.code {
			t.Errorf("%s: result = %v", c.name, r)
		}
	}
	if len(f.got()) != 0 {
		t.Fatal("a refused job reached the runner")
	}
	// The node is not left busy by a refused download.
	gw.Send(inputsJob("x10", testGrant, good), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("x10") != nil })
	if r := gw.Result("x10"); r["ok"] != true {
		t.Fatalf("after refusals: %v", r)
	}
}

// Moved from discovery_test.go: it needs the fake runner, which exists only where Unix sockets are tested
// (!windows), so a Windows `go test` compiles again.
func TestPublicNetworkOriginRefusedUnlessOptedIn(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	cycle(t, n)
	gw.Send(runJob("pn1", OriginPublicNetwork), EnvOpts{})
	cycle(t, n)
	r := gw.Result("pn1")
	if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "origin_denied" {
		t.Fatalf("default must refuse: %v", r)
	}
	if len(f.got()) != 0 {
		t.Fatal("a refused public-network job reached the runner")
	}
	n.Cfg.ServePublicNetwork = true
	gw.Send(runJob("pn2", OriginPublicNetwork), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("pn2") != nil })
	if gw.Result("pn2")["ok"] != true {
		t.Fatalf("opted-in node must serve: %v", gw.Result("pn2"))
	}
	// An owner request is unaffected by the setting.
	n.Cfg.ServePublicNetwork = false
	gw.Send(runJob("pn3", "owner"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("pn3") != nil })
	if gw.Result("pn3")["ok"] != true {
		t.Fatalf("owner origin: %v", gw.Result("pn3"))
	}
}

// TestRunJobOverLoopbackAddr: a node running natively on Windows reaches its runner at sandbox_addr
// (loopback TCP) and forwards the signed envelope exactly as over a Unix socket (ADR-036).
func TestRunJobOverLoopbackAddr(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxAddr = startRunnerTCP(t, f)
	cycle(t, n)
	if sb := sub(gw.Caps, "sandbox"); str(sb, "network") != "none" {
		t.Fatalf("capabilities sandbox record = %v", gw.Caps["sandbox"])
	}
	env := gw.Envelope(runJob("rja1", ""), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("rja1") != nil })
	if r := gw.Result("rja1"); r["ok"] != true {
		t.Fatalf("result = %v", r)
	}
	if got := f.got(); len(got) != 1 || str(got[0], "signature_hex") != env.SignatureHex {
		t.Fatalf("forwarded envelope = %v", got)
	}
}

// TestSandboxAddrConfigValidation: only 127.0.0.1 with a port from 1024 to 65535, never together
// with sandbox_socket (SECURITY: loopback only, CWE-923).
func TestSandboxAddrConfigValidation(t *testing.T) {
	parse := func(extra map[string]any) (Config, error) {
		m := map[string]any{"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1",
			"gateway_public_key_hex": hexStr(make([]byte, 32))}
		for k, v := range extra {
			m[k] = v
		}
		raw, _ := json.Marshal(m)
		return ParseConfig(raw)
	}
	if c, err := parse(map[string]any{"sandbox_addr": "127.0.0.1:7400"}); err != nil || c.SandboxAddr != "127.0.0.1:7400" {
		t.Fatalf("valid sandbox_addr: %v %q", err, c.SandboxAddr)
	}
	for _, bad := range []string{"0.0.0.0:7400", "192.168.1.5:7400", "localhost:7400", "127.0.0.1:80", "127.0.0.1:70000",
		"127.0.0.1:07400", "[::1]:7400", "127.0.0.1:7400/x", "127.0.0.1"} {
		if _, err := parse(map[string]any{"sandbox_addr": bad}); err == nil {
			t.Fatalf("sandbox_addr %q accepted", bad)
		}
	}
	if _, err := parse(map[string]any{"sandbox_addr": "127.0.0.1:7400", "sandbox_socket": "/run/s.sock"}); err == nil {
		t.Fatal("sandbox_addr together with sandbox_socket accepted")
	}
}
