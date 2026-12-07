package reach

// turn_test.go: tests of phase 7 (turn.go): operator-run TURN with an in-process pion TURN server on loopback
// (AllowLoopback stands in for public addresses). Positive: the gateway's relayed candidate carries a QUIC path; a
// node borrows the gateway's TURN over TCP (lending, Pheonix's default) with direct UDP off; a node uses its own TURN
// against a gateway that accepts TURN peers. Negative: a tampered lent credential, a wrong secret, the lend
// allow-list, turn candidates that are private, too many or outside the peer allow-list, a gateway that does not
// accept TURN peers, bad TURN URLs, non-public TURN servers, an unsafe or short secret file, expired credentials.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pion/turn/v4"
)

const testTURNSecret = "test-only-turn-shared-secret-0123456789" // SECURITY: a test fixture, not a real secret

// testTURNServer starts a pion TURN server on loopback with UDP and TCP listeners and TURN REST authentication.
func testTURNServer(t *testing.T) (udpURL, tcpURL string) {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gen := func() turn.RelayAddressGenerator {
		return &turn.RelayAddressGeneratorStatic{RelayAddress: net.ParseIP("127.0.0.1"), Address: "127.0.0.1"}
	}
	srv, err := turn.NewServer(turn.ServerConfig{Realm: "p2p.test",
		AuthHandler:       turn.LongTermTURNRESTAuthHandler(testTURNSecret, quietLogs().NewLogger("t")),
		PacketConnConfigs: []turn.PacketConnConfig{{PacketConn: pc, RelayAddressGenerator: gen()}},
		ListenerConfigs:   []turn.ListenerConfig{{Listener: ln, RelayAddressGenerator: gen()}},
		LoggerFactory:     quietLogs()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return "turn:" + pc.LocalAddr().String() + "?transport=udp", "turn:" + ln.Addr().String() + "?transport=tcp"
}

func turnCfg(t *testing.T, url, secret string) *TURNConfig {
	t.Helper()
	s, err := ParseTURNURL(url)
	if err != nil {
		t.Fatal(err)
	}
	return &TURNConfig{Servers: []TURNServer{s}, Secret: []byte(secret)}
}

// waitPath waits until the dialer's path to id is want.
func waitPath(t *testing.T, d *Dialer, id, want string, logs ...*logSink) {
	t.Helper()
	deadline := time.Now().Add(12 * time.Second)
	for d.Path(id) != want && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if d.Path(id) != want {
		var all []string
		for _, l := range logs {
			all = append(all, l.all())
		}
		t.Fatalf("path %q, want %q; logs:\n%s", d.Path(id), want, strings.Join(all, "\n---\n"))
	}
}

func dialEcho(t *testing.T, d *Dialer, h *harness, ctx context.Context) {
	t.Helper()
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(*streamConn); !ok {
		t.Fatal("a connection after the upgrade should use the QUIC path")
	}
	echoOnce(t, c, strings.Repeat("through turn ", 1500))
}

func TestTURNGatewayRelayedCandidate(t *testing.T) {
	udpURL, _ := testTURNServer(t)
	h, ctx := punchHarness(t, true, func(c *TunnelConfig) {
		c.TURN, c.turnOnly = turnCfg(t, udpURL, testTURNSecret), true
	})
	waitLog(t, h.logs, "reach turn kind=allocate transport=udp outcome=ok")
	dl := &logSink{}
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.Logf = true, true, dl.logf
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "first, through the relay")
	waitPath(t, d, h.id, "quic", dl, h.logs)
	dialEcho(t, d, h, ctx)
	waitLog(t, h.logs, "reach quic kind=conn via=turn outcome=ok")
	assertNoSecrets(t, h.logs.all()+dl.all())
}

func TestTURNLendingOverTCP(t *testing.T) {
	_, tcpURL := testTURNServer(t)
	h, ctx := punchHarness(t, true, func(c *TunnelConfig) {
		c.TURN, c.turnOnly = turnCfg(t, tcpURL, testTURNSecret), true
		c.TURN.Lend = true
	})
	waitLog(t, h.logs, "reach turn kind=allocate transport=tcp outcome=ok")
	dl := &logSink{}
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.Logf, d.TURNBorrow, d.noDirectUDP = true, true, dl.logf, true, true
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "first, through the relay")
	waitPath(t, d, h.id, "turn", dl, h.logs)
	dialEcho(t, d, h, ctx)
	waitLog(t, h.logs, "lend=true")
	waitLog(t, h.logs, "reach quic kind=conn via=turn outcome=ok")
	waitLog(t, dl, "reach turn kind=borrow transport=tcp outcome=ok")
	assertNoSecrets(t, h.logs.all()+dl.all())
}

func TestTURNNodeOwnServer(t *testing.T) {
	_, tcpURL := testTURNServer(t)
	h, ctx := punchHarness(t, true, func(c *TunnelConfig) { c.TURNPeers = true })
	dl := &logSink{}
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.Logf, d.noDirectUDP = true, true, dl.logf, true
	d.TURN = turnCfg(t, tcpURL, testTURNSecret)
	d.TURN.TTL = turnTTLDefault
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "first, through the relay")
	waitPath(t, d, h.id, "turn", dl, h.logs)
	dialEcho(t, d, h, ctx)
	waitLog(t, h.logs, "turn_peer=1")
}

func TestTURNLendRefused(t *testing.T) {
	_, tcpURL := testTURNServer(t)
	h, ctx := punchHarness(t, true, func(c *TunnelConfig) {
		c.TURN, c.turnOnly = turnCfg(t, tcpURL, testTURNSecret), true
		c.TURN.Lend = true
		c.TURN.LendAllow = []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")} // the dialer is not in it
	})
	waitLog(t, h.logs, "reach turn kind=allocate transport=tcp outcome=ok")
	d := h.dialer()
	d.Punch, d.AllowLoopback, d.TURNBorrow, d.noDirectUDP = true, true, true, true
	pctx, cancel := context.WithTimeout(ctx, punchTimeout)
	defer cancel()
	if _, err := d.punch(pctx, h.id); err == nil {
		t.Fatal("a dialer outside the lend allow-list got a TURN path")
	}
	waitLog(t, h.logs, "reach turn kind=lend outcome=refused:allow_list")
}

func TestTURNWrongSecret(t *testing.T) {
	udpURL, _ := testTURNServer(t)
	h, _ := punchHarness(t, true, func(c *TunnelConfig) {
		c.TURN = turnCfg(t, udpURL, "a-different-secret-that-the-server-does-not-know")
	})
	waitLog(t, h.logs, `reach turn kind=allocate transport=udp outcome=failed err="reach: TURN allocation refused"`)
}

// turnSignedAnswer builds a gateway answer the way punchServer.answer signs it, optionally lending.
func turnSignedAnswer(t *testing.T, nonce string, offered []string, lend *turnLend) (controlMsg, string) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, der, err := selfCert(key)
	if err != nil {
		t.Fatal(err)
	}
	id := GatewayIDOf(pub)
	cands := []string{"127.0.0.1:4000"}
	payload := punchPayload(nonce, id, offered, cands, der)
	if lend != nil {
		payload = append(payload, lendPayload(lend)...)
	}
	return controlMsg{T: "answer", Peer: offered, Cands: cands, Cert: base64.StdEncoding.EncodeToString(der),
		PublicKey: base64.StdEncoding.EncodeToString(pub), Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload)),
		Turn: lend}, id
}

func TestTURNLendSignature(t *testing.T) {
	nonce := strings.Repeat("ab", 32)
	offered := []string{"127.0.0.1:5000"}
	user, pass, _ := MintTURNCredentials([]byte(testTURNSecret), "lend-x", 5*time.Minute, time.Now())
	lend := &turnLend{URLs: []string{"turns:turn.example.org:443?transport=tcp"}, Username: user, Credential: pass}
	m, id := turnSignedAnswer(t, nonce, offered, lend)
	if _, _, err := checkAnswer(m, id, nonce, offered, true); err != nil {
		t.Fatalf("a correctly signed lending answer was refused: %v", err)
	}
	for name, mut := range map[string]func(*controlMsg){
		"credential": func(m *controlMsg) { c := *m.Turn; c.Credential = "AAAA" + c.Credential[4:]; m.Turn = &c },
		"url": func(m *controlMsg) {
			c := *m.Turn
			c.URLs = []string{"turns:evil.example.net:443?transport=tcp"}
			m.Turn = &c
		},
		"dropped": func(m *controlMsg) { m.Turn = nil },
		"added": func(m *controlMsg) {
			m.Turn = &turnLend{URLs: []string{"turn:198.51.100.7:3478?transport=udp"}, Username: user, Credential: pass}
		},
	} {
		mm, _ := turnSignedAnswer(t, nonce, offered, lend)
		mm.PublicKey, mm.Sig, mm.Cert = m.PublicKey, m.Sig, m.Cert
		mut(&mm)
		if _, _, err := checkAnswer(mm, id, nonce, offered, true); err == nil {
			t.Errorf("%s: a tampered lending answer was accepted", name)
		}
	}
	// An expired loan is refused even when signed.
	user2, pass2, _ := MintTURNCredentials([]byte(testTURNSecret), "lend-y", -time.Minute, time.Now())
	old := &turnLend{URLs: lend.URLs, Username: user2, Credential: pass2}
	m2, id2 := turnSignedAnswer(t, nonce, offered, old)
	if _, _, err := checkAnswer(m2, id2, nonce, offered, true); err == nil {
		t.Error("an expired loan was accepted")
	}
}

func TestTURNAnswerTurnCands(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mk := func(peers bool, allow []netip.Prefix) *punchServer {
		cfg := TunnelConfig{Key: key, PunchBind: "127.0.0.1:0", AllowLoopback: true, Logf: func(string, ...any) {},
			Forward: map[int]string{1: "127.0.0.1:1"}, TURNPeers: peers, TURNPeerAllow: allow}
		ps, err := startPunchServer(ctx, cfg, make(chan struct{}, 4))
		if err != nil {
			t.Fatal(err)
		}
		return ps
	}
	base := controlMsg{T: "punch", ID: strings.Repeat("ab", 16), Nonce: strings.Repeat("cd", 32), Cands: []string{"127.0.0.1:6000"}}
	ask := func(ps *punchServer, tc ...string) (controlMsg, bool) {
		m := base
		m.TurnCands = tc
		return ps.answer(ctx, m, nil)
	}
	open := mk(true, nil)
	if a, ok := ask(open, "127.0.0.2:7000"); !ok || !slices_contains(a.Peer, "127.0.0.2:7000") {
		t.Fatalf("a public turn candidate was not accepted and echoed: %v %v", ok, a.Peer)
	}
	for _, bad := range [][]string{{"10.0.0.5:7000"}, {"169.254.169.254:80"}, {"127.0.0.2:7000", "127.0.0.3:7000", "127.0.0.4:7000"},
		{"127.0.0.2:0"}, {"127.0.0.2:07000"}} {
		if _, ok := ask(open, bad...); ok {
			t.Errorf("turn candidates %v were accepted", bad)
		}
	}
	narrow := mk(true, []netip.Prefix{netip.MustParsePrefix("127.0.0.9/32")})
	if _, ok := ask(narrow, "127.0.0.2:7000"); ok {
		t.Error("a turn candidate outside the peer allow-list was accepted")
	}
	if _, ok := ask(narrow, "127.0.0.9:7000"); !ok {
		t.Error("a turn candidate inside the peer allow-list was refused")
	}
	closed := mk(false, nil)
	if a, ok := ask(closed, "127.0.0.2:7000"); !ok || slices_contains(a.Peer, "127.0.0.2:7000") {
		t.Errorf("a gateway without TURN peers must ignore turn candidates: %v %v", ok, a.Peer)
	}
}

func slices_contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestParseTURNURL(t *testing.T) {
	good := map[string]string{
		"turn:turn.example.org":                    "turn:turn.example.org:3478?transport=udp",
		"turn:Turn.Example.org:3479?transport=tcp": "turn:turn.example.org:3479?transport=tcp",
		"turns:turn.example.org":                   "turns:turn.example.org:5349?transport=tcp",
		"turns:turn.example.org:443?transport=tcp": "turns:turn.example.org:443?transport=tcp",
		"turn:198.51.100.7:3478":                   "turn:198.51.100.7:3478?transport=udp",
		"turn:[2001:db8::7]:3478?transport=tcp":    "turn:[2001:db8::7]:3478?transport=tcp",
	}
	for in, want := range good {
		s, err := ParseTURNURL(in)
		if err != nil || s.URL != want {
			t.Errorf("%q: %q %v, want %q", in, s.URL, err, want)
		}
		if again, err := ParseTURNURL(s.URL); err != nil || again.URL != s.URL {
			t.Errorf("%q: the canonical form does not parse to itself", in)
		}
	}
	for _, bad := range []string{"", "stun:turn.example.org", "turn:user@turn.example.org", "turn:turn.example.org/x",
		"turn:turn.example.org:0", "turn:turn.example.org:70000", "turn:turn.example.org:+80",
		"turns:turn.example.org?transport=udp", "turn:turn.example.org?transport=sctp", "turn:-bad-.org",
		"turn:turn.example.org?transport=udp&x=1", "turn:a_b.example.org", "turn:turn.example.org#frag",
		"https://turn.example.org"} {
		if _, err := ParseTURNURL(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestResolveTURNRefusesNonPublic(t *testing.T) {
	for _, u := range []string{"turn:10.0.0.7", "turn:192.168.1.1", "turn:127.0.0.1", "turn:169.254.169.254", "turn:100.64.0.1"} {
		s, err := ParseTURNURL(u)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := resolveTURN(context.Background(), s, false); err == nil {
			t.Errorf("%s: a non-public TURN server was accepted", u)
		}
	}
	s, _ := ParseTURNURL("turn:198.51.100.7")
	if ap, err := resolveTURN(context.Background(), s, false); err != nil || ap.String() != "198.51.100.7:3478" {
		t.Errorf("a public TURN address was refused: %v %v", ap, err)
	}
}

func TestMintTURNCredentialsWorkWithServer(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	user, pass, exp := MintTURNCredentials([]byte("k"), "gw-1", 10*time.Minute, now)
	if user != "1800000600:gw-1" || !exp.Equal(now.Add(10*time.Minute)) || pass == "" {
		t.Fatalf("got %q %q %v", user, pass, exp)
	}
	// The pion server (the same TURN REST rule as coturn use-auth-secret) accepts fresh credentials only.
	udpURL, _ := testTURNServer(t)
	s, _ := ParseTURNURL(udpURL)
	u, p, e := MintTURNCredentials([]byte(testTURNSecret), "t", 5*time.Minute, time.Now())
	a, err := allocateTURN(context.Background(), s, u, p, e, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	a.close()
	u, p, e = MintTURNCredentials([]byte(testTURNSecret), "t", -time.Minute, time.Now())
	if a, err := allocateTURN(context.Background(), s, u, p, e, nil, true); err == nil {
		a.close()
		t.Fatal("expired TURN credentials were accepted")
	}
}

func TestReadTURNSecret(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(p, mode)
		return p
	}
	if s, err := ReadTURNSecret(write("ok", "  "+testTURNSecret+"\n", 0o600)); err != nil || string(s) != testTURNSecret {
		t.Fatalf("a good secret file was refused: %v", err)
	}
	if _, err := ReadTURNSecret(write("short", "tooshort", 0o600)); err == nil {
		t.Error("a short secret was accepted")
	}
	if _, err := ReadTURNSecret(write("big", strings.Repeat("x", 600), 0o600)); err == nil {
		t.Error("an oversized secret was accepted")
	}
	if runtime.GOOS != "windows" {
		if _, err := ReadTURNSecret(write("open", testTURNSecret, 0o666)); err == nil {
			t.Error("a world-writable secret file was accepted")
		}
	}
	if _, err := ReadTURNSecret(dir); err == nil {
		t.Error("a directory was accepted as a secret file")
	}
}

func TestTURNConfigChecks(t *testing.T) {
	s, _ := ParseTURNURL("turn:198.51.100.7")
	for name, c := range map[string]TURNConfig{
		"no servers":  {Secret: []byte(testTURNSecret)},
		"no secret":   {Servers: []TURNServer{s}},
		"ttl short":   {Servers: []TURNServer{s}, Secret: []byte(testTURNSecret), TTL: time.Minute},
		"ttl long":    {Servers: []TURNServer{s}, Secret: []byte(testTURNSecret), TTL: 2 * time.Hour},
		"five server": {Servers: []TURNServer{s, s, s, s, s}, Secret: []byte(testTURNSecret)},
	} {
		if _, err := c.check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c, err := TURNConfig{Servers: []TURNServer{s}, Secret: []byte(testTURNSecret)}.check()
	if err != nil || c.TTL != turnTTLDefault {
		t.Errorf("defaults: %v %v", c.TTL, err)
	}
	// TunnelConfig: TURN needs Punch.
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := tunnelDefaults(TunnelConfig{RelayAddr: "r:1", RelayName: "r", Key: key, Forward: map[int]string{1: "x:1"},
		TURN: &c}); err == nil {
		t.Error("TURN without Punch was accepted")
	}
}

// assertNoSecrets fails when log text carries the TURN secret or a credential (CWE-532).
func assertNoSecrets(t *testing.T, logs string) {
	t.Helper()
	if strings.Contains(logs, testTURNSecret) || strings.Contains(logs, "lend-") || strings.Contains(logs, "credential") {
		t.Fatalf("TURN secret material in the logs:\n%s", logs)
	}
}

// waitLog waits up to 10 s for a log line that contains want.
func waitLog(t *testing.T, l *logSink, want string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(l.all(), want) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(l.all(), want) {
		t.Fatalf("no log line with %q in:\n%s", want, l.all())
	}
}
