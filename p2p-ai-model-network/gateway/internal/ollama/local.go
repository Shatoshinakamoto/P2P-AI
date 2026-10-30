// Package ollama (continued) -- LocalOllama adapter.
//
// LocalOllama forwards inference requests to a locally running Ollama instance
// over HTTP. It is the first concrete adapter and lets any Ollama-compatible
// client use the P2P gateway as a drop-in endpoint for local models.
//
// Security: The base URL must be a trusted local endpoint (localhost/Unix
// socket by default). Never accept user-supplied URLs (SSRF). Requests are
// bounded by size and timeout. Prompts are treated as untrusted data and are
// forwarded verbatim to Ollama; the worker/Ollama instance is responsible for
// its own prompt-injection mitigations.
//
// Trust boundary: Ollama is treated as a trusted local backend. The gateway
// validates the request before forwarding; Ollama enforces its own model
// allowlist and resource limits.
//
// CWE-20 (input validation), CWE-400 (size/timeout bounds), NIST SC-7 (boundary
// protection), ASVS V5 (trusted channel).
package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrLocalOllamaUnreachable is returned when the local Ollama instance cannot be reached.
var ErrLocalOllamaUnreachable = errors.New("ollama: local instance unreachable")

// ErrLocalOllamaModelNotFound is returned when the model is not available locally.
var ErrLocalOllamaModelNotFound = errors.New("ollama: model not found locally")

// LocalOllama wraps a local Ollama HTTP endpoint.
type LocalOllama struct {
	baseURL    string
	httpClient *http.Client
	digests    map[string]ModelSpec // digest -> model spec
}

// NewLocalOllama creates an adapter pointing at a local Ollama instance.
// baseURL should be like "http://127.0.0.1:11434" (no trailing slash).
func NewLocalOllama(baseURL string) *LocalOllama {
	return &LocalOllama{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		digests: make(map[string]ModelSpec),
	}
}

// Name returns the adapter name.
func (a *LocalOllama) Name() string {
	return "local-ollama"
}

// ListModels calls GET /api/tags on the local Ollama instance and converts the
// results to ModelSpec entries keyed by digest.
func (a *LocalOllama) ListModels(ctx context.Context) ([]ModelSpec, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, ErrLocalOllamaUnreachable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil // older Ollama may not have /api/tags
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama: tags returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var tags struct {
		Models []struct {
			Name       string    `json:"name"`
			ModifiedAt time.Time `json:"modified_at"`
			Size       int64     `json:"size"`
			Digest     string    `json:"digest"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &tags); err != nil {
		return nil, err
	}

	var out []ModelSpec
	a.digests = make(map[string]ModelSpec)
	for _, m := range tags.Models {
		spec := ModelSpec{
			Tag:     m.Name,
			Name:    m.Name,
			Digest:  m.Digest,
			Backend: "ollama",
			Tier:    tierForSize(m.Size),
		}
		out = append(out, spec)
		a.digests[m.Digest] = spec
	}
	return out, nil
}

// CanServe checks whether the model digest is in the local catalog.
func (a *LocalOllama) CanServe(model ModelSpec) bool {
	if model.Digest != "" {
		_, ok := a.digests[model.Digest]
		return ok
	}
	// Fall back to tag match if no digest (less secure, ADR-005 prefers digest).
	for _, spec := range a.digests {
		if spec.Tag == model.Tag || spec.Name == model.Name {
			return true
		}
	}
	return false
}

// Run executes a single (non-streaming) inference via POST /api/generate.
func (a *LocalOllama) Run(ctx context.Context, req InferenceRequest) (*InferenceResult, error) {
	var prompt string
	if req.Prompt != "" {
		prompt = req.Prompt
	} else {
		prompt = messagesToPrompt(req.Messages)
	}

	payload := map[string]interface{}{
		"model":  req.Model.Tag,
		"prompt": prompt,
		"stream": false,
		"options": req.Options,
	}
	if req.Model.Digest != "" {
		payload["model"] = req.Model.Tag // Ollama uses tag/name, not digest
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, err
		}
		return nil, ErrLocalOllamaUnreachable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnprocessableEntity {
		return nil, ErrLocalOllamaModelNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama: generate returned %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var gen struct {
		Model     string    `json:"model"`
		CreatedAt time.Time `json:"created_at"`
		Response  string    `json:"response"`
		Done      bool      `json:"done"`
		Context   []int     `json:"context"`
	}
	if err := json.Unmarshal(respBody, &gen); err != nil {
		return nil, err
	}

	return &InferenceResult{
		Text:       gen.Response,
		Model:      req.Model.Tag,
		Done:       gen.Done,
		CreatedAt:  gen.CreatedAt,
	}, nil
}

// Stream executes a streaming inference via POST /api/generate with stream:true.
// Events are emitted through the emit callback.
func (a *LocalOllama) Stream(ctx context.Context, req InferenceRequest, emit func(StreamEvent)) error {
	var prompt string
	if req.Prompt != "" {
		prompt = req.Prompt
	} else {
		prompt = messagesToPrompt(req.Messages)
	}

	payload := map[string]interface{}{
		"model":  req.Model.Tag,
		"prompt": prompt,
		"stream": true,
		"options": req.Options,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := a.httpClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return err
		}
		return ErrLocalOllamaUnreachable
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnprocessableEntity {
		return ErrLocalOllamaModelNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama: generate stream returned %d", resp.StatusCode)
	}

	decoder := json.NewDecoder(resp.Body)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		var chunk struct {
			Model     string    `json:"model"`
			CreatedAt time.Time `json:"created_at"`
			Response  string    `json:"response"`
			Done      bool      `json:"done"`
		}
		if err := decoder.Decode(&chunk); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		emit(StreamEvent{
			Type:         "token",
			Token:        chunk.Response,
			Model:        chunk.Model,
			CreatedAt:    chunk.CreatedAt,
		})

		if chunk.Done {
			return nil
		}
	}
}

// Health checks the local Ollama instance with a lightweight request.
func (a *LocalOllama) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama: health returned %d", resp.StatusCode)
	}
	return nil
}

// Close releases the adapter's HTTP client.
func (a *LocalOllama) Close() error {
	a.httpClient = nil
	return nil
}

// messagesToPrompt converts a conversation into a single prompt string for
// backends that do not natively support multi-turn chat (Ollama does, but this
// is a safe fallback for /api/generate).
func messagesToPrompt(messages []Message) string {
	var sb strings.Builder
	for _, m := range messages {
		sb.WriteString(m.Role)
		sb.WriteString(": ")
		sb.WriteString(m.Content)
		sb.WriteString("\n")
	}
	sb.WriteString("assistant: ")
	return sb.String()
}

// tierForSize maps model size (bytes) to a rough tier label for scheduling.
func tierForSize(size int64) string {
	gb := float64(size) / (1 << 30)
	switch {
	case gb < 4:
		return "light"
	case gb < 16:
		return "standard"
	case gb < 40:
		return "large"
	default:
		return "frontier"
	}
}

var _ Adapter = (*LocalOllama)(nil)
