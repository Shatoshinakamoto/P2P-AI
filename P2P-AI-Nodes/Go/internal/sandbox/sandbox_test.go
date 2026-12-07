//go:build linux

package sandbox

// sandbox_test.go -- tests for the run_job spec, the runner and the socket API.
//
// Security coverage: hostile specs are refused (path traversal, NUL in argv, loader variables,
// oversized and bomb files, hash mismatch, unknown types); no shell interprets argv; the job's
// environment holds nothing of the runner's; a step's whole process group dies on timeout;
// output is capped; collection never follows a symlink out of the workspace; the API refuses
// unsigned, foreign-gateway, replayed and non-run_job envelopes and a second concurrent job.

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

func gz(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, _ = w.Write(b)
	_ = w.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func file(t *testing.T, name string, content []byte) map[string]any {
	return map[string]any{"name": name, "gzip_b64": gz(t, content), "sha256": sum(content)}
}

func steps(argvs ...[]string) []any {
	out := []any{}
	for _, a := range argvs {
		l := []any{}
		for _, s := range a {
			l = append(l, s)
		}
		out = append(out, map[string]any{"argv": l})
	}
	return out
}

func newRunner(t *testing.T) *Runner {
	t.Helper()
	r, err := NewRunner(t.TempDir(), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	// P2P_SANDBOX_TEST_CONFINE=1 runs every runner test with Landlock job confinement, so the
	// whole suite also checks that confinement breaks no normal job (confine_test.go).
	if os.Getenv("P2P_SANDBOX_TEST_CONFINE") == "1" {
		confineRunner(t, r)
	}
	// P2P_SANDBOX_TEST_NATIVEBOX=/abs/p2p-nativebox runs every runner test through the native
	// backend (native_linux_test.go), so the suite also checks it breaks no normal job.
	if os.Getenv("P2P_SANDBOX_TEST_NATIVEBOX") != "" {
		nativeRunner(t, r)
	}
	return r
}

func mustJob(t *testing.T, body map[string]any, lim Limits) *Job {
	t.Helper()
	j, err := ParseJob(body, lim)
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// The argument size limit is a contract with the gateway: its tools send fixed programs as one argv entry
// (python3 -c <program>) and build them to fit 4096 bytes (runMaxArgBytes and quality_tools.go in the gateway
// module, TestDiagnosticsProgramsFitTheRunner). Changing the default here breaks those tools on older or newer
// gateways, so the value and both sides of the boundary are pinned (CWE-770: the limit bounds a job's size).
func TestParseJobArgumentSizeLimit(t *testing.T) {
	lim := DefaultLimits()
	if lim.MaxArgBytes != 4096 || lim.MaxArgs != 64 {
		t.Fatalf("limits changed: %d bytes per argument, %d arguments", lim.MaxArgBytes, lim.MaxArgs)
	}
	body := func(n int) map[string]any {
		return map[string]any{"job_id": "run-1", "steps": steps([]string{"python3", "-c", strings.Repeat("x", n)})}
	}
	if _, err := ParseJob(body(lim.MaxArgBytes), lim); err != nil {
		t.Fatalf("an argument of %d bytes was refused: %v", lim.MaxArgBytes, err)
	}
	if _, err := ParseJob(body(lim.MaxArgBytes+1), lim); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an argument of %d bytes: %v", lim.MaxArgBytes+1, err)
	}
}

func TestParseJobRefusesHostileSpecs(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxFilesBytes = 1 << 16
	ok := func() map[string]any {
		return map[string]any{"job_id": "run-1", "steps": steps([]string{"true"})}
	}
	bomb := bytes.Repeat([]byte{0}, 1<<20)
	cases := map[string]func(map[string]any){
		"bad job id":     func(m map[string]any) { m["job_id"] = "../x" },
		"no steps":       func(m map[string]any) { m["steps"] = []any{} },
		"nul in argv":    func(m map[string]any) { m["steps"] = steps([]string{"echo", "a\x00b"}) },
		"empty argv0":    func(m map[string]any) { m["steps"] = steps([]string{""}) },
		"traversal file": func(m map[string]any) { m["files"] = []any{file(t, "../../etc/passwd", []byte("x"))} },
		"absolute file":  func(m map[string]any) { m["files"] = []any{file(t, "/etc/passwd", []byte("x"))} },
		"backslash file": func(m map[string]any) { m["files"] = []any{file(t, `a\..\b`, []byte("x"))} },
		"hash mismatch": func(m map[string]any) {
			f := file(t, "a", []byte("x"))
			f["sha256"] = sum([]byte("y"))
			m["files"] = []any{f}
		},
		"gzip bomb":         func(m map[string]any) { m["files"] = []any{file(t, "a", bomb)} },
		"file and dir":      func(m map[string]any) { m["files"] = []any{file(t, "a", []byte("1")), file(t, "a/b", []byte("2"))} },
		"repeated file":     func(m map[string]any) { m["files"] = []any{file(t, "a", []byte("1")), file(t, "a", []byte("1"))} },
		"LD_PRELOAD":        func(m map[string]any) { m["env"] = map[string]any{"LD_PRELOAD": "/x.so"} },
		"PATH override":     func(m map[string]any) { m["env"] = map[string]any{"PATH": "/tmp"} },
		"lowercase env":     func(m map[string]any) { m["env"] = map[string]any{"path": "/tmp"} },
		"traversal cwd":     func(m map[string]any) { m["steps"] = []any{map[string]any{"argv": []any{"true"}, "cwd": "../.."}} },
		"traversal collect": func(m map[string]any) { m["collect"] = []any{"../"} },
		"wall too long":     func(m map[string]any) { m["wall_s"] = float64(lim.MaxWallS + 1) },
		"fractional wall":   func(m map[string]any) { m["wall_s"] = 1.5 },
		"step over wall": func(m map[string]any) {
			m["wall_s"] = 5.0
			m["steps"] = []any{map[string]any{"argv": []any{"true"}, "timeout_s": 6.0}}
		},
	}
	for name, mut := range cases {
		m := ok()
		mut(m)
		if _, err := ParseJob(m, lim); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "passwd") || strings.Contains(err.Error(), "x.so") {
			t.Errorf("%s: error echoes input: %v", name, err)
		}
	}
	if _, err := ParseJob(ok(), lim); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerEvidenceAndArtifact(t *testing.T) {
	r := newRunner(t)
	job := mustJob(t, map[string]any{
		"job_id": "run-ok",
		"files":  []any{file(t, "src/hello.txt", []byte("hello sandbox\n"))},
		"steps": steps(
			[]string{"cat", "src/hello.txt"},
			[]string{"sh", "-c", "mkdir -p out && cp src/hello.txt out/copy.txt && echo err >&2"},
			// Shell metacharacters in argv are plain text: no shell parses them (CWE-78).
			[]string{"echo", "$(id) ; rm -rf / && `x`"},
		),
		"collect": []any{"out"},
	}, r.Limits)
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Status != "succeeded" || len(ev.Steps) != 3 {
		t.Fatalf("evidence: %+v", ev)
	}
	if ev.Steps[0].Stdout != "hello sandbox\n" || ev.Steps[1].Stderr != "err\n" || ev.Steps[0].ExitCode != 0 {
		t.Fatalf("step output: %+v", ev.Steps[:2])
	}
	if ev.Steps[2].Stdout != "$(id) ; rm -rf / && `x`\n" {
		t.Fatalf("argv was interpreted: %q", ev.Steps[2].Stdout)
	}
	a := ev.Artifact
	if a == nil || a.SHA256 != sum(a.Zip) || int64(len(a.Zip)) != a.Bytes || len(a.Files) != 1 || a.Files[0].Path != "out/copy.txt" {
		t.Fatalf("artifact: %+v", a)
	}
	zr, err := zip.NewReader(bytes.NewReader(a.Zip), int64(len(a.Zip)))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip: %v", err)
	}
	f, _ := zr.File[0].Open()
	got, _ := io.ReadAll(f)
	if string(got) != "hello sandbox\n" {
		t.Fatalf("zip content %q", got)
	}
	// The per-file entry describes exactly the bytes in the zip.
	if a.Files[0].Bytes != int64(len(got)) || a.Files[0].SHA256 != sum(got) {
		t.Fatalf("file entry %+v does not match the zip content", a.Files[0])
	}
	// The workspace is gone afterwards.
	if ents, _ := os.ReadDir(r.WorkRoot); len(ents) != 0 {
		t.Fatalf("workspace left behind: %v", ents)
	}
}

func TestRunnerFailureStopsAndEnvironmentIsClean(t *testing.T) {
	t.Setenv("P2P_SECRET_TEST", "must-not-leak")
	r := newRunner(t)
	job := mustJob(t, map[string]any{"job_id": "run-fail", "env": map[string]any{"MY_VAR": "v1"},
		"steps": steps([]string{"env"}, []string{"sh", "-c", "exit 7"}, []string{"echo", "never"})}, r.Limits)
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Status != "failed" || len(ev.Steps) != 2 || ev.Steps[1].ExitCode != 7 {
		t.Fatalf("stop on failure: %+v", ev)
	}
	envOut := ev.Steps[0].Stdout
	if strings.Contains(envOut, "must-not-leak") || !strings.Contains(envOut, "MY_VAR=v1") || !strings.Contains(envOut, "PATH="+DefaultPath) {
		t.Fatalf("job environment: %s", envOut)
	}
	// With stop_on_failure false every step runs.
	job = mustJob(t, map[string]any{"job_id": "run-all", "stop_on_failure": false,
		"steps": steps([]string{"false"}, []string{"echo", "ran"}, []string{"no-such-binary-p2p"})}, r.Limits)
	ev, _ = r.Run(context.Background(), job)
	if len(ev.Steps) != 3 || ev.Steps[1].Stdout != "ran\n" || ev.Steps[2].StartError != "not_found" || ev.Status != "failed" {
		t.Fatalf("all steps: %+v", ev.Steps)
	}
}

func TestRunnerTimeoutKillsProcessGroupAndCapsOutput(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxOutputBytes = 1024
	r, _ := NewRunner(t.TempDir(), lim)
	marker := filepath.Join(t.TempDir(), "survivor")
	job := mustJob(t, map[string]any{"job_id": "run-slow", "steps": []any{
		map[string]any{"argv": []any{"sh", "-c", "head -c 100000 /dev/zero | tr '\\0' a; (sleep 3; touch " + marker + ") & sleep 30"}, "timeout_s": 1.0},
	}}, lim)
	start := time.Now()
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("timeout did not stop the step")
	}
	s := ev.Steps[0]
	if !s.TimedOut || ev.Status != "timed_out" || len(s.Stdout) != 1024 || s.StdoutBytes != 100000 || !s.Truncated {
		t.Fatalf("timeout/cap: timed_out=%v status=%s kept=%d total=%d", s.TimedOut, ev.Status, len(s.Stdout), s.StdoutBytes)
	}
	time.Sleep(4 * time.Second)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a background process of the timed-out step survived (process group not killed)")
	}
}

func TestCollectNeverFollowsSymlinks(t *testing.T) {
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(secret, []byte("host secret"), 0o600)
	r := newRunner(t)
	job := mustJob(t, map[string]any{"job_id": "run-link", "steps": steps(
		[]string{"sh", "-c", "mkdir out && ln -s " + secret + " out/link && ln -s " + outside + " escape && echo ok > out/real.txt"},
	), "collect": []any{"out", "escape", "escape/secret.txt", "missing"}}, r.Limits)
	ev, err := r.Run(context.Background(), job)
	if err != nil {
		t.Fatal(err)
	}
	a := ev.Artifact
	if len(a.Files) != 1 || a.Files[0].Path != "out/real.txt" || a.Skipped < 4 {
		t.Fatalf("collect followed a symlink or missed a file: %+v", a)
	}
	if bytes.Contains(a.Zip, []byte("host secret")) {
		t.Fatal("secret outside the workspace reached the artifact")
	}
	// A cwd that a step turned into a symlink is refused.
	job = mustJob(t, map[string]any{"job_id": "run-cwd", "stop_on_failure": false, "steps": []any{
		map[string]any{"argv": []any{"sh", "-c", "ln -s / root"}},
		map[string]any{"argv": []any{"ls"}, "cwd": "root"},
	}}, r.Limits)
	ev, _ = r.Run(context.Background(), job)
	if ev.Steps[1].StartError != "cwd_not_a_directory" {
		t.Fatalf("symlinked cwd: %+v", ev.Steps[1])
	}
}

func TestArtifactLimits(t *testing.T) {
	lim := DefaultLimits()
	lim.MaxArtifact = 1000
	r, _ := NewRunner(t.TempDir(), lim)
	job := mustJob(t, map[string]any{"job_id": "run-big", "steps": steps(
		[]string{"sh", "-c", "mkdir out && head -c 600 /dev/zero > out/a && head -c 600 /dev/zero > out/b"},
	), "collect": []any{"out"}}, lim)
	ev, _ := r.Run(context.Background(), job)
	if !ev.Artifact.Truncated || len(ev.Artifact.Files) != 1 {
		t.Fatalf("artifact limit: %+v", ev.Artifact)
	}
}

// ---- socket API

type gw struct {
	id   string
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
}

func newGW() *gw {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	return &gw{id: "gw-test", pub: pub, priv: priv}
}

func (g *gw) envelope(cmd map[string]any, id string) *node.Envelope {
	payload, _ := json.Marshal(cmd)
	now := time.Now().Unix()
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	sig := ed25519.Sign(g.priv, node.EnvelopeBytes(id, now, now+60, nonce, payload))
	return &node.Envelope{PayloadB64: base64.StdEncoding.EncodeToString(payload), SignatureHex: hex.EncodeToString(sig),
		GatewayID: id, IssuedAtUnix: now, ExpiresAtUnix: now + 60, NonceHex: hex.EncodeToString(nonce)}
}

func post(t *testing.T, url string, env *node.Envelope) (int, map[string]any) {
	t.Helper()
	return postTo(t, url+"/v1/sandbox/run", env)
}

// postTo sends {"envelope": env} to the full URL u and decodes the JSON answer.
func postTo(t *testing.T, u string, env *node.Envelope) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"envelope": env})
	res, err := http.Post(u, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func TestServerVerifiesEnvelopes(t *testing.T) {
	g := newGW()
	r := newRunner(t)
	srv := &Server{Runner: r, Verifier: node.NewEnvelopeVerifier(g.id, g.pub), Platform: map[string]any{"capabilities_version": 1.0},
		Network: "none"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	job := map[string]any{"command_id": "c1", "type": "run_job", "run_job": map[string]any{
		"job_id": "run-api", "steps": steps([]string{"sh", "-c", "mkdir o && echo hi > o/x"}), "collect": []any{"o"}}}

	env := g.envelope(job, g.id)
	st, m := post(t, ts.URL, env)
	if st != 200 || m["ok"] != true || m["artifact_zip_b64"] == nil {
		t.Fatalf("signed job: %d %v", st, m)
	}
	ev := m["evidence"].(map[string]any)
	if ev["status"] != "succeeded" || ev["artifact"].(map[string]any)["sha256"] == "" {
		t.Fatalf("evidence: %v", ev)
	}
	zipB, _ := base64.StdEncoding.DecodeString(m["artifact_zip_b64"].(string))
	if sum(zipB) != ev["artifact"].(map[string]any)["sha256"] {
		t.Fatal("artifact hash does not match the zip")
	}
	// SECURITY: replay of the same envelope is refused (CWE-294).
	if st, m = post(t, ts.URL, env); st != 403 || m["error"].(map[string]any)["code"] != "replay" {
		t.Fatalf("replay: %d %v", st, m)
	}
	// Another gateway's key and id.
	other := newGW()
	if st, _ = post(t, ts.URL, other.envelope(job, g.id)); st != 403 {
		t.Fatalf("foreign key: %d", st)
	}
	if st, _ = post(t, ts.URL, other.envelope(job, other.id)); st != 403 {
		t.Fatalf("foreign gateway id: %d", st)
	}
	// A tampered payload.
	bad := g.envelope(job, g.id)
	bad.PayloadB64 = base64.StdEncoding.EncodeToString([]byte(`{"command_id":"c1","type":"run_job","run_job":{"job_id":"evil","steps":[{"argv":["id"]}]}}`))
	if st, _ = post(t, ts.URL, bad); st != 403 {
		t.Fatalf("tampered payload: %d", st)
	}
	// Signed, but not a run_job.
	if st, _ = post(t, ts.URL, g.envelope(map[string]any{"command_id": "c2", "type": "load_model", "load_model": map[string]any{}}, g.id)); st != 400 {
		t.Fatalf("other command type: %d", st)
	}
	// Busy: a second job while one runs.
	if !r.TryAcquire() {
		t.Fatal("runner unexpectedly busy")
	}
	if st, _ = post(t, ts.URL, g.envelope(job, g.id)); st != 429 {
		t.Fatalf("busy: %d", st)
	}
	r.Release()
	// Info.
	res, _ := http.Get(ts.URL + "/v1/sandbox/info")
	var info map[string]any
	_ = json.NewDecoder(res.Body).Decode(&info)
	res.Body.Close()
	if info["network"] != "none" || info["platform"] == nil || info["version"] != Version {
		t.Fatalf("info: %v", info)
	}
	// SECURITY: a network state that was not checked is reported as present (fail closed).
	for _, n := range []string{"", "allowed", "present"} {
		if got := (&Server{Runner: r, Network: n}).Info()["network"]; got != "present" {
			t.Fatalf("Network %q reported as %v", n, got)
		}
	}
}

// TestCopyKind pins P2P_SANDBOX_COPY_KIND (ADR-035 U2): an allow-list, reported in info only when set.
func TestCopyKind(t *testing.T) {
	for _, ok := range []string{"", "universal"} {
		if got, err := ParseCopyKind(ok); err != nil || got != ok {
			t.Fatalf("%q: %q %v", ok, got, err)
		}
	}
	// SECURITY: anything else stops the runner at start (fail closed, CWE-20).
	for _, bad := range []string{"Universal", "linux", "windows", "universal ", "universal,linux"} {
		if _, err := ParseCopyKind(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	r := &Runner{}
	if _, has := (&Server{Runner: r}).Info()["copy_kind"]; has {
		t.Fatal("an OS runner reports a copy kind")
	}
	if got := (&Server{Runner: r, CopyKind: "universal"}).Info()["copy_kind"]; got != "universal" {
		t.Fatalf("copy_kind: %v", got)
	}
}

func TestServerAfterJobTamperStops(t *testing.T) {
	g := newGW()
	stopped := make(chan error, 1)
	srv := &Server{Runner: newRunner(t), Verifier: node.NewEnvelopeVerifier(g.id, g.pub),
		AfterJob: func() error { return os.ErrInvalid }, Fatal: func(err error) { stopped <- err }}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	st, _ := post(t, ts.URL, g.envelope(map[string]any{"command_id": "c", "type": "run_job",
		"run_job": map[string]any{"job_id": "run-t", "steps": steps([]string{"true"})}}, g.id))
	if st != 200 {
		t.Fatalf("status %d", st)
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Fatal was not called after a failed AfterJob check")
	}
}

// TestServerCancel checks POST /v1/sandbox/cancel: a gateway-signed cancel_run for the running
// job stops it quickly with status "cancelled"; a cancel for another id, a replay, a foreign
// signature, a run_job sent to /cancel and a bad job id all fail without touching the job.
func TestServerCancel(t *testing.T) {
	g := newGW()
	r := newRunner(t)
	srv := &Server{Runner: r, Verifier: node.NewEnvelopeVerifier(g.id, g.pub), Network: "none"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	cancelURL := ts.URL + "/v1/sandbox/cancel"
	cancelOf := func(cid, id string) map[string]any {
		return map[string]any{"command_id": cid, "type": "cancel_run", "cancel_run": map[string]any{"job_id": id}}
	}

	// Nothing running: a late cancel is harmless.
	if st, m := postTo(t, cancelURL, g.envelope(cancelOf("k0", "run-none"), g.id)); st != 200 || m["cancelled"] != false {
		t.Fatalf("cancel with no job: %d %v", st, m)
	}

	type out struct {
		st int
		m  map[string]any
	}
	done := make(chan out, 1)
	go func() {
		st, m := post(t, ts.URL, g.envelope(map[string]any{"command_id": "c1", "type": "run_job", "run_job": map[string]any{
			"job_id": "run-long", "wall_s": 60.0,
			"steps": steps([]string{"sleep", "30"}, []string{"sh", "-c", "echo should-not-run"})}}, g.id))
		done <- out{st, m}
	}()
	// Wait until the job is registered as running.
	for i := 0; ; i++ {
		r.mu.Lock()
		cur := r.curJob
		r.mu.Unlock()
		if cur == "run-long" {
			break
		}
		if i > 200 {
			t.Fatal("job did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// A cancel for another job id does not stop it.
	if st, m := postTo(t, cancelURL, g.envelope(cancelOf("k1", "run-other"), g.id)); st != 200 || m["cancelled"] != false {
		t.Fatalf("cancel of another id: %d %v", st, m)
	}
	// SECURITY: a cancel signed by another key, or for another gateway id, is refused (CWE-345).
	other := newGW()
	if st, _ := postTo(t, cancelURL, other.envelope(cancelOf("k2", "run-long"), g.id)); st != 403 {
		t.Fatalf("foreign key cancel: %d", st)
	}
	// A run_job sent to /cancel is refused by type, and a bad job id is refused.
	if st, _ := postTo(t, cancelURL, g.envelope(map[string]any{"command_id": "k3", "type": "run_job",
		"run_job": map[string]any{"job_id": "run-long"}}, g.id)); st != 400 {
		t.Fatalf("run_job on /cancel: %d", st)
	}
	if st, _ := postTo(t, cancelURL, g.envelope(cancelOf("k4", "../x"), g.id)); st != 400 {
		t.Fatalf("bad job id: %d", st)
	}
	select {
	case o := <-done:
		t.Fatalf("job ended before the real cancel: %v", o.m)
	default:
	}

	// The real cancel.
	env := g.envelope(cancelOf("k5", "run-long"), g.id)
	started := time.Now()
	if st, m := postTo(t, cancelURL, env); st != 200 || m["cancelled"] != true {
		t.Fatalf("cancel: %d %v", st, m)
	}
	var o out
	select {
	case o = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("job did not stop after cancel")
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("cancel took %v", time.Since(started))
	}
	ev, _ := o.m["evidence"].(map[string]any)
	if o.st != 200 || ev == nil || ev["status"] != "cancelled" {
		t.Fatalf("cancelled job: %d %v", o.st, o.m)
	}
	if n := len(ev["steps"].([]any)); n != 1 {
		t.Fatalf("steps after cancel: %d, want 1 (the second step must not run)", n)
	}
	// SECURITY: the same cancel envelope cannot be replayed (CWE-294).
	if st, m := postTo(t, cancelURL, env); st != 403 || m["error"].(map[string]any)["code"] != "replay" {
		t.Fatalf("replayed cancel: %d %v", st, m)
	}
	// A cancel that overtakes its job: the job then does not run at all.
	if st, m := postTo(t, cancelURL, g.envelope(cancelOf("k6", "run-early"), g.id)); st != 200 || m["cancelled"] != false {
		t.Fatalf("early cancel: %d %v", st, m)
	}
	st, m := post(t, ts.URL, g.envelope(map[string]any{"command_id": "c3", "type": "run_job", "run_job": map[string]any{
		"job_id": "run-early", "steps": steps([]string{"sh", "-c", "echo ran"})}}, g.id))
	if ev, _ := m["evidence"].(map[string]any); st != 200 || ev["status"] != "cancelled" || len(ev["steps"].([]any)) != 0 {
		t.Fatalf("job after an early cancel: %d %v", st, m)
	}
	// The runner is free again and the next job is not affected by the old cancels.
	st, m = post(t, ts.URL, g.envelope(map[string]any{"command_id": "c2", "type": "run_job", "run_job": map[string]any{
		"job_id": "run-after", "steps": steps([]string{"true"})}}, g.id))
	if st != 200 || m["evidence"].(map[string]any)["status"] != "succeeded" {
		t.Fatalf("job after cancel: %d %v", st, m)
	}
}

// TestEarlyCancelBounds checks the memory of early cancels stays bounded and expires.
func TestEarlyCancelBounds(t *testing.T) {
	r := &Runner{}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i < maxEarlyCancels+10; i++ {
		r.rememberEarlyLocked(fmt.Sprintf("run-%d", i), now.Add(time.Duration(i)*time.Millisecond))
	}
	if len(r.early) != maxEarlyCancels {
		t.Fatalf("early cancels kept: %d, want %d", len(r.early), maxEarlyCancels)
	}
	if _, ok := r.early["run-0"]; ok {
		t.Fatal("the oldest early cancel should have been dropped")
	}
	if !r.takeEarlyLocked(fmt.Sprintf("run-%d", maxEarlyCancels+9), now) || r.takeEarlyLocked(fmt.Sprintf("run-%d", maxEarlyCancels+9), now) {
		t.Fatal("an early cancel must be taken once")
	}
	r.early = map[string]time.Time{"run-old": now.Add(-earlyCancelTTL - time.Second)}
	if r.takeEarlyLocked("run-old", now) {
		t.Fatal("an expired early cancel must not stop a job")
	}
}

func TestCheckNoNetworkSeesInterfaces(t *testing.T) {
	// On a normal test host there is at least one non-loopback interface; inside the sandbox
	// container (network_mode: none) there is none. Either way the function must not panic.
	_ = CheckNoNetwork()
}

// ref is an inputs[] entry for content.
func ref(path string, content []byte) map[string]any {
	id := sum([]byte(path))[:32]
	return map[string]any{"path": path, "sha256": sum(content), "bytes": float64(len(content)), "file_id": id}
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestInputsByReference(t *testing.T) {
	lim := DefaultLimits()
	a, b := []byte("alpha\n"), []byte("bravo")
	body := map[string]any{"job_id": "in1", "steps": steps([]string{"cat", "in/a.txt", "b.txt", "inline.txt"}),
		"files":  []any{file(t, "inline.txt", []byte("inline\n"))},
		"inputs": []any{ref("in/a.txt", a), ref("b.txt", b)}}
	j := mustJob(t, body, lim)
	if len(j.Inputs) != 2 || len(j.Files) != 1 {
		t.Fatalf("parsed: %d inputs, %d files", len(j.Inputs), len(j.Files))
	}
	// SECURITY: the node can withhold or change content; both are refused (CWE-345).
	bad := map[string][]string{
		"missing":       nil,
		"one short":     {b64(a)},
		"one extra":     {b64(a), b64(b), b64(b)},
		"swapped":       {b64(b), b64(a)},
		"changed":       {b64([]byte("alphA\n")), b64(b)},
		"longer":        {b64(append(append([]byte{}, a...), 'x')), b64(b)},
		"not base64":    {"%%%", b64(b)},
		"padded wrong":  {b64(a), strings.TrimRight(b64(b), "=")},
		"way too large": {b64(bytes.Repeat([]byte("x"), 1<<16)), b64(b)},
	}
	for name, data := range bad {
		jb := mustJob(t, body, lim)
		if err := jb.SupplyInputs(data); err == nil || !strings.Contains(err.Error(), "invalid run_job") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := j.SupplyInputs([]string{b64(a), b64(b)}); err != nil {
		t.Fatal(err)
	}
	if len(j.Files) != 3 || j.Files[0].Path != "b.txt" || j.Files[1].Path != "in/a.txt" || j.Files[2].Path != "inline.txt" {
		t.Fatalf("files after supply = %v", j.Files)
	}
	ev, err := newRunner(t).Run(context.Background(), j)
	if err != nil || ev.Status != "succeeded" || ev.Steps[0].Stdout != "alpha\nbravoinline\n" {
		t.Fatalf("run: %v %+v", err, ev)
	}
	// Hostile lists.
	refusals := map[string]any{
		"not a list":         "x",
		"not an object":      []any{"x"},
		"absolute":           []any{ref("/etc/passwd", a)},
		"traversal":          []any{ref("../a", a)},
		"not canonical":      []any{ref("in//a.txt", a)},
		"trailing slash":     []any{ref("in/", a)},
		"empty":              []any{ref("", a)},
		"repeats":            []any{ref("x", a), ref("x", b)},
		"repeats a file":     []any{ref("inline.txt", a)},
		"file and directory": []any{ref("inline.txt/x", a)},
		"bad digest":         []any{map[string]any{"path": "x", "sha256": "ABC", "bytes": 1.0, "file_id": strings.Repeat("a", 32)}},
		"bad id":             []any{map[string]any{"path": "x", "sha256": sum(a), "bytes": 1.0, "file_id": "../x"}},
		"fraction":           []any{map[string]any{"path": "x", "sha256": sum(a), "bytes": 1.5, "file_id": strings.Repeat("a", 32)}},
		"negative":           []any{map[string]any{"path": "x", "sha256": sum(a), "bytes": -1.0, "file_id": strings.Repeat("a", 32)}},
		"over budget":        []any{map[string]any{"path": "x", "sha256": sum(a), "bytes": float64(lim.MaxFilesBytes), "file_id": strings.Repeat("a", 32)}},
	}
	for name, v := range refusals {
		bb := map[string]any{"job_id": "in2", "steps": steps([]string{"true"}), "files": []any{file(t, "inline.txt", []byte("inline\n"))}, "inputs": v}
		if _, err := ParseJob(bb, lim); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Files and inputs share one count.
	small := lim
	small.MaxFiles = 2
	bb := map[string]any{"job_id": "in3", "steps": steps([]string{"true"}), "files": []any{file(t, "f", a)}, "inputs": []any{ref("x", a), ref("y", b)}}
	if _, err := ParseJob(bb, small); err == nil {
		t.Error("count limit shared by files and inputs not applied")
	}
}

func TestServerSuppliesInputs(t *testing.T) {
	g := newGW()
	srv := &Server{Runner: newRunner(t), Verifier: node.NewEnvelopeVerifier(g.id, g.pub), Network: "none"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	content := []byte("from the gateway\n")
	job := func(id string, inputs ...any) *node.Envelope {
		return g.envelope(map[string]any{"command_id": id, "type": "run_job", "run_job": map[string]any{
			"job_id": "run-" + id, "steps": steps([]string{"cat", "in.txt"}), "inputs": inputs, "input_grant": strings.Repeat("a", 64)}}, g.id)
	}
	send := func(env *node.Envelope, data any) (int, map[string]any) {
		b, _ := json.Marshal(map[string]any{"envelope": env, "input_data": data})
		res, err := http.Post(ts.URL+"/v1/sandbox/run", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(res.Body).Decode(&m)
		return res.StatusCode, m
	}
	st, m := send(job("s1", ref("in.txt", content)), []string{b64(content)})
	if st != 200 || m["evidence"].(map[string]any)["steps"].([]any)[0].(map[string]any)["stdout"] != string(content) {
		t.Fatalf("with inputs: %d %v", st, m)
	}
	// Content that does not match, missing content, and content for a job without inputs.
	if st, m = send(job("s2", ref("in.txt", content)), []string{b64([]byte("forged\n"))}); st != 400 {
		t.Fatalf("forged content: %d %v", st, m)
	}
	if st, _ = send(job("s3", ref("in.txt", content)), nil); st != 400 {
		t.Fatalf("missing content: %d", st)
	}
	if st, _ = send(job("s4"), []string{b64(content)}); st != 400 {
		t.Fatalf("content without inputs: %d", st)
	}
	// Info lists the features (sessions are on with the default limits).
	if f, _ := srv.Info()["features"].([]string); len(f) != 3 || f[0] != "inputs_v1" || f[1] != "workspace_v1" || f[2] != SessionFeature {
		t.Fatalf("features = %v", srv.Info()["features"])
	}
}

// wsFile is one workspace_files entry.
func wsFile(path string, content []byte) WorkspaceFile {
	return WorkspaceFile{Path: path, Data: b64(content)}
}

// wsBody is a run_job body with a signed workspace of at most maxFiles files and maxBytes bytes.
func wsBody(id string, maxFiles, maxBytes float64, argv ...string) map[string]any {
	return map[string]any{"job_id": id, "steps": steps(argv), "workspace": map[string]any{
		"workspace_id": "prj-" + strings.Repeat("a", 32), "max_files": maxFiles, "max_bytes": maxBytes}}
}

// TestWorkspaceSnapshot covers run_job.workspace (phase 5 sandbox tools): the signed bounds,
// the snapshot checks, the manifest in the evidence, and a run on the snapshot.
func TestWorkspaceSnapshot(t *testing.T) {
	lim := DefaultLimits()
	src, readme := []byte("print('hi')\n"), []byte("# notes\n")
	j := mustJob(t, wsBody("ws1", 8, 1024, "cat", "src/main.py"), lim)
	if j.Workspace == nil || j.Workspace.MaxFiles != 8 || j.Workspace.MaxBytes != 1024 {
		t.Fatalf("workspace = %+v", j.Workspace)
	}
	if err := j.SupplyWorkspace([]WorkspaceFile{wsFile("src/main.py", src), wsFile("README.md", readme)}); err != nil {
		t.Fatal(err)
	}
	// The manifest uses the workspace-sync formula: path, sha256, size, newline-separated, in path order.
	want := sha256.Sum256([]byte("README.md\n" + sum(readme) + "\n8\nsrc/main.py\n" + sum(src) + "\n12\n"))
	if s := j.Snapshot; s == nil || s.Files != 2 || s.Bytes != 20 || s.Manifest != hex.EncodeToString(want[:]) || s.ID != "prj-"+strings.Repeat("a", 32) {
		t.Fatalf("snapshot = %+v", j.Snapshot)
	}
	ev, err := newRunner(t).Run(context.Background(), j)
	if err != nil || ev.Status != "succeeded" || ev.Steps[0].Stdout != string(src) || ev.Workspace != j.Snapshot {
		t.Fatalf("run: %v %+v", err, ev)
	}
	// An empty copy is a valid snapshot.
	je := mustJob(t, wsBody("ws2", 8, 1024, "true"), lim)
	if err := je.SupplyWorkspace([]WorkspaceFile{}); err != nil || je.Snapshot.Files != 0 {
		t.Fatalf("empty snapshot: %v %+v", err, je.Snapshot)
	}
	// Signed bounds and the operator's switch.
	off := lim
	off.MaxWorkspaceFiles = 0
	for name, c := range map[string]struct {
		body map[string]any
		lim  Limits
	}{
		"not an object": {map[string]any{"job_id": "x", "steps": steps([]string{"true"}), "workspace": "prj"}, lim},
		"bad id": {func() map[string]any {
			b := wsBody("x", 1, 1, "true")
			b["workspace"].(map[string]any)["workspace_id"] = "../etc"
			return b
		}(), lim},
		"node folder id": {func() map[string]any {
			b := wsBody("x", 1, 1, "true")
			b["workspace"].(map[string]any)["workspace_id"] = ".meta"
			return b
		}(), lim},
		"too many files": {wsBody("x", float64(lim.MaxWorkspaceFiles+1), 1, "true"), lim},
		"too many bytes": {wsBody("x", 1, float64(lim.MaxWorkspaceBytes+1), "true"), lim},
		"zero files":     {wsBody("x", 0, 1, "true"), lim},
		"fraction":       {wsBody("x", 1.5, 1, "true"), lim},
		"snapshots off":  {wsBody("x", 1, 1, "true"), off},
	} {
		if _, err := ParseJob(c.body, c.lim); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Hostile snapshots: each is refused and nothing is added to the job's files.
	big := bytes.Repeat([]byte("x"), 600)
	for name, files := range map[string][]WorkspaceFile{
		"over the count":     {wsFile("a", src), wsFile("b", src), wsFile("c", src)},
		"over the bytes":     {wsFile("a", big), wsFile("b", big)},
		"one over the bytes": {wsFile("a", bytes.Repeat([]byte("x"), 1025))},
		"absolute":           {wsFile("/etc/passwd", src)},
		"traversal":          {wsFile("../x", src)},
		"not canonical":      {wsFile("src//main.py", src)},
		"trailing slash":     {wsFile("src/", src)},
		"empty path":         {wsFile("", src)},
		"dot":                {wsFile("./x", src)},
		"non-ASCII":          {wsFile("caf\u00e9.txt", src)},
		"backslash":          {wsFile("a\\b", src)},
		"repeats":            {wsFile("a", src), wsFile("a", readme)},
		"file and folder":    {wsFile("a", src), wsFile("a/b", readme)},
		"folder then file":   {wsFile("a/b/c", src), wsFile("a/b", readme)},
		"not base64":         {{Path: "a", Data: "%%%"}},
		"padded wrong":       {{Path: "a", Data: strings.TrimRight(b64([]byte("ab")), "=")}},
	} {
		jb := mustJob(t, wsBody("x", 2, 1024, "true"), lim)
		if err := jb.SupplyWorkspace(files); err == nil || !strings.Contains(err.Error(), "invalid run_job") || len(jb.Files) != 0 || jb.Snapshot != nil {
			t.Errorf("%s: %v (files %d)", name, err, len(jb.Files))
		}
	}
	// A snapshot can never replace or nest under a signed input or inline file (CWE-345).
	in := []byte("signed\n")
	for name, p := range map[string]string{"same path as a file": "inline.txt", "same path as an input": "in/a.txt",
		"under a file": "inline.txt/x", "folder of an input": "in/a.txt/y", "parent of an input": "in"} {
		b := wsBody("x", 4, 1024, "true")
		b["files"] = []any{file(t, "inline.txt", in)}
		b["inputs"] = []any{ref("in/a.txt", in)}
		b["input_grant"] = strings.Repeat("a", 64)
		jb := mustJob(t, b, lim)
		if err := jb.SupplyInputs([]string{b64(in)}); err != nil {
			t.Fatal(err)
		}
		if err := jb.SupplyWorkspace([]WorkspaceFile{wsFile(p, src)}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Content for a job that signed no workspace.
	plain := mustJob(t, map[string]any{"job_id": "x", "steps": steps([]string{"true"})}, lim)
	if err := plain.SupplyWorkspace([]WorkspaceFile{wsFile("a", src)}); err == nil {
		t.Error("snapshot without a signed workspace accepted")
	}
}

// TestServerWorkspaceSnapshot checks the socket API: a signed workspace needs its snapshot, and
// a snapshot needs a signed workspace.
func TestServerWorkspaceSnapshot(t *testing.T) {
	g := newGW()
	srv := &Server{Runner: newRunner(t), Verifier: node.NewEnvelopeVerifier(g.id, g.pub), Network: "none"}
	ts := httptest.NewServer(srv)
	defer ts.Close()
	content := []byte("from the copy\n")
	job := func(id string, withWS bool) *node.Envelope {
		b := map[string]any{"job_id": "run-" + id, "steps": steps([]string{"cat", "notes.txt"})}
		if withWS {
			b = wsBody("run-"+id, 4, 4096, "cat", "notes.txt")
		}
		return g.envelope(map[string]any{"command_id": id, "type": "run_job", "run_job": b}, g.id)
	}
	send := func(env *node.Envelope, files any) (int, map[string]any) {
		req := map[string]any{"envelope": env}
		if files != nil {
			req["workspace_files"] = files
		}
		b, _ := json.Marshal(req)
		res, err := http.Post(ts.URL+"/v1/sandbox/run", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(res.Body).Decode(&m)
		return res.StatusCode, m
	}
	st, m := send(job("w1", true), []WorkspaceFile{wsFile("notes.txt", content)})
	ev, _ := m["evidence"].(map[string]any)
	ws, _ := ev["workspace"].(map[string]any)
	if st != 200 || ev["steps"].([]any)[0].(map[string]any)["stdout"] != string(content) || ws["files"] != 1.0 || ws["bytes"] != float64(len(content)) {
		t.Fatalf("with a snapshot: %d %v", st, m)
	}
	if st, m = send(job("w2", true), nil); st != 400 {
		t.Fatalf("signed workspace without a snapshot: %d %v", st, m)
	}
	if st, m = send(job("w3", false), []WorkspaceFile{wsFile("notes.txt", content)}); st != 400 {
		t.Fatalf("snapshot without a signed workspace: %d %v", st, m)
	}
	if st, m = send(job("w4", true), []WorkspaceFile{}); st != 200 || m["evidence"].(map[string]any)["status"] != "failed" {
		t.Fatalf("empty snapshot (cat finds nothing): %d %v", st, m)
	}
	if l, _ := srv.Info()["limits"].(map[string]any); l["max_workspace_files"] != 4096 || l["max_workspace_bytes"] != int64(32<<20) {
		t.Fatalf("limits = %v", srv.Info()["limits"])
	}
}
