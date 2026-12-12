// Package labartex bridges the offline lab's chat-only model broker to the OpenAI-compatible
// /v1/chat/completions API that a separately installed ARTEX (ADR-063 section 8.3) expects, so an
// arm's-length ARTEX process inside the no-network lab can reach a model without ever opening a
// network socket.
//
// Place in the project: it runs inside the lab container only, started by the artex lab driver
// (cmd/p2plab-artex, a later increment). It is the one and only thing ARTEX talks to for inference;
// ARTEX is pointed at it with ARTEX_LLM_BASE_URL=http://127.0.0.1:<port>/v1. Because ARTEX reaches
// it over plain loopback HTTP and this package never imports or links any ARTEX code, the AGPL-3.0
// boundary of section 8.3.1 is preserved (ARTEX stays a separate program).
//
// Inputs and trust boundaries: the HTTP request body comes from ARTEX, which is itself driving over
// a person's own (possibly malicious) code, so it is untrusted (CWE-20). The broker answer is an
// untrusted model completion. The bridge validates and clamps every request to the broker's own
// allow-list before forwarding, and shapes the answer back without interpreting it.
//
// Security controls:
//   - Loopback only: the listener binds 127.0.0.1, never a routable address (NIST SC-7, CWE-668).
//   - Request bounds: a hard body-size cap and the broker's limits on message count, content length
//     and max_tokens (CWE-400, CWE-770).
//   - Role allow-list: only system/user/assistant reach the broker; other roles are coerced to the
//     nearest allowed one, never passed through blindly (CWE-20).
//   - Optional bearer token minted by the caller, required on every request, so even on loopback a
//     stray in-container process cannot use the bridge (defense in depth, NIST AC-3).
//   - No egress: the bridge only ever dials the broker's Unix socket; it opens no network socket, so
//     it cannot be turned into an exfiltration channel (CWE-918). The lab's egress canaries are the
//     backstop.
//
// Dependencies: Go standard library only.
package labartex

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	// maxRequestBytes caps the OpenAI request body the bridge will read (CWE-400). ARTEX prompts are
	// large but bounded; this is comfortably above a full context window of text.
	maxRequestBytes = 4 << 20
	// brokerMaxMessages / brokerMaxContent / brokerMaxTokens mirror the broker's own limits
	// (internal/node/lab_broker.go) so the bridge rejects or clamps before the broker has to.
	brokerMaxMessages = 64
	brokerMaxContent  = 64 << 10
	brokerMaxTokens   = 2048
	// defaultMaxTokens is used when the request names none; it keeps answers bounded.
	defaultMaxTokens = 1024
	// answerLimit bounds how much of the broker answer the bridge reads back (CWE-400).
	answerLimit = 128 << 10
)

// Bridge is a configured OpenAI-to-broker translator. Build one with New, then mount Handler on a
// loopback server, or use ListenAndServe.
type Bridge struct {
	brokerSocket string
	brokerModel  string // reported as the model name in responses; cosmetic only
	token        string // required bearer token, or "" to accept any Authorization
	client       *http.Client
}

// New builds a Bridge.
//
// brokerSocket is the absolute path of the node's chat-only broker Unix socket inside the container
// (the P2P_LAB_INFER_SOCKET the runner sets). model is the label echoed back as the response model
// (purely cosmetic; the broker chooses the real model). token, when non-empty, must be presented as
// "Authorization: Bearer <token>" on every request.
//
// Security: the HTTP client is pinned to dial only the Unix socket, so no value in a request can make
// it reach the network (CWE-918). Preconditions: brokerSocket must be a path the broker is serving.
func New(brokerSocket, model, token string) (*Bridge, error) {
	if brokerSocket == "" {
		return nil, errors.New("labartex: broker socket path is required")
	}
	if model == "" {
		model = "p2p-lab-broker"
	}
	// SECURITY: the transport dials ONLY the broker's Unix socket regardless of the URL host, so the
	// bridge can never be redirected to a network address (CWE-918, NIST SC-7).
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", brokerSocket)
		},
		DisableKeepAlives: true,
	}
	return &Bridge{
		brokerSocket: brokerSocket,
		brokerModel:  model,
		token:        token,
		// The broker serializes calls and is slow; give a generous but finite timeout (CWE-400).
		client: &http.Client{Timeout: 170 * time.Second, Transport: tr},
	}, nil
}

// openAIMessage is one chat message in an OpenAI request. Content may be a plain string or an array
// of content parts; the bridge flattens the text parts and ignores the rest.
type openAIMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// openAIRequest is the subset of the OpenAI chat-completions request the bridge understands. Any
// other field (tools, functions, temperature, stream, ...) is accepted and ignored: the chat-only
// broker supports none of them, and silently dropping them is safer than honoring them.
type openAIRequest struct {
	Messages  []openAIMessage `json:"messages"`
	MaxTokens *int            `json:"max_tokens"`
	Stream    bool            `json:"stream"`
}

// brokerRequest is the broker's /v1/lab/chat body (allow-list: messages + max_tokens only).
type brokerRequest struct {
	Messages  []brokerMessage `json:"messages"`
	MaxTokens int             `json:"max_tokens"`
}

type brokerMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Handler is the http.Handler that serves POST /v1/chat/completions. SECURITY: it is written to be
// mounted only on a loopback listener (see ListenAndServe); it performs no authorization beyond the
// optional bearer token because it is not meant to be network-reachable.
func (b *Bridge) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", b.handleChat)
	// A minimal models list: some OpenAI clients probe it on startup.
	mux.HandleFunc("/v1/models", b.handleModels)
	return mux
}

func (b *Bridge) authOK(r *http.Request) bool {
	if b.token == "" {
		return true
	}
	const p = "Bearer "
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, p) {
		return false
	}
	// SECURITY: constant-time compare so a wrong token cannot be guessed by timing (CWE-208).
	return subtle.ConstantTimeCompare([]byte(h[len(p):]), []byte(b.token)) == 1
}

func (b *Bridge) handleModels(w http.ResponseWriter, r *http.Request) {
	if !b.authOK(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data":   []map[string]any{{"id": b.brokerModel, "object": "model", "owned_by": "p2p-lab"}},
	})
}

func (b *Bridge) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !b.authOK(r) {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	// SECURITY: bound the body before decoding (CWE-400).
	var req openAIRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, maxRequestBytes+1))
	if err := dec.Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.Stream {
		// Streaming is not supported by the chat-only broker; tell the client plainly rather than
		// pretend. ARTEX falls back to a non-streamed call.
		writeErr(w, http.StatusBadRequest, "streaming is not supported by the offline lab broker")
		return
	}
	bmsgs, err := toBrokerMessages(req.Messages)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	maxTok := defaultMaxTokens
	if req.MaxTokens != nil {
		maxTok = *req.MaxTokens
	}
	if maxTok < 1 {
		maxTok = 1
	}
	if maxTok > brokerMaxTokens {
		maxTok = brokerMaxTokens // SECURITY: clamp to the broker's ceiling (CWE-770).
	}

	content, err := b.callBroker(r.Context(), brokerRequest{Messages: bmsgs, MaxTokens: maxTok})
	if err != nil {
		// 502: the upstream (broker) failed. No broker detail is leaked beyond a short reason.
		writeErr(w, http.StatusBadGateway, "broker call failed: "+err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "labchat-" + randID(),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   b.brokerModel,
		"choices": []map[string]any{{
			"index":         0,
			"message":       map[string]any{"role": "assistant", "content": content},
			"finish_reason": "stop",
		}},
	})
}

// toBrokerMessages validates and coerces OpenAI messages into the broker's allow-list. SECURITY:
// roles are coerced to system/user/assistant (never passed through unknown), content is flattened to
// text and length-capped, and the message count is bounded (CWE-20, CWE-400).
func toBrokerMessages(in []openAIMessage) ([]brokerMessage, error) {
	if len(in) == 0 {
		return nil, errors.New("messages is required and must be non-empty")
	}
	if len(in) > brokerMaxMessages {
		return nil, fmt.Errorf("too many messages (max %d)", brokerMaxMessages)
	}
	out := make([]brokerMessage, 0, len(in))
	for _, m := range in {
		role := coerceRole(m.Role)
		content := flattenContent(m.Content)
		if len(content) > brokerMaxContent {
			content = content[:brokerMaxContent] // SECURITY: cap before the broker has to (CWE-400).
		}
		out = append(out, brokerMessage{Role: role, Content: content})
	}
	return out, nil
}

// coerceRole maps any OpenAI role to one the broker accepts. tool/function results and the
// "developer" role carry context, so they become user/system text rather than being dropped.
func coerceRole(r string) string {
	switch r {
	case "system", "user", "assistant":
		return r
	case "developer":
		return "system"
	default: // tool, function, or anything unexpected: treat as user-provided context.
		return "user"
	}
}

// flattenContent turns OpenAI content (a string, or an array of {type,text} parts) into plain text.
// Non-text parts (images, audio) are ignored: the broker is text-only.
func flattenContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if p.Text != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return ""
}

// callBroker posts the request to the broker over its Unix socket and returns the answer content.
func (b *Bridge) callBroker(ctx context.Context, br brokerRequest) (string, error) {
	body, err := json.Marshal(br)
	if err != nil {
		return "", err
	}
	// The host in the URL is ignored by the pinned Unix-socket transport.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://lab/v1/lab/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return "", errors.New("broker unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("broker status %d", resp.StatusCode)
	}
	var out struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, answerLimit+1024)).Decode(&out); err != nil {
		return "", errors.New("broker answer invalid")
	}
	if len(out.Content) > answerLimit {
		out.Content = out.Content[:answerLimit]
	}
	return out.Content, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr writes an OpenAI-shaped error object so ARTEX's client parses it.
func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"message": msg, "type": "invalid_request_error"}})
}
