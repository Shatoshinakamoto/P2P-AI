package node

// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Tag struct {
	Name, Digest string
	Size         int64
}

type Running struct {
	Name, Digest string
	VRAMBytes    int64
	Size         int64
}

// Ollama is the provider-Ollama client. c has a 10 minute whole-request timeout; pc (pulls only) has none and relies
// on PullIdle between progress lines instead, because a large model download can take hours.
type Ollama struct{ c, pc *Client }

// PullIdle is how long a pull may go without a progress line before the node gives up (NODE-SPEC 4.1).
var PullIdle = 30 * time.Minute

func NewOllama(base string) (*Ollama, error) { return NewOllamaWithTLS(base, TLSConfig{}) }

// NewOllamaWithTLS configures a separate trust policy for the provider-local Ollama endpoint (local only).
func NewOllamaWithTLS(base string, tlsConfig TLSConfig) (*Ollama, error) {
	return NewOllamaWithPolicy(base, tlsConfig, false)
}

// NewOllamaWithPolicy builds the provider-Ollama client with the NODE-SPEC 10.1 address policy.
// allowRemote is config ollama_allow_remote. SECURITY: the URL is checked here and every resolved address is
// checked again at connect time, so the node cannot be pointed at metadata or remote hosts (CWE-918).
func NewOllamaWithPolicy(base string, tlsConfig TLSConfig, allowRemote bool) (*Ollama, error) {
	p, err := CheckOllamaURL(base, allowRemote)
	if err != nil {
		return nil, err
	}
	c, err := newClient(base, tlsConfig, 10*time.Minute, policyControl(p.Scheme, allowRemote))
	if err != nil {
		return nil, err
	}
	// SECURITY: the same address policy and TLS settings; only the whole-request timeout differs (StreamIdle).
	pc, err := newClient(base, tlsConfig, 0, policyControl(p.Scheme, allowRemote))
	if err != nil {
		return nil, err
	}
	withBreaker(c, pc) // fail fast while the backend is unreachable (backend_breaker.go)
	return &Ollama{c, pc}, nil
}

func asList(v any) []map[string]any {
	out := []map[string]any{}
	if l, ok := v.([]any); ok {
		for _, x := range l {
			if m, ok := x.(map[string]any); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func str(m map[string]any, k string) string  { s, _ := m[k].(string); return s }
func num(m map[string]any, k string) float64 { f, _ := m[k].(float64); return f }
func sub(m map[string]any, k string) map[string]any {
	s, _ := m[k].(map[string]any)
	if s == nil {
		return map[string]any{}
	}
	return s
}
func firstStr(m map[string]any, ks ...string) string {
	for _, k := range ks {
		if s := str(m, k); s != "" {
			return s
		}
	}
	return ""
}

func (o *Ollama) Tags() ([]Tag, error) {
	r, err := o.c.JSON("GET", "/api/tags", nil, nil)
	if err != nil {
		return nil, err
	}
	var out []Tag
	for _, m := range asList(r["models"]) {
		// SECURITY: capSize keeps a hostile or broken size in 0..2^51 before the int64 conversion (CWE-190).
		out = append(out, Tag{firstStr(m, "name", "model"), strings.ToLower(str(m, "digest")), capSize(num(m, "size"))})
	}
	return out, nil
}

func (o *Ollama) Ps() ([]Running, error) {
	r, err := o.c.JSON("GET", "/api/ps", nil, nil)
	if err != nil {
		return nil, err
	}
	var out []Running
	for _, m := range asList(r["models"]) {
		out = append(out, Running{firstStr(m, "name", "model"), strings.ToLower(str(m, "digest")), int64(num(m, "size_vram")), int64(num(m, "size"))})
	}
	return out, nil
}

// keep loads (ka -1: kept until unloaded) or unloads (ka 0) name. An empty /api/generate is Ollama's own way to do
// that, but an embedding-only model (embeddinggemma, qwen3-embedding) refuses /api/generate with 400 ("does not
// support generate"), so the node could never load or advertise it (PC run rs3, 2026-11-15). Only on that 400 the
// same keep_alive is sent through /api/embed with a one-letter input, which loads or unloads the model there.
// SECURITY: the model name is one the caller already checked against the operator's allowed list; the fallback is
// limited to status 400, so a timeout or a 5xx of a chat model never turns into a second load attempt (CWE-400).
func (o *Ollama) keep(name string, ka int) error {
	_, err := o.c.JSON("POST", "/api/generate", map[string]any{"model": name, "prompt": "", "keep_alive": ka, "stream": false}, nil)
	var he *HTTPError
	if err == nil || !errors.As(err, &he) || he.Status != 400 {
		return err
	}
	_, err = o.c.JSON("POST", "/api/embed", map[string]any{"model": name, "input": "a", "keep_alive": ka}, nil)
	return err
}
func (o *Ollama) Load(name string) error   { return o.keep(name, -1) }
func (o *Ollama) Unload(name string) error { return o.keep(name, 0) }

// PullStream pulls name with "stream": true and calls fn per progress object (NODE-SPEC section 4.1). fn returning
// false stops reading and closes the connection, which makes Ollama stop the download. A status >= 300, a read error,
// a line that is not JSON or PullIdle without a line is an error.
func (o *Ollama) PullStream(name string, fn func(map[string]any) bool) error {
	return o.pc.StreamIdle("POST", "/api/pull", map[string]any{"model": name, "stream": true}, PullIdle, fn)
}

// Delete removes an installed model (used when a finished pull leaves the models above the disk quota).
func (o *Ollama) Delete(name string) error {
	_, err := o.c.JSON("DELETE", "/api/delete", map[string]any{"model": name}, nil)
	return err
}
func (o *Ollama) Alive() bool { _, err := o.c.JSON("GET", "/api/version", nil, nil); return err == nil }

const (
	// maxFormatBytes and maxFormatDepth bound the optional "format" schema of run_inference.
	maxFormatBytes = 16 << 10
	maxFormatDepth = 8
)

// chatFormat checks the optional "format" of a run_inference command and returns the value to hand to Ollama's
// /api/chat: a JSON Schema object, or nothing.
//
// SECURITY: the schema comes from the gateway (a signed command, but still input). Ollama compiles it into a
// grammar, and a huge or deeply nested schema makes that expensive, so it is bounded in size and depth and anything
// else (a string, a list, an oversized object) is dropped rather than forwarded (CWE-20, CWE-400, CWE-770). A
// dropped format only means the answer is not constrained; the gateway validates every tool call itself.
func chatFormat(v any) (map[string]any, bool) {
	m, isObj := v.(map[string]any)
	if !isObj || len(m) == 0 || jsonDepth(m, 1) > maxFormatDepth {
		return nil, false
	}
	b, err := json.Marshal(m)
	if err != nil || len(b) > maxFormatBytes {
		return nil, false
	}
	return m, true
}

// jsonDepth returns the nesting depth of a decoded JSON value, stopping once it passes maxFormatDepth.
func jsonDepth(v any, depth int) int {
	if depth > maxFormatDepth {
		return depth
	}
	deepest := depth
	switch t := v.(type) {
	case map[string]any:
		for _, c := range t {
			if d := jsonDepth(c, depth+1); d > deepest {
				deepest = d
			}
		}
	case []any:
		for _, c := range t {
			if d := jsonDepth(c, depth+1); d > deepest {
				deepest = d
			}
		}
	}
	return deepest
}

// Stream maps a run_inference body to /api/chat (messages/tools) or /api/generate and calls fn per chunk.
// numPredict is the output-token cap from OutputTokenLimit (>= 1); it is always sent because Ollama's own default
// is to generate until the model stops (CWE-770). fn returning false stops reading and closes the response.
func (o *Ollama) Stream(name string, cmd map[string]any, numPredict int, fn func(map[string]any) bool) error {
	opt := sub(cmd, "options")
	options := map[string]any{"num_predict": numPredict}
	if v, ok := opt["temperature"].(float64); ok {
		options["temperature"] = v
	}
	if v := num(opt, "context_tokens"); v != 0 {
		options["num_ctx"] = int(v)
	}
	msgs, _ := cmd["messages"].([]any)
	tools, _ := cmd["tools"].([]any)
	if len(msgs) > 0 || len(tools) > 0 {
		if len(msgs) == 0 {
			msgs = []any{map[string]any{"role": "user", "content": cmd["prompt"]}}
		}
		body := map[string]any{"model": name, "messages": msgs, "stream": true, "keep_alive": -1, "options": options}
		if len(tools) > 0 {
			body["tools"] = tools
		}
		// NODE-SPEC section 4: an optional JSON Schema that constrains the answer (Ollama structured outputs).
		if f, ok := chatFormat(cmd["format"]); ok {
			body["format"] = f
		}
		return o.c.Stream("POST", "/api/chat", body, fn)
	}
	return o.c.Stream("POST", "/api/generate", map[string]any{"model": name, "prompt": cmd["prompt"], "stream": true, "keep_alive": -1, "options": options}, fn)
}

// GenerateCtx streams one plain /api/generate answer for the idle eval worker (selftrain_eval.go): temperature 0, a
// fixed seed and a hard output cap, no tools, no files. ctx ends the request at once (preemption, per-task deadline).
// keep_alive stays -1 like every other call of this node, so an eval never shortens the life of a loaded model.
// SECURITY: num_predict is always sent, because Ollama's own default is to generate until the model stops (CWE-770).
func (o *Ollama) GenerateCtx(ctx context.Context, name, prompt string, numPredict int, fn func(map[string]any) bool) error {
	return o.c.stream(ctx, "POST", "/api/generate", map[string]any{"model": name, "prompt": prompt, "stream": true, "keep_alive": -1,
		"options": map[string]any{"num_predict": numPredict, "temperature": 0.0, "seed": 42}}, fn)
}
