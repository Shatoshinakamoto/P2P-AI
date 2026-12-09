package node

// lab_broker.go -- the chat-only model broker for offline security labs (ADR-063, design section 8.3).
//
// Purpose: a lab has no network, but its engine (P2P-AI's own lab driver, or ARTEX through the
// driver's shim) needs a model. The node serves one Unix socket, mounted into the lab runner's
// container, that answers chat requests with this node's own local model. Model calls therefore
// never leave the node's machine, and the socket can carry chat text and nothing else.
//
//	POST /v1/lab/chat {"messages": [{"role": "system"|"user"|"assistant", "content": string}], "max_tokens"?: 1-2048}
//	  -> {"content": string}
//
// Inputs and trust boundaries: everything on the socket comes from inside a lab (untrusted: a
// prompt-injected engine, a hostile target). The model name and backend address are operator
// configuration (lab_infer_model, ollama_url), never request data.
//
// Security controls:
//   - CWE-918 / NIST SC-7(5): no URL, host, model, tool, file or format field is accepted; unknown
//     fields are refused; the backend is the node's configured model server only.
//   - CWE-400 / CWE-770: request at most 256 KiB, at most 64 messages, each at most 64 KiB, answer
//     capped by max_tokens (<= 2048) and 64 KiB; one call at a time; at most 30 calls a minute.
//   - CWE-532: only counts and durations are logged, never prompt or answer text.
//   - CWE-209: fixed error codes; backend errors are not echoed.
//   - Socket mode 0660 in a folder the operator shares with the lab runner only (CWE-668).
//
// Dependencies: Go standard library; this package's Ollama client.

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	labBrokerMaxBody     = 256 << 10
	labBrokerMaxMessages = 64
	labBrokerMaxContent  = 64 << 10
	labBrokerMaxAnswer   = 64 << 10
	labBrokerMaxTokens   = 2048
	labBrokerPerMinute   = 30
	labBrokerCallTimeout = 120 * time.Second
)

// labChatFunc runs one chat on the node's model and returns the answer text. Replaced in tests.
type labChatFunc func(ctx context.Context, msgs []any, maxTokens int) (string, error)

// labBroker is the handler behind the lab socket.
type labBroker struct {
	chat labChatFunc
	mu   sync.Mutex // one call at a time
	rmu  sync.Mutex
	win  time.Time
	used int
	now  func() time.Time
}

func (b *labBroker) allow() bool {
	b.rmu.Lock()
	defer b.rmu.Unlock()
	now := b.now()
	if now.Sub(b.win) >= time.Minute {
		b.win, b.used = now, 0
	}
	if b.used >= labBrokerPerMinute {
		return false
	}
	b.used++
	return true
}

func labFail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code}})
}

// parseLabChat validates a broker request. SECURITY: exact allow-list (CWE-20).
func parseLabChat(body map[string]any) ([]any, int, string) {
	for k := range body {
		if k != "messages" && k != "max_tokens" {
			return nil, 0, "unknown_field"
		}
	}
	maxTok := 512
	if v, ok := body["max_tokens"]; ok {
		f, isNum := v.(float64)
		if !isNum || f != float64(int(f)) || f < 1 || f > labBrokerMaxTokens {
			return nil, 0, "invalid_max_tokens"
		}
		maxTok = int(f)
	}
	list, ok := body["messages"].([]any)
	if !ok || len(list) == 0 || len(list) > labBrokerMaxMessages {
		return nil, 0, "invalid_messages"
	}
	out := make([]any, 0, len(list))
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok || len(m) != 2 {
			return nil, 0, "invalid_messages"
		}
		role, _ := m["role"].(string)
		content, isStr := m["content"].(string)
		if (role != "system" && role != "user" && role != "assistant") || !isStr || len(content) > labBrokerMaxContent ||
			strings.IndexByte(content, 0) >= 0 {
			return nil, 0, "invalid_messages"
		}
		out = append(out, map[string]any{"role": role, "content": content})
	}
	return out, maxTok, ""
}

func (b *labBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/lab/chat" {
		labFail(w, 404, "not_found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, labBrokerMaxBody)
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		labFail(w, 400, "invalid_json")
		return
	}
	msgs, maxTok, bad := parseLabChat(body)
	if bad != "" {
		labFail(w, 400, bad)
		return
	}
	if !b.allow() {
		labFail(w, 429, "rate_limited")
		return
	}
	if !b.mu.TryLock() {
		labFail(w, 429, "busy")
		return
	}
	defer b.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), labBrokerCallTimeout)
	defer cancel()
	start := time.Now()
	text, err := b.chat(ctx, msgs, maxTok)
	if err != nil {
		log.Printf("lab broker: model call failed after %d ms", time.Since(start).Milliseconds())
		labFail(w, 502, "model_unavailable")
		return
	}
	if len(text) > labBrokerMaxAnswer {
		text = text[:labBrokerMaxAnswer]
	}
	log.Printf("lab broker: %d messages, %d answer bytes, %d ms", len(msgs), len(text), time.Since(start).Milliseconds())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"content": text})
}

