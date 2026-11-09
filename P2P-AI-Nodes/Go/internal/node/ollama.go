package node

// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).

import (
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

func (o *Ollama) keep(name string, ka int) error {
	_, err := o.c.JSON("POST", "/api/generate", map[string]any{"model": name, "prompt": "", "keep_alive": ka, "stream": false}, nil)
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
		return o.c.Stream("POST", "/api/chat", body, fn)
	}
	return o.c.Stream("POST", "/api/generate", map[string]any{"model": name, "prompt": cmd["prompt"], "stream": true, "keep_alive": -1, "options": options}, fn)
}
