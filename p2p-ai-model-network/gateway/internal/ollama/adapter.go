// Package ollama (continued) -- inference adapter interface.
//
// The Adapter is the boundary between the Ollama-compatible API and the actual
// inference backend. Implementations include:
//   - LocalOllama: forwards to a locally running Ollama instance (HTTP).
//   - WorkerAdapter: routes to a remote P2P worker via the control plane.
//   - PipelineAdapter: (future) routes through Project A's distributed pipeline.
//
// ADR-003: backend-neutral. Adapters are swappable without changing the API layer.
// ADR-004: no arbitrary remote execution -- adapters expose only typed inference ops.
// ADR-005: models are identified by digest, not name.
//
// Trust boundary: adapter implementations receive validated requests only.
// They must not execute shell, arbitrary processes, or unrestricted filesystem ops.
package ollama

import (
	"context"
	"errors"
	"time"
)

// ErrAdapterUnavailable is returned when no backend can serve the request.
var ErrAdapterUnavailable = errors.New("ollama: no adapter available")

// ErrModelNotLoaded is returned when the model is not loaded on the target backend.
var ErrModelNotLoaded = errors.New("ollama: model not loaded")

// ErrContextTooLarge is returned when the prompt/context exceeds backend limits.
var ErrContextTooLarge = errors.New("ollama: context too large")

// PeerRef identifies a P2P worker peer capable of inference.
type PeerRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Backend   string `json:"backend"` // "ollama", "cuda", "cpu", etc.
	Cluster   string `json:"cluster,omitempty"`
	VRAMGB    int    `json:"vram_gb,omitempty"`
	RAMGB     int    `json:"ram_gb,omitempty"`
	CPUCores  int    `json:"cpu_cores,omitempty"`
	TokensPerSec float64 `json:"tokens_per_sec,omitempty"`
	LatencyMs   float64 `json:"latency_ms,omitempty"`
	ModelDigests []string `json:"model_digests,omitempty"` // digests this peer can serve
}

// ModelSpec describes a model available in the network catalog.
type ModelSpec struct {
	Tag          string `json:"tag"`          // e.g. "llama3.1:8b"
	Name         string `json:"name"`
	Digest       string `json:"digest"`       // SHA-256 of the artifact (ADR-005)
	Family       string `json:"family"`       // e.g. "llama", "qwen"
	ParamsB      int    `json:"params_b"`     // parameter count in billions
	Quantization string `json:"quantization"` // e.g. "Q4_K_M"
	ContextK     int    `json:"context_k"`    // context length in thousands of tokens
	VRAMGB       int    `json:"vram_gb"`      // VRAM required to load
	RAMGB        int    `json:"ram_gb"`       // system RAM required
	Tier         string `json:"tier"`         // "light", "standard", "large", "frontier"
	Backend      string `json:"backend"`      // preferred backend: "ollama", "cuda", "cpu"
}

// InferenceResult is a complete (non-streamed) inference result.
type InferenceResult struct {
	Text     string    `json:"text"`
	Model    string    `json:"model"`
	Done     bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
	Stats    *Stats    `json:"stats,omitempty"`
}

// StreamEvent is emitted by a streaming inference run.
type StreamEvent struct {
	Type      string    `json:"type"` // "token", "status", "done", "error"
	Token     string    `json:"token,omitempty"`
	Stage     string    `json:"stage,omitempty"`
	Progress  int       `json:"progress,omitempty"`
	ETASeconds int      `json:"eta_seconds,omitempty"`
	Message   string    `json:"message,omitempty"`
	Stats     *Stats    `json:"stats,omitempty"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// InferenceRequest is the internal request passed to an adapter.
type InferenceRequest struct {
	JobID      string           `json:"job_id"`
	UserID     string           `json:"user_id,omitempty"`
	Model      ModelSpec        `json:"model"`
	Prompt     string           `json:"prompt,omitempty"`
	Messages   []Message        `json:"messages,omitempty"`
	Mode       ExecutionMode    `json:"mode"`
	Options    Options          `json:"options"`
	Attachments []AttachmentRef `json:"attachments,omitempty"`
	MaxClusters int             `json:"max_clusters,omitempty"`
	HeavyMinVRAM int             `json:"heavy_min_vram_gb,omitempty"`
	Signal     <-chan struct{} `json:"-"` // cancellation signal (closed = abort)
}

// Adapter is the inference backend interface. Implementations must be safe for
// concurrent use and must validate model digests before loading/executing.
type Adapter interface {
	// Name returns a human-readable adapter name.
	Name() string
	// ListModels returns models this adapter can serve, keyed by digest.
	ListModels(ctx context.Context) ([]ModelSpec, error)
	// CanServe reports whether this adapter can load/run the given model.
	CanServe(model ModelSpec) bool
	// Run executes a single inference and returns the full result.
	Run(ctx context.Context, req InferenceRequest) (*InferenceResult, error)
	// Stream executes a streaming inference, emitting events to the channel.
	Stream(ctx context.Context, req InferenceRequest, emit func(StreamEvent)) error
	// Health reports whether the backend is reachable and responsive.
	Health(ctx context.Context) error
	// Close releases adapter resources.
	Close() error
}

// MultiAdapter routes requests to the first adapter that can serve the model.
// It is used by the gateway to fall back across backends.
type MultiAdapter struct {
	adapters []Adapter
}

// NewMultiAdapter builds a MultiAdapter from the given adapters.
func NewMultiAdapter(adapters ...Adapter) *MultiAdapter {
	return &MultiAdapter{adapters: adapters}
}

// Name returns a composite name.
func (m *MultiAdapter) Name() string {
	return "multi"
}

// ListModels returns the union of models from all adapters (digest-deduped).
func (m *MultiAdapter) ListModels(ctx context.Context) ([]ModelSpec, error) {
	seen := map[string]struct{}{}
	var out []ModelSpec
	for _, a := range m.adapters {
		models, err := a.ListModels(ctx)
		if err != nil {
			continue
		}
		for _, mod := range models {
			if mod.Digest == "" {
				// skip models without a digest (cannot be integrity-verified)
				continue
			}
			if _, ok := seen[mod.Digest]; ok {
				continue
			}
			seen[mod.Digest] = struct{}{}
			out = append(out, mod)
		}
	}
	return out, nil
}

// CanServe returns true if any adapter can serve the model.
func (m *MultiAdapter) CanServe(model ModelSpec) bool {
	for _, a := range m.adapters {
		if a.CanServe(model) {
			return true
		}
	}
	return false
}

// Run tries each adapter in order until one succeeds.
func (m *MultiAdapter) Run(ctx context.Context, req InferenceRequest) (*InferenceResult, error) {
	var lastErr error
	for _, a := range m.adapters {
		if !a.CanServe(req.Model) {
			continue
		}
		res, err := a.Run(ctx, req)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = ErrAdapterUnavailable
	}
	return nil, lastErr
}

// Stream tries each adapter in order until one accepts and streams successfully.
func (m *MultiAdapter) Stream(ctx context.Context, req InferenceRequest, emit func(StreamEvent)) error {
	var lastErr error
	for _, a := range m.adapters {
		if !a.CanServe(req.Model) {
			continue
		}
		err := a.Stream(ctx, req, emit)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = ErrAdapterUnavailable
	}
	return lastErr
}

// Health checks all adapters and returns the first healthy one's error (nil if any healthy).
func (m *MultiAdapter) Health(ctx context.Context) error {
	var lastErr error
	for _, a := range m.adapters {
		if err := a.Health(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

// Close closes all adapters.
func (m *MultiAdapter) Close() error {
	var lastErr error
	for _, a := range m.adapters {
		if err := a.Close(); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// Ensure MultiAdapter implements Adapter at compile time.
var _ Adapter = (*MultiAdapter)(nil)
