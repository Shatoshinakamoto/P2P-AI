package node

// nexus_backend.go — ADR-038 phase E1: the Go node prefers a NEXUS Engine proxy for inference when one answers.
//
// Purpose: when a NEXUS Engine proxy runs beside the node in its P2P-AI profile (crate nexus-p2p-profile in the
// nexus-engine repository), run_inference, embed and the idle eval worker send their model calls to it instead of
// straight to Ollama. Nexus then adds its own planning, caching and routing in front of the same models. Model
// management (tags, ps, load, unload, pull, delete) always stays on ollama_url, because the Nexus profile does not
// serve /api/delete and passes the rest through to Ollama anyway.
//
// Inputs: config model_engine, nexus_url, nexus_token_file, nexus_tls, ollama_allow_remote; the proxy's answers.
// Outputs: the engine in use and the handshake record, sent as capabilities `model_engine` and `nexus`.
// Trust boundary: the proxy is a backend like Ollama: its answers are untrusted and go through the same bounded
// readers (httpc.go). The bearer token is a secret the node holds; the proxy is the only place it is sent.
//
// Security controls:
//   - the URL passes the NODE-SPEC 10.1 ollama_url policy at startup and every resolved address is checked again at
//     connect time, so model_engine cannot be used to reach metadata services or remote hosts (CWE-918);
//   - the token comes from a file only, 32-4096 visible ASCII characters (which also rules out header injection,
//     CWE-113), is never logged or reported, and is sent only in the Authorization header to nexus_url (CWE-798,
//     CWE-532, NIST IA-5);
//   - Nexus is used only after a handshake that names the p2p-ai profile, version 1 and the nexus-proxy service with
//     strictly shaped fields; anything else means "no Nexus" (fail closed to Ollama, CWE-20, CWE-636);
//   - redirects are off for every backend client (httpc.go), so the token is never forwarded elsewhere;
//   - "nexus-runtime" is refused until the native backend exists (ADR-038 E4); it will then serve only models on the
//     parity pass list (E3, nexus_parity.go, decision X1), so no unproven runtime serves network traffic;
//   - in "auto", a Nexus failure before the first answer chunk falls back to Ollama for that request; a transport
//     error, 401/403 or 5xx (other than 503 busy) also takes Nexus out of use until the next handshake succeeds, so
//     a broken proxy does not add a failed round trip to every request (NIST SC-5);
//   - Pass 8 (ADR-054 C1): the node knows the profile's C8 limits (config nexus_max_tokens, nexus_max_body_bytes,
//     nexus_max_concurrent, or the proxy's own values when its handshake carries a valid `limits` record). In
//     "auto" a call that would exceed them goes straight to Ollama instead of costing a refused round trip; in
//     "nexus-proxy" a call over the token or body limit is refused locally (the proxy would refuse it anyway), and
//     the concurrency count never refuses (CWE-400, CWE-770);
//   - a 503 or 429 answer to the handshake means "busy", not "gone": the last good state is kept, so a full proxy is
//     not dropped for a whole recheck period exactly while it is working (the profile counts the handshake against
//     its concurrency cap);
//   - the proxy's token-ledger headers (x-nexus-original-tokens, x-nexus-packed-tokens, x-nexus-tokens-saved) are
//     read as bounded whole numbers only and reported in the completed event as `nexus_tokens`, never echoed as
//     text (CWE-20, CWE-117); a key of that name inside any backend chunk is removed first, so neither Ollama nor
//     the proxy body can forge it.
//
// Dependencies: standard library only.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Model engine names (config model_engine and capabilities model_engine).
const (
	ModelEngineAuto         = "auto"
	ModelEngineOllama       = "ollama"
	ModelEngineNexusProxy   = "nexus-proxy"
	ModelEngineNexusRuntime = "nexus-runtime" // reserved: refused until the native backend (E4); E3 pass list is read
)

// Handshake values the node accepts (nexus-engine docs/features/p2p-ai-profile.md, C6).
const (
	nexusProfile        = "p2p-ai"
	nexusProfileVersion = 1
	nexusProxyService   = "nexus-proxy"
	nexusRuntimeService = "nexus-runtime" // the native lane's runtime (native_lane.go, NR-8)
	nexusHandshakePath  = "/nexus/p2p/profile"
	maxNexusFeatures    = 32
)

// Profile C8 limits: defaults and allowed ranges of the proxy flags --p2p-max-tokens, --p2p-max-body-bytes and
// --p2p-max-concurrent (nexus-engine docs/features/p2p-ai-profile.md section 4; pinned in
// deploy/nexus/profile-contract.json and checked by scripts/nexus_profile_contract.py).
const (
	NexusDefaultMaxTokens     = 4096
	NexusDefaultMaxBodyBytes  = 4194304
	NexusDefaultMaxConcurrent = 8
	nexusMaxTokensCap         = 131072
	nexusMinBodyBytes         = 1024
	nexusMaxBodyBytesCap      = 67108864
	nexusMaxConcurrentCap     = 256
)

// Profile features the node acts on (nexus-engine PROXY_FEATURES / P2P_FEATURES).
const (
	NexusFeatureToolCallsOut = "tool-calls-out" // tool calls come back to the caller; the backend never runs them
	NexusFeatureLimits       = "limits"
)

// nexusTokensKey is the completed-event field with the proxy's token ledger (NODE-SPEC 3.3).
const nexusTokensKey = "nexus_tokens"

// maxNexusTokenCount bounds each ledger number, like prompt_eval_count (CWE-20).
const maxNexusTokenCount = 1e9

// NexusLimits are the profile's C8 limits as the node applies them.
type NexusLimits struct {
	MaxTokens, MaxBodyBytes, MaxConcurrent int
}

// Local refusals before a call reaches the proxy (Pass 8, ADR-054 C1). They never take Nexus out of use.
var (
	errNexusTokens = errors.New("output-token cap above the NEXUS Engine profile limit")
	errNexusBody   = errors.New("request body above the NEXUS Engine profile limit")
	errNexusBusy   = errors.New("NEXUS Engine profile concurrency limit reached")
)

// Variables so tests can shorten them.
var (
	// NexusRecheck is how often the heartbeat loop repeats the handshake (refreshNexus).
	NexusRecheck = 60 * time.Second
	// NexusHandshakeTimeout bounds one handshake, which runs on the heartbeat loop.
	NexusHandshakeTimeout = 3 * time.Second
)

var (
	nexusTokenRe   = regexp.MustCompile(`^[\x21-\x7e]+$`) // length 32-4096 checked beside it (Go caps {n,m} at 1000)
	nexusVersionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$`)
	nexusFeatureRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)
)

// validateModelEngine checks the model_engine keys of c (called from ParseConfig).
//
// Security: an unknown engine fails closed (CWE-20); nexus_url gets the ollama_url address policy (CWE-918) and its
// own TLS options are checked like ollama_tls; "nexus-proxy" without a token is refused at startup rather than
// failing every request later.
func validateModelEngine(c Config) error {
	switch c.ModelEngine {
	case "", ModelEngineAuto, ModelEngineOllama:
	case ModelEngineNexusProxy:
		if c.NexusTokenFile == "" {
			return cfgErr("model_engine nexus-proxy needs nexus_token_file")
		}
	case ModelEngineNexusRuntime:
		// NR-8: the native runtime is not a replacement engine for Ollama names; it is an extra lane with its own
		// `nexus/` models, configured with nexus_runtime_url (native_lane.go). Refused so nobody expects Ollama
		// names to run there.
		return cfgErr("model_engine nexus-runtime is not an engine: set nexus_runtime_url and nexus_runtime_token_file for the native NEXUS lane")
	default:
		return cfgErr("model_engine must be auto, ollama or nexus-proxy")
	}
	if c.ModelEngine == ModelEngineOllama {
		return nil // nexus_* keys are ignored
	}
	// SECURITY: the profile limits use the proxy's own ranges, so a typo cannot disable the local checks (CWE-1287).
	if c.NexusMaxTokens < 1 || c.NexusMaxTokens > nexusMaxTokensCap {
		return cfgErr("nexus_max_tokens must be a whole number from 1 to %d", nexusMaxTokensCap)
	}
	if c.NexusMaxBodyBytes < nexusMinBodyBytes || c.NexusMaxBodyBytes > nexusMaxBodyBytesCap {
		return cfgErr("nexus_max_body_bytes must be a whole number from %d to %d", nexusMinBodyBytes, nexusMaxBodyBytesCap)
	}
	if c.NexusMaxConcurrent < 1 || c.NexusMaxConcurrent > nexusMaxConcurrentCap {
		return cfgErr("nexus_max_concurrent must be a whole number from 1 to %d", nexusMaxConcurrentCap)
	}
	if c.NexusURL == "" {
		return cfgErr("nexus_url must not be empty")
	}
	if !strings.HasPrefix(c.NexusURL, "http://") && !strings.HasPrefix(c.NexusURL, "https://") {
		return cfgErr("nexus_url must be http(s)")
	}
	// SECURITY: the same NODE-SPEC 10.1 policy as ollama_url (CWE-918).
	if _, err := CheckOllamaURL(c.NexusURL, c.OllamaAllowRemote); err != nil {
		return cfgErr("nexus_url: %v", err)
	}
	if err := validateTLSConfig(c.NexusURL, c.NexusTLS); err != nil {
		return cfgErr("nexus_tls: %v", err)
	}
	return nil
}

// ReadNexusToken reads the Nexus profile token from path (config nexus_token_file); "" for an empty path.
//
// Security: a secret in its own file, never in the JSON config (CWE-798). 32-4096 visible ASCII characters, the
// same lower bound Nexus itself enforces, and no spaces or control characters, so it cannot inject headers
// (CWE-113). Errors never contain the token. Fails closed.
func ReadNexusToken(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", cfgErr("cannot read nexus_token_file")
	}
	tok := strings.TrimSpace(string(data))
	if len(tok) < 32 || len(tok) > 4096 || !nexusTokenRe.MatchString(tok) {
		return "", cfgErr("nexus_token_file must contain a 32-4096 character token without spaces")
	}
	return tok, nil
}

// NexusInfo is a validated handshake answer, reported as capabilities `nexus`.
type NexusInfo struct {
	ProfileVersion int
	EngineVersion  string
	Features       []string
	// Limits is the proxy's own C8 limits when the handshake carried a valid optional `limits` record (proposed to
	// nexus-engine in ADR-054; profile version 1 does not send it yet), else nil: then the node's config applies.
	Limits *NexusLimits
}

// Has reports whether the handshake listed feature f.
func (i *NexusInfo) Has(f string) bool {
	if i == nil {
		return false
	}
	for _, x := range i.Features {
		if x == f {
			return true
		}
	}
	return false
}

// wire is the capabilities form of the record.
func (i *NexusInfo) wire() map[string]any {
	return map[string]any{"profile_version": i.ProfileVersion, "engine_version": i.EngineVersion,
		"features": append([]string{}, i.Features...)}
}

// parseNexusHandshake checks a GET /nexus/p2p/profile answer.
//
// Security: every field has an exact value or a strict shape, so a different service on the port (or a Nexus with
// the profile off) is never mistaken for the profile; the strings that reach capabilities and logs are drawn from
// small allow-lists, so they cannot carry log or markup injection (CWE-20, CWE-117).
func parseNexusHandshake(m map[string]any) (*NexusInfo, error) {
	return parseNexusHandshakeFor(m, nexusProxyService)
}

// parseNexusHandshakeFor is parseNexusHandshake for an expected service name: "nexus-proxy" (E1) or "nexus-runtime"
// (the native lane, NR-8). SECURITY: the service must match exactly, so a proxy is never taken for the runtime or the
// other way round (CWE-20, CWE-436).
func parseNexusHandshakeFor(m map[string]any, service string) (*NexusInfo, error) {
	if str(m, "profile") != nexusProfile {
		return nil, errors.New("not the p2p-ai profile")
	}
	if v, ok := m["profile_version"].(float64); !ok || v != nexusProfileVersion {
		return nil, errors.New("unsupported profile_version")
	}
	if str(m, "service") != service {
		return nil, errors.New("not the " + service + " service")
	}
	ver := str(m, "engine_version")
	if !nexusVersionRe.MatchString(ver) {
		return nil, errors.New("bad engine_version")
	}
	info := &NexusInfo{ProfileVersion: nexusProfileVersion, EngineVersion: ver, Features: []string{}}
	if raw, present := m["features"]; present {
		list, isList := raw.([]any)
		if !isList || len(list) > maxNexusFeatures {
			return nil, errors.New("bad features")
		}
		seen := map[string]bool{}
		for _, x := range list {
			f, isStr := x.(string)
			if !isStr || !nexusFeatureRe.MatchString(f) {
				return nil, errors.New("bad features")
			}
			if !seen[f] {
				seen[f] = true
				info.Features = append(info.Features, f)
			}
		}
	}
	info.Limits = parseNexusLimits(m["limits"])
	return info, nil
}

// parseNexusLimits reads the optional handshake record limits{max_tokens, max_body_bytes, max_concurrent}. All three
// must be whole numbers inside the proxy's own flag ranges; anything else gives nil (the node's config applies).
//
// Security: advisory only and strictly typed; a malformed record cannot widen anything, because a nil result falls
// back to the operator's config, never to "no limit" (CWE-20, CWE-1287).
func parseNexusLimits(v any) *NexusLimits {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	whole := func(k string, lo, hi float64) (int, bool) {
		f, ok := m[k].(float64)
		if !ok || f != math.Trunc(f) || f < lo || f > hi {
			return 0, false
		}
		return int(f), true
	}
	t, ok1 := whole("max_tokens", 1, nexusMaxTokensCap)
	b, ok2 := whole("max_body_bytes", nexusMinBodyBytes, nexusMaxBodyBytesCap)
	c, ok3 := whole("max_concurrent", 1, nexusMaxConcurrentCap)
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	return &NexusLimits{MaxTokens: t, MaxBodyBytes: b, MaxConcurrent: c}
}

// nexusBackend is the NEXUS Engine proxy client of one node.
type nexusBackend struct {
	c      *Client
	auth   map[string]string // Authorization header; SECURITY: never logged or reported
	forced bool              // model_engine nexus-proxy: no fallback to Ollama
	info   atomic.Pointer[NexusInfo]
	// cfgLimits are the operator's nexus_max_* values; a valid handshake `limits` record replaces them.
	cfgLimits NexusLimits
	// inflight counts this node's calls at the proxy (Pass 8, ADR-054 C1).
	inflight atomic.Int32
	// mu serializes handshakes and the logging of state changes.
	mu       sync.Mutex
	lastNote string // last logged state, so a steady state is logged once
	// service is the handshake service this backend must name: nexusProxyService (E1) or nexusRuntimeService (NR-8).
	service string
	// label names the backend in log lines (fixed text, never from the backend).
	label string
	// onHandshake runs under mu after every handshake that reached the backend (the native lane lists its models
	// there, native_lane.go). nil for the proxy.
	onHandshake func(ctx context.Context, info *NexusInfo)
}

// newNexusBackend builds the client. token must come from ReadNexusToken.
//
// Security: the same address policy and dial-time checks as the Ollama client (CWE-918); no breaker, because the
// node tracks Nexus's health itself (markDown / handshake).
func newNexusBackend(base string, tlsConfig TLSConfig, allowRemote bool, token string, forced bool, lim NexusLimits) (*nexusBackend, error) {
	p, err := CheckOllamaURL(base, allowRemote)
	if err != nil {
		return nil, err
	}
	c, err := newClient(base, tlsConfig, 10*time.Minute, policyControl(p.Scheme, allowRemote))
	if err != nil {
		return nil, err
	}
	if lim.MaxTokens <= 0 {
		lim.MaxTokens = NexusDefaultMaxTokens
	}
	if lim.MaxBodyBytes <= 0 {
		lim.MaxBodyBytes = NexusDefaultMaxBodyBytes
	}
	if lim.MaxConcurrent <= 0 {
		lim.MaxConcurrent = NexusDefaultMaxConcurrent
	}
	return &nexusBackend{c: c, auth: map[string]string{"Authorization": "Bearer " + token}, forced: forced, cfgLimits: lim,
		service: nexusProxyService, label: "NEXUS Engine proxy"}, nil
}

// limits are the C8 limits in force: the proxy's own when its handshake reported them, else the config.
func (x *nexusBackend) limits() NexusLimits {
	if info := x.info.Load(); info != nil && info.Limits != nil {
		return *info.Limits
	}
	return x.cfgLimits
}

// numPredictOf is options.num_predict of an Ollama body (the node always sets it for generation; embed has none).
func numPredictOf(body map[string]any) (int, bool) {
	opts, _ := body["options"].(map[string]any)
	switch v := opts["num_predict"].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	}
	return 0, false
}

// admit checks one call against the profile limits before it is sent and counts it as in flight. It returns the
// encoded body (sent as is, so the size checked is the size sent) and a release function.
//
// Security: the token and body limits refuse locally in both modes, because the proxy would answer 400/413 anyway
// (CWE-770). The concurrency count refuses only in "auto", where the call then goes to Ollama at once; a forced
// engine has nowhere else to go and sends, as before (the proxy's 503 still protects it).
func (x *nexusBackend) admit(body map[string]any) (json.RawMessage, func(), error) {
	lim := x.limits()
	if n, ok := numPredictOf(body); ok && n > lim.MaxTokens {
		return nil, nil, errNexusTokens
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > lim.MaxBodyBytes {
		return nil, nil, errNexusBody
	}
	for {
		cur := x.inflight.Load()
		if !x.forced && cur >= int32(lim.MaxConcurrent) {
			return nil, nil, errNexusBusy
		}
		if x.inflight.CompareAndSwap(cur, cur+1) {
			break
		}
	}
	var once sync.Once
	return raw, func() { once.Do(func() { x.inflight.Add(-1) }) }, nil
}

// nexusTelemetry reads the proxy's token-ledger headers (nexus-proxy routes/chat.rs attach_nexus_headers) as
// {original, packed, saved}, or nil when any is missing or not a whole number in [0, 1e9], or saved > original.
//
// Security: numbers only, parsed with strconv and range-checked; header text is never stored or logged (CWE-20,
// CWE-117).
func nexusTelemetry(h http.Header) map[string]any {
	read := func(k string) (int64, bool) {
		v := h.Get(k)
		if v == "" || len(v) > 10 {
			return 0, false
		}
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil && n >= 0 && n <= maxNexusTokenCount
	}
	orig, ok1 := read("X-Nexus-Original-Tokens")
	packed, ok2 := read("X-Nexus-Packed-Tokens")
	saved, ok3 := read("X-Nexus-Tokens-Saved")
	if !ok1 || !ok2 || !ok3 || saved > orig {
		return nil
	}
	return map[string]any{"original": orig, "packed": packed, "saved": saved}
}

// withoutNexusTokens wraps fn so a backend chunk can never carry its own nexus_tokens or nexus_receipt field (only
// the node sets them).
func withoutNexusTokens(fn func(map[string]any) bool) func(map[string]any) bool {
	return func(m map[string]any) bool {
		delete(m, nexusTokensKey)
		delete(m, nexusReceiptKey)
		return fn(m)
	}
}

// handshake asks the proxy for its profile and records the answer (nil when it is not a usable Nexus).
// It returns whether the usable state changed.
func (x *nexusBackend) handshake() bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), NexusHandshakeTimeout)
	defer cancel()
	before := x.info.Load() != nil
	m, err := x.c.JSONCtx(ctx, "GET", nexusHandshakePath, nil, x.auth)
	var info *NexusInfo
	note := ""
	var he *HTTPError
	if errors.As(err, &he) && (he.Status == http.StatusServiceUnavailable || he.Status == http.StatusTooManyRequests) {
		// Busy, not gone: the profile counts the handshake against its concurrency cap. Keep the last state
		// (Pass 8, ADR-054 C1).
		return false
	}
	if err != nil {
		note = "not reachable or refused (" + backendErrClass(err) + ")"
	} else if info, err = parseNexusHandshakeFor(m, x.service); err != nil {
		note = "answered but is not a usable P2P-AI profile (" + err.Error() + ")"
		info = nil
	} else {
		note = "in use (engine " + info.EngineVersion + ")"
	}
	x.info.Store(info)
	if x.onHandshake != nil {
		x.onHandshake(ctx, info)
	}
	if note != x.lastNote {
		x.lastNote = note
		// SECURITY: fixed text plus allow-listed values; no token, no backend body (CWE-532, CWE-117).
		log.Printf("model engine: %s %s", x.label, note)
	}
	return before != (info != nil)
}

// markDown takes Nexus out of use until the next successful handshake.
func (x *nexusBackend) markDown(err error) {
	if x.info.Swap(nil) != nil {
		then := "using Ollama"
		if x.service == nexusRuntimeService {
			then = "native lane off"
		}
		log.Printf("model engine: %s failed (%s); %s until it answers the handshake again", x.label, backendErrClass(err), then)
	}
}

// backendErrClass names an error without echoing backend text (CWE-209).
func backendErrClass(err error) string {
	var he *HTTPError
	switch {
	case errors.As(err, &he):
		return "http " + strconv.Itoa(he.Status)
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, ErrPolicy):
		return "address refused by policy"
	default:
		return "connection error"
	}
}

// nexusTakesDown reports whether err means the proxy itself is broken (rather than this one request being refused).
func nexusTakesDown(err error) bool {
	var he *HTTPError
	if errors.As(err, &he) {
		// 401/403: wrong token; 5xx: proxy fault. 503 is the profile's concurrency cap (busy, not broken), 501 is a
		// route this proxy build does not serve (e.g. `pull_unavailable`; Pass 8 G3), and other 4xx answers (400 token
		// cap, 404 model, 413 body) are about this request only.
		return he.Status == 401 || he.Status == 403 || (he.Status >= 500 && he.Status != 503 && he.Status != 501)
	}
	return true // transport error
}

// SetNexus attaches the Nexus proxy client (nil: Ollama only).
func (o *Ollama) SetNexus(x *nexusBackend) { o.nx = x }

// Engine is the engine inference goes to right now: "nexus-proxy" or "ollama" (capabilities model_engine).
func (o *Ollama) Engine() string {
	if o.nx != nil && (o.nx.forced || o.nx.info.Load() != nil) {
		return ModelEngineNexusProxy
	}
	return ModelEngineOllama
}

// NexusInfo is the last good handshake, or nil while Nexus is not in use.
func (o *Ollama) NexusInfo() *NexusInfo {
	if o.nx == nil {
		return nil
	}
	return o.nx.info.Load()
}

// inferStream sends one streaming inference call to Nexus when it is in use, else (or on an early Nexus failure in
// auto) to Ollama. fn sees the same Ollama-format NDJSON chunks either way; on the Nexus path the final (done)
// chunk also carries the proxy's token ledger as nexus_tokens when its headers were valid.
func (o *Ollama) inferStream(ctx context.Context, path string, body map[string]any, fn func(map[string]any) bool) error {
	if name, _ := body["model"].(string); IsNativeModel(name) {
		// NR-8: SECURITY: a `nexus/` name goes only to the native runtime, never to Ollama or the proxy (CWE-436).
		return o.nativeStream(ctx, path, body, fn)
	}
	x := o.nx
	if x == nil || (!x.forced && x.info.Load() == nil) {
		return o.c.streamH(ctx, "POST", path, body, nil, withoutNexusTokens(fn))
	}
	raw, release, err := x.admit(body)
	if err != nil {
		if x.forced {
			return err // SECURITY: refused locally; the proxy would refuse it too (CWE-770)
		}
		return o.c.streamH(ctx, "POST", path, body, nil, withoutNexusTokens(fn)) // over a profile limit: Ollama
	}
	started := false
	var tel, rec map[string]any
	err = x.c.streamHdr(ctx, "POST", path, raw, x.auth, func(h http.Header) { tel, rec = nexusTelemetry(h), nexusReceipt(h) },
		func(m map[string]any) bool {
			started = true
			delete(m, nexusTokensKey)
			delete(m, nexusReceiptKey) // ADR-061 NI1: only the validated headers fill the receipt (CWE-345)
			if done, _ := m["done"].(bool); done {
				if tel != nil {
					m[nexusTokensKey] = tel
				}
				if rec != nil {
					m[nexusReceiptKey] = rec
				}
			}
			return fn(m)
		})
	release() // before any fallback, so the slot is not held while Ollama answers
	if err == nil || started || ctx.Err() != nil || x.forced {
		// After the first chunk the answer cannot be restarted elsewhere; a forced engine has no fallback.
		// A cancelled job (ctx ended, ADR-048 A9) says nothing about the proxy's health.
		if err != nil && !started && x.forced && ctx.Err() == nil && nexusTakesDown(err) {
			x.markDown(err)
		}
		return err
	}
	if nexusTakesDown(err) {
		x.markDown(err)
	}
	return o.c.streamH(ctx, "POST", path, body, nil, withoutNexusTokens(fn)) // fallback: Ollama (ADR-038)
}

// inferDo is inferStream for a single JSON answer (embed). The caller closes the response body.
func (o *Ollama) inferDo(ctx context.Context, path string, body map[string]any) (*http.Response, error) {
	if name, _ := body["model"].(string); IsNativeModel(name) {
		// NR-8: the runtime's p2p profile serves no /api/embed; a native name never goes to Ollama (CWE-436).
		return nil, errNativeUnavailable
	}
	x := o.nx
	if x != nil && (x.forced || x.info.Load() != nil) {
		raw, release, err := x.admit(body)
		if err != nil {
			if x.forced {
				return nil, err
			}
			return o.c.doCtx(ctx, "POST", path, body, nil) // over a profile limit: Ollama
		}
		res, err := x.c.doCtx(ctx, "POST", path, raw, x.auth)
		if err == nil && res.StatusCode >= 300 {
			err = &HTTPError{res.StatusCode}
			res.Body.Close()
			res = nil
		}
		if err == nil {
			// The slot is held until the caller has read the answer.
			res.Body = &releaseOnClose{ReadCloser: res.Body, release: release}
			return res, nil
		}
		release()
		if nexusTakesDown(err) && ctx.Err() == nil {
			x.markDown(err)
		}
		if x.forced || ctx.Err() != nil {
			return nil, err
		}
	}
	return o.c.doCtx(ctx, "POST", path, body, nil)
}

// handshakeNexusNow runs the first handshake before the node first sends capabilities (register), so a node next to
// a running Nexus reports it from the start. Bounded by NexusHandshakeTimeout.
func (n *Node) handshakeNexusNow() {
	if !n.servesModels() {
		return
	}
	if x := n.Ol.nx; x != nil {
		x.handshake()
		n.nexusCheck.Store(time.Now().UnixNano())
	}
	if l := n.Ol.nv; l != nil {
		l.x.handshake() // NR-8: also lists the runtime's servable models (native_lane.go)
		n.nexusCheck.Store(time.Now().UnixNano())
	}
}

// nexusCapsFingerprint names what the capabilities say about the engine: the engine in use plus, while Nexus is in use,
// its engine_version, features and limits. A proxy upgrade (new version, a feature such as tool-calls-out appearing or
// going) changes it, so the gateway's routing (ADR-054 C3) follows within one recheck (Pass 8 G1). Values are already
// allow-listed by parseNexusHandshake, so the separators cannot be forged.
func nexusCapsFingerprint(engine string, info *NexusInfo) string {
	if info == nil {
		return engine
	}
	fp := engine + "|" + strconv.Itoa(info.ProfileVersion) + "|" + info.EngineVersion + "|" + strings.Join(info.Features, ",")
	if l := info.Limits; l != nil {
		fp += "|" + strconv.Itoa(l.MaxTokens) + "/" + strconv.Itoa(l.MaxBodyBytes) + "/" + strconv.Itoa(l.MaxConcurrent)
	}
	return fp
}

// refreshNexus repeats the handshake every NexusRecheck (on the heartbeat loop) and re-sends capabilities when the
// engine in use or its handshake record (version, features, limits) has changed, so the gateway's view follows the
// node's.
func (n *Node) refreshNexus() {
	x, l := n.Ol.nx, n.Ol.nv
	if (x == nil && l == nil) || !n.servesModels() {
		return
	}
	now := time.Now().UnixNano()
	if last := n.nexusCheck.Load(); last != 0 && now-last < int64(NexusRecheck) {
		return
	}
	n.nexusCheck.Store(now)
	if x != nil {
		x.handshake()
	}
	if l != nil {
		l.x.handshake()    // NR-8 native lane: handshake plus model list (native_lane.go)
		n.recomputeSlots() // NR-7: free memory and the model set may have moved (slot_split.go)
	}
	if sent, _ := n.nexusSent.Load().(string); n.engineFingerprint() != sent {
		_, _ = n.authed("/v1/node/capabilities", n.Capabilities()) // best effort; retried next check
	}
}
