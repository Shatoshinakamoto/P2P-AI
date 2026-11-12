package p2pai

// client_test.go -- tests of the p2pai client against httptest gateways (plain and TLS).
//
// What it checks: the URL, key and option checks of New; the headers sent; the error format and
// that no error holds the key; redirects are not followed; the response, SSE line and download
// caps; streamed chat (comments, chunks, [DONE], error events, a cut stream); id allow-lists
// (nothing is sent for a bad id); multipart upload; download digest checks; TLS with a private CA,
// without it, and with a server below TLS 1.2; Raw path checks.
// SECURITY: CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-400, CWE-345, CWE-532, CWE-117.

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

const testKey = "p2p-test-0123456789abcdef0123456789abcdef"

func newTest(t *testing.T, h http.HandlerFunc, o Options) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(srv.URL, testKey, o)
	if err != nil {
		t.Fatal(err)
	}
	return c, srv
}

func TestNewChecks(t *testing.T) {
	ok := []string{"https://gw.example:8080", "http://127.0.0.1:8080", "http://[::1]:1/", "http://localhost:9/base/"}
	for _, u := range ok {
		if _, err := New(u, testKey, Options{}); err != nil {
			t.Errorf("%s refused: %v", u, err)
		}
	}
	bad := []string{"", "gw.example", "ftp://gw.example", "http://gw.example", "http://10.0.0.1:8080",
		"https://user:pw@gw.example", "https://gw.example/?a=1", "https://gw.example/#x", "http://127.0.0.2.example"}
	for _, u := range bad {
		if _, err := New(u, testKey, Options{}); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	// DEV ONLY opt-in.
	if _, err := New("http://gw.example", testKey, Options{AllowInsecureHTTP: true}); err != nil {
		t.Errorf("AllowInsecureHTTP: %v", err)
	}
	for _, k := range []string{"", "a\r\nX-Evil: 1", "a b", strings.Repeat("k", 513), "kéy"} {
		_, err := New("https://gw.example", k, Options{})
		if err == nil {
			t.Errorf("key %q accepted", k)
		} else if k != "" && strings.Contains(err.Error(), k) {
			t.Errorf("the error echoes the key: %v", err)
		}
	}
	if _, err := New("https://gw.example", testKey, Options{Trust: "root"}); err == nil {
		t.Error("bad trust accepted")
	}
	if _, err := New("https://gw.example", testKey, Options{CAFile: filepath.Join(t.TempDir(), "none.pem")}); err == nil {
		t.Error("missing CA file accepted")
	}
	empty := filepath.Join(t.TempDir(), "empty.pem")
	os.WriteFile(empty, []byte("not a cert"), 0o600)
	if _, err := New("https://gw.example", testKey, Options{CAFile: empty}); err == nil {
		t.Error("CA file without a certificate accepted")
	}
	if _, err := New("https://gw.example", testKey, Options{UserAgent: "a\nb"}); err == nil {
		t.Error("bad user agent accepted")
	}
	c, _ := New("https://gw.example/x/", testKey, Options{})
	if s := fmt.Sprint(c); strings.Contains(s, testKey) || c.BaseURL() != "https://gw.example/x" {
		t.Errorf("String/BaseURL: %s %s", s, c.BaseURL())
	}
}

func TestHeadersAndBasePath(t *testing.T) {
	var got http.Header
	var path string
	c, srv := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		got, path = r.Header.Clone(), r.URL.Path
		w.Write([]byte(`{"status":"ok","nodes_online":3}`))
	}, Options{})
	h, err := c.Health(context.Background())
	if err != nil || h.NodesOnline != 3 || h.Status != "ok" {
		t.Fatalf("health: %v %v", h, err)
	}
	if got.Get("Authorization") != "Bearer "+testKey || !strings.HasPrefix(got.Get("User-Agent"), "p2pai-go/") || got.Get("X-P2P-Trust") != "" {
		t.Fatalf("headers: %v", got)
	}
	c2, _ := New(srv.URL+"/prefix/", testKey, Options{Trust: "private", UserAgent: "app/1"})
	c2.Health(context.Background())
	if path != "/prefix/health" || got.Get("X-P2P-Trust") != "private" || !strings.HasPrefix(got.Get("User-Agent"), "app/1 p2pai-go/") {
		t.Fatalf("prefix %s trust %q ua %q", path, got.Get("X-P2P-Trust"), got.Get("User-Agent"))
	}
}

func TestAPIError(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", "req-0123456789abcdef")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(429)
		w.Write([]byte(`{"error":{"message":"quota\u001b[31m exceeded\nforged line","type":"rate_limit","code":"quota_exceeded"}}`))
	}, Options{})
	_, err := c.Usage(context.Background())
	var ae *APIError
	if !errors.As(err, &ae) {
		t.Fatalf("not an APIError: %v", err)
	}
	if ae.Status != 429 || ae.Code != "quota_exceeded" || ae.RetryAfter != 30 || ae.RequestID != "req-0123456789abcdef" {
		t.Fatalf("%+v", ae)
	}
	// SECURITY: control characters are removed and the key is never in the error (CWE-117, CWE-532).
	if strings.ContainsAny(ae.Message, "\x1b\n") || strings.Contains(err.Error(), testKey) {
		t.Fatalf("error text: %q", err.Error())
	}
	// The older {"error":"text"} form and a body that is not JSON.
	c2, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/usage" {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"invalid key"}`))
			return
		}
		w.WriteHeader(502)
		w.Write([]byte("<html>bad gateway</html>"))
	}, Options{})
	if _, err := c2.Usage(context.Background()); !errors.As(err, &ae) || ae.Status != 401 || ae.Message != "invalid key" {
		t.Fatalf("string error: %v", err)
	}
	if _, err := c2.Models(context.Background()); !errors.As(err, &ae) || ae.Status != 502 || ae.Message != "" {
		t.Fatalf("html error: %v", err)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var leaked atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked.Add(1)
	}))
	defer other.Close()
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/steal", http.StatusFound)
	}, Options{})
	_, err := c.Models(context.Background())
	var ae *APIError
	if !errors.As(err, &ae) || ae.Status != 302 {
		t.Fatalf("redirect: %v", err)
	}
	if leaked.Load() != 0 {
		t.Fatal("the redirect was followed")
	}
}

func TestResponseCap(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"data":[{"id":"%s"}]}`, strings.Repeat("m", 2000))
	}, Options{MaxResponseBytes: 1024})
	if _, err := c.Models(context.Background()); err == nil || !strings.Contains(err.Error(), "MaxResponseBytes") {
		t.Fatalf("cap: %v", err)
	}
	c2, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"data":`)) }, Options{})
	if _, err := c2.Models(context.Background()); err == nil {
		t.Fatal("broken JSON accepted")
	}
}

func TestChat(t *testing.T) {
	var body map[string]any
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		json.NewDecoder(r.Body).Decode(&body)
		w.Write([]byte(`{"id":"c1","object":"chat.completion","model":"m:1b","choices":[{"index":0,"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`))
	}, Options{})
	temp := 0.2
	r, err := c.Chat(context.Background(), ChatRequest{Model: "m:1b", Temperature: &temp,
		Messages: []Message{{Role: "user", Content: "ping"}, {Role: "user", Parts: []map[string]any{{"type": "text", "text": "x"}}}},
		Extra:    map[string]any{"model": "evil", "stream": true, "p2p": map[string]any{"tools": "inline"}}})
	if err != nil || r.Text() != "pong" || r.Usage.TotalTokens != 4 {
		t.Fatalf("chat: %v %v", r, err)
	}
	// SECURITY: Extra cannot change the typed fields.
	if body["model"] != "m:1b" || body["stream"] != false || body["p2p"] == nil || body["temperature"] != 0.2 {
		t.Fatalf("body: %v", body)
	}
	msgs := body["messages"].([]any)
	if msgs[0].(map[string]any)["content"] != "ping" {
		t.Fatalf("string content: %v", msgs[0])
	}
	if _, isList := msgs[1].(map[string]any)["content"].([]any); !isList {
		t.Fatalf("parts content: %v", msgs[1])
	}
	var m Message
	if err := json.Unmarshal([]byte(`{"role":"user","content":[{"type":"text","text":"a"}]}`), &m); err != nil || len(m.Parts) != 1 {
		t.Fatalf("parts round trip: %v %v", m, err)
	}
}

func sse(lines ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		if b["stream"] != true || r.Header.Get("Accept") != "text/event-stream" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Request-Id", "req-s")
		for _, l := range lines {
			io.WriteString(w, l+"\n")
		}
	}
}

func readStream(t *testing.T, c *Client) (string, error) {
	t.Helper()
	s, err := c.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		return "", err
	}
	defer s.Close()
	var out strings.Builder
	for s.Next() {
		out.WriteString(s.Chunk().Text())
	}
	if s.RequestID() != "req-s" {
		t.Errorf("request id %q", s.RequestID())
	}
	return out.String(), s.Err()
}

func TestChatStream(t *testing.T) {
	chunk := func(s string) string {
		return `data: {"id":"c","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"` + s + `"}}]}`
	}
	c, _ := newTest(t, sse(`: p2p {"stage":"queued"}`, "", chunk("hel"), "", "event: x", "id: 4", chunk("lo"), "", "data: [DONE]", "", chunk("after")), Options{})
	if txt, err := readStream(t, c); err != nil || txt != "hello" {
		t.Fatalf("stream: %q %v", txt, err)
	}
	// An error event ends the stream with an APIError.
	c, _ = newTest(t, sse(chunk("a"), `data: {"error":{"message":"node lost","code":"upstream_error"}}`, chunk("b")), Options{})
	txt, err := readStream(t, c)
	var ae *APIError
	if txt != "a" || !errors.As(err, &ae) || ae.Code != "upstream_error" || ae.RequestID != "req-s" {
		t.Fatalf("error event: %q %v", txt, err)
	}
	// A stream cut before [DONE] is reported.
	c, _ = newTest(t, sse(chunk("a")), Options{})
	if _, err := readStream(t, c); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("cut stream: %v", err)
	}
	// SECURITY: a line over 1 MiB ends the stream (CWE-400).
	c, _ = newTest(t, sse("data: "+strings.Repeat("x", maxSSELine+10)), Options{})
	if _, err := readStream(t, c); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Fatalf("long line: %v", err)
	}
	c, _ = newTest(t, sse("data: {not json"), Options{})
	if _, err := readStream(t, c); err == nil {
		t.Fatal("bad JSON accepted")
	}
	// Not an event stream.
	c, _ = newTest(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) }, Options{})
	if _, err := readStream(t, c); err == nil {
		t.Fatal("JSON answer accepted as a stream")
	}
	// Close before the end is safe to repeat.
	c, _ = newTest(t, sse(chunk("a"), chunk("b"), "data: [DONE]"), Options{})
	s, err := c.ChatStream(context.Background(), ChatRequest{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	s.Next()
	s.Close()
	s.Close()
	if s.Next() {
		t.Fatal("Next after Close")
	}
}

func TestIDsAreCheckedBeforeSending(t *testing.T) {
	var hits atomic.Int32
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{}`))
	}, Options{})
	ctx := context.Background()
	for _, id := range []string{"", "../admin", "a/b", "a?b", "a%2fb", strings.Repeat("a", 129), "a b"} {
		if _, err := c.File(ctx, id); !errors.Is(err, ErrInvalidID) {
			t.Errorf("File(%q): %v", id, err)
		}
		if err := c.DeleteProject(ctx, id); !errors.Is(err, ErrInvalidID) {
			t.Errorf("DeleteProject(%q): %v", id, err)
		}
		if _, err := c.Job(ctx, id); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Job(%q): %v", id, err)
		}
		if _, err := c.DownloadFile(ctx, id, io.Discard); !errors.Is(err, ErrInvalidID) {
			t.Errorf("DownloadFile(%q): %v", id, err)
		}
	}
	for _, m := range []string{"", "../x", "a/../b", "m?x", "-m"} {
		if _, err := c.Model(ctx, m); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Model(%q): %v", m, err)
		}
	}
	for _, p := range []string{"/admin", "/v1/../admin", "/v1/x?y=1", "/v1/a%2f", "/v1//x", "v1/x"} {
		if _, err := c.Raw(ctx, "GET", p, nil, nil); err == nil {
			t.Errorf("Raw(%q) accepted", p)
		}
	}
	if _, err := c.Raw(ctx, "TRACE", "/v1/x", nil, nil); err == nil {
		t.Error("Raw TRACE accepted")
	}
	if hits.Load() != 0 {
		t.Fatalf("%d requests were sent for bad ids", hits.Load())
	}
	if _, err := c.Model(ctx, "library/qwen2.5:7b"); err != nil {
		t.Fatalf("a valid model name: %v", err)
	}
	if _, err := c.Raw(ctx, "GET", "/v1/toolkits", nil, nil); err != nil || hits.Load() != 2 {
		t.Fatalf("Raw: %v", err)
	}
}

func TestUploadFile(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			w.WriteHeader(400)
			return
		}
		f, fh, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(f)
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"id": strings.Repeat("a", 32), "object": "file", "bytes": len(b),
			"filename": fh.Filename, "purpose": r.FormValue("purpose"), "state": "available"})
	}, Options{})
	f, err := c.UploadFile(context.Background(), `..\dir/../notes.txt`, strings.NewReader("hello"), "assistants")
	if err != nil || f.Filename != "notes.txt" || f.Bytes != 5 || f.Purpose != "assistants" {
		t.Fatalf("upload: %+v %v", f, err)
	}
	for _, n := range []string{"", "/", "a\nb"} {
		if _, err := c.UploadFile(context.Background(), n, strings.NewReader("x"), ""); err == nil {
			t.Errorf("name %q accepted", n)
		}
	}
	// A reader error aborts the upload.
	if _, err := c.UploadFile(context.Background(), "x.txt", io.MultiReader(strings.NewReader("a"), errReader{}), ""); err == nil {
		t.Fatal("a failed reader still uploaded")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("disk error") }

func TestDownloadFile(t *testing.T) {
	content := "file content"
	sum := sha256.Sum256([]byte(content))
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/files/" + strings.Repeat("a", 32) + "/content":
			w.Header().Set("ETag", etag)
			io.WriteString(w, content)
		case "/v1/files/" + strings.Repeat("b", 32) + "/content":
			w.Header().Set("ETag", etag)
			io.WriteString(w, "tampered")
		default:
			io.WriteString(w, strings.Repeat("z", 100))
		}
	}, Options{MaxDownloadBytes: 50})
	var b strings.Builder
	if n, err := c.DownloadFile(context.Background(), strings.Repeat("a", 32), &b); err != nil || n != int64(len(content)) || b.String() != content {
		t.Fatalf("download: %d %v", n, err)
	}
	if _, err := c.DownloadFile(context.Background(), strings.Repeat("b", 32), io.Discard); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("tampered: %v", err)
	}
	if _, err := c.DownloadFile(context.Background(), strings.Repeat("c", 32), io.Discard); !errors.Is(err, ErrDownloadTooLarge) {
		t.Fatalf("too large: %v", err)
	}
}

func TestProjectsAndRuns(t *testing.T) {
	var runBody map[string]any
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/v1/projects":
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(map[string]any{"id": strings.Repeat("1", 32), "name": b["name"], "role": "owner", "members": map[string]any{}})
		case r.Method == "GET" && r.URL.Path == "/v1/projects":
			w.Write([]byte(`{"object":"list","data":[{"id":"p1","name":"a","role":"viewer"}]}`))
		case r.Method == "DELETE":
			w.Write([]byte(`{"deleted":true}`))
		case r.URL.Path == "/v1/runs":
			json.NewDecoder(r.Body).Decode(&runBody)
			w.Write([]byte(`{"job_id":"run-1","status":"succeeded"}`))
		default:
			w.WriteHeader(404)
		}
	}, Options{})
	ctx := context.Background()
	p, err := c.CreateProject(ctx, "demo", "")
	if err != nil || p.Name != "demo" || p.Role != "owner" {
		t.Fatalf("create: %+v %v", p, err)
	}
	if _, err := c.CreateProject(ctx, " ", ""); err == nil {
		t.Fatal("empty name accepted")
	}
	ps, err := c.Projects(ctx)
	if err != nil || len(ps) != 1 || ps[0].Role != "viewer" {
		t.Fatalf("list: %v %v", ps, err)
	}
	if err := c.DeleteProject(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Run(ctx, RunRequest{}); err == nil {
		t.Fatal("run without steps accepted")
	}
	out, err := c.Run(ctx, RunRequest{Steps: []RunStep{{Argv: []string{"echo", "hi"}}}, WallS: 30})
	if err != nil || out["status"] != "succeeded" || runBody["wall_s"] != 30.0 {
		t.Fatalf("run: %v %v %v", out, err, runBody)
	}
}

func TestTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"m:1b"}]}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.pem")
	os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0o600)
	c, err := New(srv.URL, testKey, Options{CAFile: ca})
	if err != nil {
		t.Fatal(err)
	}
	if ms, err := c.Models(context.Background()); err != nil || len(ms) != 1 || ms[0].ID != "m:1b" {
		t.Fatalf("TLS with the CA: %v %v", ms, err)
	}
	// SECURITY: without the CA the certificate is refused (CWE-295).
	c2, _ := New(srv.URL, testKey, Options{})
	if _, err := c2.Models(context.Background()); err == nil {
		t.Fatal("an unknown CA was accepted")
	}
	// SECURITY: a server limited to TLS 1.1 is refused (NIST SP 800-52r2).
	old := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	old.TLS = &tls.Config{MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}
	old.StartTLS()
	defer old.Close()
	os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: old.Certificate().Raw}), 0o600)
	c3, _ := New(old.URL, testKey, Options{CAFile: ca})
	if _, err := c3.Models(context.Background()); err == nil {
		t.Fatal("TLS 1.1 was accepted")
	}
}

func TestEmbeddingsUsageJob(t *testing.T) {
	c, _ := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/embeddings":
			w.Write([]byte(`{"model":"e","data":[{"index":0,"embedding":[1,0.5]}],"usage":{"prompt_tokens":1}}`))
		case "/v1/usage":
			w.Write([]byte(`{"key_id":"k1","role":"user","total_tokens":7,"monthly_cap":100,"remaining":93}`))
		case "/v1/jobs/job-1":
			w.Write([]byte(`{"state":"running","progress":0.5}`))
		}
	}, Options{})
	ctx := context.Background()
	e, err := c.Embeddings(ctx, EmbeddingsRequest{Model: "e", Input: "x"})
	if err != nil || len(e.Data) != 1 || e.Data[0].Embedding[1] != 0.5 {
		t.Fatalf("embeddings: %v %v", e, err)
	}
	u, err := c.Usage(ctx)
	if err != nil || u.TotalTokens != 7 || *u.Remaining != 93 {
		t.Fatalf("usage: %v %v", u, err)
	}
	j, err := c.Job(ctx, "job-1")
	if err != nil || j["state"] != "running" {
		t.Fatalf("job: %v %v", j, err)
	}
}
