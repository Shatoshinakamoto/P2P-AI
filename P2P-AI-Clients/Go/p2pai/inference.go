package p2pai

// inference.go -- models, chat (whole and streamed), embeddings, usage, job progress and health
// (docs/api/gateway.md, "Models and inference", "Jobs and usage").
//
// The request and response types follow the OpenAI wire format the gateway speaks. Fields the
// client does not model are kept in Extra (requests) or can be read from the raw JSON of the
// answer with the Raw methods, so a newer gateway never breaks an older client.
//
// Security controls: model names are allow-listed before they go into a path (CWE-22); the SSE
// reader bounds every line (1 MiB) and stops at "[DONE]" or the first error event (CWE-400);
// stream errors carry the gateway's code and message only (CWE-209).

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Model is one entry of GET /v1/models.
type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
	// P2P is the gateway's own record of the model (context length, embeddings, nodes...).
	P2P map[string]any `json:"p2p,omitempty"`
}

// Health is GET /health.
type Health struct {
	Status      string `json:"status"`
	NodesOnline int    `json:"nodes_online"`
}

// Message is one chat message. Content is a string for plain text; for multi-part content set
// Parts instead (it is sent as the content array).
type Message struct {
	Role       string           `json:"role"`
	Content    string           `json:"-"`
	Parts      []map[string]any `json:"-"`
	Name       string           `json:"name,omitempty"`
	ToolCalls  []ToolCall       `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

// MarshalJSON sends Parts as the content array when set, else Content as a string.
func (m Message) MarshalJSON() ([]byte, error) {
	type plain Message
	out := struct {
		plain
		Content any `json:"content"`
	}{plain: plain(m), Content: m.Content}
	if m.Parts != nil {
		out.Content = m.Parts
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads content as a string, or keeps an array in Parts.
func (m *Message) UnmarshalJSON(b []byte) error {
	type plain Message
	var in struct {
		plain
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	*m = Message(in.plain)
	if len(in.Content) > 0 && in.Content[0] == '[' {
		return json.Unmarshal(in.Content, &m.Parts)
	}
	if len(in.Content) > 0 && string(in.Content) != "null" {
		return json.Unmarshal(in.Content, &m.Content)
	}
	return nil
}

// ToolCall is a function call the model asked for.
type ToolCall struct {
	Index    *int   `json:"index,omitempty"` // set in stream deltas
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

// ChatRequest is POST /v1/chat/completions. Stream is set by the method called.
type ChatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	TopP        *float64  `json:"top_p,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stop        []string  `json:"stop,omitempty"`
	Seed        *int64    `json:"seed,omitempty"`
	Tools       []any     `json:"tools,omitempty"`
	ToolChoice  any       `json:"tool_choice,omitempty"`
	// Requirements asks for nodes with given capabilities (docs/features/peer-capabilities.md).
	Requirements map[string]any `json:"requirements,omitempty"`
	// Licence is the request-level licence constraint (docs/features/licence-routing.md,
	// page 12 / ADR-047 C6). It is a narrow-only override of the project's flow licence block:
	// it may add required flags / required licences, narrow the accepted set, add denied uses,
	// and only tighten the unknown policy. The gateway validates and intersects it server-side
	// (agent_runs_api.go / licence_flow_bridge.go); the client only constructs the value, so a
	// hostile client can never widen a ceiling (CWE-863, NIST AC-3 / AC-6).
	// SECURITY: every entry is allow-listed against the licence registry (ids, flags, uses)
	// before the request is accepted; unresolvable entries are dropped, not honoured.
	Licence map[string]any `json:"licence,omitempty"`
	// Extra holds any other field of the request; it never overrides the fields above.
	Extra  map[string]any `json:"-"`
	stream bool
}

// MarshalJSON merges Extra under the typed fields.
func (r ChatRequest) MarshalJSON() ([]byte, error) {
	type plain ChatRequest
	b, err := json.Marshal(struct {
		plain
		Stream bool `json:"stream"`
	}{plain(r), r.stream})
	if err != nil || len(r.Extra) == 0 {
		return b, err
	}
	m := map[string]any{}
	for k, v := range r.Extra {
		m[k] = v
	}
	var typed map[string]json.RawMessage
	if err := json.Unmarshal(b, &typed); err != nil {
		return nil, err
	}
	for k, v := range typed {
		m[k] = v // SECURITY: typed fields win, Extra cannot change model or stream
	}
	return json.Marshal(m)
}

// Usage is the token count of one answer.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Choice is one answer of a chat completion.
type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

// ChatResponse is the answer of a chat completion.
type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   *Usage   `json:"usage,omitempty"`
}

// Text returns the first choice's text, or "".
func (r *ChatResponse) Text() string {
	if r == nil || len(r.Choices) == 0 {
		return ""
	}
	return r.Choices[0].Message.Content
}

// ChunkChoice is one choice of a stream chunk.
type ChunkChoice struct {
	Index int `json:"index"`
	Delta struct {
		Role      string     `json:"role,omitempty"`
		Content   string     `json:"content,omitempty"`
		ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	} `json:"delta"`
	FinishReason *string `json:"finish_reason"`
}

// ChatChunk is one event of a streamed chat completion.
type ChatChunk struct {
	ID      string        `json:"id"`
	Object  string        `json:"object"`
	Created int64         `json:"created"`
	Model   string        `json:"model"`
	Choices []ChunkChoice `json:"choices"`
	Usage   *Usage        `json:"usage,omitempty"`
}

// Text returns the first choice's delta text, or "".
func (c *ChatChunk) Text() string {
	if c == nil || len(c.Choices) == 0 {
		return ""
	}
	return c.Choices[0].Delta.Content
}

// Health returns GET /health (no key needed by the gateway; the client sends it anyway).
func (c *Client) Health(ctx context.Context) (*Health, error) {
	var h Health
	if err := c.doJSON(ctx, http.MethodGet, "/health", nil, nil, &h); err != nil {
		return nil, err
	}
	return &h, nil
}

// Models returns the models some node can serve now, filtered by the key's allow-list.
func (c *Client) Models(ctx context.Context) ([]Model, error) {
	var out struct {
		Data []Model `json:"data"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/models", nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// Model returns one catalog entry (an *APIError with status 404 when nobody serves it).
func (c *Client) Model(ctx context.Context, id string) (*Model, error) {
	// SECURITY: allow-list before the name goes into the path (CWE-22).
	if !modelRe.MatchString(id) || strings.Contains(id, "..") {
		return nil, ErrInvalidID
	}
	var m Model
	if err := c.doJSON(ctx, http.MethodGet, "/v1/models/"+escapeModel(id), nil, nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// escapeModel path-escapes each "/"-separated part of a model name.
func escapeModel(id string) string {
	parts := strings.Split(id, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// Chat sends a chat completion and waits for the whole answer.
func (c *Client) Chat(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	req.stream = false
	var out ChatResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/chat/completions", nil, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ChatStream is a streamed chat completion. Call Next until it returns false, then Err.
// Close ends it early. It is not safe for concurrent use.
type ChatStream struct {
	res   *http.Response
	sc    *bufio.Scanner
	cur   *ChatChunk
	err   error
	done  bool
	reqID string
}

// maxSSELine bounds one SSE line; a chunk is far smaller (CWE-400).
const maxSSELine = 1 << 20

// ChatStream starts a streamed chat completion. The stream runs until ctx ends, the gateway
// sends [DONE] or Close is called; Options.Timeout does not apply.
func (c *Client) ChatStream(ctx context.Context, req ChatRequest) (*ChatStream, error) {
	req.stream = true
	hr, err := c.newRequest(ctx, http.MethodPost, "/v1/chat/completions", nil, req, "")
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Accept", "text/event-stream")
	res, err := c.send(hr)
	if err != nil {
		return nil, err
	}
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		res.Body.Close()
		return nil, errors.New("p2pai: the gateway did not answer with an event stream")
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 0, 64<<10), maxSSELine)
	return &ChatStream{res: res, sc: sc, reqID: res.Header.Get("X-Request-Id")}, nil
}

// Next reads the next chunk. It returns false at the end of the stream or on an error.
//
// SECURITY: ":" comment lines (the gateway's progress lines) and other SSE fields are skipped;
// an "error" object in a data line ends the stream with an *APIError.
func (s *ChatStream) Next() bool {
	if s.done {
		return false
	}
	for s.sc.Scan() {
		line := s.sc.Bytes()
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue // blank separators, ": p2p" comments, event:/id: fields
		}
		data := bytes.TrimSpace(line[5:])
		if string(data) == "[DONE]" {
			s.finish(nil)
			return false
		}
		var probe struct {
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &probe) == nil && len(probe.Error) > 0 && string(probe.Error) != "null" {
			var obj struct {
				Message string `json:"message"`
				Type    string `json:"type"`
				Code    any    `json:"code"`
			}
			e := &APIError{Status: s.res.StatusCode, RequestID: clean(s.reqID, 64)}
			if json.Unmarshal(probe.Error, &obj) == nil {
				e.Message, e.Type = clean(obj.Message, 500), clean(obj.Type, 64)
				if cs, ok := obj.Code.(string); ok {
					e.Code = clean(cs, 64)
				}
			}
			s.finish(e)
			return false
		}
		var ch ChatChunk
		if err := json.Unmarshal(data, &ch); err != nil {
			s.finish(errors.New("p2pai: the stream holds an event that is not valid JSON"))
			return false
		}
		s.cur = &ch
		return true
	}
	if err := s.sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			s.finish(errors.New("p2pai: a stream line is longer than 1 MiB"))
		} else {
			s.finish(err)
		}
		return false
	}
	// The connection ended without [DONE]: the answer may be cut.
	s.finish(io.ErrUnexpectedEOF)
	return false
}

func (s *ChatStream) finish(err error) {
	s.done, s.err, s.cur = true, err, nil
	s.res.Body.Close()
}

// Chunk returns the chunk Next read.
func (s *ChatStream) Chunk() *ChatChunk { return s.cur }

// Err returns the error that ended the stream, nil after a clean [DONE].
func (s *ChatStream) Err() error { return s.err }

// RequestID returns the gateway's X-Request-Id of the stream.
func (s *ChatStream) RequestID() string { return clean(s.reqID, 64) }

// Close ends the stream and releases the connection. It is safe to call more than once.
func (s *ChatStream) Close() error {
	if !s.done {
		s.finish(nil)
	}
	return nil
}

// EmbeddingsRequest is POST /v1/embeddings. Input is a string or a list of strings.
type EmbeddingsRequest struct {
	Model      string `json:"model"`
	Input      any    `json:"input"`
	Dimensions int    `json:"dimensions,omitempty"`
}

// Embedding is one vector of an embeddings answer.
type Embedding struct {
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

// EmbeddingsResponse is the answer of POST /v1/embeddings (float encoding).
type EmbeddingsResponse struct {
	Model string      `json:"model"`
	Data  []Embedding `json:"data"`
	Usage *Usage      `json:"usage,omitempty"`
}

// Embeddings returns one vector per input.
func (c *Client) Embeddings(ctx context.Context, req EmbeddingsRequest) (*EmbeddingsResponse, error) {
	var out EmbeddingsResponse
	if err := c.doJSON(ctx, http.MethodPost, "/v1/embeddings", nil, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// KeyUsage is GET /v1/usage: the key's own usage this month.
type KeyUsage struct {
	KeyID            string `json:"key_id"`
	Name             string `json:"name"`
	Role             string `json:"role"`
	Period           string `json:"period"`
	PromptTokens     int64  `json:"prompt_tokens"`
	CompletionTokens int64  `json:"completion_tokens"`
	TotalTokens      int64  `json:"total_tokens"`
	Requests         int64  `json:"requests"`
	MonthlyCap       *int64 `json:"monthly_cap"`
	Remaining        *int64 `json:"remaining"`
}

// Usage returns the key's own usage, cap and what is left this month.
func (c *Client) Usage(ctx context.Context) (*KeyUsage, error) {
	var u KeyUsage
	if err := c.doJSON(ctx, http.MethodGet, "/v1/usage", nil, nil, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

// Job returns GET /v1/jobs/{id}: state, stage, progress and ETA, as the gateway's JSON object.
func (c *Client) Job(ctx context.Context, id string) (map[string]any, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	var out map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/v1/jobs/"+id, nil, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
