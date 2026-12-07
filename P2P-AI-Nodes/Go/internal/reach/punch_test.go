package reach

// punch_test.go: tests of phase 2 (punch.go): signaling through the relay, the signed answer, the QUIC path and the
// fallback, all in process on loopback (AllowLoopback stands in for two NATs; the real NAT case is the Docker test
// deploy/compose.punch-test.yml). Negative cases: forged answers, a certificate with another key, candidates the
// dialer never offered, bad and dangerous candidates, the relay's source-address filter, a gateway that refuses two
// public addresses, a port the gateway did not allow, punching turned off.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

// punchHarness is a relay with STUN on its port, a gateway agent with punching on, and an echo target.
// tcpAndUDPOnOnePort binds one loopback port number on both TCP and UDP. Windows reserves blocks of about 100 ports
// per protocol (excluded port ranges, e.g. Hyper-V) and hands out ephemeral ports in sequence, so taking the system's
// pick for one protocol and retrying the next numbers can stay inside a block the other protocol may not use (PC runs
// r8e to r8g). Random numbers below the dynamic range (20000-49151) step out of any block.
func tcpAndUDPOnOnePort(t *testing.T) (net.Listener, net.PacketConn) {
	t.Helper()
	var last error
	for try := 0; try < 64; try++ {
		n, err := rand.Int(rand.Reader, big.NewInt(49152-20000))
		if err != nil {
			t.Fatal(err)
		}
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(20000+int(n.Int64())))
		pc, err := net.ListenPacket("udp", addr)
		if err != nil {
			last = err
			continue
		}
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, pc
		}
		_ = pc.Close()
		last = err
	}
	t.Fatal(last)
	return nil, nil
}

func punchHarness(t *testing.T, punch bool, opts ...func(*TunnelConfig)) (*harness, context.Context) {
	t.Helper()
	// The STUN responder takes the relay's port number on UDP. On Windows a free TCP port can fall in a range the
	// system reserves for UDP (excluded port ranges, e.g. Hyper-V; found by the PC runs r8e and r8f), so the UDP port
	// is taken first, where the system picks only ports it allows, and the relay's TCP listener then takes the same
	// number (test harness only).
	ln, pc := tcpAndUDPOnOnePort(t)
	t.Cleanup(func() { _ = pc.Close() })
	h := newHarnessOn(t, func(c *RelayConfig) { c.AllowLoopback = true }, true, ln)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = NewResponder(ResponderConfig{}).Serve(ctx, pc) }()
	target := echoServer(t, ctx)
	reg := make(chan struct{}, 4)
	cfg := TunnelConfig{RelayAddr: h.relayAddr, RelayName: testRelayName, RootCAs: h.pool, Key: h.key,
		Forward: map[int]string{h.echoPort: target}, Logf: h.logs.logf, Punch: punch, PunchBind: "127.0.0.1:0",
		AllowLoopback: true, OnRegistered: func() { reg <- struct{}{} }}
	for _, o := range opts {
		o(&cfg)
	}
	go func() { _ = RunTunnel(ctx, cfg) }()
	select {
	case <-reg:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel did not register")
	}
	return h, ctx
}

func echoOnce(t *testing.T, c net.Conn, text string) {
	t.Helper()
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(c, text); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, len(text))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != text {
		t.Fatalf("echo: %q %v", b, err)
	}
}

func TestPunchUpgradesToQUIC(t *testing.T) {
	h, ctx := punchHarness(t, true)
	dl := &logSink{}
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.Logf = true, true, dl.logf
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	if _, isQUIC := c.(*streamConn); isQUIC {
		t.Fatal("the first connection should go through the relay")
	}
	echoOnce(t, c, "first, through the relay")
	deadline := time.Now().Add(10 * time.Second)
	for d.Path(h.id) != "quic" && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if d.Path(h.id) != "quic" {
		t.Fatalf("no QUIC path; dialer log:\n%s\nagent and relay log:\n%s", dl.all(), h.logs.all())
	}
	for i := 0; i < 3; i++ {
		c, err = d.DialGateway(ctx, h.id, h.echoPort)
		if err != nil {
			t.Fatal(err)
		}
		if _, isQUIC := c.(*streamConn); !isQUIC {
			t.Fatal("a connection after the upgrade should use QUIC")
		}
		echoOnce(t, c, strings.Repeat("direct ", 2000)) // several QUIC packets
	}
	// A port the gateway did not allow: the stream is closed without data.
	if s := d.directConn(ctx, h.id, 1); s != nil {
		_ = s.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = io.WriteString(s, "x")
		if n, _ := s.Read(make([]byte, 1)); n != 0 {
			t.Error("a disallowed port answered over QUIC")
		}
		s.Close()
	}
	time.Sleep(200 * time.Millisecond)
	logs := h.logs.all() + "\n" + dl.all()
	for _, want := range []string{"reach relay kind=punch gateway=" + h.id + " outcome=ok", "reach punch kind=answer outcome=ok",
		"reach dial kind=punch gateway=" + h.id + " outcome=ok", "reach quic kind=stream port=7443 outcome=ok",
		"reach quic kind=stream port=1 outcome=refused:port"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %q:\n%s", want, logs)
		}
	}
	// SECURITY: no address in any log line (CWE-532).
	if strings.Contains(logs, "127.0.0.1") {
		t.Errorf("an address was logged:\n%s", logs)
	}
}

func TestPunchOffKeepsRelay(t *testing.T) {
	h, ctx := punchHarness(t, false)
	dl := &logSink{}
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.Logf = true, true, dl.logf
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "relay only")
	deadline := time.Now().Add(9 * time.Second)
	for !strings.Contains(dl.all(), "kind=punch") && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if d.Path(h.id) != "relay" || !strings.Contains(dl.all(), "outcome=failed") {
		t.Fatalf("want a failed punch and the relay path: %s", dl.all())
	}
	c, err = d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "still through the relay")
}

// signedAnswer makes an answer as a gateway would, for checkAnswer tests.
func signedAnswer(t *testing.T, key ed25519.PrivateKey, nonce string, peer, cands []string) controlMsg {
	t.Helper()
	_, der, err := selfCert(key)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.Public().(ed25519.PublicKey)
	return controlMsg{T: "answer", Peer: peer, Cands: cands, Cert: base64.StdEncoding.EncodeToString(der),
		PublicKey: base64.StdEncoding.EncodeToString(pub),
		Sig:       base64.StdEncoding.EncodeToString(ed25519.Sign(key, punchPayload(nonce, GatewayIDOf(pub), peer, cands, der)))}
}

func TestCheckAnswer(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	id := GatewayIDOf(key.Public().(ed25519.PublicKey))
	nonce := strings.Repeat("ab", 32)
	offered := []string{"203.0.113.7:4000", "192.168.1.5:4000"}
	good := signedAnswer(t, key, nonce, offered[:1], []string{"198.51.100.9:5000"})
	if c, tc, err := checkAnswer(good, id, nonce, offered, false); err != nil || len(c) != 1 || tc.ServerName != RelayName(id) ||
		tc.InsecureSkipVerify || tc.RootCAs == nil {
		t.Fatalf("good answer: %v %v", c, err)
	}
	mut := func(f func(*controlMsg)) controlMsg { m := good; f(&m); return m }
	otherCert := signedAnswer(t, other, nonce, offered[:1], []string{"198.51.100.9:5000"})
	for name, m := range map[string]controlMsg{
		"wrong type":        mut(func(m *controlMsg) { m.T = "punch_answer" }),
		"other key":         signedAnswer(t, other, nonce, offered[:1], []string{"198.51.100.9:5000"}),
		"changed candidate": mut(func(m *controlMsg) { m.Cands = []string{"198.51.100.10:5000"} }),
		"never offered":     signedAnswer(t, key, nonce, []string{"203.0.113.99:1"}, []string{"198.51.100.9:5000"}),
		"other nonce":       signedAnswer(t, key, strings.Repeat("cd", 32), offered[:1], []string{"198.51.100.9:5000"}),
		"metadata address":  signedAnswer(t, key, nonce, offered[:1], []string{"169.254.169.254:80"}),
		"loopback":          signedAnswer(t, key, nonce, offered[:1], []string{"127.0.0.1:80"}),
		"cert of other key": mut(func(m *controlMsg) { m.Cert = otherCert.Cert }),
		"no signature":      mut(func(m *controlMsg) { m.Sig = "" }),
		"padded key":        mut(func(m *controlMsg) { m.PublicKey = strings.TrimRight(m.PublicKey, "=") }),
	} {
		if _, _, err := checkAnswer(m, id, nonce, offered, false); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCandidatesAndTargets(t *testing.T) {
	for _, bad := range [][]string{
		nil, {"0.0.0.0:1"}, {"224.0.0.1:1"}, {"169.254.169.254:80"}, {"[fe80::1]:1"}, {"127.0.0.1:1"},
		{"1.2.3.4:0"}, {"1.2.3.4:080"}, {"1.2.3.4"}, {"host.example:1"}, {"1.2.3.4:1", "1.2.3.4:1"},
		{"1.1.1.1:1", "1.1.1.1:2", "1.1.1.1:3", "1.1.1.1:4", "1.1.1.1:5", "1.1.1.1:6", "1.1.1.1:7", "1.1.1.1:8", "1.1.1.1:9"},
	} {
		if _, err := parseCands(bad, false); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, err := parseCands([]string{"127.0.0.1:1"}, true); err != nil {
		t.Error("loopback refused in test mode")
	}
	ap := func(s ...string) []netip.AddrPort {
		c, err := parseCands(s, false)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	peer := ap("203.0.113.7:4000", "192.168.1.5:4000")
	// Different NATs: the peer's LAN address is not probed.
	if got := punchTargets(peer, ap("198.51.100.1:9"), false); len(got) != 1 || got[0].String() != "203.0.113.7:4000" {
		t.Errorf("other NAT: %v", got)
	}
	// The same NAT (same public address): the LAN address is used too.
	if got := punchTargets(peer, ap("203.0.113.7:9", "192.168.1.9:9"), false); len(got) != 2 {
		t.Errorf("same NAT: %v", got)
	}
}

func TestPunchRefusals(t *testing.T) {
	h, ctx := punchHarness(t, true)
	// The relay keeps only candidates from the dialer's own address: a public candidate elsewhere is dropped, and
	// with nothing left the offer is refused (R4).
	c, err := dialRelay(ctx, h.relayAddr, testRelayName, "", h.pool, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, "PUNCH "+h.id+"\n")
	_ = writeMsg(c, controlMsg{T: "offer", Nonce: strings.Repeat("ab", 32), Cands: []string{"8.8.8.8:53"}})
	m, err := readMsg(newLineReader(c))
	c.Close()
	if err != nil || m.T != "error" || m.Code != "bad_request" {
		t.Errorf("victim candidate: %+v %v", m, err)
	}
	// An unknown gateway.
	c, _ = dialRelay(ctx, h.relayAddr, testRelayName, "", h.pool, 3*time.Second)
	_, _ = io.WriteString(c, "PUNCH "+strings.Repeat("ef", 20)+"\n")
	_ = writeMsg(c, controlMsg{T: "offer", Nonce: strings.Repeat("ab", 32), Cands: []string{"127.0.0.1:9"}})
	m, err = readMsg(newLineReader(c))
	c.Close()
	if err != nil || m.Code != "no_gateway" {
		t.Errorf("unknown gateway: %+v %v", m, err)
	}
	// The gateway refuses a request naming two public addresses, even if a relay passed it on.
	cfg, _ := tunnelDefaults(TunnelConfig{RelayAddr: h.relayAddr, RelayName: testRelayName, Key: h.key,
		Forward: map[int]string{1: "127.0.0.1:1"}, Logf: h.logs.logf, PunchBind: "127.0.0.1:0"})
	ps, err := startPunchServer(ctx, cfg, make(chan struct{}, 1))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ps.answer(ctx, controlMsg{T: "punch", ID: strings.Repeat("ab", 16), Nonce: strings.Repeat("ab", 32),
		Cands: []string{"1.1.1.1:1", "8.8.8.8:1"}}, nil); ok {
		t.Error("two public addresses answered")
	}
	if _, ok := ps.answer(ctx, controlMsg{T: "punch", ID: "x", Nonce: strings.Repeat("ab", 32),
		Cands: []string{"1.1.1.1:1"}}, nil); ok {
		t.Error("bad id answered")
	}
	// The gateway's punch budget.
	ps.count, ps.countT = punchPerMin, time.Now()
	if ps.allow() {
		t.Error("budget not applied")
	}
}
