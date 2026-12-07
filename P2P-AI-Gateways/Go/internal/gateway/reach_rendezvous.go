package gateway

// reach_rendezvous.go: the server side of the HTTPS reach rendezvous (ADR-026 phase 3b, docs/features/reach-rendezvous.md)
// on the Go gateway and hub. A public gateway or hub can carry the hole-punch signaling for gateways behind NAT as a
// fallback beside their relays (Pheonix, 2026-11-17: "Both so there is fallbacks here"). Opt-in with
// GATEWAY_REACH_RENDEZVOUS=on; it needs GATEWAY_TLS_CERT, because tokens are bearer secrets (CWE-319).
//
// This is a port of P2P-AI-Nodes/Go/internal/reach/rendezvous.go (the gateway module does not import the node module);
// both pass decentralized/protocol/vectors/reach-rendezvous.json, and reach_rendezvous_test.go runs the whole exchange.
//
// Inputs / trust boundaries: every /v1/reach/* request is unauthenticated input from the internet. The rendezvous is
// not a trust anchor: answers are signed by the gateway key and checked by the dialer, registrations are signed by the
// gateway key for this host name.
// Outputs: JSON with fixed error codes; log lines carry gateway ids and outcomes, never addresses (CWE-532).
//
// Security controls: signed, short-lived, host-bound, single-use registrations (CWE-290, CWE-294, CWE-345); 256-bit
// tokens compared in constant time (CWE-208); a gateway answers only its own offers (CWE-639); dialer candidates kept
// only when they are the requester's own address or private (CWE-406, CWE-918); 4 KiB bodies, bounded registrations,
// offers, polls and a per-address connect budget, on top of the gateway's own per-IP limiter (CWE-400, CWE-770,
// NIST SC-5); strict JSON with unknown fields refused (CWE-20).
//
// Dependencies: Go standard library only.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	rvRegPrefix     = "P2PREACH-RV-REG-V1"
	rvMaxBody       = 4096
	rvMaxAnswer     = 3072
	rvTokenTTL      = 10 * time.Minute
	rvMaxExpiry     = 120 * time.Second
	rvPollWait      = 25 * time.Second
	rvAnswerWait    = 6 * time.Second
	rvOffersPerGW   = 8
	rvConnectPerMin = 30
	rvMaxCands      = 8
)

var (
	rvGatewayIDRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	rvOfferIDRe   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	rvNonceRe     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	rvCGNAT       = netip.MustParsePrefix("100.64.0.0/10")
)

// rendezvousRegPayload is the exact byte string a gateway signs to register (shared vectors).
func rendezvousRegPayload(gatewayID, nonce string, expiresAt int64, host string) []byte {
	return []byte(rvRegPrefix + "\n" + gatewayID + "\n" + nonce + "\n" + strconv.FormatInt(expiresAt, 10) + "\n" + host)
}

// rvGatewayIDOf is the reach gateway id: the first 20 bytes of SHA-256 of the Ed25519 public key, in hex.
func rvGatewayIDOf(pub []byte) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:20])
}

// rvIsHostCand reports a private (LAN) address, used only between peers behind the same NAT.
func rvIsHostCand(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || rvCGNAT.Contains(a) || a.IsLoopback()
}

// rvParseCands checks a candidate list: 1 to 8 canonical "ip:port" texts, no duplicates, none unspecified, multicast
// or link-local, loopback only in tests (CWE-20, CWE-347: canonical text gives a signature one meaning).
func rvParseCands(list []string, allowLoopback bool) ([]netip.AddrPort, error) {
	if len(list) == 0 || len(list) > rvMaxCands {
		return nil, errors.New("1 to 8 candidates")
	}
	out := make([]netip.AddrPort, 0, len(list))
	for _, s := range list {
		ap, err := netip.ParseAddrPort(s)
		if err != nil || ap.String() != s || ap.Port() == 0 {
			return nil, errors.New("bad candidate")
		}
		a := ap.Addr().Unmap()
		if !a.IsValid() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
			a.IsInterfaceLocalMulticast() || (!allowLoopback && a.IsLoopback()) || slices.Contains(out, ap) {
			return nil, errors.New("bad candidate")
		}
		out = append(out, ap)
	}
	return out, nil
}

// rendezvousConfig sets the server's limits. Zero values take the defaults.
type rendezvousConfig struct {
	MaxGateways   int                              // registrations at once (default 1024)
	ConnectPerMin int                              // connect requests per source address per minute (default 30)
	PollWait      time.Duration                    // long-poll length (default 25 s)
	AnswerWait    time.Duration                    // how long a connect waits for the gateway (default 6 s)
	Host          string                           // the host name registrations must sign; empty = the request's Host
	AllowLoopback bool                             // tests only: loopback candidates
	Now           func() time.Time                 // tests
	Logf          func(format string, args ...any) // nil = quiet
}

type rvOffer struct {
	ID    string   `json:"offer_id"`
	Nonce string   `json:"nonce"`
	Cands []string `json:"cands"`
}

type rvGateway struct {
	token   string
	expires time.Time
	offers  chan rvOffer
	poll    chan struct{} // closed to end the current long poll
	pending int
}

type rvPending struct {
	gateway string
	ch      chan json.RawMessage
}

// reachRendezvous is the /v1/reach/* handler, mounted on the gateway API listener and on the hub member listener
// when GATEWAY_REACH_RENDEZVOUS=on.
type reachRendezvous struct {
	cfg     rendezvousConfig
	mu      sync.Mutex
	gws     map[string]*rvGateway
	tokens  map[string]string // token -> gateway id
	pending map[string]*rvPending
	nonces  map[string]time.Time
	rate    map[netip.Addr]*rvBudget
}

// newReachRendezvous returns a rendezvous handler with cfg's limits.
func newReachRendezvous(cfg rendezvousConfig) *reachRendezvous {
	if cfg.MaxGateways <= 0 {
		cfg.MaxGateways = 1024
	}
	if cfg.ConnectPerMin <= 0 {
		cfg.ConnectPerMin = rvConnectPerMin
	}
	if cfg.PollWait <= 0 {
		cfg.PollWait = rvPollWait
	}
	if cfg.AnswerWait <= 0 {
		cfg.AnswerWait = rvAnswerWait
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	return &reachRendezvous{cfg: cfg, gws: map[string]*rvGateway{}, tokens: map[string]string{}, pending: map[string]*rvPending{},
		nonces: map[string]time.Time{}, rate: map[netip.Addr]*rvBudget{}}
}

func rvSend(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

func rvErr(w http.ResponseWriter, status int, code string) {
	rvSend(w, status, map[string]string{"error": code})
}

// rvDecode reads a JSON body strictly: at most 4 KiB, application/json, no unknown fields, nothing after it.
func rvDecode(r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return false
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, rvMaxBody+1))
	if err != nil || len(b) > rvMaxBody {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.More() {
		return false
	}
	return true
}

// ServeHTTP routes /v1/reach/register, /inbox, /answer and /connect; anything else is 404.
func (z *reachRendezvous) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	z.sweep()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/reach/register":
		z.register(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/v1/reach/inbox":
		z.inbox(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/reach/answer":
		z.answer(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/reach/connect":
		z.connect(w, r)
	default:
		rvErr(w, http.StatusNotFound, "not_found")
	}
}

// sweep drops expired registrations and nonces (bounded state, CWE-770).
func (z *reachRendezvous) sweep() {
	now := z.cfg.Now()
	z.mu.Lock()
	defer z.mu.Unlock()
	for id, g := range z.gws {
		if now.After(g.expires) {
			delete(z.tokens, g.token)
			delete(z.gws, id)
			close(g.poll)
		}
	}
	for n, exp := range z.nonces {
		if now.After(exp) {
			delete(z.nonces, n)
		}
	}
}

type rvRegister struct {
	V         int    `json:"v"`
	GatewayID string `json:"gateway_id"`
	PublicKey string `json:"public_key"`
	Nonce     string `json:"nonce"`
	ExpiresAt int64  `json:"expires_at"`
	Sig       string `json:"sig"`
}

func (z *reachRendezvous) register(w http.ResponseWriter, r *http.Request) {
	var m rvRegister
	if !rvDecode(r, &m) || m.V != 1 || !rvGatewayIDRe.MatchString(m.GatewayID) || !rvNonceRe.MatchString(m.Nonce) {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	now := z.cfg.Now()
	exp := time.Unix(m.ExpiresAt, 0)
	// SECURITY: a short, future expiry bounds how long a captured registration could be replayed (CWE-294).
	if !exp.After(now) || exp.Sub(now) > rvMaxExpiry {
		rvErr(w, http.StatusBadRequest, "bad_expiry")
		return
	}
	pub, err := base64.StdEncoding.DecodeString(m.PublicKey)
	sig, serr := base64.StdEncoding.DecodeString(m.Sig)
	if err != nil || serr != nil || len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize ||
		rvGatewayIDOf(pub) != m.GatewayID {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	host := z.cfg.Host
	if host == "" {
		host = strings.ToLower(r.Host)
	}
	// SECURITY: the signature names this rendezvous's host, so it is useless at another one (CWE-290).
	if !ed25519.Verify(ed25519.PublicKey(pub), rendezvousRegPayload(m.GatewayID, m.Nonce, m.ExpiresAt, host), sig) {
		z.cfg.Logf("reach rendezvous kind=register gateway=%s outcome=refused:signature", m.GatewayID)
		rvErr(w, http.StatusUnauthorized, "bad_signature")
		return
	}
	tb := make([]byte, 32)
	if _, err := rand.Read(tb); err != nil {
		rvErr(w, http.StatusServiceUnavailable, "busy")
		return
	}
	token := hex.EncodeToString(tb)
	z.mu.Lock()
	if _, seen := z.nonces[m.Nonce]; seen {
		z.mu.Unlock()
		rvErr(w, http.StatusConflict, "replay")
		return
	}
	old := z.gws[m.GatewayID]
	if old == nil && len(z.gws) >= z.cfg.MaxGateways {
		z.mu.Unlock()
		z.cfg.Logf("reach rendezvous kind=register gateway=%s outcome=refused:full", m.GatewayID)
		rvErr(w, http.StatusServiceUnavailable, "full")
		return
	}
	z.nonces[m.Nonce] = exp
	g := &rvGateway{token: token, expires: now.Add(rvTokenTTL), offers: make(chan rvOffer, rvOffersPerGW), poll: make(chan struct{})}
	if old != nil {
		// A new registration replaces the old one: its token stops working and its long poll ends.
		delete(z.tokens, old.token)
		close(old.poll)
		g.offers = old.offers
		g.pending = old.pending
	}
	z.gws[m.GatewayID] = g
	z.tokens[token] = m.GatewayID
	z.mu.Unlock()
	z.cfg.Logf("reach rendezvous kind=register gateway=%s outcome=ok", m.GatewayID)
	rvSend(w, http.StatusOK, map[string]any{"token": token, "expires_in": int(rvTokenTTL / time.Second),
		"poll_s": int(z.cfg.PollWait / time.Second)})
}

// registered is the number of live registrations and the limit (operator statistics, reach_stats.go).
func (z *reachRendezvous) registered() (int, int) {
	z.mu.Lock()
	defer z.mu.Unlock()
	return len(z.gws), z.cfg.MaxGateways
}

// gatewayOf returns the gateway id of the request's bearer token, or "".
//
// SECURITY: the token is 256 random bits, so a lookup cannot be guessed; the found entry is compared again in
// constant time (CWE-208).
func (z *reachRendezvous) gatewayOf(r *http.Request) (string, *rvGateway) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || len(tok) != 64 {
		return "", nil
	}
	if _, err := hex.DecodeString(tok); err != nil {
		return "", nil
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	id := z.tokens[tok]
	g := z.gws[id]
	if g == nil || subtle.ConstantTimeCompare([]byte(g.token), []byte(tok)) != 1 {
		return "", nil
	}
	return id, g
}

func (z *reachRendezvous) inbox(w http.ResponseWriter, r *http.Request) {
	id, g := z.gatewayOf(r)
	if g == nil {
		rvErr(w, http.StatusUnauthorized, "unknown_token")
		return
	}
	z.mu.Lock()
	// One long poll per gateway: a new one ends the old one (CWE-400).
	close(g.poll)
	g.poll = make(chan struct{})
	poll := g.poll
	z.mu.Unlock()
	t := time.NewTimer(z.cfg.PollWait)
	defer t.Stop()
	var out []rvOffer
	select {
	case o := <-g.offers:
		out = append(out, o)
	drain:
		for len(out) < rvOffersPerGW {
			select {
			case o := <-g.offers:
				out = append(out, o)
			default:
				break drain
			}
		}
	case <-t.C:
	case <-poll:
	case <-r.Context().Done():
		return
	}
	if len(out) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	z.cfg.Logf("reach rendezvous kind=inbox gateway=%s offers=%d", id, len(out))
	rvSend(w, http.StatusOK, map[string]any{"offers": out})
}

type rvAnswerReq struct {
	OfferID string          `json:"offer_id"`
	Answer  json.RawMessage `json:"answer"`
}

func (z *reachRendezvous) answer(w http.ResponseWriter, r *http.Request) {
	id, g := z.gatewayOf(r)
	if g == nil {
		rvErr(w, http.StatusUnauthorized, "unknown_token")
		return
	}
	var m rvAnswerReq
	if !rvDecode(r, &m) || !rvOfferIDRe.MatchString(m.OfferID) || len(m.Answer) == 0 || len(m.Answer) > rvMaxAnswer ||
		m.Answer[0] != '{' {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	z.mu.Lock()
	p := z.pending[m.OfferID]
	z.mu.Unlock()
	// SECURITY: a gateway can answer only offers made to it (CWE-639).
	if p == nil || p.gateway != id {
		rvErr(w, http.StatusNotFound, "unknown_offer")
		return
	}
	select {
	case p.ch <- m.Answer:
		w.WriteHeader(http.StatusNoContent)
	default:
		rvErr(w, http.StatusConflict, "answered")
	}
}

type rvConnect struct {
	V         int      `json:"v"`
	GatewayID string   `json:"gateway_id"`
	Nonce     string   `json:"nonce"`
	Cands     []string `json:"cands"`
}

// rvMaxSources bounds the connect-budget map (CWE-770).
const rvMaxSources = 10000

// rvSourceKey is the key a connect budget counts against: an IPv4 address itself, an IPv6 address's /64 (as the
// /64's first address). Security: one subscriber's 2^64 addresses are one source (ADR-053 rule 2, CWE-770).
func rvSourceKey(a netip.Addr) netip.Addr {
	a = a.Unmap().WithZone("")
	if a.Is4() {
		return a
	}
	if p, err := a.Prefix(64); err == nil {
		return p.Addr()
	}
	return a
}

// rvBudget is one source's connect budget: the accepted connects inside the last minute, and when the source last
// asked at all (accepted or refused), which orders eviction so a refused but still-active source is not the first
// to lose its state (ADR-053).
type rvBudget struct {
	ts   []time.Time
	seen time.Time
}

// rvLastUse is a source's last request time in Unix nanoseconds.
func rvLastUse(b *rvBudget) float64 { return float64(b.seen.UnixNano()) }

// allowConnect is the per-source budget for connect requests (sliding minute).
func (z *reachRendezvous) allowConnect(src netip.Addr) bool {
	now := z.cfg.Now()
	z.mu.Lock()
	defer z.mu.Unlock()
	// SECURITY (ADR-053, P7-S3 Go side, CWE-770, NIST SC-5): an IPv6 /64 counts as one source, and a full map is
	// never cleared. The old reset at 10,000 sources let one client with fresh addresses wipe every budget at once.
	// Now sources whose last request is over a minute old go first, then the least recently used eighth.
	src = rvSourceKey(src)
	if _, known := z.rate[src]; !known && len(z.rate) >= rvMaxSources {
		for k, b := range z.rate {
			if now.Sub(b.seen) >= time.Minute {
				delete(z.rate, k)
			}
		}
		if len(z.rate) >= rvMaxSources {
			evictOldest(z.rate, rvLastUse)
		}
	}
	b := z.rate[src]
	if b == nil {
		b = &rvBudget{}
		z.rate[src] = b
	}
	b.seen = now
	keep := b.ts[:0]
	for _, t := range b.ts {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= z.cfg.ConnectPerMin {
		b.ts = keep
		return false
	}
	b.ts = append(keep, now)
	return true
}

func (z *reachRendezvous) connect(w http.ResponseWriter, r *http.Request) {
	srcAP, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	src := srcAP.Addr().Unmap()
	if !z.allowConnect(src) {
		// No gateway id yet (the body is not read); the line feeds the operator's quota-hit count (reach_stats.go).
		z.cfg.Logf("reach rendezvous kind=connect outcome=refused:rate")
		rvErr(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var m rvConnect
	if !rvDecode(r, &m) || m.V != 1 || !rvGatewayIDRe.MatchString(m.GatewayID) || !rvNonceRe.MatchString(m.Nonce) {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	cands, err := rvParseCands(m.Cands, z.cfg.AllowLoopback)
	if err != nil {
		rvErr(w, http.StatusBadRequest, "bad_request")
		return
	}
	// SECURITY: the same rule as the relay: only the dialer's own source address, or private ones (R4, CWE-406).
	var kept []string
	for _, ap := range cands {
		if ap.Addr().Unmap() == src || rvIsHostCand(ap.Addr()) && !ap.Addr().IsLoopback() {
			kept = append(kept, ap.String())
		}
	}
	if len(kept) == 0 {
		z.cfg.Logf("reach rendezvous kind=connect gateway=%s outcome=refused:candidates", m.GatewayID)
		rvErr(w, http.StatusBadRequest, "bad_candidates")
		return
	}
	ob := make([]byte, 16)
	if _, err := rand.Read(ob); err != nil {
		rvErr(w, http.StatusServiceUnavailable, "busy")
		return
	}
	oid := hex.EncodeToString(ob)
	p := &rvPending{gateway: m.GatewayID, ch: make(chan json.RawMessage, 1)}
	z.mu.Lock()
	g := z.gws[m.GatewayID]
	if g == nil || g.pending >= rvOffersPerGW {
		z.mu.Unlock()
		z.cfg.Logf("reach rendezvous kind=connect gateway=%s outcome=refused:no_gateway_or_busy", m.GatewayID)
		rvErr(w, http.StatusNotFound, "no_gateway")
		return
	}
	g.pending++
	z.pending[oid] = p
	z.mu.Unlock()
	defer func() {
		z.mu.Lock()
		delete(z.pending, oid)
		if g.pending > 0 {
			g.pending--
		}
		z.mu.Unlock()
	}()
	select {
	case g.offers <- rvOffer{ID: oid, Nonce: m.Nonce, Cands: kept}:
	default:
		rvErr(w, http.StatusServiceUnavailable, "busy")
		return
	}
	t := time.NewTimer(z.cfg.AnswerWait)
	defer t.Stop()
	select {
	case a := <-p.ch:
		z.cfg.Logf("reach rendezvous kind=connect gateway=%s outcome=ok", m.GatewayID)
		rvSend(w, http.StatusOK, map[string]json.RawMessage{"answer": a})
	case <-t.C:
		z.cfg.Logf("reach rendezvous kind=connect gateway=%s outcome=failed:timeout", m.GatewayID)
		rvErr(w, http.StatusGatewayTimeout, "timeout")
	case <-r.Context().Done():
	}
}

// validReachRendezvousConfig checks GATEWAY_REACH_RENDEZVOUS, _HOST and _MAX (fail closed, NIST CM-6).
//
// SECURITY: the rendezvous hands out bearer tokens and carries signed answers, so it is refused on a plain HTTP
// listener (CWE-319); the host must be a plain lower-case DNS name with an optional port, so the signed payload has
// one meaning (CWE-20).
func validReachRendezvousConfig(c *Config) error {
	switch c.ReachRendezvous {
	case "", "off": // "" = a Config built in code without the field
		return nil
	case "on":
	default:
		return errors.New("GATEWAY_REACH_RENDEZVOUS must be off or on")
	}
	if c.TLSCert == "" || c.TLSKey == "" {
		return errors.New("GATEWAY_REACH_RENDEZVOUS=on needs GATEWAY_TLS_CERT and GATEWAY_TLS_KEY (tokens are secrets)")
	}
	if c.ReachRendezvousMax < 1 || c.ReachRendezvousMax > 100000 {
		return errors.New("GATEWAY_REACH_RENDEZVOUS_MAX must be 1-100000")
	}
	if h := c.ReachRendezvousHost; h != "" && !validRendezvousHost(h) {
		return errors.New("GATEWAY_REACH_RENDEZVOUS_HOST must be a lower-case host name with an optional :port")
	}
	return nil
}

// validRendezvousHost accepts "name" or "name:port": DNS labels of letters, digits and hyphens, a port 1-65535, and
// never a relay name (.reach.p2p-ai.invalid).
func validRendezvousHost(h string) bool {
	name, port, found := strings.Cut(h, ":")
	if found {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	}
	if name == "" || len(name) > 253 || strings.HasSuffix(name, ".reach.p2p-ai.invalid") {
		return false
	}
	for _, l := range strings.Split(name, ".") {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, ch := range l {
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}
