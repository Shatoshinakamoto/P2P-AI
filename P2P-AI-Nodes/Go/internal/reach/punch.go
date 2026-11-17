package reach

// punch.go: phase 2 of docs/features/nat-traversal-design.md (ADR-026): a direct QUIC path between a node's agent and
// a gateway's agent through both NATs (UDP hole punching), with the relay of phase 1 as the signaling channel and
// as the fallback.
//
//	dialer --TLS--> relay  "PUNCH <40 hex gateway id>\n"
//	    dialer -> {"t":"offer","nonce":<64 hex>,"cands":[<ip:port>...]}        its own UDP candidates (1-8)
//	    relay  -> gateway (control): {"t":"punch","id":<32 hex>,"nonce":...,"cands":[kept candidates]}
//	    gateway-> relay (control):   {"t":"punch_answer","id":...,"peer":[candidates it got],"cands":[its own],
//	                                  "cert":<b64 DER>,"public_key":<b64 Ed25519>,"sig":<b64>}
//	    relay  -> dialer: {"t":"answer", the same fields}   or {"t":"error","code":...}
//	both agents send small probe datagrams to the other's candidates; the dialer opens QUIC (TLS 1.3, ALPN
//	"p2preach/1") to the gateway's candidates; the first handshake that completes is the path. Each TCP connection
//	is one QUIC stream that starts with a 2-byte port, then carries the node's own TLS end to end.
//
// One UDP socket per agent carries STUN, probes and QUIC (quic.Transport), so the mapping STUN reports is the one the
// peer punches through. The relay hosts answer STUN on their own TCP port number (UDP).
//
// Inputs / trust boundaries: the relay is semi-trusted (verified TLS, but it may lie); the dialer is untrusted; the
// gateway's answer is trusted only after its signature and certificate are checked against the gateway id the
// dialer was asked to reach (the id is the hash of the gateway's key, so it pins the key).
// Outputs: QUIC connections; streams spliced to the gateway agent's allowed local targets; log lines with ids, ports,
// paths and outcomes, never addresses (CWE-532).
//
// Security controls (design section 5.1):
//   - R1, CWE-290, CWE-345: the answer is signed by the gateway key over the dialer's nonce, the gateway id, both
//     candidate lists and the hash of the QUIC certificate; the dialer checks id = hash(key), the signature, and that
//     the certificate holds that same key. The QUIC handshake then proves the key again (TLS 1.3, CertificateVerify),
//     with the certificate as the only root and the relay name as the server name, so verification is never off
//     (CWE-295). Inside QUIC the node's own TLS, CA, pin and enrollment run unchanged (R2).
//   - R4, CWE-406, CWE-918 (punching as a reflection weapon): candidates are at most 8, canonical, never unspecified,
//     multicast, link-local (cloud metadata) or loopback; the relay keeps only the dialer's public candidates whose
//     address is the one the dialer's TLS connection came from; the gateway also requires one public address only;
//     private (LAN) candidates are used only when both sides' public addresses are equal (the same NAT). Probes are
//     1-byte datagrams, at most 12 per candidate over 3 s; punch requests are rate-limited at the relay (the dial
//     budget) and at the gateway (punchPerMin). QUIC's own anti-amplification limit applies to the handshake.
//   - R6, CWE-400, CWE-770: caps on punch sessions, QUIC connections and streams at once, handshake and idle
//     timeouts, a 2-byte stream header read with a deadline.
//   - The forwarded port of every stream is checked against the operator's forward map (CWE-441).
//   - FIPS note: TLS 1.3 inside QUIC; AES-GCM suites come first in Go; Ed25519 is allowed by FIPS 186-5.
//
// Dependencies: github.com/quic-go/quic-go v0.65.0 (RFC 9000/9001 QUIC, maintained, BSD-3; chosen in the design,
// section 4.5, instead of a home-made reliable UDP layer: "never roll your own crypto"); Go standard library.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
)

const (
	punchSigPrefix = "P2PREACH-PUNCH-V1\n"
	quicALPN       = "p2preach/1"
	maxCands       = 8
	probeRounds    = 12                     // probe datagrams per candidate
	probeEvery     = 250 * time.Millisecond // between probe rounds (3 s in all)
	punchPerMin    = 30                     // punch answers per minute at one gateway agent
	maxQUICConns   = 64                     // QUIC connections at once at one gateway agent
	stunWait       = 2 * time.Second        // for a STUN answer
	punchTimeout   = 8 * time.Second        // whole punch attempt at the dialer
	streamHdrWait  = 10 * time.Second       // for the 2-byte port at the start of a stream
)

// quicConfig is the QUIC configuration of both sides.
//
// Security: no 0-RTT (replay, CWE-294); bounded streams (CWE-770); keepalive every 15 s keeps the NAT mappings open;
// a path silent for 60 s is dropped and the relay is used until a new punch succeeds (design 4.5).
func quicConfig() *quic.Config {
	return &quic.Config{HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 60 * time.Second,
		KeepAlivePeriod: 15 * time.Second, MaxIncomingStreams: 64, MaxIncomingUniStreams: -1, Allow0RTT: false}
}

// candAllowed reports whether a candidate address may be offered, accepted or probed.
//
// Security: never unspecified, multicast or link-local (cloud metadata at 169.254.169.254), never loopback outside
// tests (CWE-918, CWE-406).
func candAllowed(a netip.Addr, allowLoopback bool) bool {
	a = a.Unmap()
	if !a.IsValid() || a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() {
		return false
	}
	return allowLoopback || !a.IsLoopback()
}

// isHostCand reports a private (LAN) address: used only between peers behind the same NAT.
func isHostCand(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || isCGNAT(a) || a.IsLoopback()
}

// parseCands checks a candidate list: 1 to maxCands canonical "ip:port" texts, no duplicates, all allowed.
func parseCands(list []string, allowLoopback bool) ([]netip.AddrPort, error) {
	if len(list) == 0 || len(list) > maxCands {
		return nil, errors.New("reach: 1 to 8 candidates")
	}
	out := make([]netip.AddrPort, 0, len(list))
	for _, s := range list {
		ap, err := netip.ParseAddrPort(s)
		// SECURITY: canonical text only, so a signature has one meaning (CWE-347); port 0 is not a destination.
		if err != nil || ap.String() != s || ap.Port() == 0 || !candAllowed(ap.Addr(), allowLoopback) {
			return nil, errors.New("reach: bad candidate")
		}
		if slices.Contains(out, ap) {
			return nil, errors.New("reach: duplicate candidate")
		}
		out = append(out, ap)
	}
	return out, nil
}

// publicIPs returns the distinct public addresses of a candidate list.
func publicIPs(c []netip.AddrPort) []netip.Addr {
	var out []netip.Addr
	for _, ap := range c {
		a := ap.Addr().Unmap()
		if !isHostCand(a) && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// punchTargets picks the peer candidates this side may probe and dial: every public one, and the private ones only
// when both sides have the same single public address (the same NAT) or in loopback tests.
//
// Security: a peer cannot make this side spray datagrams at someone's LAN unless both are behind one NAT (R4).
func punchTargets(peer, mine []netip.AddrPort, allowLoopback bool) []netip.AddrPort {
	pp, mp := publicIPs(peer), publicIPs(mine)
	sameNAT := len(pp) == 1 && len(mp) == 1 && pp[0] == mp[0]
	var out []netip.AddrPort
	for _, ap := range peer {
		if !isHostCand(ap.Addr()) || sameNAT || allowLoopback {
			out = append(out, ap)
		}
	}
	return out
}

// punchPayload is the signed text of a punch answer.
func punchPayload(nonce, gatewayID string, peer, cands []string, certDER []byte) []byte {
	h := sha256.Sum256(certDER)
	return []byte(punchSigPrefix + nonce + "\n" + gatewayID + "\n" + strings.Join(peer, ",") + "\n" +
		strings.Join(cands, ",") + "\n" + hex.EncodeToString(h[:]))
}

// selfCert makes the QUIC certificate of a gateway agent: self-signed with the gateway's own Ed25519 key, for the
// relay name only, valid 30 days (a new one at every start).
func selfCert(key ed25519.PrivateKey) (tls.Certificate, []byte, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	name := RelayName(GatewayIDOf(key.Public().(ed25519.PublicKey)))
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(30 * 24 * time.Hour), BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA: true, MaxPathLenZero: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, der, nil
}

// checkAnswer verifies a gateway's punch answer for gateway id and returns its candidates and the QUIC TLS
// configuration that pins its certificate.
//
// Security: see the file header (R1). Every field is checked before any address is used.
func checkAnswer(m controlMsg, id, nonce string, offered []string, allowLoopback bool) ([]netip.AddrPort, *tls.Config, error) {
	bad := errors.New("reach: bad punch answer")
	if m.T != "answer" {
		return nil, nil, bad
	}
	pub, err := base64.StdEncoding.DecodeString(m.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize || base64.StdEncoding.EncodeToString(pub) != m.PublicKey ||
		GatewayIDOf(pub) != id {
		return nil, nil, bad
	}
	sig, err := base64.StdEncoding.DecodeString(m.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, nil, bad
	}
	der, err := base64.StdEncoding.DecodeString(m.Cert)
	if err != nil || len(der) == 0 {
		return nil, nil, bad
	}
	if !ed25519.Verify(pub, punchPayload(nonce, id, m.Peer, m.Cands, der), sig) {
		return nil, nil, bad
	}
	// The gateway must have seen only candidates this dialer offered (the relay may drop some, never add).
	for _, p := range m.Peer {
		if !slices.Contains(offered, p) {
			return nil, nil, bad
		}
	}
	cands, err := parseCands(m.Cands, allowLoopback)
	if err != nil {
		return nil, nil, bad
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, bad
	}
	if k, ok := cert.PublicKey.(ed25519.PublicKey); !ok || !k.Equal(ed25519.PublicKey(pub)) {
		return nil, nil, bad
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	// SECURITY: full verification with the pinned certificate as the only root and the relay name as server name.
	tc := &tls.Config{RootCAs: pool, ServerName: RelayName(id), NextProtos: []string{quicALPN}, MinVersion: tls.VersionTLS13}
	return cands, tc, nil
}

// ---- the shared UDP socket: STUN, probes, QUIC -------------------------------------------------------------------

// udpPeer is one agent's UDP socket with its QUIC transport and a STUN client on the same socket.
type udpPeer struct {
	conn *net.UDPConn
	tr   *quic.Transport
	mu   sync.Mutex
	wait map[TransactionID]chan netip.AddrPort
	pm   *portMapper // phase 4 router mapping of this socket's port; nil = off
}

// newUDPPeer opens the socket on bind (":0" for any port) and starts reading non-QUIC datagrams (STUN answers;
// probes are dropped).
func newUDPPeer(ctx context.Context, bind string) (*udpPeer, error) {
	ua, err := net.ResolveUDPAddr("udp", bind)
	if err != nil {
		return nil, err
	}
	c, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, err
	}
	p := &udpPeer{conn: c, tr: &quic.Transport{Conn: c}, wait: map[TransactionID]chan netip.AddrPort{}}
	go p.readLoop(ctx)
	return p, nil
}

func (p *udpPeer) close() { _ = p.tr.Close(); _ = p.conn.Close() }

// readLoop hands STUN answers to the request that waits for them; everything else that is not QUIC is dropped.
func (p *udpPeer) readLoop(ctx context.Context) {
	buf := make([]byte, 1500)
	for {
		n, from, err := p.tr.ReadNonQUICPacket(ctx, buf)
		if err != nil {
			return
		}
		if n < 20 {
			continue // a probe, or junk
		}
		var id TransactionID
		copy(id[:], buf[8:20])
		p.mu.Lock()
		ch := p.wait[id]
		p.mu.Unlock()
		if ch == nil {
			continue // SECURITY: only answers to our own transactions (CWE-345)
		}
		ap, err := ParseBindingResponse(buf[:n], id)
		if _, ok := from.(*net.UDPAddr); err != nil || !ok {
			continue
		}
		select {
		case ch <- ap:
		default:
		}
	}
}

// mapped asks the STUN servers (UDP) for this socket's public address and returns the first answer.
func (p *udpPeer) mapped(ctx context.Context, servers []string) (netip.AddrPort, error) {
	ch := make(chan netip.AddrPort, len(servers))
	var ids []TransactionID
	defer func() {
		p.mu.Lock()
		for _, id := range ids {
			delete(p.wait, id)
		}
		p.mu.Unlock()
	}()
	for _, s := range servers {
		ua, err := net.ResolveUDPAddr("udp", s)
		if err != nil {
			continue
		}
		id, err := NewTransactionID()
		if err != nil {
			return netip.AddrPort{}, err
		}
		p.mu.Lock()
		p.wait[id] = ch
		p.mu.Unlock()
		ids = append(ids, id)
		_, _ = p.tr.WriteTo(BuildBindingRequest(id), ua)
	}
	if len(ids) == 0 {
		return netip.AddrPort{}, errors.New("reach: no STUN server resolved")
	}
	t := time.NewTimer(stunWait)
	defer t.Stop()
	select {
	case ap := <-ch:
		return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), nil
	case <-t.C:
		return netip.AddrPort{}, errors.New("reach: no STUN answer")
	case <-ctx.Done():
		return netip.AddrPort{}, ctx.Err()
	}
}

// candidates returns this socket's candidates: the STUN-mapped address, then up to 3 private interface addresses
// with the socket's port (for peers behind the same NAT). allowLoopback adds 127.0.0.1 (tests).
func (p *udpPeer) candidates(ctx context.Context, stunServers []string, allowLoopback bool) []netip.AddrPort {
	var out []netip.AddrPort
	// The router-mapped address first: it is endpoint-independent, so it also works for a dialer behind a symmetric
	// NAT (phase 4, portmap.go). It already passed the candidate rules in checkExt.
	if ap, ok := p.pm.external(); ok {
		out = append(out, ap)
	}
	if ap, err := p.mapped(ctx, stunServers); err == nil && candAllowed(ap.Addr(), allowLoopback) && !slices.Contains(out, ap) {
		out = append(out, ap)
	}
	port := uint16(p.conn.LocalAddr().(*net.UDPAddr).Port)
	if addrs, err := net.InterfaceAddrs(); err == nil {
		n := 0
		for _, a := range addrs {
			pfx, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			ip := pfx.Addr().Unmap()
			if n < 3 && ip.Is4() && isHostCand(ip) && !ip.IsLoopback() && candAllowed(ip, false) {
				ap := netip.AddrPortFrom(ip, port)
				if !slices.Contains(out, ap) {
					out = append(out, ap)
					n++
				}
			}
		}
	}
	if allowLoopback {
		ap := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
		if !slices.Contains(out, ap) && len(out) < maxCands {
			out = append(out, ap)
		}
	}
	return out
}

// probe sends 1-byte datagrams to each target, probeRounds times, so this side's NAT lets the peer's packets in.
//
// Security: bounded count and rate (CWE-406); the first byte 0 is not QUIC, so the peer drops it.
func (p *udpPeer) probe(ctx context.Context, targets []netip.AddrPort) {
	for i := 0; i < probeRounds && ctx.Err() == nil; i++ {
		for _, t := range targets {
			_, _ = p.tr.WriteTo([]byte{0}, net.UDPAddrFromAddrPort(t))
		}
		select {
		case <-ctx.Done():
		case <-time.After(probeEvery):
		}
	}
}

// stunServersOf turns relay host:port addresses into STUN server addresses (the same host and port, over UDP).
func stunServersOf(addrs ...string) []string { return slices.Clone(addrs) }

// candText returns the canonical texts of candidates.
func candText(c []netip.AddrPort) []string {
	out := make([]string, len(c))
	for i, ap := range c {
		out[i] = ap.String()
	}
	return out
}

// ---- streams as net.Conn ------------------------------------------------------------------------------------------

// streamConn is a QUIC stream with its connection's addresses, usable as a net.Conn.
type streamConn struct {
	*quic.Stream
	c *quic.Conn
}

func (s *streamConn) LocalAddr() net.Addr  { return s.c.LocalAddr() }
func (s *streamConn) RemoteAddr() net.Addr { return s.c.RemoteAddr() }

// Close ends both directions: the write side with FIN, the read side with a stop request.
func (s *streamConn) Close() error {
	s.Stream.CancelRead(0)
	return s.Stream.Close()
}

// ---- the gateway side ---------------------------------------------------------------------------------------------

// punchServer is the gateway agent's QUIC side: it answers punch requests that arrive over the relay control channel
// and serves streams to the forward map.
type punchServer struct {
	cfg     TunnelConfig
	peer    *udpPeer
	ln      *quic.Listener
	certDER []byte
	sem     chan struct{} // forwarded streams at once, shared with the relay path
	conns   chan struct{}
	mu      sync.Mutex
	count   int
	countT  time.Time
}

// startPunchServer opens the UDP socket and the QUIC listener. stunAddr is the relay's host:port.
func startPunchServer(ctx context.Context, cfg TunnelConfig, sem chan struct{}) (*punchServer, error) {
	cert, der, err := selfCert(cfg.Key)
	if err != nil {
		return nil, err
	}
	p, err := newUDPPeer(ctx, cfg.PunchBind)
	if err != nil {
		return nil, err
	}
	tc := &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{quicALPN}, MinVersion: tls.VersionTLS13}
	ln, err := p.tr.Listen(tc, quicConfig())
	if err != nil {
		p.close()
		return nil, err
	}
	if cfg.PortMap.IsValid() {
		// SECURITY: only this UDP socket's own port is mapped, with a short lease deleted on stop (risk R9).
		p.pm = startPortMap(ctx, cfg.PortMap, uint16(p.conn.LocalAddr().(*net.UDPAddr).Port), cfg.AllowLoopback, cfg.Logf)
	}
	s := &punchServer{cfg: cfg, peer: p, ln: ln, certDER: der, sem: sem, conns: make(chan struct{}, maxQUICConns),
		countT: time.Now()}
	go func() { <-ctx.Done(); _ = ln.Close(); p.close() }()
	go s.acceptLoop(ctx)
	return s, nil
}

func (s *punchServer) acceptLoop(ctx context.Context) {
	for {
		c, err := s.ln.Accept(ctx)
		if err != nil {
			return
		}
		select {
		case s.conns <- struct{}{}:
		default:
			_ = c.CloseWithError(1, "busy") // SECURITY: connection cap (CWE-770)
			continue
		}
		go func() {
			defer func() { <-s.conns }()
			s.cfg.Logf("reach quic kind=conn outcome=ok")
			for {
				st, err := c.AcceptStream(ctx)
				if err != nil {
					return
				}
				go s.serveStream(ctx, &streamConn{Stream: st, c: c})
			}
		}()
	}
}

// serveStream reads the 2-byte port and splices the stream to that port's local target.
func (s *punchServer) serveStream(ctx context.Context, st *streamConn) {
	start := time.Now()
	defer st.Close()
	_ = st.SetReadDeadline(time.Now().Add(streamHdrWait)) // SECURITY: no slow header (CWE-400)
	var hdr [2]byte
	if _, err := io.ReadFull(st, hdr[:]); err != nil {
		return
	}
	port := int(binary.BigEndian.Uint16(hdr[:]))
	target, ok := s.cfg.Forward[port]
	if !ok { // SECURITY: only the operator's ports (CWE-441)
		s.cfg.Logf("reach quic kind=stream port=%d outcome=refused:port", port)
		return
	}
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	default:
		s.cfg.Logf("reach quic kind=stream port=%d outcome=refused:busy", port)
		return
	}
	local, err := (&net.Dialer{Timeout: s.cfg.DialTimeout}).DialContext(ctx, "tcp", target)
	if err != nil {
		s.cfg.Logf("reach quic kind=stream port=%d outcome=failed:local", port)
		return
	}
	defer local.Close()
	_ = st.SetReadDeadline(time.Time{})
	up, down := splice(st, st, local, s.cfg.IdleTimeout)
	s.cfg.Logf("reach quic kind=stream port=%d outcome=ok bytes_in=%d bytes_out=%d ms=%d", port, up, down,
		time.Since(start).Milliseconds())
}

// allow applies the punch budget of this agent.
func (s *punchServer) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.countT) >= time.Minute {
		s.countT, s.count = time.Now(), 0
	}
	if s.count >= punchPerMin {
		return false
	}
	s.count++
	return true
}

// answer handles one punch request from the relay. It returns the answer to send, and starts the probes.
func (s *punchServer) answer(ctx context.Context, m controlMsg, stunServers []string) (controlMsg, bool) {
	// SECURITY: the relay is semi-trusted: id, nonce and candidates are checked here too (CWE-20).
	if !connIDRe.MatchString(m.ID) || !nonceRe.MatchString(m.Nonce) {
		return controlMsg{}, false
	}
	peer, err := parseCands(m.Cands, s.cfg.AllowLoopback)
	if err != nil || len(publicIPs(peer)) > 1 { // SECURITY: one public address only (R4, CWE-406)
		s.cfg.Logf("reach punch kind=answer outcome=refused:candidates")
		return controlMsg{}, false
	}
	if !s.allow() {
		s.cfg.Logf("reach punch kind=answer outcome=refused:rate")
		return controlMsg{}, false
	}
	actx, cancel := context.WithTimeout(ctx, stunWait+time.Second)
	mine := s.peer.candidates(actx, stunServers, s.cfg.AllowLoopback)
	cancel()
	if len(mine) == 0 {
		s.cfg.Logf("reach punch kind=answer outcome=failed:no_candidates")
		return controlMsg{}, false
	}
	gid := GatewayIDOf(s.cfg.Key.Public().(ed25519.PublicKey))
	peerText, mineText := candText(peer), candText(mine)
	sig := ed25519.Sign(s.cfg.Key, punchPayload(m.Nonce, gid, peerText, mineText, s.certDER))
	targets := punchTargets(peer, mine, s.cfg.AllowLoopback)
	pctx, pcancel := context.WithTimeout(ctx, time.Duration(probeRounds)*probeEvery+time.Second)
	go func() { defer pcancel(); s.peer.probe(pctx, targets) }()
	s.cfg.Logf("reach punch kind=answer outcome=ok cands=%d targets=%d", len(mine), len(targets))
	return controlMsg{T: "punch_answer", ID: m.ID, Peer: peerText, Cands: mineText,
		Cert:      base64.StdEncoding.EncodeToString(s.certDER),
		PublicKey: base64.StdEncoding.EncodeToString(s.cfg.Key.Public().(ed25519.PublicKey)),
		Sig:       base64.StdEncoding.EncodeToString(sig)}, true
}

// ---- the dialer side ----------------------------------------------------------------------------------------------

// quicPath is an established direct path to one gateway.
type quicPath struct {
	c *quic.Conn
}

// punchState is the dialer's punching state (in Dialer).
type punchState struct {
	mu      sync.Mutex
	peer    *udpPeer
	paths   map[string]*quicPath
	running map[string]bool
	last    map[string]time.Time
}

// retryAfter is how long the dialer waits after a failed punch before it tries that gateway again.
const retryAfter = 2 * time.Minute

// directConn opens a stream to port on an established path, or returns nil.
func (d *Dialer) directConn(ctx context.Context, id string, port int) net.Conn {
	d.ps.mu.Lock()
	p := d.ps.paths[id]
	d.ps.mu.Unlock()
	if p == nil {
		return nil
	}
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	st, err := p.c.OpenStreamSync(sctx)
	if err != nil {
		d.dropPath(id, p)
		return nil
	}
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(port))
	if _, err := st.Write(hdr[:]); err != nil {
		st.CancelRead(0)
		_ = st.Close()
		d.dropPath(id, p)
		return nil
	}
	return &streamConn{Stream: st, c: p.c}
}

func (d *Dialer) dropPath(id string, p *quicPath) {
	d.ps.mu.Lock()
	if d.ps.paths[id] == p {
		delete(d.ps.paths, id)
	}
	d.ps.mu.Unlock()
	_ = p.c.CloseWithError(0, "")
}

// Path reports the path new connections to gateway id use now: "quic" or "relay" (status view, tests).
func (d *Dialer) Path(id string) string {
	d.ps.mu.Lock()
	defer d.ps.mu.Unlock()
	if d.ps.paths[id] != nil {
		return "quic"
	}
	return "relay"
}

// maybePunch starts one background punch attempt to gateway id, unless one runs or one failed recently.
func (d *Dialer) maybePunch(id string) {
	d.ps.mu.Lock()
	if d.ps.paths == nil {
		d.ps.paths, d.ps.running, d.ps.last = map[string]*quicPath{}, map[string]bool{}, map[string]time.Time{}
	}
	if d.ps.paths[id] != nil || d.ps.running[id] || time.Since(d.ps.last[id]) < retryAfter {
		d.ps.mu.Unlock()
		return
	}
	d.ps.running[id] = true
	d.ps.last[id] = time.Now()
	d.ps.mu.Unlock()
	go func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), punchTimeout)
		defer cancel()
		c, err := d.punch(ctx, id)
		d.ps.mu.Lock()
		d.ps.running[id] = false
		if err == nil {
			p := &quicPath{c: c}
			d.ps.paths[id] = p
			d.ps.mu.Unlock()
			d.logf("reach dial kind=punch gateway=%s outcome=ok ms=%d", id, time.Since(start).Milliseconds())
			go func() {
				<-c.Context().Done()
				d.dropPath(id, p)
				d.logf("reach dial kind=path gateway=%s path=relay reason=quic_closed", id)
			}()
			return
		}
		d.ps.mu.Unlock()
		d.logf("reach dial kind=punch gateway=%s outcome=failed err=%q", id, err.Error())
	}()
}

func (d *Dialer) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

// udp returns the dialer's shared UDP socket, opened on first use.
func (d *Dialer) udp() (*udpPeer, error) {
	d.ps.mu.Lock()
	defer d.ps.mu.Unlock()
	if d.ps.peer != nil {
		return d.ps.peer, nil
	}
	p, err := newUDPPeer(context.Background(), ":0")
	if err != nil {
		return nil, err
	}
	d.ps.peer = p
	return p, nil
}

// punch runs the signaling through the first relay that answers, then probes and dials QUIC.
func (d *Dialer) punch(ctx context.Context, id string) (*quic.Conn, error) {
	p, err := d.udp()
	if err != nil {
		return nil, err
	}
	var addrs []string
	for _, r := range d.Relays {
		addrs = append(addrs, r.Addr)
	}
	mine := p.candidates(ctx, append(stunServersOf(addrs...), d.STUN...), d.AllowLoopback)
	if len(mine) == 0 {
		return nil, errors.New("reach: no UDP candidates (UDP blocked?)")
	}
	nb := make([]byte, 32)
	if _, err := rand.Read(nb); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(nb)
	offered := candText(mine)
	var last error = errors.New("reach: no relay or rendezvous")
	// Signaling: every relay first, then every rendezvous (phase 3b): two independent paths, either may fail.
	signals := make([]func() (controlMsg, error), 0, len(d.Relays)+len(d.Rendezvous))
	for _, r := range d.Relays {
		signals = append(signals, func() (controlMsg, error) { return d.signal(ctx, r, id, nonce, offered) })
	}
	for _, ep := range d.Rendezvous {
		signals = append(signals, func() (controlMsg, error) { return d.signalRendezvous(ctx, ep, id, nonce, offered) })
	}
	for _, sig := range signals {
		if ctx.Err() != nil {
			break
		}
		ans, err := sig()
		if err != nil {
			last = err
			continue
		}
		cands, tc, err := checkAnswer(ans, id, nonce, offered, d.AllowLoopback)
		if err != nil {
			return nil, err
		}
		targets := punchTargets(cands, mine, d.AllowLoopback)
		if len(targets) == 0 {
			return nil, errors.New("reach: no usable gateway candidate")
		}
		pctx, pcancel := context.WithCancel(ctx)
		go p.probe(pctx, targets)
		c, err := dialFirst(ctx, p.tr, targets, tc)
		pcancel()
		return c, err
	}
	return nil, last
}

// punchedConn is DialGateway without any relay: use the direct path, punching one first when there is none.
func (d *Dialer) punchedConn(ctx context.Context, id string, port int) (net.Conn, error) {
	if c := d.directConn(ctx, id, port); c != nil {
		return c, nil
	}
	start := time.Now()
	pctx, cancel := context.WithTimeout(ctx, punchTimeout)
	c, err := d.punch(pctx, id)
	cancel()
	if err != nil {
		d.logf("reach dial kind=punch gateway=%s outcome=failed err=%q", id, err.Error())
		return nil, err
	}
	p := &quicPath{c: c}
	d.ps.mu.Lock()
	if d.ps.paths == nil {
		d.ps.paths, d.ps.running, d.ps.last = map[string]*quicPath{}, map[string]bool{}, map[string]time.Time{}
	}
	if old := d.ps.paths[id]; old != nil {
		d.ps.mu.Unlock()
		_ = c.CloseWithError(0, "") // another dial won the race; use its path
		p = old
	} else {
		d.ps.paths[id] = p
		d.ps.mu.Unlock()
		d.logf("reach dial kind=punch gateway=%s outcome=ok ms=%d", id, time.Since(start).Milliseconds())
		go func() { <-c.Context().Done(); d.dropPath(id, p) }()
	}
	if conn := d.directConn(ctx, id, port); conn != nil {
		return conn, nil
	}
	return nil, errors.New("reach: the direct path closed")
}

// signal sends the offer through relay r and reads the gateway's answer.
func (d *Dialer) signal(ctx context.Context, r RelayEndpoint, id, nonce string, offered []string) (controlMsg, error) {
	timeout := d.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	c, err := dialRelay(ctx, r.Addr, r.Name, d.RootCAs, timeout)
	if err != nil {
		return controlMsg{}, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(punchTimeout))
	if _, err := io.WriteString(c, "PUNCH "+id+"\n"); err != nil {
		return controlMsg{}, err
	}
	if err := writeMsg(c, controlMsg{T: "offer", Nonce: nonce, Cands: offered}); err != nil {
		return controlMsg{}, err
	}
	m, err := readMsg(newLineReader(c))
	if err != nil {
		return controlMsg{}, err
	}
	if m.T == "error" {
		code := m.Code
		if !regexpCode.MatchString(code) {
			code = "unknown"
		}
		return controlMsg{}, fmt.Errorf("%w: %s", ErrRelayRefused, code)
	}
	return m, nil
}

// dialFirst opens QUIC to every target at once and keeps the first handshake that completes.
func dialFirst(ctx context.Context, tr *quic.Transport, targets []netip.AddrPort, tc *tls.Config) (*quic.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type res struct {
		c   *quic.Conn
		err error
	}
	ch := make(chan res, len(targets))
	for _, t := range targets {
		go func(t netip.AddrPort) {
			c, err := tr.Dial(ctx, net.UDPAddrFromAddrPort(t), tc.Clone(), quicConfig())
			ch <- res{c, err}
		}(t)
	}
	var won *quic.Conn
	var last error = errors.New("reach: punch timed out")
	for range targets {
		r := <-ch
		if r.err != nil {
			last = r.err
			continue
		}
		if won == nil {
			won = r.c
			cancel() // stop the other attempts
			continue
		}
		_ = r.c.CloseWithError(0, "duplicate")
	}
	if won == nil {
		return nil, last
	}
	return won, nil
}
