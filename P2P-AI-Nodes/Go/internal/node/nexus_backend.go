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
//     a broken proxy does not add a failed round trip to every request (NIST SC-5).
//
// Dependencies: standard library only.

import (
	"context"
	"errors"
	"log"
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
	nexusHandshakePath  = "/nexus/p2p/profile"
	maxNexusFeatures    = 32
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
		// SECURITY: ADR-038 X1: the native runtime serves only models that passed the parity gate. The gate and its
		// pass list exist (E3, nexus_parity.go), but the node has no native-runtime backend yet (E4), so the engine
		// is not offered at all.
		return cfgErr("model_engine nexus-runtime is reserved until the Nexus native backend (ADR-038 E4)")
	default:
		return cfgErr("model_engine must be auto, ollama or nexus-proxy")
	}
	if c.ModelEngine == ModelEngineOllama {
		return nil // nexus_* keys are ignored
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
	if str(m, "profile") != nexusProfile {
		return nil, errors.New("not the p2p-ai profile")
	}
	if v, ok := m["profile_version"].(float64); !ok || v != nexusProfileVersion {
		return nil, errors.New("unsupported profile_version")
	}
	if str(m, "service") != nexusProxyService {
		return nil, errors.New("not the nexus-proxy service")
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
	return info, nil
}

// nexusBackend is the NEXUS Engine proxy client of one node.
type nexusBackend struct {
	c      *Client
	auth   map[string]string // Authorization header; SECURITY: never logged or reported
	forced bool              // model_engine nexus-proxy: no fallback to Ollama
	info   atomic.Pointer[NexusInfo]
	// mu serializes handshakes and the logging of state changes.
	mu       sync.Mutex
	lastNote string // last logged state, so a steady state is logged once
}

// newNexusBackend builds the client. token must come from ReadNexusToken.
//
// Security: the same address policy and dial-time checks as the Ollama client (CWE-918); no breaker, because the
// node tracks Nexus's health itself (markDown / handshake).
func newNexusBackend(base string, tlsConfig TLSConfig, allowRemote bool, token string, forced bool) (*nexusBackend, error) {
	p, err := CheckOllamaURL(base, allowRemote)
	if err != nil {
		return nil, err
	}
	c, err := newClient(base, tlsConfig, 10*time.Minute, policyControl(p.Scheme, allowRemote))
	if err != nil {
		return nil, err
	}
	return &nexusBackend{c: c, auth: map[string]string{"Authorization": "Bearer " + token}, forced: forced}, nil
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
	if err != nil {
		note = "not reachable or refused (" + backendErrClass(err) + ")"
	} else if info, err = parseNexusHandshake(m); err != nil {
		note = "answered but is not a usable P2P-AI profile (" + err.Error() + ")"
		info = nil
	} else {
		note = "in use (engine " + info.EngineVersion + ")"
	}
	x.info.Store(info)
	if note != x.lastNote {
		x.lastNote = note
		// SECURITY: fixed text plus allow-listed values; no token, no backend body (CWE-532, CWE-117).
		log.Printf("model engine: NEXUS Engine proxy %s", note)
	}
	return before != (info != nil)
}

// markDown takes Nexus out of use until the next successful handshake.
func (x *nexusBackend) markDown(err error) {
	if x.info.Swap(nil) != nil {
		log.Printf("model engine: NEXUS Engine proxy failed (%s); using Ollama until it answers the handshake again", backendErrClass(err))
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
		// 401/403: wrong token; 5xx: proxy fault. 503 is the profile's concurrency cap (busy, not broken), and other
		// 4xx answers (400 token cap, 404 model, 413 body) are about this request only.
		return he.Status == 401 || he.Status == 403 || (he.Status >= 500 && he.Status != 503)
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
// auto) to Ollama. fn sees the same Ollama-format NDJSON chunks either way.
func (o *Ollama) inferStream(ctx context.Context, path string, body map[string]any, fn func(map[string]any) bool) error {
	x := o.nx
	if x == nil || (!x.forced && x.info.Load() == nil) {
		return o.c.streamH(ctx, "POST", path, body, nil, fn)
	}
	started := false
	err := x.c.streamH(ctx, "POST", path, body, x.auth, func(m map[string]any) bool {
		started = true
		return fn(m)
	})
	if err == nil || started || ctx.Err() != nil || x.forced {
		// After the first chunk the answer cannot be restarted elsewhere; a forced engine has no fallback.
		if err != nil && !started && x.forced && nexusTakesDown(err) {
			x.markDown(err)
		}
		return err
	}
	if nexusTakesDown(err) {
		x.markDown(err)
	}
	return o.c.streamH(ctx, "POST", path, body, nil, fn) // fallback: Ollama (ADR-038)
}

// inferDo is inferStream for a single JSON answer (embed). The caller closes the response body.
func (o *Ollama) inferDo(ctx context.Context, path string, body map[string]any) (*http.Response, error) {
	x := o.nx
	if x != nil && (x.forced || x.info.Load() != nil) {
		res, err := x.c.doCtx(ctx, "POST", path, body, x.auth)
		if err == nil && res.StatusCode >= 300 {
			err = &HTTPError{res.StatusCode}
			res.Body.Close()
			res = nil
		}
		if err == nil {
			return res, nil
		}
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
	if x := n.Ol.nx; x != nil && n.servesModels() {
		x.handshake()
		n.nexusCheck.Store(time.Now().UnixNano())
	}
}

// refreshNexus repeats the handshake every NexusRecheck (on the heartbeat loop) and re-sends capabilities when the
// engine in use has changed, so the gateway's view follows the node's.
func (n *Node) refreshNexus() {
	x := n.Ol.nx
	if x == nil || !n.servesModels() {
		return
	}
	now := time.Now().UnixNano()
	if last := n.nexusCheck.Load(); last != 0 && now-last < int64(NexusRecheck) {
		return
	}
	n.nexusCheck.Store(now)
	x.handshake()
	if sent, _ := n.nexusSent.Load().(string); n.Ol.Engine() != sent {
		_, _ = n.authed("/v1/node/capabilities", n.Capabilities()) // best effort; retried next check
	}
}
