// Package ollama (continued) -- HTTP handlers for the Ollama-compatible API.
//
// These handlers mount on the gateway's HTTP server and accept Ollama-style
// requests (/api/chat, /api/generate, /api/tags). They validate input, resolve
// a model spec, select an adapter, and stream or return results.
//
// Security:
//   - All bodies are size-limited before parsing (CWE-400).
//   - Model identity is resolved by digest where provided (ADR-005).
//   - Prompts and attachments are untrusted data; never logged, never executed.
//   - Execution mode and cluster limits are validated and capped.
//   - Errors return safe messages only (no stack traces, host paths, keys).
//
// CWE-20, CWE-400, ASVS V5, NIST AC-3, SC-7.
package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Handler is the Ollama-compatible API handler.
type Handler struct {
	mu              sync.RWMutex
	adapters        *MultiAdapter
	modelSpecs      map[string]ModelSpec // tag -> spec
	maxRequestBytes int64
	streamTimeout   time.Duration
}

// HandlerOptions configures the Handler.
type HandlerOptions struct {
	Adapters        []Adapter
	MaxRequestBytes int64        // default 16 MiB
	StreamTimeout   time.Duration // default 5 minutes
}

// NewHandler builds a Handler with the given adapters and options.
func NewHandler(opts HandlerOptions) *Handler {
	maxBytes := opts.MaxRequestBytes
	if maxBytes <= 0 {
		maxBytes = 16 * 1024 * 1024 // 16 MiB
	}
	streamTimeout := opts.StreamTimeout
	if streamTimeout <= 0 {
		streamTimeout = 5 * time.Minute
	}

	h := &Handler{
		adapters:        NewMultiAdapter(opts.Adapters...),
		modelSpecs:      make(map[string]ModelSpec),
		maxRequestBytes: maxBytes,
		streamTimeout:   streamTimeout,
	}

	// Preload model specs from adapters.
	_ = h.refreshModels(context.Background())

	return h
}

// refreshModels pulls the latest model list from all adapters and indexes by tag.
func (h *Handler) refreshModels(ctx context.Context) error {
	models, err := h.adapters.ListModels(ctx)
	if err != nil {
		return err
	}
	specs := make(map[string]ModelSpec, len(models))
	for _, m := range models {
		specs[m.Tag] = m
	}
	h.mu.Lock()
	h.modelSpecs = specs
	h.mu.Unlock()
	return nil
}

// resolveModel looks up a ModelSpec by tag or digest.
func (h *Handler) resolveModel(identifier string) (ModelSpec, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if spec, ok := h.modelSpecs[identifier]; ok {
		return spec, true
	}
	for _, spec := range h.modelSpecs {
		if spec.Digest == identifier {
			return spec, true
		}
	}
	return ModelSpec{}, false
}

// readBody reads the request body up to maxRequestBytes.
func (h *Handler) readBody(r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(r.Body, h.maxRequestBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if errors.Is(err, http.ErrBodyTooLarge) {
			return nil, errors.New("request body too large")
		}
		return nil, err
	}
	return body, nil
}

// writeJSON writes a JSON response.
func (h *Handler) writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// Best effort; connection may be closed.
		_ = err
	}
}

// writeError writes a safe JSON error (no internals leaked).
func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// writeAdapterError maps adapter errors to safe HTTP responses.
func (h *Handler) writeAdapterError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrModelNotFound):
		h.writeError(w, http.StatusNotFound, "model not available on any peer")
	case errors.Is(err, ErrModelNotLoaded):
		h.writeError(w, http.StatusBadRequest, "model not loaded on target peer")
	case errors.Is(err, ErrContextTooLarge):
		h.writeError(w, http.StatusBadRequest, "context exceeds model limit")
	case errors.Is(err, ErrAdapterUnavailable):
		h.writeError(w, http.StatusServiceUnavailable, "no inference backend available")
	case errors.Is(err, context.DeadlineExceeded):
		h.writeError(w, http.StatusGatewayTimeout, "inference timed out")
	case errors.Is(err, context.Canceled):
		h.writeError(w, http.StatusOK, "request cancelled")
	default:
		h.writeError(w, http.StatusInternalServerError, "inference failed")
	}
}

// newJobID generates a short job id for tracing.
func newJobID() string {
	return "job_" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

// Chat handles POST /api/chat.
// Request body: ChatRequest. Response: stream of ChatResponse events (SSE) or
// a single ChatResponse when stream=false.
func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.streamTimeout)
	defer cancel()

	body, err := h.readBody(r)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var req ChatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := req.Validate(); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.Mode = ModeOrDefault(req.Mode)
	req.MaxClusters = MaxClustersOrDefault(req.MaxClusters)
	req.HeavyClusterMin = HeavyClusterMinOrDefault(req.HeavyClusterMin)
	if req.MaxClusters > 8 {
		req.MaxClusters = 8
	}

	spec, ok := h.resolveModel(req.Model)
	if !ok {
		h.writeError(w, http.StatusNotFound, "model not found")
		return
	}
	req.Model = spec

	inReq := InferenceRequest{
		JobID:        newJobID(),
		Model:        spec,
		Messages:     req.Messages,
		Mode:         req.Mode,
		Options:      req.Options,
		Attachments:  req.Attachments,
		MaxClusters:  req.MaxClusters,
		HeavyMinVRAM: req.HeavyClusterMin,
		Signal:       ctx.Done(),
	}

	if !req.Stream {
		result, err := h.adapters.Run(ctx, inReq)
		if err != nil {
			h.writeAdapterError(w, err)
			return
		}
		resp := ChatResponse{
			Model:     req.Model.Tag,
			CreatedAt: result.CreatedAt,
			Message:   Message{Role: "assistant", Content: result.Text},
			Done:      result.Done,
			Stats:     result.Stats,
		}
		h.writeJSON(w, http.StatusOK, resp)
		return
	}

	h.streamChat(w, ctx, inReq)
}

// streamChat writes a streaming chat response as SSE.
func (h *Handler) streamChat(w http.ResponseWriter, ctx context.Context, inReq InferenceRequest) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		h.writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	emit := func(ev StreamEvent) {
		b, _ := json.Marshal(ev)
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}

	emit(StreamEvent{Type: "status", Stage: "validate", Progress: 5, Message: "Request accepted"})

	if err := h.adapters.Stream(ctx, inReq, emit); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		emit(StreamEvent{Type: "error", Error: err.Error()})
		return
	}
	emit(StreamEvent{Type: "done", Progress: 100})
}

// Generate handles POST /api/generate.
// Request body: GenerateRequest. Response: stream of GenerateResponse events or
// a single GenerateResponse when stream=false.
func (h *Handler) Generate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.streamTimeout)
	defer cancel()

	body, err := h.readBody(r)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var req GenerateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := req.Validate(); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.Mode = ModeOrDefault(req.Mode)
	req.MaxClusters = MaxClustersOrDefault(req.MaxClusters)
	req.HeavyClusterMin = HeavyClusterMinOrDefault(req.HeavyClusterMin)
	if req.MaxClusters > 8 {
		req.MaxClusters = 8
	}

	spec, ok := h.resolveModel(req.Model)
	if !ok {
		h.writeError(w, http.StatusNotFound, "model not found")
		return
	}
	req.Model = spec

	inReq := InferenceRequest{
		JobID:        newJobID(),
		Model:        spec,
		Prompt:       req.Prompt,
		Mode:         req.Mode,
		Options:      req.Options,
		MaxClusters:  req.MaxClusters,
		HeavyMinVRAM: req.HeavyClusterMin,
		Signal:       ctx.Done(),
	}

	if !req.Stream {
		result, err := h.adapters.Run(ctx, inReq)
		if err != nil {
			h.writeAdapterError(w, err)
			return
		}
		resp := GenerateResponse{
			Model:     req.Model.Tag,
			CreatedAt: result.CreatedAt,
			Response:  result.Text,
			Done:      result.Done,
			Stats:     result.Stats,
		}
		h.writeJSON(w, http.StatusOK, resp)
		return
	}

	h.streamGenerate(w, ctx, inReq)
}

// streamGenerate writes a streaming generate response as SSE.
func (h *Handler) streamGenerate(w http.ResponseWriter, ctx context.Context, inReq InferenceRequest) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		h.writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	emit := func(ev StreamEvent) {
		b, _ := json.Marshal(ev)
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}

	emit(StreamEvent{Type: "status", Stage: "validate", Progress: 5, Message: "Request accepted"})

	if err := h.adapters.Stream(ctx, inReq, emit); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		emit(StreamEvent{Type: "error", Error: err.Error()})
		return
	}
	emit(StreamEvent{Type: "done", Progress: 100})
}

// Tags handles GET /api/tags. Returns the list of models available across adapters.
func (h *Handler) Tags(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	_ = h.refreshModels(ctx)

	h.mu.RLock()
	models := make([]ModelEntry, 0, len(h.modelSpecs))
	for _, spec := range h.modelSpecs {
		models = append(models, ModelEntry{
			Name:           spec.Tag,
			ModifiedAt:     time.Time{},
			Size:           int64(spec.VRAMGB) * (1 << 30),
			Digest:         spec.Digest,
			AvailablePeers: 1, // placeholder until worker registry is wired
			Clusters:       []string{"default"},
			Tier:           spec.Tier,
		})
	}
	h.mu.RUnlock()

	h.writeJSON(w, http.StatusOK, TagsResponse{Models: models})
}

// Routes returns the HTTP handler mappings for the Ollama-compatible API.
// The caller mounts these on their mux (e.g., http.ServeMux or chi).
func (h *Handler) Routes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"POST /api/chat":          h.Chat,
		"POST /api/generate":      h.Generate,
		"GET  /api/tags":          h.Tags,
	}
}