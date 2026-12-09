package node

// lab_broker_test.go -- the offline-lab model broker accepts chat text only (ADR-063).

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func brokerCall(b *labBroker, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	b.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/lab/chat", strings.NewReader(body)))
	return rr
}

func TestLabBrokerChatOnly(t *testing.T) {
	var got []any
	b := &labBroker{now: time.Now, chat: func(_ context.Context, m []any, n int) (string, error) {
		got = m
		return "hello", nil
	}}
	rr := brokerCall(b, `{"messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"hello"`) || len(got) != 1 {
		t.Fatalf("ok call: %d %s", rr.Code, rr.Body)
	}
	for _, bad := range []string{
		`{"messages":[{"role":"user","content":"hi"}],"model":"other"}`,
		`{"messages":[{"role":"user","content":"hi"}],"url":"http://example.com"}`,
		`{"messages":[{"role":"tool","content":"hi"}]}`,
		`{"messages":[{"role":"user","content":"hi","images":["x"]}]}`,
		`{"messages":[]}`,
		`{"messages":[{"role":"user","content":"hi"}],"max_tokens":99999}`,
		`not json`,
	} {
		if rr := brokerCall(b, bad); rr.Code != 400 {
			t.Fatalf("accepted %s: %d", bad, rr.Code)
		}
	}
	rr = httptest.NewRecorder()
	b.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/lab/chat", nil))
	if rr.Code != 404 {
		t.Fatal("GET served")
	}
}

func TestLabBrokerRateLimit(t *testing.T) {
	now := time.Unix(1000, 0)
	b := &labBroker{now: func() time.Time { return now }, chat: func(context.Context, []any, int) (string, error) { return "x", nil }}
	ok := `{"messages":[{"role":"user","content":"hi"}]}`
	for i := 0; i < labBrokerPerMinute; i++ {
		if rr := brokerCall(b, ok); rr.Code != 200 {
			t.Fatalf("call %d: %d", i, rr.Code)
		}
	}
	if rr := brokerCall(b, ok); rr.Code != 429 {
		t.Fatal("no rate limit")
	}
	now = now.Add(61 * time.Second)
	if rr := brokerCall(b, ok); rr.Code != 200 {
		t.Fatal("limit did not reset")
	}
}

func TestLabInferConfig(t *testing.T) {
	base := `{"node_name":"n1","gateway_id":"gw","gateway_url":"http://127.0.0.1:8080","gateway_public_key_hex":"` + strings.Repeat("a", 64) + `"`
	if _, err := ParseConfig([]byte(base + `,"lab_infer_socket":"/run/lab/infer.sock","lab_infer_model":"qwen2.5:7b"}`)); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for _, bad := range []string{`,"lab_infer_socket":"rel.sock","lab_infer_model":"m"}`, `,"lab_infer_socket":"/x.sock","lab_infer_model":"http://evil"}`,
		`,"lab_infer_socket":"/x.sock"}`} {
		if _, err := ParseConfig([]byte(base + bad)); err == nil || !strings.Contains(err.Error(), "lab_infer") {
			t.Fatalf("accepted %s: %v", bad, err)
		}
	}
}
