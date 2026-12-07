package reach

// rendezvous_test.go: tests of phase 3b (rendezvous.go), in process on loopback (AllowLoopback stands in for NATs):
//   - a gateway agent with no relay at all, reachable through a rendezvous and a direct QUIC path only;
//   - the fallback: the relay cannot carry the punch, the rendezvous does;
//   - the protocol's refusals: forged, replayed, expired and foreign-host registrations, unknown tokens, answers to
//     another gateway's offer, foreign candidates, oversize bodies, unknown fields, rate limits;
//   - the shared vectors in decentralized/protocol/vectors/reach-rendezvous.json.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// rvHarness is an HTTPS rendezvous and a STUN responder on loopback.
type rvHarness struct {
	srv  *httptest.Server
	z    *Rendezvous
	ep   RendezvousEndpoint
	pool *x509.CertPool
	stun string
	logs *logSink
}

func newRVHarness(t *testing.T, ctx context.Context) *rvHarness {
	t.Helper()
	logs := &logSink{}
	z := NewRendezvous(RendezvousConfig{AllowLoopback: true, PollWait: 2 * time.Second, Logf: logs.logf})
	srv := httptest.NewTLSServer(z)
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	ep, err := ParseRendezvousURL(srv.URL, true)
	if err != nil {
		t.Fatal(err)
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() { _ = NewResponder(ResponderConfig{}).Serve(ctx, pc) }()
	return &rvHarness{srv: srv, z: z, ep: ep, pool: pool, stun: pc.LocalAddr().String(), logs: logs}
}

// waitFor polls cond for up to d.
func waitFor(d time.Duration, cond func() bool) bool {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if cond() {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return cond()
}

func TestRendezvousOnlyGatewayIsReachedOverQUIC(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rv := newRVHarness(t, ctx)
	_, key, _ := ed25519.GenerateKey(nil)
	id := GatewayIDOf(key.Public().(ed25519.PublicKey))
	target := echoServer(t, ctx)
	agentLogs := &logSink{}
	// SECURITY: a rendezvous-only agent: no relay, so no data path through any third party.
	go func() {
		err := RunTunnel(ctx, TunnelConfig{RootCAs: rv.pool, Key: key, Forward: map[int]string{7443: target},
			Logf: agentLogs.logf, Punch: true, PunchBind: "127.0.0.1:0", AllowLoopback: true,
			Rendezvous: []RendezvousEndpoint{rv.ep}, STUN: []string{rv.stun}})
		if err != nil {
			t.Errorf("RunTunnel: %v", err)
		}
	}()
	if !waitFor(5*time.Second, func() bool { return strings.Contains(agentLogs.all(), "kind=register n=1 outcome=ok") }) {
		t.Fatalf("no registration:\n%s\n%s", agentLogs.all(), rv.logs.all())
	}
	dl := &logSink{}
	d := &Dialer{RootCAs: rv.pool, Punch: true, AllowLoopback: true, Logf: dl.logf,
		Rendezvous: []RendezvousEndpoint{rv.ep}, STUN: []string{rv.stun}}
	c, err := d.DialGateway(ctx, id, 7443)
	if err != nil {
		t.Fatalf("dial: %v\ndialer:\n%s\nagent:\n%s\nrendezvous:\n%s", err, dl.all(), agentLogs.all(), rv.logs.all())
	}
	if _, isQUIC := c.(*streamConn); !isQUIC {
		t.Fatal("a rendezvous-only dial must use QUIC")
	}
	echoOnce(t, c, "direct, signaled through the rendezvous")
	c, err = d.DialGateway(ctx, id, 7443) // reuses the path
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "again")
	logs := agentLogs.all() + "\n" + dl.all() + "\n" + rv.logs.all()
	for _, want := range []string{"reach rendezvous kind=register gateway=" + id + " outcome=ok",
		"reach rendezvous kind=connect gateway=" + id + " outcome=ok", "reach punch kind=answer outcome=ok",
		"reach dial kind=punch gateway=" + id + " outcome=ok"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %q:\n%s", want, logs)
		}
	}
	// SECURITY: no address in any log line (CWE-532).
	if strings.Contains(logs, "127.0.0.1") {
		t.Errorf("an address was logged:\n%s", logs)
	}
}

func TestRendezvousCarriesThePunchWhenTheRelayCannot(t *testing.T) {
	// The relay refuses loopback candidates (AllowLoopback off), so its PUNCH fails; the rendezvous must carry it.
	h := newHarness(t, nil, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rv := newRVHarness(t, ctx)
	target := echoServer(t, ctx)
	// The relay's certificate and the rendezvous's are from different test CAs: trust both (before any use).
	rv.pool.AddCert(h.leaf)
	reg := make(chan struct{}, 4)
	go func() {
		_ = RunTunnel(ctx, TunnelConfig{RelayAddr: h.relayAddr, RelayName: testRelayName, RootCAs: rv.pool, Key: h.key,
			Forward: map[int]string{h.echoPort: target}, Logf: h.logs.logf, Punch: true, PunchBind: "127.0.0.1:0",
			AllowLoopback: true, Rendezvous: []RendezvousEndpoint{rv.ep}, STUN: []string{rv.stun},
			OnRegistered: func() { reg <- struct{}{} }})
	}()
	select {
	case <-reg:
	case <-time.After(5 * time.Second):
		t.Fatal("tunnel did not register")
	}
	if !waitFor(5*time.Second, func() bool { return strings.Contains(h.logs.all(), "kind=register n=1 outcome=ok") }) {
		t.Fatalf("no rendezvous registration:\n%s", h.logs.all())
	}
	dl := &logSink{}
	d := h.dialer()
	d.RootCAs = rv.pool
	d.Punch, d.AllowLoopback, d.Logf = true, true, dl.logf
	d.Rendezvous, d.STUN = []RendezvousEndpoint{rv.ep}, []string{rv.stun}
	c, err := d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	echoOnce(t, c, "first, through the relay")
	if !waitFor(10*time.Second, func() bool { return d.Path(h.id) == "quic" }) {
		t.Fatalf("no QUIC path:\ndialer:\n%s\nagent and relay:\n%s\nrendezvous:\n%s", dl.all(), h.logs.all(), rv.logs.all())
	}
	// The relay refused the offer (its loopback candidates are not allowed there), so it never logs a carried punch.
	if strings.Contains(h.logs.all(), "reach relay kind=punch gateway="+h.id+" outcome=ok") ||
		!strings.Contains(rv.logs.all(), "reach rendezvous kind=connect gateway="+h.id+" outcome=ok") {
		t.Fatalf("want the relay to refuse and the rendezvous to carry the punch:\n%s\n%s", h.logs.all(), rv.logs.all())
	}
	c, err = d.DialGateway(ctx, h.id, h.echoPort)
	if err != nil {
		t.Fatal(err)
	}
	if _, isQUIC := c.(*streamConn); !isQUIC {
		t.Fatal("after the fallback punch new connections should use QUIC")
	}
	echoOnce(t, c, "direct")
}

// rvPost calls the handler directly with a chosen source address.
func rvPost(z *Rendezvous, method, path, from, host, token string, body any) *httptest.ResponseRecorder {
	var b []byte
	switch v := body.(type) {
	case nil:
	case []byte:
		b = v
	default:
		b, _ = json.Marshal(v)
	}
	r := httptest.NewRequest(method, "https://"+host+path, bytes.NewReader(b))
	r.Host, r.RemoteAddr = host, from
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	z.ServeHTTP(w, r)
	return w
}

func regBody(key ed25519.PrivateKey, nonce string, exp int64, host string) rvRegister {
	pub := key.Public().(ed25519.PublicKey)
	id := GatewayIDOf(pub)
	return rvRegister{V: 1, GatewayID: id, PublicKey: base64.StdEncoding.EncodeToString(pub), Nonce: nonce, ExpiresAt: exp,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(key, RendezvousRegPayload(id, nonce, exp, host)))}
}

func TestRendezvousRefusals(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	z := NewRendezvous(RendezvousConfig{Now: func() time.Time { return now }, ConnectPerMin: 3, AnswerWait: 200 * time.Millisecond,
		PollWait: 200 * time.Millisecond})
	const host, from = "rv.example.org", "203.0.113.5:40000"
	_, key, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	id := GatewayIDOf(key.Public().(ed25519.PublicKey))
	n := func(c byte) string { return strings.Repeat(string(c), 64) }
	exp := now.Unix() + 60
	cases := map[string]struct {
		body any
		want int
	}{
		"bad signature": {func() any {
			b := regBody(key, n('1'), exp, host)
			b.Sig = regBody(other, n('1'), exp, host).Sig
			return b
		}(), 401},
		"another host": {regBody(key, n('2'), exp, "rv.attacker.example"), 401},
		"id of another key": {func() any {
			b := regBody(key, n('3'), exp, host)
			b.GatewayID = GatewayIDOf(other.Public().(ed25519.PublicKey))
			return b
		}(), 400},
		"expired":        {regBody(key, n('4'), now.Unix()-1, host), 400},
		"expiry too far": {regBody(key, n('5'), now.Unix()+3600, host), 400},
		"short nonce":    {regBody(key, "abcd", exp, host), 400},
		"unknown field":  {[]byte(`{"v":1,"gateway_id":"` + id + `","extra":1}`), 400},
		"too large":      {append([]byte(`{"v":1,"pad":"`), append(bytes.Repeat([]byte("a"), 5000), '"', '}')...), 400},
		"wrong version":  {func() any { b := regBody(key, n('6'), exp, host); b.V = 2; return b }(), 400},
	}
	for name, c := range cases {
		if w := rvPost(z, "POST", "/v1/reach/register", from, host, "", c.body); w.Code != c.want {
			t.Errorf("%s: %d, want %d (%s)", name, w.Code, c.want, w.Body.String())
		}
	}
	// A good registration, then its replay.
	good := regBody(key, n('a'), exp, host)
	w := rvPost(z, "POST", "/v1/reach/register", from, host, "", good)
	if w.Code != 200 {
		t.Fatalf("register: %d %s", w.Code, w.Body.String())
	}
	var reg struct{ Token string }
	_ = json.Unmarshal(w.Body.Bytes(), &reg)
	if w := rvPost(z, "POST", "/v1/reach/register", from, host, "", good); w.Code != 409 {
		t.Errorf("replayed registration: %d", w.Code)
	}
	// Unknown and malformed tokens.
	for _, tok := range []string{"", strings.Repeat("0", 64), "x", reg.Token + "0"} {
		if w := rvPost(z, "GET", "/v1/reach/inbox", from, host, tok, nil); w.Code != 401 {
			t.Errorf("token %q: %d", tok, w.Code)
		}
	}
	// A connect: the candidate from another public address is dropped, so only a private one may remain.
	if w := rvPost(z, "POST", "/v1/reach/connect", from, host, "", rvConnect{V: 1, GatewayID: id, Nonce: n('b'),
		Cands: []string{"198.51.100.7:4000"}}); w.Code != 400 {
		t.Errorf("foreign candidate only: %d %s", w.Code, w.Body.String())
	}
	// Unknown gateway.
	if w := rvPost(z, "POST", "/v1/reach/connect", from, host, "", rvConnect{V: 1, GatewayID: strings.Repeat("e", 40),
		Nonce: n('c'), Cands: []string{"203.0.113.5:4000"}}); w.Code != 404 {
		t.Errorf("unknown gateway: %d", w.Code)
	}
	// A connect that nobody answers times out, and the offer reaches the gateway's inbox with only kept candidates.
	done := make(chan int, 1)
	go func() {
		done <- rvPost(z, "POST", "/v1/reach/connect", from, host, "", rvConnect{V: 1, GatewayID: id, Nonce: n('d'),
			Cands: []string{"203.0.113.5:4000", "198.51.100.7:4000", "10.0.0.5:4000"}}).Code
	}()
	var in struct{ Offers []rvOffer }
	if !waitFor(2*time.Second, func() bool {
		w := rvPost(z, "GET", "/v1/reach/inbox", from, host, reg.Token, nil)
		_ = json.Unmarshal(w.Body.Bytes(), &in)
		return w.Code == 200
	}) {
		t.Fatal("offer never reached the inbox")
	}
	if len(in.Offers) != 1 || strings.Join(in.Offers[0].Cands, ",") != "203.0.113.5:4000,10.0.0.5:4000" {
		t.Fatalf("offer: %+v", in.Offers)
	}
	if code := <-done; code != 504 {
		t.Errorf("unanswered connect: %d", code)
	}
	// An answer by another gateway's token to this offer is refused.
	og := regBody(other, n('f'), exp, host)
	w = rvPost(z, "POST", "/v1/reach/register", from, host, "", og)
	var oreg struct{ Token string }
	_ = json.Unmarshal(w.Body.Bytes(), &oreg)
	if w := rvPost(z, "POST", "/v1/reach/answer", from, host, oreg.Token, map[string]any{"offer_id": in.Offers[0].ID,
		"answer": map[string]any{"cands": []string{"1.2.3.4:5"}}}); w.Code != 404 {
		t.Errorf("answer by another gateway: %d", w.Code)
	}
	// The per-source connect budget (3 per minute here; four were used above).
	if w := rvPost(z, "POST", "/v1/reach/connect", from, host, "", rvConnect{V: 1, GatewayID: id, Nonce: n('9'),
		Cands: []string{"203.0.113.5:4000"}}); w.Code != 429 {
		t.Errorf("rate limit: %d", w.Code)
	}
	// After the token lifetime the registration is gone.
	now = now.Add(rvTokenTTL + time.Second)
	if w := rvPost(z, "GET", "/v1/reach/inbox", from, host, reg.Token, nil); w.Code != 401 {
		t.Errorf("expired token: %d", w.Code)
	}
	if w := rvPost(z, "GET", "/nope", from, host, "", nil); w.Code != 404 {
		t.Errorf("unknown path: %d", w.Code)
	}
}

func TestParseRendezvousURL(t *testing.T) {
	ep, err := ParseRendezvousURL("https://Hub.Example.org:8443/", false)
	if err != nil || ep.Base != "https://hub.example.org:8443" || ep.Host != "hub.example.org:8443" {
		t.Fatalf("%+v %v", ep, err)
	}
	for _, bad := range []string{"http://hub.example.org", "https://u:p@hub.example.org", "https://hub.example.org/x",
		"https://hub.example.org/?a=1", "https://" + strings.Repeat("a", 40) + ReachSuffix, "https://10.0.0.1",
		"https://127.0.0.1:8443", "https://hub.example.org:0", "ftp://x"} {
		if _, err := ParseRendezvousURL(bad, false); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if _, err := ParseRendezvousURL("https://10.0.0.1:8443", true); err != nil {
		t.Errorf("private allowed: %v", err)
	}
}

// TestRendezvousVectors checks the shared registration vectors every implementation must match.
func TestRendezvousVectors(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../decentralized/protocol/vectors/reach-rendezvous.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Register []struct {
			Seed, Nonce, Host, Payload, Sig string
			GatewayID                       string `json:"gateway_id"`
			PublicKey                       string `json:"public_key"`
			ExpiresAt                       int64  `json:"expires_at"`
		} `json:"register"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Register) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	for i, r := range v.Register {
		seed, _ := hex.DecodeString(r.Seed)
		key := ed25519.NewKeyFromSeed(seed)
		pub := key.Public().(ed25519.PublicKey)
		payload := RendezvousRegPayload(r.GatewayID, r.Nonce, r.ExpiresAt, r.Host)
		if GatewayIDOf(pub) != r.GatewayID || base64.StdEncoding.EncodeToString(pub) != r.PublicKey ||
			string(payload) != r.Payload || base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload)) != r.Sig {
			t.Errorf("vector %d does not match", i)
		}
	}
}

// ADR-053 (P7-S3 Go side): a flood of fresh sources must not reset an active source's connect budget, and the
// addresses of one IPv6 /64 share one budget (CWE-770, NIST SC-5).
func TestRendezvousConnectBudgetSurvivesFloodADR053(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	z := NewRendezvous(RendezvousConfig{ConnectPerMin: 2, Now: func() time.Time { return now }})
	victim := netip.MustParseAddr("2001:db8:9:9::1")
	z.allowConnect(victim)
	if !z.allowConnect(netip.MustParseAddr("2001:db8:9:9::2")) {
		t.Fatal("second connect in budget")
	}
	if z.allowConnect(netip.MustParseAddr("2001:db8:9:9:ffff::7")) {
		t.Fatal("a /64 must share one budget")
	}
	for i := 0; i < rvMaxSources+200; i++ {
		now = now.Add(time.Microsecond)
		z.allowConnect(netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}))
		if i%500 == 0 {
			z.allowConnect(victim)
		}
	}
	if len(z.rate) > rvMaxSources {
		t.Fatalf("unbounded: %d", len(z.rate))
	}
	if z.allowConnect(victim) {
		t.Fatal("flood reset an active source's connect budget")
	}
}
