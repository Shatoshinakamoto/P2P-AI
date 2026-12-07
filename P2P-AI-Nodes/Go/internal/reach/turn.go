package reach

// turn.go: phase 7 of docs/features/nat-traversal-design.md (ADR-026): optional, operator-run TURN (RFC 8656) for
// gateways and nodes on networks that block UDP. Design and how-to: docs/features/turn-relay.md.
//
// A TURN allocation is one more candidate on the existing direct path (punch.go), nothing else changes:
//
//   - Gateway agent (TunnelConfig.TURN): keeps one allocation on each operator TURN server (over UDP, TCP or TLS to
//     the server), runs a QUIC listener on it with the same pinned certificate as the punch socket, and adds the
//     relayed address to the SIGNED candidates of every punch answer. Any dialer that can send UDP reaches it, even
//     when the gateway's own network blocks UDP.
//   - Lending (TURNConfig.Lend, Pheonix 2026-12-07 "Both, lending first"): a dialer whose offer sets "turn_lend"
//     gets short-lived credentials for the gateway's own TURN server in the signed answer, allocates there itself
//     (over TCP or TLS when its network blocks UDP) and dials QUIC from that allocation to the gateway's relayed
//     candidate. The gateway's allocation permits its own relayed address, so the two allocations talk inside the
//     operator's server.
//   - The node's own TURN (Dialer.TURN): a dialer whose operator runs TURN allocates there and offers the relayed
//     address in "turn_cands"; the gateway probes it and permits it on its own allocations.
//
// Credentials are never long-lived: both sides mint TURN REST credentials (coturn use-auth-secret / static-auth-secret)
// from the operator's shared secret, which never leaves the operator's machine and never crosses the network:
// username "<unix expiry>:<label>", password base64(HMAC(secret, username)), valid for TTL (2 min to 1 h, default
// 10 min). Allocations are replaced before their credentials expire.
//
// Inputs / trust boundaries: operator config (TURN URLs, secret file, allow-lists) is trusted; the TURN server is
// semi-trusted (it sees metadata and could drop traffic, but every QUIC path is still TLS 1.3 pinned to the gateway
// key, R1); lent credentials and TURN URLs in an answer come from the gateway (signed with its key, but the gateway is
// not trusted until enrollment); dialer "turn_cands" are untrusted.
// Outputs: relayed QUIC listeners/transports, extra signed candidates, permission and probe datagrams sent through
// the operator's TURN server, log lines without addresses or credentials (CWE-532).
//
// Security controls:
//   - Off by default (NIST CM-7); every knob needs the operator.
//   - No long-lived static credentials on the wire (NIST IA-5(1), ASVS V2.10): only time-limited TURN REST
//     credentials; the secret is read from a file that must not be writable by others (CWE-732) and is never logged.
//   - SSRF / reflection (CWE-918, CWE-406): TURN server hosts must resolve to public addresses (never private,
//     loopback, link-local or multicast) - this also covers TURN URLs a gateway lends; traffic sent through an
//     allocation goes only to public candidates; dialer turn_cands are at most 2, canonical, public and, when the
//     operator sets TunnelConfig.TURNPeerAllow, inside that allow-list; a gateway uses them only when it runs TURN
//     itself or the operator sets TunnelConfig.TURNPeers (deny by default); they get the same bounded probes as any candidate.
//   - Lending is rate-limited (lendPerMin) and, with TURNConfig.LendAllow, limited to dialers whose public address is
//     in that allow-list. Operators should also restrict lent credentials at the server (docs: coturn
//     allowed-peer-ip / denied-peer-ip), because TURN credentials alone cannot name the peer.
//   - Integrity of lent credentials (CWE-345): they are covered by the gateway's Ed25519 answer signature, so a relay
//     or rendezvous cannot swap in its own TURN server.
//   - TLS to "turns:" servers: full verification against system roots or the operator's CA file, TLS 1.2 minimum
//     (CWE-295, NIST SC-8).
//   - Resource limits (CWE-400, CWE-770): at most maxTURNServers allocations, bounded allocate time, the punch
//     server's existing QUIC connection and stream caps apply to the TURN listeners too.
//   - SECURITY-WARNING (accepted risk, docs/SECURITY-LOG.md 2026-12-07): TURN message integrity and the coturn TURN
//     REST credential are HMAC-SHA-1 by protocol (RFC 8489 section 14.5, coturn use-auth-secret). CLAUDE.md bans SHA-1
//     "for security"; NIST SP 800-131A Rev. 2 still allows HMAC-SHA-1. It only guards a short-lived TURN login, and
//     the stricter control is applied around it: "turns:" (TLS) is recommended, and all payload is TLS 1.3 end to end.
//
// Dependencies: github.com/pion/turn/v4 v4.1.4 (RFC 8656 client, maintained, MIT; pulls github.com/pion/stun/v3
// v3.1.7 and github.com/pion/dtls/v3 v3.1.16, both bumped past GHSA-34rh-wp3j-6cxc / GHSA-7c2r-jhm9-43vf; OSV.dev
// checked 2026-12-07: no known vulnerabilities in the pinned set). Chosen over writing a TURN client ourselves
// (CLAUDE.md "never roll your own"). quic-go as in punch.go.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // SECURITY-WARNING: required by the TURN REST credential format (see the file header)
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v4"
	"github.com/quic-go/quic-go"
)

const (
	maxTURNServers = 4                // TURN servers per agent
	maxTurnCands   = 2                // dialer turn_cands per offer
	turnTTLDefault = 10 * time.Minute // credential lifetime when the operator sets none
	turnTTLMin     = 2 * time.Minute
	turnTTLMax     = time.Hour
	turnAllocWait  = 6 * time.Second // connect + allocate at one TURN server
	lendPerMin     = 10              // lent credentials per minute at one gateway agent
	turnSigPrefix  = "P2PREACH-TURN-V1\n"
	maxTURNSecret  = 512 // bytes in the secret file
	minTURNSecret  = 16
)

// turnHostRe is a DNS name (letters, digits, hyphens, dots); IP literals are parsed separately.
var turnHostRe = regexp.MustCompile(`^(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*$`)

// TURNServer is one parsed TURN URL.
type TURNServer struct {
	URL       string // canonical: "turn:host:port?transport=udp|tcp" or "turns:host:port?transport=tcp"
	Host      string // DNS name or IP literal (no brackets)
	Port      int
	Transport string // "udp", "tcp" or "tls"
}

// ParseTURNURL checks one TURN URL (RFC 7065): turn:host[:port][?transport=udp|tcp] or turns:host[:port][?transport=tcp].
// The default ports are 3478 (turn) and 5349 (turns).
//
// Security: allow-list parsing (CWE-20): only these two schemes, a DNS name or IP literal, a port 1-65535, no user
// info, path or other query keys. The result's URL is canonical so a signature over it has one meaning (CWE-347).
func ParseTURNURL(s string) (TURNServer, error) {
	bad := fmt.Errorf("reach: bad TURN URL (want turn:host[:port][?transport=udp|tcp] or turns:host[:port])")
	if len(s) > 300 {
		return TURNServer{}, bad
	}
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok || (scheme != "turn" && scheme != "turns") || strings.ContainsAny(rest, "@/#") {
		return TURNServer{}, bad
	}
	hostport, query, _ := strings.Cut(rest, "?")
	transport := "udp"
	if scheme == "turns" {
		transport = "tls"
	}
	switch query {
	case "":
	case "transport=udp":
		if scheme == "turns" {
			return TURNServer{}, bad // DTLS TURN is not supported
		}
	case "transport=tcp":
		if scheme == "turn" {
			transport = "tcp"
		}
	default:
		return TURNServer{}, bad
	}
	port := 3478
	if scheme == "turns" {
		port = 5349
	}
	host := hostport
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p {
			return TURNServer{}, bad
		}
		host, port = h, n
	} else if strings.HasPrefix(hostport, "[") && strings.HasSuffix(hostport, "]") {
		host = hostport[1 : len(hostport)-1]
	}
	if a, err := netip.ParseAddr(host); err == nil {
		host = a.Unmap().String()
	} else if !turnHostRe.MatchString(host) || len(host) > 253 {
		return TURNServer{}, bad
	} else {
		host = strings.ToLower(host)
	}
	q := "udp"
	if transport != "udp" {
		q = "tcp"
	}
	return TURNServer{URL: scheme + ":" + net.JoinHostPort(host, strconv.Itoa(port)) + "?transport=" + q,
		Host: host, Port: port, Transport: transport}, nil
}

// TURNConfig is an operator's TURN setup for a gateway agent (TunnelConfig.TURN) or a dialer (Dialer.TURN).
type TURNConfig struct {
	Servers []TURNServer // 1 to maxTURNServers
	// Secret is the TURN server's shared secret (coturn static-auth-secret with use-auth-secret), from a file
	// (ReadTURNSecret). Never logged, never sent.
	Secret []byte
	TTL    time.Duration // credential lifetime, turnTTLMin to turnTTLMax (0 = turnTTLDefault)
	// Lend (gateway only) gives dialers that ask short-lived credentials for this gateway's TURN servers.
	Lend bool
	// LendAllow (gateway only): lend only to dialers whose public address is inside one prefix; empty = any.
	LendAllow []netip.Prefix
	RootCAs   *x509.CertPool // for "turns:" servers; nil = system roots
}

// check validates c and fills in defaults.
func (c TURNConfig) check() (TURNConfig, error) {
	if len(c.Servers) == 0 || len(c.Servers) > maxTURNServers {
		return c, fmt.Errorf("reach: TURN needs 1 to %d servers", maxTURNServers)
	}
	if len(c.Secret) < minTURNSecret || len(c.Secret) > maxTURNSecret {
		return c, errors.New("reach: TURN needs the server's shared secret (16 to 512 bytes, from a file)")
	}
	if c.TTL == 0 {
		c.TTL = turnTTLDefault
	}
	if c.TTL < turnTTLMin || c.TTL > turnTTLMax {
		return c, errors.New("reach: TURN credential lifetime must be 2m to 1h")
	}
	return c, nil
}

// ReadTURNSecret reads a TURN shared secret from a file: surrounding white space is dropped.
//
// Security: secrets come from a file (or a container secret), never a flag or the command line (CWE-214); the file
// must not be writable by others on Unix (CWE-732); size bounded (CWE-400).
func ReadTURNSecret(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("reach: cannot open the TURN secret file")
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("reach: the TURN secret file is not a regular file")
	} else if runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("reach: the TURN secret file must not be writable by group or others")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxTURNSecret+64))
	if err != nil {
		return nil, errors.New("reach: cannot read the TURN secret file")
	}
	s := []byte(strings.TrimSpace(string(b)))
	if len(s) < minTURNSecret || len(s) > maxTURNSecret {
		return nil, errors.New("reach: the TURN secret must be 16 to 512 bytes")
	}
	return s, nil
}

// MintTURNCredentials returns TURN REST credentials (draft-uberti-behave-turn-rest, coturn use-auth-secret):
// username "<unix expiry>:<label>" and password base64(HMAC-SHA-1(secret, username)), valid until now+ttl.
//
// Security: time-limited by construction; the label is a random tag, not an identity (CWE-200).
func MintTURNCredentials(secret []byte, label string, ttl time.Duration, now time.Time) (user, pass string, exp time.Time) {
	exp = now.Add(ttl).Truncate(time.Second)
	user = strconv.FormatInt(exp.Unix(), 10) + ":" + label
	// SECURITY-WARNING: HMAC-SHA-1 is what the TURN server checks (file header, accepted risk).
	m := hmac.New(sha1.New, secret)
	m.Write([]byte(user))
	return user, base64.StdEncoding.EncodeToString(m.Sum(nil)), exp
}

// randomLabel is a fresh random TURN username label: "<prefix>-<16 hex>".
func randomLabel(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

// turnLend is lent TURN access in a punch answer: canonical TURN URLs and one time-limited credential pair.
type turnLend struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
}

// lendPayload is the extra signed text of an answer that lends TURN access (appended to punchPayload).
func lendPayload(l *turnLend) []byte {
	return []byte("\n" + turnSigPrefix + strings.Join(l.URLs, ",") + "\n" + l.Username + "\n" + l.Credential)
}

// lendExpiry checks a lent credential's shape and returns its expiry.
//
// Security: bounded sizes and a lifetime no longer than turnTTLMax from now (CWE-20); expired ones are refused.
func lendExpiry(l *turnLend, now time.Time) (time.Time, error) {
	bad := errors.New("reach: bad lent TURN credentials")
	if l == nil || len(l.URLs) == 0 || len(l.URLs) > maxTURNServers || len(l.Username) > 128 || len(l.Credential) > 128 ||
		l.Credential == "" {
		return time.Time{}, bad
	}
	ts, _, ok := strings.Cut(l.Username, ":")
	n, err := strconv.ParseInt(ts, 10, 64)
	if !ok || err != nil {
		return time.Time{}, bad
	}
	exp := time.Unix(n, 0)
	if !exp.After(now) || exp.After(now.Add(turnTTLMax+time.Minute)) {
		return time.Time{}, bad
	}
	for _, u := range l.URLs {
		if s, err := ParseTURNURL(u); err != nil || s.URL != u {
			return time.Time{}, bad
		}
	}
	return exp, nil
}

// keepTurnCands checks a dialer's turn_cands: at most maxTurnCands canonical, public candidates inside allow (empty =
// any). It returns nil when any one is bad.
//
// Security: R4 for relayed candidates (CWE-406, CWE-918): never private, loopback (outside tests), link-local or
// multicast; the operator's allow-list narrows them further.
func keepTurnCands(list []string, allow []netip.Prefix, allowLoopback bool) ([]netip.AddrPort, bool) {
	if len(list) == 0 {
		return nil, true
	}
	if len(list) > maxTurnCands {
		return nil, false
	}
	out, err := parseCands(list, allowLoopback)
	if err != nil {
		return nil, false
	}
	for _, ap := range out {
		if !turnTargetOK(ap.Addr(), allowLoopback) || !inPrefixes(ap.Addr(), allow) {
			return nil, false
		}
	}
	return out, true
}

// turnTargetOK reports whether traffic may be sent to a through a TURN server: public addresses only (loopback in
// tests). SECURITY: a TURN server must never be used to reach its own private network (CWE-918).
func turnTargetOK(a netip.Addr, allowLoopback bool) bool {
	a = a.Unmap()
	if !candAllowed(a, allowLoopback) {
		return false
	}
	return !isHostCand(a) || allowLoopback && a.IsLoopback()
}

// inPrefixes reports whether a is in one of ps; an empty list allows any address.
func inPrefixes(a netip.Addr, ps []netip.Prefix) bool {
	if len(ps) == 0 {
		return true
	}
	a = a.Unmap()
	for _, p := range ps {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// publicTargets keeps the candidates that may be reached through a TURN server.
func publicTargets(c []netip.AddrPort, allowLoopback bool) []netip.AddrPort {
	var out []netip.AddrPort
	for _, ap := range c {
		if turnTargetOK(ap.Addr(), allowLoopback) {
			out = append(out, ap)
		}
	}
	return out
}

// ---- one allocation ---------------------------------------------------------------------------------------------

// turnAlloc is one UDP allocation on a TURN server, with a QUIC transport on the relayed socket.
type turnAlloc struct {
	srv     TURNServer
	client  *turn.Client
	base    io.Closer
	relay   net.PacketConn
	tr      *quic.Transport
	relayed netip.AddrPort
	expires time.Time // when its credentials expire
	once    sync.Once
}

// quietLogs keeps pion's own logger silent: its lines may carry addresses (CWE-532).
func quietLogs() logging.LoggerFactory {
	return &logging.DefaultLoggerFactory{Writer: io.Discard, DefaultLogLevel: logging.LogLevelDisabled,
		ScopeLevels: map[string]logging.LogLevel{}}
}

// resolveTURN resolves srv's host to one address that may be used.
//
// Security: SSRF guard (CWE-918): only public addresses (loopback only in tests); a name that resolves to anything
// else is refused, so neither the operator's typo nor a lent URL can aim the agent at a private network.
func resolveTURN(ctx context.Context, srv TURNServer, allowLoopback bool) (netip.AddrPort, error) {
	var ips []netip.Addr
	if a, err := netip.ParseAddr(srv.Host); err == nil {
		ips = []netip.Addr{a}
	} else {
		rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ips, err = net.DefaultResolver.LookupNetIP(rctx, "ip4", srv.Host)
		cancel()
		if err != nil {
			return netip.AddrPort{}, errors.New("reach: TURN server name did not resolve")
		}
	}
	for _, a := range ips {
		a = a.Unmap()
		if a.Is4() && turnTargetOK(a, allowLoopback) {
			return netip.AddrPortFrom(a, uint16(srv.Port)), nil
		}
	}
	return netip.AddrPort{}, errors.New("reach: TURN server must have a public IPv4 address")
}

// allocateTURN connects to srv (UDP, TCP or TLS), logs in with user/pass and allocates a relayed UDP address.
//
// Security: see resolveTURN (CWE-918); TLS is verified against roots (nil = system roots) with the URL's host as the
// name, TLS 1.2 minimum (CWE-295); the whole step is bounded by turnAllocWait (CWE-400).
func allocateTURN(ctx context.Context, srv TURNServer, user, pass string, exp time.Time, roots *x509.CertPool,
	allowLoopback bool) (*turnAlloc, error) {
	ctx, cancel := context.WithTimeout(ctx, turnAllocWait)
	defer cancel()
	ap, err := resolveTURN(ctx, srv, allowLoopback)
	if err != nil {
		return nil, err
	}
	var pc net.PacketConn
	var base io.Closer
	switch srv.Transport {
	case "udp":
		c, err := net.ListenPacket("udp4", ":0")
		if err != nil {
			return nil, err
		}
		pc, base = c, c
	case "tcp", "tls":
		raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", ap.String())
		if err != nil {
			return nil, errors.New("reach: cannot connect to the TURN server")
		}
		var c net.Conn = raw
		if srv.Transport == "tls" {
			// SECURITY: verified TLS to the TURN server (CWE-295, NIST SC-8); never InsecureSkipVerify.
			tc := tls.Client(raw, &tls.Config{ServerName: srv.Host, RootCAs: roots, MinVersion: tls.VersionTLS12})
			if err := tc.HandshakeContext(ctx); err != nil {
				_ = raw.Close()
				return nil, errors.New("reach: TLS to the TURN server failed")
			}
			c = tc
		}
		pc, base = turn.NewSTUNConn(c), c
	default:
		return nil, errors.New("reach: bad TURN transport")
	}
	cl, err := turn.NewClient(&turn.ClientConfig{STUNServerAddr: ap.String(), TURNServerAddr: ap.String(), Conn: pc,
		Username: user, Password: pass, LoggerFactory: quietLogs()})
	if err != nil {
		_ = base.Close()
		return nil, err
	}
	type res struct {
		pc  net.PacketConn
		err error
	}
	ch := make(chan res, 1)
	go func() {
		if err := cl.Listen(); err != nil {
			ch <- res{nil, err}
			return
		}
		r, err := cl.Allocate()
		ch <- res{r, err}
	}()
	var r res
	select {
	case r = <-ch:
	case <-ctx.Done():
		cl.Close()
		_ = base.Close()
		return nil, errors.New("reach: TURN allocation timed out")
	}
	if r.err != nil {
		cl.Close()
		_ = base.Close()
		// SECURITY: a fixed text: pion's errors can carry the server address and the username (CWE-532).
		return nil, errors.New("reach: TURN allocation refused")
	}
	ua, ok := r.pc.LocalAddr().(*net.UDPAddr)
	relayed := netip.AddrPort{}
	if ok {
		relayed = ua.AddrPort()
		relayed = netip.AddrPortFrom(relayed.Addr().Unmap(), relayed.Port())
	}
	if !ok || !turnTargetOK(relayed.Addr(), allowLoopback) || relayed.Port() == 0 {
		_ = r.pc.Close()
		cl.Close()
		_ = base.Close()
		return nil, errors.New("reach: the TURN server gave a relayed address that is not public")
	}
	return &turnAlloc{srv: srv, client: cl, base: base, relay: r.pc, tr: &quic.Transport{Conn: r.pc},
		relayed: relayed, expires: exp}, nil
}

// close releases the allocation (the server deallocates on close or when its lifetime runs out).
func (a *turnAlloc) close() {
	a.once.Do(func() {
		_ = a.tr.Close()
		_ = a.relay.Close()
		a.client.Close()
		_ = a.base.Close()
	})
}

// permit installs TURN permissions for the given peer addresses (only public ones) so their datagrams reach the
// relayed address. Errors are ignored: a missing permission only means that path does not win.
func (a *turnAlloc) permit(peers []netip.AddrPort, allowLoopback bool) {
	var addrs []net.Addr
	for _, p := range publicTargets(peers, allowLoopback) {
		addrs = append(addrs, net.UDPAddrFromAddrPort(p))
	}
	if len(addrs) > 0 {
		_ = a.client.CreatePermission(addrs...)
	}
}

// probe sends the same bounded 1-byte probes as udpPeer.probe through the allocation, to public targets only.
func (a *turnAlloc) probe(ctx context.Context, targets []netip.AddrPort, allowLoopback bool) {
	targets = publicTargets(targets, allowLoopback)
	for i := 0; i < probeRounds && ctx.Err() == nil && len(targets) > 0; i++ {
		for _, t := range targets {
			_, _ = a.relay.WriteTo([]byte{0}, net.UDPAddrFromAddrPort(t))
		}
		select {
		case <-ctx.Done():
		case <-time.After(probeEvery):
		}
	}
}

// ---- the gateway side ---------------------------------------------------------------------------------------------

// turnGateway keeps the gateway agent's allocations fresh and serves QUIC on each one.
type turnGateway struct {
	cfg    TURNConfig
	allowL bool
	logf   func(string, ...any)
	serve  func(ctx context.Context, ln *quic.Listener) // the punch server's accept loop
	tc     *tls.Config
	mu     sync.Mutex
	cur    map[string]*turnAlloc // by server URL
	lendN  int
	lendT  time.Time
}

// startTURNGateway allocates on every server now (failures are logged and retried) and keeps them renewed until ctx
// ends.
func startTURNGateway(ctx context.Context, cfg TURNConfig, tc *tls.Config, allowLoopback bool, logf func(string, ...any),
	serve func(context.Context, *quic.Listener)) *turnGateway {
	g := &turnGateway{cfg: cfg, allowL: allowLoopback, logf: logf, serve: serve, tc: tc, cur: map[string]*turnAlloc{},
		lendT: time.Now()}
	for _, s := range cfg.Servers {
		g.renew(ctx, s)
	}
	go g.loop(ctx)
	return g
}

// renew replaces the allocation on s with a fresh one (new credentials); the old one is closed after a grace period
// so connections on it can move to the new candidate through the dialers' own re-punch.
func (g *turnGateway) renew(ctx context.Context, s TURNServer) {
	user, pass, exp := MintTURNCredentials(g.cfg.Secret, randomLabel("gw"), g.cfg.TTL, time.Now())
	a, err := allocateTURN(ctx, s, user, pass, exp, g.cfg.RootCAs, g.allowL)
	if err != nil {
		g.logf("reach turn kind=allocate transport=%s outcome=failed err=%q", s.Transport, err.Error())
		return
	}
	ln, err := a.tr.Listen(g.tc, quicConfig())
	if err != nil {
		a.close()
		g.logf("reach turn kind=listen outcome=failed")
		return
	}
	go g.serve(ctx, ln)
	g.mu.Lock()
	old := g.cur[s.URL]
	g.cur[s.URL] = a
	g.mu.Unlock()
	g.logf("reach turn kind=allocate transport=%s outcome=ok ttl_s=%d", s.Transport, int(g.cfg.TTL.Seconds()))
	if old != nil {
		time.AfterFunc(time.Until(old.expires)+30*time.Second, old.close)
	}
}

// loop renews each allocation at 80 % of its credential lifetime, and retries failed servers every 30 s.
func (g *turnGateway) loop(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	lastTry := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			g.mu.Lock()
			for _, a := range g.cur {
				a.close()
			}
			g.mu.Unlock()
			return
		case <-t.C:
		}
		for _, s := range g.cfg.Servers {
			g.mu.Lock()
			a := g.cur[s.URL]
			g.mu.Unlock()
			due := a == nil && time.Since(lastTry[s.URL]) >= 30*time.Second ||
				a != nil && time.Until(a.expires) < g.cfg.TTL/5
			if due {
				lastTry[s.URL] = time.Now()
				g.renew(ctx, s)
			}
		}
	}
}

// allocs returns the current allocations.
func (g *turnGateway) allocs() []*turnAlloc {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]*turnAlloc, 0, len(g.cur))
	for _, s := range g.cfg.Servers {
		if a := g.cur[s.URL]; a != nil {
			out = append(out, a)
		}
	}
	return out
}

// allowLend applies the lending budget.
func (g *turnGateway) allowLend() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Since(g.lendT) >= time.Minute {
		g.lendT, g.lendN = time.Now(), 0
	}
	if g.lendN >= lendPerMin {
		return false
	}
	g.lendN++
	return true
}

// lend returns lent credentials for the servers that hold an allocation now, or nil. dialerIPs are the dialer's
// public addresses (as kept by the relay or rendezvous).
//
// Security: off unless the operator turned it on; rate-limited; LendAllow-checked (deny when no dialer address is
// inside); one random label per loan; lifetime = the operator's TTL (CWE-770, NIST AC-3).
func (g *turnGateway) lend(dialerIPs []netip.Addr) *turnLend {
	if g == nil || !g.cfg.Lend {
		return nil
	}
	if len(g.cfg.LendAllow) > 0 && !slices.ContainsFunc(dialerIPs, func(a netip.Addr) bool { return inPrefixes(a, g.cfg.LendAllow) }) {
		g.logf("reach turn kind=lend outcome=refused:allow_list")
		return nil
	}
	as := g.allocs()
	if len(as) == 0 {
		return nil
	}
	if !g.allowLend() {
		g.logf("reach turn kind=lend outcome=refused:rate")
		return nil
	}
	user, pass, _ := MintTURNCredentials(g.cfg.Secret, randomLabel("lend"), g.cfg.TTL, time.Now())
	l := &turnLend{Username: user, Credential: pass}
	for _, a := range as {
		l.URLs = append(l.URLs, a.srv.URL)
		// The borrower's allocation lives on the same server; its relayed address is that server's relay address,
		// usually the one this allocation got. Permitting it lets the borrower's datagrams in.
		go a.permit([]netip.AddrPort{a.relayed}, g.allowL)
	}
	g.logf("reach turn kind=lend outcome=ok servers=%d", len(l.URLs))
	return l
}

// ---- the dialer side ----------------------------------------------------------------------------------------------

// turnDialer holds a dialer's own allocations (Dialer.TURN), one at a time, replaced before expiry.
type turnDialer struct {
	mu  sync.Mutex
	cur *turnAlloc
}

// ownTURN returns the dialer's current own allocation, making a new one when there is none or it expires within a
// fifth of its lifetime. Servers are tried in order.
func (d *Dialer) ownTURN(ctx context.Context) *turnAlloc {
	if d.TURN == nil {
		return nil
	}
	d.td.mu.Lock()
	defer d.td.mu.Unlock()
	if a := d.td.cur; a != nil && time.Until(a.expires) > d.TURN.TTL/5 {
		return a
	}
	for _, s := range d.TURN.Servers {
		user, pass, exp := MintTURNCredentials(d.TURN.Secret, randomLabel("node"), d.TURN.TTL, time.Now())
		a, err := allocateTURN(ctx, s, user, pass, exp, d.TURN.RootCAs, d.AllowLoopback)
		if err != nil {
			d.logf("reach turn kind=allocate transport=%s outcome=failed err=%q", s.Transport, err.Error())
			continue
		}
		if old := d.td.cur; old != nil {
			time.AfterFunc(time.Until(old.expires)+30*time.Second, old.close)
		}
		d.td.cur = a
		d.logf("reach turn kind=allocate transport=%s outcome=ok", s.Transport)
		return a
	}
	return nil
}

// borrowTURN allocates on the first lent server that works, with the lent credentials.
//
// Security: the lent URLs were signed by the gateway (checkAnswer) and parsed again; resolveTURN refuses non-public
// servers, so a hostile gateway cannot aim this node at its own network (CWE-918).
func (d *Dialer) borrowTURN(ctx context.Context, l *turnLend) *turnAlloc {
	exp, err := lendExpiry(l, time.Now())
	if err != nil {
		return nil
	}
	for _, u := range l.URLs {
		s, err := ParseTURNURL(u)
		if err != nil {
			continue
		}
		a, err := allocateTURN(ctx, s, l.Username, l.Credential, exp, d.TURNRootCAs, d.AllowLoopback)
		if err != nil {
			d.logf("reach turn kind=borrow transport=%s outcome=failed err=%q", s.Transport, err.Error())
			continue
		}
		d.logf("reach turn kind=borrow transport=%s outcome=ok", s.Transport)
		return a
	}
	return nil
}

// ---- configuration text (flags, environment, node.json) ----------------------------------------------------------

// TURNSetup is a TURN setup as an operator writes it: comma-separated URLs, the secret file, the credential lifetime,
// an optional CA file for "turns:" servers and, for gateways, lending with its allow-list.
type TURNSetup struct {
	URLs       string
	SecretFile string
	TTL        time.Duration // 0 = turnTTLDefault
	CAFile     string
	Lend       bool
	LendAllow  string // comma-separated CIDR prefixes; empty = any dialer
}

// Config checks the setup and returns the TURN configuration, or nil when no URL is given (TURN off).
//
// Security: every field is validated here (CWE-20): URLs by ParseTURNURL, the secret by ReadTURNSecret (file only,
// CWE-214, CWE-732), prefixes by ParsePrefixList; a secret file or lending without URLs is an error, not ignored.
func (s TURNSetup) Config() (*TURNConfig, error) {
	var servers []TURNServer
	for _, u := range strings.FieldsFunc(s.URLs, func(r rune) bool { return r == ',' || r == ' ' }) {
		srv, err := ParseTURNURL(u)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(servers, func(x TURNServer) bool { return x.URL == srv.URL }) {
			servers = append(servers, srv)
		}
	}
	if len(servers) == 0 {
		if s.SecretFile != "" || s.Lend || s.LendAllow != "" || s.CAFile != "" {
			return nil, errors.New("reach: TURN options need at least one TURN URL")
		}
		return nil, nil
	}
	if s.SecretFile == "" {
		return nil, errors.New("reach: TURN needs a secret file (the TURN server's shared secret)")
	}
	secret, err := ReadTURNSecret(s.SecretFile)
	if err != nil {
		return nil, err
	}
	allow, err := ParsePrefixList(s.LendAllow)
	if err != nil {
		return nil, err
	}
	c := TURNConfig{Servers: servers, Secret: secret, TTL: s.TTL, Lend: s.Lend, LendAllow: allow}
	if s.CAFile != "" {
		if c.RootCAs, err = LoadCAFile(s.CAFile); err != nil {
			return nil, err
		}
	}
	c, err = c.check()
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ParsePrefixList reads up to 32 comma-separated CIDR prefixes (canonical, masked) for the TURN allow-lists.
//
// Security: allow-list input (CWE-20); a prefix shorter than /8 (IPv4) or /16 (IPv6) is refused as far too broad
// to mean anything (CLAUDE.md section 5, "overly broad allowlist entries").
func ParsePrefixList(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := netip.ParsePrefix(f)
		if err != nil || p != p.Masked() {
			return nil, fmt.Errorf("reach: %q is not a canonical CIDR prefix", f)
		}
		if p.Addr().Is4() && p.Bits() < 8 || p.Addr().Is6() && p.Bits() < 16 {
			return nil, fmt.Errorf("reach: prefix %q is too broad for an allow-list", f)
		}
		out = append(out, p)
	}
	if len(out) > 32 {
		return nil, errors.New("reach: at most 32 prefixes")
	}
	return out, nil
}
