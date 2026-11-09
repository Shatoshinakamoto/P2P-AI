package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyHandlerForwardsRequestAndStreamingResponse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/v1/chat/completions" || r.URL.RawQuery != "stream=true" {
			t.Errorf("upstream URL = %q, want chat path with stream=true", r.URL.String())
		}
		if r.Host != "localhost:8080" {
			t.Errorf("Host = %q, want original public host", r.Host)
		}
		if got := r.Header.Get("X-Forwarded-Host"); got != "localhost:8080" {
			t.Errorf("X-Forwarded-Host = %q", got)
		}
		if got := r.Header.Get("X-Forwarded-Proto"); got != "http" {
			t.Errorf("X-Forwarded-Proto = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "request-body" {
			t.Errorf("body = %q", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "data: second\n\n")
	}))
	defer upstream.Close()

	handler, err := proxyHandler(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/v1/chat/completions?stream=true", strings.NewReader("request-body"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/event-stream") {
		t.Fatalf("content type = %q", got)
	}
	if got := rec.Body.String(); got != "data: first\n\ndata: second\n\n" {
		t.Fatalf("stream body = %q", got)
	}
}

func TestProxyHealthDoesNotCallUpstream(t *testing.T) {
	handler, err := proxyHandler("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost:8080/__ingress_health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("health response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestProxyHandlerRejectsInvalidUpstream(t *testing.T) {
	for _, target := range []string{"", "https://example.com", "http:///missing-host", "file:///etc/passwd"} {
		if _, err := proxyHandler(target); err == nil {
			t.Errorf("proxyHandler(%q) accepted invalid upstream", target)
		}
	}
}

func TestProxyReturnsBadGatewayWhenUpstreamIsDown(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	target := upstream.URL
	upstream.Close()

	handler, err := proxyHandler(target)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost:8080/health", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if strings.Contains(rec.Body.String(), target) {
		t.Fatal("proxy leaked internal upstream URL in error response")
	}
}

func TestBuildServersCanLeaveOutTheGatewayListener(t *testing.T) {
	both, err := buildServers("http://gateway:8080", "http://web:3000")
	if err != nil || len(both) != 2 || both[0].Addr != ":8080" || both[1].Addr != ":3000" {
		t.Fatalf("both = %v, %v", both, err)
	}
	webOnly, err := buildServers("off", "http://web:3000")
	if err != nil || len(webOnly) != 1 || webOnly[0].Addr != ":3000" {
		t.Fatalf("webOnly = %v, %v", webOnly, err)
	}
	for _, bad := range [][2]string{{"https://gateway:8080", "http://web:3000"}, {"off", "ftp://x"}, {"", "http://web:3000"}} {
		if _, err := buildServers(bad[0], bad[1]); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
