// Package ollama provides an Ollama-compatible HTTP API facade for the P2P
// Network GPU gateway. It wraps distributed inference behind the same JSON
// endpoints Ollama clients expect (/api/chat, /api/generate, /api/tags, etc.).
//
// ADR-014: We do not fork Ollama initially. We implement an Ollama-compatible
// gateway API and route requests to workers running local Ollama models, or
// (later) to Project A's distributed pipeline runtime.
//
// Trust boundary: all request bodies are untrusted client input. Validate
// every field before scheduling. Never forward raw prompts or file bytes to
// workers except through signed, scoped plans.
//
// Security: CWE-20 (input validation), CWE-400 (request size/rate limits),
// ASVS V5 (authentication/session), NIST AC-3 (deny by default).
package ollama

import (
	"encoding/json"
	"errors"
	"time"
)

// ErrMissingModel is returned when a request does not specify a model.
var ErrMissingModel = errors.New("ollama: model is required")

// ErrMissingPrompt is returned when a request does not specify a prompt or messages.
var ErrMissingPrompt = errors.New("ollama: prompt or messages are required")

// ErrModelNotFound is returned when the requested model is not available on any worker.
var ErrModelNotFound = errors.New("ollama: model not found on any eligible peer")

// ErrUnsupportedMode is returned when the requested execution mode is not supported.
var ErrUnsupportedMode = errors.New("ollama: unsupported execution mode")

// ExecutionMode selects how the gateway handles an inference request.
type ExecutionMode string

const (
	// ModeReplica routes the request to a single worker already serving the model.
	ModeReplica ExecutionMode = "replica"
	// ModeMapReduce shards context across multiple workers and synthesizes on an apex peer.
	ModeMapReduce ExecutionMode = "map_reduce"
	// ModePipeline routes through Project A's distributed pipeline (future).
	ModePipeline ExecutionMode = "pipeline"
)

// ChatRequest mirrors Ollama's /api/chat request body.
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Format      string    `json:"format,omitempty"`
	Options     Options   `json:"options,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
	KeepAlive   *string   `json:"keep_alive,omitempty"`
	ToolChoice  string    `json:"tool_choice,omitempty"`
	// P2P extension: execution mode hint. Defaults to replica.
	Mode            ExecutionMode `json:"mode,omitempty"`
	MaxClusters     int           `json:"max_clusters,omitempty"` // P2P extension: cap clusters for map_reduce
	HeavyClusterMin int           `json:"heavy_cluster_min_vram_gb,omitempty"`
}

// Message mirrors Ollama's message structure.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// P2P extension: scoped attachment references, never raw file bytes.
	Attachments []AttachmentRef `json:"attachments,omitempty"`
}

// AttachmentRef is a digest-verified, opaque reference to an uploaded attachment.
type AttachmentRef struct {
	AttachmentID string `json:"attachment_id"`
	SHA256       string `json:"sha256"`
	ByteLength   int64  `json:"byte_length"`
	MediaType    string `json:"media_type"`
	DisplayName  string `json:"display_name"`
	Purpose      string `json:"purpose"` // context, image_input, reference, etc.
}

// Options mirrors Ollama's request options.
type Options struct {
	Seed            *int     `json:"seed,omitempty"`
	NumPredict      *int     `json:"num_predict,omitempty"`
	TopK            *int     `json:"top_k,omitempty"`
	TopP            *float64 `json:"top_p,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	RepeatPenalty   *float64 `json:"repeat_penalty,omitempty"`
	FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`
	PresencePenalty *float64 `json:"presence_penalty,omitempty"`
	NumCtx          *int     `json:"num_ctx,omitempty"`
	NumBatch        *int     `json:"num_batch,omitempty"`
	NumGqa          *int     `json:"num_gqa,omitempty"`
	NumGpu          *int     `json:"num_gpu,omitempty"`
	MainGpu         *int     `json:"main_gpu,omitempty"`
	LowVram         *bool    `json:"low_vram,omitempty"`
	F16Kv           *bool    `json:"f16_kv,omitempty"`
	VocabOnly       *bool    `json:"vocab_only,omitempty"`
	UseMmap         *bool    `json:"use_mmap,omitempty"`
	UseMlock        *bool    `json:"use_mlock,omitempty"`
	EmbeddingOnly   *bool    `json:"embedding_only,omitempty"`
	NumThread       *int     `json:"num_thread,omitempty"`
	ChatTemplate    string   `json:"chat_template,omitempty"`
	Timeout         *int     `json:"timeout,omitempty"`
}

// ChatResponse mirrors Ollama's /api/chat response body (streaming message).
type ChatResponse struct {
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"created_at"`
	Message   Message   `json:"message"`
	Done      bool      `json:"done"`
	// P2P extension: progress/status events interleaved with tokens.
	Stage     string `json:"stage,omitempty"`
	Progress  int    `json:"progress,omitempty"`
	ETASeconds int   `json:"eta_seconds,omitempty"`
	Stats     *Stats `json:"stats,omitempty"`
}

// Stats mirrors Ollama's final response stats, extended with P2P metrics.
type Stats struct {
	PromptTokens     int     `json:"prompt_tokens"`
	PromptTokensPerSec float64 `json:"prompt_tokens_per_second"`
	PredictTokens    int     `json:"predict_tokens"`
	PredictTokensPerSec float64 `json:"predict_tokens_per_second"`
	// P2P extension
	Shards      int     `json:"shards,omitempty"`
	Clusters    []string `json:"clusters,omitempty"`
	Peers       int     `json:"peers,omitempty"`
	DurationMs  int64   `json:"duration_ms,omitempty"`
	RawKB       float64 `json:"raw_kb,omitempty"`
	CompressedKB float64 `json:"compressed_kb,omitempty"`
}

// GenerateRequest mirrors Ollama's /api/generate request body.
type GenerateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Format string `json:"format,omitempty"`
	Options Options `json:"options,omitempty"`
	Stream  bool   `json:"stream,omitempty"`
	KeepAlive *string `json:"keep_alive,omitempty"`
	System  string `json:"system,omitempty"`
	Template string `json:"template,omitempty"`
	Context []int  `json:"context,omitempty"`
	Mode    ExecutionMode `json:"mode,omitempty"`
}

// GenerateResponse mirrors Ollama's /api/generate response body.
type GenerateResponse struct {
	Model     string    `json:"model"`
	CreatedAt time.Time `json:"created_at"`
	Response  string    `json:"response"`
	Done      bool      `json:"done"`
	Context   []int     `json:"context,omitempty"`
	Stats     *Stats    `json:"stats,omitempty"`
}

// TagsResponse mirrors Ollama's /api/tags response body.
type TagsResponse struct {
	Models []ModelEntry `json:"models"`
}

// ModelEntry mirrors Ollama's model listing entry.
type ModelEntry struct {
	Name       string    `json:"name"`
	ModifiedAt time.Time `json:"modified_at"`
	Size       int64     `json:"size"`
	Digest     string    `json:"digest"`
	// P2P extension: which peers are serving this model.
	AvailablePeers int `json:"available_peers,omitempty"`
	// P2P extension: cluster assignments.
	Clusters []string `json:"clusters,omitempty"`
	// P2P extension: model tier for scheduling.
	Tier string `json:"tier,omitempty"`
}

// Validate checks that a ChatRequest has the minimum required fields.
func (r *ChatRequest) Validate() error {
	if r.Model == "" {
		return ErrMissingModel
	}
	if len(r.Messages) == 0 {
		return ErrMissingPrompt
	}
	for i := range r.Messages {
		if r.Messages[i].Role == "" || r.Messages[i].Content == "" {
			return errors.New("ollama: message role and content are required")
		}
	}
	return nil
}

// Validate checks that a GenerateRequest has the minimum required fields.
func (r *GenerateRequest) Validate() error {
	if r.Model == "" {
		return ErrMissingModel
	}
	if r.Prompt == "" {
		return ErrMissingPrompt
	}
	return nil
}

// MarshalJSON produces deterministic output for tests and logging.
func (r ChatResponse) MarshalJSON() ([]byte, error) {
	type Alias ChatResponse
	return json.Marshal(Alias(r))
}

// DefaultOptions returns sane defaults matching Ollama behavior.
func DefaultOptions() Options {
	return Options{
		Temperature:   ptrFloat64(0.7),
		TopP:          ptrFloat64(0.9),
		NumPredict:    ptrInt(128),
	}
}

func ptrInt(v int) *int { return &v }
func ptrFloat64(v float64) *float64 { return &v }

// ModeOrDefault returns the effective execution mode, defaulting to replica.
func ModeOrDefault(m ExecutionMode) ExecutionMode {
	if m == "" {
		return ModeReplica
	}
	return m
}

// IsValidMode reports whether m is a recognized execution mode.
func IsValidMode(m ExecutionMode) bool {
	switch m {
	case ModeReplica, ModeMapReduce, ModePipeline:
		return true
	}
	return false
}

// MaxClustersOrDefault returns the effective max clusters, defaulting to 3.
func MaxClustersOrDefault(n int) int {
	if n <= 0 {
		return 3
	}
	return n
}

// HeavyClusterMinOrDefault returns the effective apex VRAM threshold, defaulting to 64 GB.
func HeavyClusterMinOrDefault(n int) int {
	if n <= 0 {
		return 64
	}
	return n
}
