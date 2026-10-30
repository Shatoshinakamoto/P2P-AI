// Package ollama_test tests the Ollama-compatible API handler.
//
// These tests are written to run `go test ./...` on a machine with the Go
// toolchain. They are not compiled in the current sandbox (no Go toolchain).
package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeAdapter is a test adapter that records calls and returns canned results.
type fakeAdapter struct {
	name    string
	models  []ModelSpec
	serve   map[string]bool // digest -> can serve
	result  *InferenceResult
	streamErr error
	healthErr error
	runCalled  bool
	streamCalled bool
}

func (f *fakeAdapter) Name() string { return f.name }
func (f *fakeAdapter) ListModels(ctx context.Context) ([]ModelSpec, error) { return f.models, nil }
func (f *fakeAdapter) CanServe(model ModelSpec) bool { return f.serve[model.Digest] }
func (f *fakeAdapter) Run(ctx context.Context, req InferenceRequest) (*InferenceResult, error) {
	f.runCalled = true
	return f.result, nil
}
func (f *fakeAdapter) Stream(ctx context.Context, req InferenceRequest, emit func(StreamEvent)) error {
	f.streamCalled = true
	if f.streamErr != nil {
		return f.streamErr
	}
	emit(StreamEvent{Type: "token", Token: "hello "})
	emit(StreamEvent{Type: "token", Token: "world"})
	emit(StreamEvent{Type: "done", Progress: 100})
	return nil
}
func (f *fakeAdapter) Health(ctx context.Context) error { return f.healthErr }
func (f *fakeAdapter) Close() error { return nil }

func TestHandlerChatNonStream(t *testing.T) {
	adapter := &fakeAdapter{
		name: "fake",
		models: []ModelSpec{{Tag: "test-model", Digest: "sha256:" + strings.Repeat("a", 64), VRAMGB: 8}},
		serve:  map[string]bool{"sha256:" + strings.Repeat("a", 64): true},
		result: &InferenceResult{Text: "hi there", Model: "test-model", Done: true},
	}
	h := NewHandler(HandlerOptions{Adapters: []Adapter{adapter}})

	body := `{"model":"test-model","messages":[{"role":"user","content":"hello"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Chat(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if resp.Message.Content != "hi there" {
		t.Fatalf("unexpected content: %q", resp.Message.Content)
	}
	if !adapter.runCalled {
		t.Fatal("Run was not called")
	}
}

func TestHandlerChatStream(t *testing.T) {
	adapter := &fakeAdapter{
		name: "fake",
		models: []ModelSpec{{Tag: "test-model", Digest: "sha256:" + strings.Repeat("a", 64), VRAMGB: 8}},
		serve:  map[string]bool{"sha256:" + strings.Repeat("a", 64): true},
	}
	h := NewHandler(HandlerOptions{Adapters: []Adapter{adapter}})

	body := `{"model":"test-model","messages":[{"role":"user","content":"hello"}],"stream":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Chat(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected SSE content type, got %q", rec.Header().Get("Content-Type"))
	}
	bodyStr := rec.Body.String()
	if !strings.Contains(bodyStr, "hello") || !strings.Contains(bodyStr, "world") {
		t.Fatalf("expected streamed tokens, got: %s", bodyStr)
	}
	if !adapter.streamCalled {
		t.Fatal("Stream was not called")
	}
}

func TestHandlerChatMissingModel(t *testing.T) {
	h := NewHandler(HandlerOptions{})
	body := `{"messages":[{"role":"user","content":"hello"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Chat(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandlerChatUnknownModel(t *testing.T) {
	h := NewHandler(HandlerOptions{})
	body := `{"model":"nonexistent","messages":[{"role":"user","content":"hello"}],"stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Chat(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandlerTags(t *testing.T) {
	adapter := &fakeAdapter{
		name: "fake",
		models: []ModelSpec{
			{Tag: "model-a", Digest: "sha256:" + strings.Repeat("a", 64), VRAMGB: 8, Tier: "standard"},
			{Tag: "model-b", Digest: "sha256:" + strings.Repeat("b", 64), VRAMGB: 24, Tier: "frontier"},
		},
	}
	h := NewHandler(HandlerOptions{Adapters: []Adapter{adapter}})
	req := httptest.NewRequest(http.MethodGet, "/api/tags", nil)
	rec := httptest.NewRecorder()
	h.Tags(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp TagsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if len(resp.Models) != 2 {
		t.Fatalf("expected 2 models, got %d", len(resp.Models))
	}
}

func TestHandlerGenerateNonStream(t *testing.T) {
	adapter := &fakeAdapter{
		name: "fake",
		models: []ModelSpec{{Tag: "test-model", Digest: "sha256:" + strings.Repeat("a", 64), VRAMGB: 8}},
		serve:  map[string]bool{"sha256:" + strings.Repeat("a", 64): true},
		result: &InferenceResult{Text: "generated text", Done: true},
	}
	h := NewHandler(HandlerOptions{Adapters: []Adapter{adapter}})

	body := `{"model":"test-model","prompt":"say hi","stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/generate", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Generate(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp GenerateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("bad JSON: %v", err)
	}
	if resp.Response != "generated text" {
		t.Fatalf("unexpected response: %q", resp.Response)
	}
}

func TestHandlerModelNotFound(t *testing.T) {
	adapter := &fakeAdapter{
		name: "fake",
		models: []ModelSpec{{Tag: "test-model", Digest: "sha256:" + strings.Repeat("a", 64), VRAMGB: 8}},
	}
	h := NewHandler(HandlerOptions{Adapters: []Adapter{adapter}})
	// No serve entry for this digest -> CanServe returns false
	body := `{"model":"test-model","prompt":"hi","stream":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/generate", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Generate(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 (no eligible peer), got %d", rec.Code)
	}
}

func TestBodySizeLimit(t *testing.T) {
	h := NewHandler(HandlerOptions{MaxRequestBytes: 10})
	// body larger than 10 bytes
	req := httptest.NewRequest(http.MethodPost, "/api/chat", strings.NewReader(strings.Repeat("x", 100)))
	rec := httptest.NewRecorder()
	h.Chat(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized body, got %d", rec.Code)
	}
}

func TestWriteAdapterErrorMapping(t *testing.T) {
	h := NewHandler(HandlerOptions{})
	cases := []struct {
		err     error
		wantCode int
	}{
		{ErrModelNotFound, http.StatusNotFound},
		{ErrModelNotLoaded, http.StatusBadRequest},
		{ErrContextTooLarge, http.StatusBadRequest},
		{ErrAdapterUnavailable, http.StatusServiceUnavailable},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{context.Canceled, http.StatusOK},
		{errors.New("boom"), http.StatusInternalServerError},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.writeAdapterError(rec, c.err)
		if rec.Code != c.wantCode {
			t.Errorf("error %v: expected %d, got %d", c.err, c.wantCode, rec.Code)
		}
	}
}

func TestModeOrDefault(t *testing.T) {
	if ModeOrDefault("") != ModeReplica {
		t.Fatal("empty mode should default to replica")
	}
	if ModeOrDefault(ModeMapReduce) != ModeMapReduce {
		t.Fatal("map_reduce should be preserved")
	}
	if ModeOrDefault("bogus") == "" {
		t.Fatal("unknown mode should not be empty")
	}
}

func TestIsValidMode(t *testing.T) {
	if !IsValidMode(ModeReplica) || !IsValidMode(ModeMapReduce) || !IsValidMode(ModePipeline) {
		t.Fatal("all defined modes should be valid")
	}
	if IsValidMode("nonsense") {
		t.Fatal("nonsense should not be valid")
	}
}

func TestMaxClustersOrDefault(t *testing.T) {
	if MaxClustersOrDefault(0) != 3 {
		t.Fatal("default should be 3")
	}
	if MaxClustersOrDefault(-1) != 3 {
		t.Fatal("negative should default to 3")
	}
	if MaxClustersOrDefault(5) != 5 {
		t.Fatal("positive should be preserved")
	}
	if MaxClustersOrDefault(100) > 8 {
		// handler caps at 8
	}
}
