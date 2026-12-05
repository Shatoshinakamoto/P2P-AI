package main

// main_test.go -- tests of the p2pai command against an httptest gateway.
//
// What it checks: settings from flags, environment and a key file (with the permission warning);
// that there is no --key flag; exit codes 0, 1 and 2; that the key never appears in any output;
// chat (whole, streamed, from stdin) with terminal escape sequences removed unless --raw; models,
// usage, files (upload, list, download to a new file only, refusing an existing one) and projects;
// run from a request file (unknown fields refused) and from argv.
// SECURITY: CWE-214, CWE-276, CWE-150, CWE-59, CWE-532.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const key = "p2p-cli-0123456789abcdef0123456789abcdef"

// licT records the licence field of chat bodies so the --licence flag tests can assert the
// CLI passed its values through to the wire unchanged (narrow-only, CWE-863).
type licT struct {
	*testing.T
	licence map[string]any
}

// fakeGateway answers the routes the CLI uses. When lc is non-nil, the licence field of a chat
// body is recorded in lc.licence so a test can assert the CLI's --licence flags reached the wire
// unchanged.
func fakeGateway(t *testing.T, lc *licT) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":{"message":"invalid key","code":"unauthenticated"}}`))
			return
		}
		switch {
		case r.URL.Path == "/health":
			w.Write([]byte(`{"status":"ok","nodes_online":2}`))
		case r.URL.Path == "/v1/models":
			w.Write([]byte(`{"data":[{"id":"a:1b"},{"id":"b:7b\u001b[2J"}]}`))
		case r.URL.Path == "/v1/chat/completions":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			if lc != nil {
				if l, ok := b["licence"].(map[string]any); ok {
					lc.licence = l
				}
			}
			msgs := b["messages"].([]any)
			last := msgs[len(msgs)-1].(map[string]any)["content"].(string)
			if b["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				for _, p := range []string{"echo:", last, "\u001b]0;pwned\u0007"} {
					c, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": p}}}})
					w.Write([]byte("data: " + string(c) + "\n\n"))
				}
				w.Write([]byte("data: [DONE]\n\n"))
				return
			}
			c, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "echo:" + last + "\u001b[31m"}}}})
			w.Write(c)
		case r.URL.Path == "/v1/usage":
			w.Write([]byte(`{"key_id":"k1","role":"user","period":"2026-11","total_tokens":12,"prompt_tokens":8,"completion_tokens":4,"requests":3,"monthly_cap":100,"remaining":88}`))
		case r.URL.Path == "/v1/files" && r.Method == "POST":
			r.ParseMultipartForm(1 << 20)
			_, fh, _ := r.FormFile("file")
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"id": strings.Repeat("f", 32), "filename": fh.Filename, "state": "available"})
		case r.URL.Path == "/v1/files":
			w.Write([]byte(`{"data":[{"id":"` + strings.Repeat("f", 32) + `","bytes":5,"state":"available","filename":"a.txt"}]}`))
		case strings.HasSuffix(r.URL.Path, "/content"):
			w.Write([]byte("hello"))
		case r.URL.Path == "/v1/projects" && r.Method == "POST":
			w.WriteHeader(201)
			w.Write([]byte(`{"id":"` + strings.Repeat("1", 32) + `","name":"demo","role":"owner"}`))
		case r.URL.Path == "/v1/projects":
			w.Write([]byte(`{"data":[{"id":"p1","name":"demo","role":"owner"}]}`))
		case r.URL.Path == "/v1/runs":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			st := "succeeded"
			if steps := b["steps"].([]any); steps[0].(map[string]any)["argv"].([]any)[0] == "false" {
				st = "failed"
			}
			json.NewEncoder(w).Encode(map[string]any{"status": st, "job_id": "run-1"})
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"message":"not found","code":"not_found"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type result struct {
	code     int
	out, err string
}

func runCLI(t *testing.T, env map[string]string, stdin string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, func(k string) string { return env[k] }, strings.NewReader(stdin), &out, &errb)
	r := result{code, out.String(), errb.String()}
	// SECURITY: the key never appears in any output (CWE-532).
	if strings.Contains(r.out+r.err, key) {
		t.Fatalf("the key was printed: %+v", r)
	}
	return r
}

func TestSettings(t *testing.T) {
	srv := fakeGateway(t, nil)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key}
	if r := runCLI(t, env, "", "health"); r.code != 0 || r.out != "ok, 2 node(s) online\n" {
		t.Fatalf("health: %+v", r)
	}
	if r := runCLI(t, nil, "", "version"); r.code != 0 || !strings.HasPrefix(r.out, "p2pai ") {
		t.Fatalf("version: %+v", r)
	}
	if r := runCLI(t, nil, "", "-h"); r.code != 0 || !strings.Contains(r.out, "Commands:") {
		t.Fatalf("help: %+v", r)
	}
	// SECURITY: no --key flag (CWE-214).
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL}, "", "--key", key, "health"); r.code != 2 {
		t.Fatalf("--key accepted: %+v", r)
	}
	if r := runCLI(t, map[string]string{"P2P_AI_KEY": key}, "", "health"); r.code != 2 || !strings.Contains(r.err, "P2P_AI_URL") {
		t.Fatalf("no URL: %+v", r)
	}
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL}, "", "health"); r.code != 2 {
		t.Fatalf("no key: %+v", r)
	}
	if r := runCLI(t, map[string]string{"P2P_AI_URL": "http://gw.example", "P2P_AI_KEY": key}, "", "health"); r.code != 2 || !strings.Contains(r.err, "https") {
		t.Fatalf("plain http off loopback: %+v", r)
	}
	if r := runCLI(t, env, "", "nope"); r.code != 2 {
		t.Fatalf("unknown command: %+v", r)
	}
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": "p2p-wrong"}, "", "usage"); r.code != 1 || !strings.Contains(r.err, "401 (unauthenticated)") {
		t.Fatalf("bad key: %+v", r)
	}
	// Key file: used, and a file others can read is reported.
	dir := t.TempDir()
	kf := filepath.Join(dir, "key")
	os.WriteFile(kf, []byte(key+"\n"), 0o600)
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL}, "", "--key-file", kf, "usage"); r.code != 0 || strings.Contains(r.err, "WARNING") ||
		!strings.Contains(r.out, "12 tokens") || !strings.Contains(r.out, "88 left") {
		t.Fatalf("key file: %+v", r)
	}
	if runtime.GOOS != "windows" {
		os.Chmod(kf, 0o644)
		if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY_FILE": kf}, "", "usage"); r.code != 0 || !strings.Contains(r.err, "chmod 600") {
			t.Fatalf("readable key file: %+v", r)
		}
	}
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL}, "", "--key-file", dir, "usage"); r.code != 2 {
		t.Fatalf("directory as key file: %+v", r)
	}
	big := filepath.Join(dir, "big")
	os.WriteFile(big, bytes.Repeat([]byte("k"), maxKeyFile+1), 0o600)
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL}, "", "--key-file", big, "usage"); r.code != 2 {
		t.Fatalf("big key file: %+v", r)
	}
}

func TestChatAndModels(t *testing.T) {
	srv := fakeGateway(t, nil)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key, "P2P_AI_MODEL": "a:1b"}
	// SECURITY: escape sequences from the gateway are removed (CWE-150).
	r := runCLI(t, env, "", "models")
	if r.code != 0 || r.out != "a:1b\nb:7b[2J\n" {
		t.Fatalf("models: %q", r.out)
	}
	r = runCLI(t, env, "", "chat", "hi", "there")
	if r.code != 0 || r.out != "echo:hi there[31m\n" {
		t.Fatalf("chat: %q", r.out)
	}
	r = runCLI(t, env, "", "--raw", "chat", "x")
	if r.code != 0 || !strings.Contains(r.out, "\x1b[31m") {
		t.Fatalf("raw chat: %q", r.out)
	}
	r = runCLI(t, env, "from stdin", "chat", "--stream", "-s", "be brief")
	if r.code != 0 || r.out != "echo:from stdin]0;pwned\n" {
		t.Fatalf("stream: %q", r.out)
	}
	r = runCLI(t, env, "", "--json", "chat", "--stream", "q")
	if r.code != 0 || strings.Count(r.out, "\n") != 3 || strings.Contains(r.out, "\x1b") {
		t.Fatalf("json stream: %q", r.out)
	}
	if r = runCLI(t, map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key}, "", "chat", "x"); r.code != 2 {
		t.Fatalf("no model: %+v", r)
	}
	if r = runCLI(t, env, "  ", "chat"); r.code != 2 {
		t.Fatalf("empty prompt: %+v", r)
	}
	if r = runCLI(t, env, "", "--json", "models"); r.code != 0 || !strings.Contains(r.out, `"id": "a:1b"`) {
		t.Fatalf("json models: %q", r.out)
	}
}

func TestFilesProjectsRun(t *testing.T) {
	srv := fakeGateway(t, nil)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key}
	dir := t.TempDir()
	in := filepath.Join(dir, "in.txt")
	os.WriteFile(in, []byte("hello"), 0o600)
	fid := strings.Repeat("f", 32)
	if r := runCLI(t, env, "", "files", "upload", in); r.code != 0 || r.out != fid+"\n" {
		t.Fatalf("upload: %+v", r)
	}
	if r := runCLI(t, env, "", "files", "list"); r.code != 0 || !strings.Contains(r.out, "a.txt") {
		t.Fatalf("list: %+v", r)
	}
	out := filepath.Join(dir, "out.txt")
	if r := runCLI(t, env, "", "files", "download", fid, "-o", out); r.code != 0 {
		t.Fatalf("download: %+v", r)
	}
	if b, _ := os.ReadFile(out); string(b) != "hello" {
		t.Fatalf("downloaded %q", b)
	}
	if st, _ := os.Stat(out); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode())
	}
	// SECURITY: an existing file (or a link) is never written through (CWE-59).
	if r := runCLI(t, env, "", "files", "download", "-o", out, fid); r.code != 2 || !strings.Contains(r.err, "exists") {
		t.Fatalf("existing output: %+v", r)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link")
		target := filepath.Join(dir, "target")
		os.Symlink(target, link)
		if r := runCLI(t, env, "", "files", "download", fid, "-o", link); r.code != 2 {
			t.Fatalf("symlink output: %+v", r)
		}
		if _, err := os.Stat(target); err == nil {
			t.Fatal("written through a dangling link")
		}
	}
	// A failed download leaves no file.
	bad := filepath.Join(dir, "bad.txt")
	if r := runCLI(t, map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": "p2p-wrong"}, "", "files", "download", fid, "-o", bad); r.code != 1 {
		t.Fatalf("failed download: %+v", r)
	}
	if _, err := os.Stat(bad); err == nil {
		t.Fatal("a failed download left a file")
	}
	if r := runCLI(t, env, "", "files", "download", fid, "-o", "-"); r.code != 0 || r.out != "hello" {
		t.Fatalf("download to stdout: %+v", r)
	}
	if r := runCLI(t, env, "", "files", "get", "../x"); r.code != 1 || !strings.Contains(r.err, "invalid id") {
		t.Fatalf("bad id: %+v", r)
	}
	if r := runCLI(t, env, "", "projects", "create", "demo", "--description", "d"); r.code != 0 || r.out != strings.Repeat("1", 32)+"\n" {
		t.Fatalf("create: %+v", r)
	}
	if r := runCLI(t, env, "", "projects", "list"); r.code != 0 || r.out != "p1\towner\tdemo\n" {
		t.Fatalf("projects: %+v", r)
	}
	if r := runCLI(t, env, "", "run", "--", "echo", "hi"); r.code != 0 || !strings.Contains(r.out, "succeeded") {
		t.Fatalf("run: %+v", r)
	}
	if r := runCLI(t, env, "", "run", "--", "false"); r.code != 1 || !strings.Contains(r.err, "status failed") {
		t.Fatalf("failed run: %+v", r)
	}
	rf := filepath.Join(dir, "run.json")
	os.WriteFile(rf, []byte(`{"steps":[{"argv":["true"]}],"wall_s":10}`), 0o600)
	if r := runCLI(t, env, "", "run", "-f", rf); r.code != 0 {
		t.Fatalf("run -f: %+v", r)
	}
	os.WriteFile(rf, []byte(`{"steps":[{"argv":["true"]}],"wal_s":10}`), 0o600)
	if r := runCLI(t, env, "", "run", "-f", rf); r.code != 2 {
		t.Fatalf("unknown field accepted: %+v", r)
	}
	if r := runCLI(t, env, "", "run", "--wall", "0", "--", "x"); r.code != 2 {
		t.Fatalf("bad wall: %+v", r)
	}
}

// TestChatLicenceFlags exercises the --licence flags end to end: the repeatable
// --licence/--licence-required/--licence-deny-use/--licence-unknown flags must be merged into
// the request's "licence" map exactly, and the gateway sees no licence when none was given.
//
// SECURITY: the CLI builds a narrow-only override; it never rewrites or sanitises the values
// (that is the gateway's job, parseLicenceConstraint), it only passes them through. The test
// asserts the client did not accidentally drop or re-quote a value (CWE-863, NIST AC-3/AC-6).
func TestChatLicenceFlags(t *testing.T) {
	lc := &licT{T: t}
	srv := fakeGateway(t, lc)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key, "P2P_AI_MODEL": "a:1b"}
	if r := runCLI(t, env, "", "chat", "-m", "a:1b", "hi"); r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	if lc.licence != nil {
		t.Fatalf("licence must be absent when no flag is given: %v", lc.licence)
	}
	if r := runCLI(t, env, "", "chat", "-m", "a:1b", "--licence", "mit", "--licence", "apache-2.0", "hi"); r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	if got := lc.licence["accepted"]; len(got.([]any)) != 2 || got.([]any)[0] != "mit" || got.([]any)[1] != "apache-2.0" {
		t.Fatalf("accepted = %v, want [mit apache-2.0]", got)
	}
	if r := runCLI(t, env, "", "chat", "-m", "a:1b", "--licence-required", "mit", "--licence-deny-use", "train", "--licence-unknown", "stop", "hi"); r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	if got := lc.licence["required_licences"]; len(got.([]any)) != 1 || got.([]any)[0] != "mit" {
		t.Fatalf("required_licences = %v", got)
	}
	if got := lc.licence["deny_use"]; len(got.([]any)) != 1 || got.([]any)[0] != "train" {
		t.Fatalf("deny_use = %v", got)
	}
	if got := lc.licence["unknown"]; got != "stop" {
		t.Fatalf("unknown = %v, want stop", got)
	}
}

// TestChatLicenceUnknownRejectsBadValue: an unrecognised --licence-unknown value is dropped
// (it cannot silently become permissive) while the rest of the request still succeeds. The
// gateway would reject an invalid value too; the client just must not emit a value that could
// be misread as "allow".
func TestChatLicenceUnknownRejectsBadValue(t *testing.T) {
	lc := &licT{T: t}
	srv := fakeGateway(t, lc)
	env := map[string]string{"P2P_AI_URL": srv.URL, "P2P_AI_KEY": key, "P2P_AI_MODEL": "a:1b"}
	if r := runCLI(t, env, "", "chat", "-m", "a:1b", "--licence-unknown", "permissive", "hi"); r.code != 0 {
		t.Fatalf("chat: %+v", r)
	}
	if _, ok := lc.licence["unknown"]; ok {
		t.Fatalf("an invalid --licence-unknown must not be sent: %v", lc.licence)
	}
}
