package node

// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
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
	// CtxTokens is the context size the backend loaded the model with (/api/ps context_length); 0 = not reported.
	// ADR-048 D32 (runtime_hints.go): reused so a job does not make the backend reload the model for a new num_ctx.
	CtxTokens int
}

// Ollama is the provider-Ollama client. c has a 10 minute whole-request timeout; pc (pulls only) has none and relies
// on PullIdle between progress lines instead, because a large model download can take hours.
type Ollama struct {
	c, pc *Client
	// status caches the last good /api/tags and /api/ps answers for Tags and Ps (statusCache).
	status statusCache
	// nx is the NEXUS Engine proxy that takes inference calls when it is in use (nexus_backend.go, ADR-038 E1), or
	// nil. Set once in NewNode before any request.
	nx *nexusBackend
	// nv is the native NEXUS lane (native_lane.go, NR-8): the only backend for `nexus/` model names, or nil. Set
	// once in NewNode before any request.
	nv *nativeLane
}

// Status reads (/api/tags, /api/ps) run on the heartbeat loop (workerStatus, Capabilities) and before a job is
// acknowledged (policy), so a slow backend must not hold either up. History of the rules below:
//   - 2026-11-17 (busy keep-alive): heartbeats came about 20 s late while a model was busy, so a read waits at most
//     StatusTimeout when a usable answer (at most StatusStale old) can stand in for it.
//   - 2026-11-21: Ollama with 54 installed models took about 2.3 s for every /api/tags, so with nothing cached a read
//     waits up to StatusColdTimeout instead; cutting it short left the node with no reading at all.
//   - 2026-11-21: the two Go nodes sent /api/ps in bursts above ollama-guard's 20 requests a second, so an answer
//     younger than StatusFresh is reused and callers share one read.
//   - 2026-11-22: ollama-guard then refused status reads for "too many requests in flight" (its limit of 8 is shared
//     by both nodes' reads and chats). A read the node gave up on after StatusTimeout kept running at the guard and
//     at Ollama, and every few seconds another one was started, so given-up reads piled up there. Now each path has
//     at most ONE read in flight: a caller that stops waiting leaves it running (bounded by StatusColdTimeout) and the
//     next callers join it, and its answer fills the cache when it arrives. A refusal by the backend (429, 503) is
//     treated like a timeout: the last good reading is used.
//
// Variables so tests can shorten them.
var (
	StatusFresh       = 500 * time.Millisecond
	StatusTimeout     = 2 * time.Second
	StatusColdTimeout = 30 * time.Second
	StatusStale       = 60 * time.Second
)

// statusSlot is the cached answer and the one running read of one status path. Guarded by mu.
type statusSlot[T any] struct {
	mu      sync.Mutex
	val     T
	at      time.Time     // time of the last good answer (zero: none yet)
	fresh   time.Time     // until when val is reused without a read (StatusFresh); invalidate clears it
	gen     uint64        // bumped by invalidate; a read started before the bump does not satisfy a later caller
	running chan struct{} // closed when the running read ends; nil when no read runs
	runGen  uint64        // gen when the running read started
	started time.Time     // when the running read started
	lastErr error         // result of the last finished read (nil after a good one)
}

// statusCache holds both status paths.
type statusCache struct {
	tags statusSlot[[]Tag]
	ps   statusSlot[[]Running]
}

// invalidate drops the StatusFresh reuse of both answers and makes callers wait for a read started after this call
// (the stale fallback stays). Called after a load, an unload, a pull or a delete, so the node never acts on its own
// old reading.
func (o *Ollama) invalidate() {
	for _, f := range []func(){o.status.tags.invalidate, o.status.ps.invalidate} {
		f()
	}
}

func (s *statusSlot[T]) invalidate() {
	s.mu.Lock()
	s.fresh, s.gen = time.Time{}, s.gen+1
	s.mu.Unlock()
}

// softStatusErr reports errors after which the last good reading may stand in: a read that took too long, or the
// backend (or ollama-guard in front of it) refusing for load (429, 503). A refused connection, an open breaker or any
// other status is not soft, so a dead or misbehaving backend still fails fast.
func softStatusErr(err error) bool {
	var he *HTTPError
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &he) && (he.Status == 429 || he.Status == 503))
}

// statusGet returns the answer of slot s for path, read with parse. See the variable block above for the rules.
// SECURITY: at most one backend read per path at a time and a reused fresh answer, so callers cannot multiply the load
// on a shared, rate-limited backend (CWE-770); every wait and every read is bounded (CWE-400); a stand-in answer is
// the node's own reading, never older than StatusStale, and the policy still checks every job against it (NIST AC-3).
func statusGet[T any](o *Ollama, s *statusSlot[T], path string, parse func(map[string]any) T, clone func(T) T) (T, error) {
	var zero T
	for attempt := 0; attempt < 2; attempt++ {
		s.mu.Lock()
		now := time.Now()
		if !s.at.IsZero() && now.Before(s.fresh) {
			v := clone(s.val)
			s.mu.Unlock()
			return v, nil
		}
		usable := !s.at.IsZero() && now.Sub(s.at) <= StatusStale
		if s.running != nil && usable && now.Sub(s.started) >= StatusTimeout {
			// The running read is already slower than we would wait: use the reading now.
			v := clone(s.val)
			s.mu.Unlock()
			return v, nil
		}
		if s.running == nil {
			ch := make(chan struct{})
			s.running, s.runGen, s.started = ch, s.gen, now
			// The limits are read here, not in the goroutine, which may outlive the caller.
			limit, fresh := StatusColdTimeout, StatusFresh
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), limit)
				defer cancel()
				r, err := o.c.JSONCtx(ctx, "GET", path, nil, nil)
				s.mu.Lock()
				if err == nil {
					s.val, s.at = parse(r), time.Now()
					if s.runGen == s.gen {
						s.fresh = s.at.Add(fresh)
					}
				}
				s.lastErr, s.running = err, nil
				s.mu.Unlock()
				close(ch)
			}()
		}
		ch, stale := s.running, s.runGen != s.gen
		s.mu.Unlock()
		wait := StatusColdTimeout
		if usable {
			wait = StatusTimeout
		}
		timer := time.NewTimer(wait)
		select {
		case <-ch:
			timer.Stop()
			if stale {
				continue // that read started before a model change: read once more
			}
			s.mu.Lock()
			err, v, ok := s.lastErr, clone(s.val), !s.at.IsZero() && time.Since(s.at) <= StatusStale
			s.mu.Unlock()
			if err == nil || (ok && softStatusErr(err)) {
				return v, nil
			}
			return zero, err
		case <-timer.C:
			if usable {
				s.mu.Lock()
				v := clone(s.val)
				s.mu.Unlock()
				return v, nil
			}
			return zero, fmt.Errorf("%s: %w", path, context.DeadlineExceeded)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.at.IsZero() && time.Since(s.at) <= StatusStale {
		return clone(s.val), nil
	}
	return zero, fmt.Errorf("%s: %w", path, context.DeadlineExceeded)
}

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
	return &Ollama{c: c, pc: pc}, nil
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

// Tags lists the installed models (/api/tags), bounded, shared and cached (statusGet). Any error that is not soft
// (backend down, breaker open) is returned at once, so a dead backend still fails fast.
func (o *Ollama) Tags() ([]Tag, error) {
	return statusGet(o, &o.status.tags, "/api/tags", func(r map[string]any) []Tag {
		var out []Tag
		for _, m := range asList(r["models"]) {
			// SECURITY: capSize keeps a hostile or broken size in 0..2^51 before the int64 conversion (CWE-190).
			out = append(out, Tag{firstStr(m, "name", "model"), strings.ToLower(str(m, "digest")), capSize(num(m, "size"))})
		}
		return out
	}, func(v []Tag) []Tag { return append([]Tag(nil), v...) })
}

// Ps lists the loaded models (/api/ps), bounded, shared and cached like Tags.
func (o *Ollama) Ps() ([]Running, error) {
	return statusGet(o, &o.status.ps, "/api/ps", func(r map[string]any) []Running {
		var out []Running
		for _, m := range asList(r["models"]) {
			out = append(out, Running{Name: firstStr(m, "name", "model"), Digest: strings.ToLower(str(m, "digest")),
				VRAMBytes: int64(num(m, "size_vram")), Size: int64(num(m, "size")), CtxTokens: psCtxTokens(m)})
		}
		return out
	}, func(v []Running) []Running { return append([]Running(nil), v...) })
}

// keep loads (ka -1: kept until unloaded) or unloads (ka 0) name. An empty /api/generate is Ollama's own way to do
// that, but an embedding-only model (embeddinggemma, qwen3-embedding) refuses /api/generate with 400 ("does not
// support generate"), so the node could never load or advertise it (PC run rs3, 2026-11-15). Only on that 400 the
// same keep_alive is sent through /api/embed with a one-letter input, which loads or unloads the model there.
// SECURITY: the model name is one the caller already checked against the operator's allowed list; the fallback is
// limited to status 400, so a timeout or a 5xx of a chat model never turns into a second load attempt (CWE-400).
func (o *Ollama) keep(name string, ka int) error {
	defer o.invalidate() // what is loaded may have changed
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
	defer o.invalidate() // what is installed may have changed
	return o.pc.StreamIdle("POST", "/api/pull", map[string]any{"model": name, "stream": true}, PullIdle, fn)
}

// Delete removes an installed model (used when a finished pull leaves the models above the disk quota).
func (o *Ollama) Delete(name string) error {
	defer o.invalidate()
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
	return o.StreamCtx(context.Background(), name, cmd, numPredict, fn)
}

// StreamCtx is Stream with a context: ending ctx closes the backend request at once, also while the backend is
// still evaluating the prompt and has sent nothing yet (ADR-048 A9, cancel_job reaching prefill).
func (o *Ollama) StreamCtx(ctx context.Context, name string, cmd map[string]any, numPredict int, fn func(map[string]any) bool) error {
	if wantsSwarm(cmd) {
		// ADR-038 E10: a grant-covered NEXUS swarm run (nexus_swarm.go); SECURITY: never falls back (CWE-436).
		return o.swarmStream(ctx, cmd, numPredict, fn)
	}
	opt := sub(cmd, "options")
	options := map[string]any{"num_predict": numPredict}
	if v, ok := opt["temperature"].(float64); ok {
		options["temperature"] = v
	}
	if v := num(opt, "context_tokens"); v != 0 {
		options["num_ctx"] = int(v)
	}
	// PRV-23b (2026-12-07): top_p, top_k, seed and stop used to be dropped here although the gateway accepts and checks
	// them (options.go checkOptions), so a chat's run settings silently did nothing. samplingOptions re-checks each
	// value against the same ranges (the command is signed, but still input; CWE-20) and leaves out anything else.
	for k, v := range samplingOptions(opt) {
		options[k] = v
	}
	msgs, _ := cmd["messages"].([]any)
	tools, _ := cmd["tools"].([]any)
	if len(msgs) > 0 || len(tools) > 0 {
		if len(msgs) == 0 {
			msgs = []any{map[string]any{"role": "user", "content": cmd["prompt"]}}
		}
		body := map[string]any{"model": name, "messages": msgs, "stream": true, "keep_alive": -1, "options": options}
		// PRV-23b Think: an explicit true/false goes to Ollama's "think"; any other value is ignored (CWE-20).
		if th, ok := cmd["think"].(bool); ok {
			body["think"] = th
		}
		if len(tools) > 0 {
			body["tools"] = tools
		}
		// NODE-SPEC section 4: an optional JSON Schema that constrains the answer (Ollama structured outputs).
		if f, ok := chatFormat(cmd["format"]); ok {
			body["format"] = f
		}
		// LIC-10b: a licence pool goes to the NEXUS proxy as nexus_licence_pool (refused when it cannot go there).
		if err := o.addLicencePool(cmd, body); err != nil {
			return err
		}
		// ADR-039 M9: the injection relay flag goes only to a NEXUS proxy (nexus_inject.go); plain Ollama never sees it.
		if wantsInject(cmd) && o.Engine() == "nexus-proxy" {
			body["nexus_inject"] = true
		}
		return o.inferStream(ctx, "/api/chat", body, fn)
	}
	body := map[string]any{"model": name, "prompt": cmd["prompt"], "stream": true, "keep_alive": -1, "options": options}
	if err := o.addLicencePool(cmd, body); err != nil {
		return err
	}
	return o.inferStream(ctx, "/api/generate", body, fn)
}

// Bounds of the sampling options a node passes on, the same as the gateway's options.go (checkOptions).
const (
	maxSeedAbs   = 1 << 53
	maxStopWords = 16
	maxStopBytes = 200
)

// samplingOptions returns the allow-listed sampling options of a run_inference command, each checked against the
// gateway's ranges: top_p 0..1, top_k integer 0..1000, seed integer |seed| <= 2^53, stop up to 16 strings of at most
// 200 bytes. A value out of range or of the wrong type is left out (the backend then uses its default), never
// passed on (CWE-20, CWE-770).
func samplingOptions(opt map[string]any) map[string]any {
	out := map[string]any{}
	if v, ok := opt["top_p"].(float64); ok && v >= 0 && v <= 1 {
		out["top_p"] = v
	}
	if v, ok := opt["top_k"].(float64); ok && v == math.Trunc(v) && v >= 0 && v <= 1000 {
		out["top_k"] = int(v)
	}
	if v, ok := opt["seed"].(float64); ok && v == math.Trunc(v) && math.Abs(v) <= maxSeedAbs {
		out["seed"] = int64(v)
	}
	var stops []string
	switch st := opt["stop"].(type) {
	case string:
		stops = []string{st}
	case []any:
		for _, x := range st {
			s, isStr := x.(string)
			if !isStr {
				return out
			}
			stops = append(stops, s)
		}
	}
	if len(stops) > 0 && len(stops) <= maxStopWords {
		for _, s := range stops {
			if s == "" || len(s) > maxStopBytes {
				return out
			}
		}
		out["stop"] = stops
	}
	return out
}

// GenerateCtx streams one plain /api/generate answer for the idle eval worker (selftrain_eval.go): temperature 0, a
// fixed seed and a hard output cap, no tools, no files. ctx ends the request at once (preemption, per-task deadline).
// keep_alive stays -1 like every other call of this node, so an eval never shortens the life of a loaded model.
// SECURITY: num_predict is always sent, because Ollama's own default is to generate until the model stops (CWE-770).
func (o *Ollama) GenerateCtx(ctx context.Context, name, prompt string, numPredict int, fn func(map[string]any) bool) error {
	return o.inferStream(ctx, "/api/generate", map[string]any{"model": name, "prompt": prompt, "stream": true, "keep_alive": -1,
		"options": map[string]any{"num_predict": numPredict, "temperature": 0.0, "seed": 42}}, fn)
}
