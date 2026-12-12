// bridge_test.go -- unit tests for the OpenAI->broker bridge (ADR-063 section 8.3). A fake broker on
// a Unix socket stands in for the node; the tests assert the translation, the clamps, the loopback
// bind and the auth gate. No network and no ARTEX are involved.
package labartex

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeBroker serves /v1/lab/chat on a Unix socket, recording the last request it saw and returning a
// canned answer. It also enforces the real broker's allow-list so a test fails if the bridge forwards
// a bad field.
type fakeBroker struct {
	sock    string
	lastReq brokerRequest
	answer  string
	srv     *http.Server
}

func newFakeBroker(t *testing.T, answer string) *fakeBroker {
	t.Helper()
	dir := t.TempDir()
	sock := filepath.Join(dir, "b.sock")
	fb := &fakeBroker{sock: sock, answer: answer}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/lab/chat", func(w http.ResponseWriter, r *http.Request) {
		var raw map[string]any
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if json.Unmarshal(body, &raw) != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		for k := range raw { // the real broker refuses any key but these two
			if k != "messages" && k != "max_tokens" {
				http.Error(w, "unknown field "+k, http.StatusBadRequest)
				return
			}
		}
		_ = json.Unmarshal(body, &fb.lastReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"content": fb.answer})
	})
	fb.srv = &http.Server{Handler: mux}
	go func() { _ = fb.srv.Serve(ln) }()
	t.Cleanup(func() { _ = fb.srv.Close() })
	return fb
}

func (fb *fakeBroker) bridge(t *testing.T, token string) *Bridge {
	t.Helper()
	b, err := New(fb.sock, "test-model", token)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return b
}

func post(h http.Handler, token, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	h.ServeHTTP(rr, req)
	return rr
}

func TestChatTranslatesAndAnswers(t *testing.T) {
	fb := newFakeBroker(t, "looks ok")
	h := fb.bridge(t, "").Handler()
	rr := post(h, "", `{"model":"x","messages":[{"role":"user","content":"hi"}],"max_tokens":16,"temperature":0.2}`)
	if rr.Code != 200 {
		t.Fatalf("code %d body %s", rr.Code, rr.Body.String())
	}
	var out struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.Choices) != 1 || out.Choices[0].Message.Content != "looks ok" {
		t.Fatalf("unexpected answer: %s", rr.Body.String())
	}
	if fb.lastReq.MaxTokens != 16 || len(fb.lastReq.Messages) != 1 || fb.lastReq.Messages[0].Role != "user" {
		t.Fatalf("broker got wrong request: %+v", fb.lastReq)
	}
}

func TestMaxTokensClampedToBrokerCeiling(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	rr := post(h, "", `{"messages":[{"role":"user","content":"hi"}],"max_tokens":99999}`)
	if rr.Code != 200 {
		t.Fatalf("code %d", rr.Code)
	}
	if fb.lastReq.MaxTokens != brokerMaxTokens {
		t.Fatalf("max_tokens not clamped: %d", fb.lastReq.MaxTokens)
	}
}

func TestRolesCoercedToAllowList(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	// tool and developer roles must be coerced; if not, the fake broker would still accept them, so
	// assert the coercion on the forwarded request directly.
	rr := post(h, "", `{"messages":[{"role":"developer","content":"sys"},{"role":"tool","content":"res"},{"role":"user","content":"q"}]}`)
	if rr.Code != 200 {
		t.Fatalf("code %d body %s", rr.Code, rr.Body.String())
	}
	got := fb.lastReq.Messages
	if len(got) != 3 || got[0].Role != "system" || got[1].Role != "user" || got[2].Role != "user" {
		t.Fatalf("roles not coerced: %+v", got)
	}
}

func TestArrayContentFlattened(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	rr := post(h, "", `{"messages":[{"role":"user","content":[{"type":"text","text":"a"},{"type":"image_url","image_url":{"url":"x"}},{"type":"text","text":"b"}]}]}`)
	if rr.Code != 200 {
		t.Fatalf("code %d", rr.Code)
	}
	if fb.lastReq.Messages[0].Content != "a\nb" {
		t.Fatalf("content not flattened: %q", fb.lastReq.Messages[0].Content)
	}
}

func TestStreamingRejected(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	rr := post(h, "", `{"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("streaming not rejected: %d", rr.Code)
	}
}

func TestEmptyMessagesRejected(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	rr := post(h, "", `{"messages":[]}`)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("empty messages not rejected: %d", rr.Code)
	}
}

func TestAuthTokenRequired(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "secret").Handler()
	if rr := post(h, "", `{"messages":[{"role":"user","content":"hi"}]}`); rr.Code != http.StatusUnauthorized {
		t.Fatalf("missing token accepted: %d", rr.Code)
	}
	if rr := post(h, "wrong", `{"messages":[{"role":"user","content":"hi"}]}`); rr.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token accepted: %d", rr.Code)
	}
	if rr := post(h, "secret", `{"messages":[{"role":"user","content":"hi"}]}`); rr.Code != 200 {
		t.Fatalf("right token rejected: %d", rr.Code)
	}
}

func TestContentLengthCapped(t *testing.T) {
	fb := newFakeBroker(t, "ok")
	h := fb.bridge(t, "").Handler()
	big := strings.Repeat("x", brokerMaxContent+500)
	body, _ := json.Marshal(map[string]any{"messages": []map[string]any{{"role": "user", "content": big}}})
	rr := post(h, "", string(body))
	if rr.Code != 200 {
		t.Fatalf("code %d", rr.Code)
	}
	if len(fb.lastReq.Messages[0].Content) != brokerMaxContent {
		t.Fatalf("content not capped: %d", len(fb.lastReq.Messages[0].Content))
	}
}

func TestListenAndServeBindsLoopbackOnly(t *testing.T) {
	fb := newFakeBroker(t, "pong")
	b := fb.bridge(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() { errCh <- b.ListenAndServe(ctx, 0, addrCh) }()
	addr := <-addrCh
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatalf("bridge did not bind loopback: %s", addr)
	}
	// a real request over the loopback listener
	cli := &http.Client{Timeout: 5 * time.Second}
	resp, err := cli.Post("http://"+addr+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"messages":[{"role":"user","content":"ping"}]}`))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serve error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
