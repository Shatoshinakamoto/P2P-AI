package node

// discovery_test.go -- tests of node discovery (suggest mode) and the serve_public_network refusal:
// byte-exact check against the TypeScript library's vectors, hostile advertisements, probe replay and
// wrong key, ranking by measured latency, the operator's filters, DNS-rebinding style address refusal,
// redirects, and config validation.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const dNow = int64(1800000100)

type testGW struct {
	priv     ed25519.PrivateKey
	pub      ed25519.PublicKey
	id       string
	delay    time.Duration
	badProbe bool
	srv      *httptest.Server
}

func newTestGW(t *testing.T, seedByte byte, delay time.Duration) *testGW {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = seedByte
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	g := &testGW{priv: priv, pub: pub, id: hex.EncodeToString(sum[:])[:40], delay: delay}
	g.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/probe" {
			http.NotFound(w, r)
			return
		}
		time.Sleep(g.delay)
		nonce := r.URL.Query().Get("nonce")
		key := g.priv
		if g.badProbe {
			key = ed25519.NewKeyFromSeed(make([]byte, 32)) // answers with someone else's key
		}
		sig := ed25519.Sign(key, []byte(fmt.Sprintf("%s%s\n%d\n%s", adProbePrefix, nonce, dNow, g.id)))
		json.NewEncoder(w).Encode(map[string]any{"gateway_id": g.id, "nonce": nonce, "ts": dNow, "sig": base64.StdEncoding.EncodeToString(sig)})
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *testGW) advert(t *testing.T, mod func(m map[string]any)) string {
	m := map[string]any{
		"v": int64(1), "gateway_id": g.id, "public_key": base64.StdEncoding.EncodeToString(g.pub),
		"endpoints":       map[string]any{"api": g.srv.URL + "/", "attach": g.srv.URL + "/", "probe": g.srv.URL + "/v1/probe"},
		"node_gateway_id": "gw-1", "node_public_key": strings.Repeat("11", 32),
		"seq": int64(1), "issued_at": dNow - 100, "expires_at": dNow + 3000, "enrollment": "approval", "offers_public": false, "hub_url": "", "hub_public_key": "",
		"summary":   map[string]any{"models": []any{"m"}, "nodes": map[string]any{"private": int64(0), "trusted": int64(1), "public": int64(0)}, "region": "eu"},
		"terms_url": "", "contact": "",
	}
	if mod != nil {
		mod(m)
	}
	body, err := canonJSON(m)
	if err != nil {
		t.Fatal(err)
	}
	m["sig"] = base64.StdEncoding.EncodeToString(ed25519.Sign(g.priv, []byte(adSigPrefix+body)))
	out, _ := canonJSON(m)
	return out
}

func dirServer(t *testing.T, adverts ...string) *httptest.Server {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"adverts": adverts})
	}))
	t.Cleanup(s.Close)
	return s
}

func trustClient(srvs ...*httptest.Server) *http.Client {
	pool := x509.NewCertPool()
	for _, s := range srvs {
		pool.AddCert(s.Certificate())
	}
	return discoveryClient(true, &tls.Config{RootCAs: pool})
}

func discCfg(dir string) Config {
	c := Defaults()
	c.Discovery, c.DiscoveryDirectories = "suggest", []string{dir}
	return c
}

func TestAdvertMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Advert string `json:"advert"`
		Probe  struct {
			GatewayID string `json:"gateway_id"`
			Nonce     string `json:"nonce"`
			TS        int64  `json:"ts"`
			Sig       string `json:"sig"`
		} `json:"probe"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	a, code := verifyAdvert(v.Advert, dNow, false)
	if a == nil {
		t.Fatalf("vector refused: %s", code)
	}
	pr, _ := json.Marshal(v.Probe)
	if !verifyProbeReply(pr, v.Probe.Nonce, a, dNow) {
		t.Fatal("vector probe refused")
	}
}

func TestVerifyAdvertHostile(t *testing.T) {
	g := newTestGW(t, 1, 0)
	other := newTestGW(t, 2, 0)
	if a, code := verifyAdvert(g.advert(t, nil), dNow, true); a == nil {
		t.Fatalf("good advert refused: %s", code)
	}
	// Without allowPrivate the test server's loopback endpoints are refused.
	if _, code := verifyAdvert(g.advert(t, nil), dNow, false); code != "bad_endpoint" {
		t.Fatalf("loopback endpoint: %s", code)
	}
	tamper := strings.Replace(g.advert(t, nil), `"offers_public":false`, `"offers_public":true`, 1)
	cases := map[string]struct{ text, want string }{
		"tampered":      {tamper, "bad_signature"},
		"wrong id":      {g.advert(t, func(m map[string]any) { m["gateway_id"] = other.id }), "bad_id"},
		"other key":     {g.advert(t, func(m map[string]any) { m["public_key"] = base64.StdEncoding.EncodeToString(other.pub) }), "bad_id"},
		"bad node key":  {g.advert(t, func(m map[string]any) { m["node_public_key"] = "xyz" }), "bad_shape"},
		"bad node id":   {g.advert(t, func(m map[string]any) { m["node_gateway_id"] = "a b" }), "bad_shape"},
		"hub url alone": {g.advert(t, func(m map[string]any) { m["hub_url"] = "https://gw.example.org:8443/" }), "bad_shape"},
		"hub key alone": {g.advert(t, func(m map[string]any) { m["hub_public_key"] = strings.Repeat("22", 32) }), "bad_shape"},
		"hub bad key":   {g.advert(t, func(m map[string]any) { m["hub_url"] = "https://gw.example.org/"; m["hub_public_key"] = "zz" }), "bad_shape"},
		"hub http url": {g.advert(t, func(m map[string]any) {
			m["hub_url"] = "http://gw.example.org/"
			m["hub_public_key"] = strings.Repeat("22", 32)
		}), "bad_shape"},
		"unknown field": {g.advert(t, func(m map[string]any) { m["extra"] = int64(1) }), "bad_shape"},
		"expired":       {g.advert(t, func(m map[string]any) { m["expires_at"] = dNow - 1 }), "expired"},
		"future":        {g.advert(t, func(m map[string]any) { m["issued_at"] = dNow + 5000; m["expires_at"] = dNow + 6000 }), "bad_time"},
		"too long":      {g.advert(t, func(m map[string]any) { m["expires_at"] = dNow - 100 + 86401 }), "bad_time"},
		"bad enrolment": {g.advert(t, func(m map[string]any) { m["enrollment"] = "anyone" }), "bad_enrollment"},
		"duplicate key": {strings.Replace(g.advert(t, nil), `"v":1`, `"v":1,"v":1`, 1), "bad_json"},
		"float":         {strings.Replace(g.advert(t, nil), `"seq":1`, `"seq":1.5`, 1), "bad_json"},
		"garbage":       {"nope", "bad_json"},
		"huge":          {strings.Repeat("a", 5000), "too_large"},
	}
	for name, c := range cases {
		_, code := verifyAdvert(c.text, dNow, true)
		if code != c.want {
			t.Errorf("%s: got %q want %q", name, code, c.want)
		}
	}
	for _, u := range []string{"https://localhost/", "https://10.0.0.1/", "https://169.254.169.254/", "https://[::1]/", "https://u:p@a.example/", "http://a.example/", "https://2130706433/"} {
		if _, ok := validAdURL(u, false); ok {
			t.Errorf("%s accepted", u)
		}
	}
}

func TestDiscoverRanksByMeasuredLatencyAndFilters(t *testing.T) {
	slow := newTestGW(t, 1, 40*time.Millisecond)
	fast := newTestGW(t, 2, 0)
	closed := newTestGW(t, 3, 0)
	denied := newTestGW(t, 4, 0)
	bad := newTestGW(t, 5, 0)
	bad.badProbe = true
	us := newTestGW(t, 6, 0)
	noTerms := newTestGW(t, 7, 0)
	dir := dirServer(t,
		slow.advert(t, nil), fast.advert(t, func(m map[string]any) { m["terms_url"] = "https://terms.example.org/t" }),
		closed.advert(t, func(m map[string]any) { m["enrollment"] = "closed" }), denied.advert(t, nil), bad.advert(t, nil),
		us.advert(t, func(m map[string]any) { m["summary"].(map[string]any)["region"] = "us" }), noTerms.advert(t, nil), "junk",
		fast.advert(t, func(m map[string]any) { m["seq"] = int64(0); m["terms_url"] = "" }), // older seq of the same gateway is ignored
	)
	servers := []*httptest.Server{dir, slow.srv, fast.srv, closed.srv, denied.srv, bad.srv, us.srv, noTerms.srv}
	cfg := discCfg(dir.URL)
	cfg.DiscoveryDenylist = []string{denied.id}
	cfg.DiscoveryRegions = []string{"eu"}
	cfg.DiscoveryProbes = 3
	list, rej := Discover(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(servers...), true)
	ids := []string{}
	for _, e := range list {
		ids = append(ids, e.GatewayID)
	}
	// fast and noTerms both answer at once (either may rank first); the slow one is last.
	if len(list) != 3 || list[len(list)-1].GatewayID != slow.id || (list[0].GatewayID != fast.id && list[1].GatewayID != fast.id) {
		t.Fatalf("ranking %v (rejected %v)", ids, rej)
	}
	for _, e := range list {
		if e.GatewayID == fast.id && e.TermsURL == "" {
			t.Error("the higher-seq record must win")
		}
	}
	for id, want := range map[string]string{denied.id: "denylisted", closed.id: "enrollment closed (no token)", bad.id: "probe failed", us.id: "region not allowed"} {
		if rej[id] != want {
			t.Errorf("%s: %q want %q", id[:6], rej[id], want)
		}
	}
	// Requiring terms leaves only the gateway that published them.
	cfg.DiscoveryRequireTerms = true
	list, _ = Discover(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(servers...), true)
	if len(list) != 1 || list[0].GatewayID != fast.id {
		t.Fatalf("terms filter: %+v", list)
	}
}

// TestDiscoverWantSandbox (ADR-037 P4): with discovery_want_sandbox only gateways whose signed advert carries
// offers.sandbox true stay in the list; the others are named in the rejected list.
func TestDiscoverWantSandbox(t *testing.T) {
	with := newTestGW(t, 1, 0)
	without := newTestGW(t, 2, 0)
	falseOffer := newTestGW(t, 3, 0)
	dir := dirServer(t,
		with.advert(t, func(m map[string]any) { m["offers"] = map[string]any{"sandbox": true} }),
		without.advert(t, nil),
		falseOffer.advert(t, func(m map[string]any) { m["offers"] = map[string]any{"sandbox": false} }))
	servers := []*httptest.Server{dir, with.srv, without.srv, falseOffer.srv}
	cfg := discCfg(dir.URL)
	now := func() time.Time { return time.Unix(dNow, 0) }
	if list, _ := Discover(context.Background(), cfg, now, trustClient(servers...), true); len(list) != 3 {
		t.Fatalf("without the filter all three stay: %+v", list)
	}
	cfg.DiscoveryWantSandbox = true
	list, rej := Discover(context.Background(), cfg, now, trustClient(servers...), true)
	if len(list) != 1 || list[0].GatewayID != with.id || !list[0].OffersSandbox {
		t.Fatalf("want only the sandbox gateway: %+v (rejected %v)", list, rej)
	}
	for _, id := range []string{without.id, falseOffer.id} {
		if rej[id] != "no sandbox offered" {
			t.Errorf("%s: %q", id[:6], rej[id])
		}
	}
}

func TestDiscoverRefusesPrivateAddressesAndRedirects(t *testing.T) {
	g := newTestGW(t, 1, 0)
	dir := dirServer(t, g.advert(t, nil))
	// Production client (allowPrivate=false): the dialer refuses the loopback address after resolution.
	list, rej := Discover(context.Background(), discCfg(dir.URL), func() time.Time { return time.Unix(dNow, 0) }, nil, false)
	if len(list) != 0 || rej[dir.URL] == "" {
		t.Fatalf("loopback directory must be refused: %v %v", list, rej)
	}
	var hits atomic.Int32
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer target.Close()
	redir := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer redir.Close()
	list, rej = Discover(context.Background(), discCfg(redir.URL), func() time.Time { return time.Unix(dNow, 0) }, trustClient(redir, target), true)
	if len(list) != 0 || hits.Load() != 0 || rej[redir.URL] == "" {
		t.Fatalf("redirect followed: hits=%d %v", hits.Load(), rej)
	}
}

func TestDiscoverOffDoesNothing(t *testing.T) {
	cfg := Defaults()
	list, rej := Discover(context.Background(), cfg, time.Now, nil, false)
	if list != nil || rej["discovery"] != "off" {
		t.Fatalf("%v %v", list, rej)
	}
}

func TestDiscoveryConfigValidation(t *testing.T) {
	good := discCfg("https://dir.example.org")
	if err := validateDiscoveryConfig(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(c *Config){
		"yes":          func(c *Config) { c.Discovery = "yes" },
		"no directory": func(c *Config) { c.DiscoveryDirectories = nil },
		"http":         func(c *Config) { c.DiscoveryDirectories = []string{"http://dir.example.org"} },
		"loopback":     func(c *Config) { c.DiscoveryDirectories = []string{"https://127.0.0.1"} },
		"too many": func(c *Config) {
			c.DiscoveryDirectories = strings.Split(strings.Repeat("https://d.example.org,", 9), ",")[:9]
		},
		"probes zero":   func(c *Config) { c.DiscoveryProbes = 0 },
		"probes 11":     func(c *Config) { c.DiscoveryProbes = 11 },
		"newline entry": func(c *Config) { c.DiscoveryDenylist = []string{"a\nb"} },
		"want sandbox while off": func(c *Config) {
			c.Discovery, c.DiscoveryWantSandbox = "off", true
		},
	}
	for name, mod := range bad {
		c := good
		mod(&c)
		if validateDiscoveryConfig(c) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	off := Defaults()
	off.DiscoveryDirectories = []string{"garbage"}
	if validateDiscoveryConfig(off) != nil {
		t.Error("off must not check the rest")
	}
	// Through the file parser, with the required keys present.
	base := `{"node_name":"n","gateway_url":"https://gw.example.org","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("ab", 32) + `"`
	if _, err := ParseConfig([]byte(base + `,"discovery":"suggest","discovery_directories":["https://d.example.org"],"serve_public_network":true}`)); err != nil {
		t.Fatal(err)
	}
	c, err := ParseConfig([]byte(base + `}`))
	if err != nil || c.ServePublicNetwork || c.Discovery != "off" {
		t.Fatalf("defaults must be off: %+v %v", c, err)
	}
	// auto picks the gateway itself: a fixed gateway, key or token beside it is refused; without them it parses.
	if _, err := ParseConfig([]byte(base + `,"discovery":"auto","discovery_directories":["https://d.example.org"]}`)); err == nil {
		t.Error("auto with a fixed gateway accepted")
	}
	auto := `{"node_name":"n","discovery":"auto","discovery_directories":["https://d.example.org"]`
	if c, err := ParseConfig([]byte(auto + `}`)); err != nil || c.Discovery != "auto" {
		t.Fatalf("auto config: %+v %v", c, err)
	}
	if _, err := ParseConfig([]byte(auto + `,"enroll_token_file":"/x"}`)); err == nil {
		t.Error("auto with a token file accepted")
	}
	if _, err := ParseConfig([]byte(`{"node_name":"n","discovery":"auto"}`)); err == nil {
		t.Error("auto without directories accepted")
	}
}

// Auto mode joins only open gateways, the fastest one, with the identity from its verified advert.
func TestResolveAutoPicksFastestOpenGateway(t *testing.T) {
	open := func(g *testGW, id string) string {
		return g.advert(t, func(m map[string]any) {
			m["enrollment"] = "open"
			m["node_gateway_id"] = id
			m["node_public_key"] = strings.Repeat("ab", 32)
		})
	}
	slow, fast, appr := newTestGW(t, 1, 60*time.Millisecond), newTestGW(t, 2, 0), newTestGW(t, 3, 0)
	dir := dirServer(t, open(slow, "slow-gw"), open(fast, "fast-gw"), appr.advert(t, nil)) // appr: enrollment "approval"
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.DiscoveryProbes = "auto", 2
	got, pick, err := ResolveAuto(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(dir, slow.srv, fast.srv, appr.srv), true)
	if err != nil {
		t.Fatal(err)
	}
	if pick.GatewayID != fast.id || got.GatewayID != "fast-gw" || got.GatewayPublicKeyHex != strings.Repeat("ab", 32) || got.GatewayURL != fast.srv.URL || got.EnrollTokenFile != "" {
		t.Fatalf("wrong choice: %+v / %+v", got, pick)
	}
	// Nothing qualifies: an approval-only gateway is not joined (a node has no token for it).
	only := dirServer(t, appr.advert(t, nil))
	cfg.DiscoveryDirectories = []string{only.URL}
	if _, _, err := ResolveAuto(context.Background(), cfg, func() time.Time { return time.Unix(dNow, 0) }, trustClient(only, appr.srv), true); err == nil {
		t.Fatal("joined a gateway that is not open")
	}
	// Not in auto mode: refused.
	cfg.Discovery = "suggest"
	if _, _, err := ResolveAuto(context.Background(), cfg, time.Now, nil, false); err == nil {
		t.Fatal("resolved outside auto mode")
	}
}

func TestSelectGatewayHysteresis(t *testing.T) {
	mk := func(id string, ms float64) DiscoveryEntry { return DiscoveryEntry{GatewayID: id, MedianMS: ms} }
	if _, ok := selectGateway("", nil); ok {
		t.Fatal("empty list must select nothing")
	}
	if e, _ := selectGateway("", []DiscoveryEntry{mk("a", 50), mk("b", 80)}); e.GatewayID != "a" {
		t.Fatalf("no current: %v", e)
	}
	cases := []struct {
		name, cur string
		list      []DiscoveryEntry
		want      string
	}{
		{"keep when close", "b", []DiscoveryEntry{mk("a", 45), mk("b", 50)}, "b"},
		{"keep when gain under 20 ms", "b", []DiscoveryEntry{mk("a", 10), mk("b", 25)}, "b"},
		{"keep when gain under 25 percent", "b", []DiscoveryEntry{mk("a", 300), mk("b", 360)}, "b"},
		{"switch when clearly better", "b", []DiscoveryEntry{mk("a", 40), mk("b", 120)}, "a"},
		{"switch when current is gone", "z", []DiscoveryEntry{mk("a", 90), mk("b", 95)}, "a"},
		{"keep the best itself", "a", []DiscoveryEntry{mk("a", 10), mk("b", 500)}, "a"},
	}
	for _, c := range cases {
		if e, _ := selectGateway(c.cur, c.list); e.GatewayID != c.want {
			t.Errorf("%s: got %s want %s", c.name, e.GatewayID, c.want)
		}
	}
}

func TestReselectAutoSwitchesOnlyWhenWorthIt(t *testing.T) {
	// Not t.Context(): that needs Go 1.24, and this module declares go 1.22 (go vet's stdversion check refuses it).
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	open := func(g *testGW, id string) string {
		return g.advert(t, func(m map[string]any) {
			m["enrollment"] = "open"
			m["node_gateway_id"] = id
			m["node_public_key"] = strings.Repeat("ab", 32)
		})
	}
	// 300 ms, not less: on a loaded Windows PC (local-ci, 2026-12-02) a 0-delay probe's median can pass a small delay,
	// so the "gone" round below picked the slow gateway. A wide gap keeps the ranking independent of scheduler jitter.
	slow, fast := newTestGW(t, 1, 300*time.Millisecond), newTestGW(t, 2, 0)
	dir := dirServer(t, open(slow, "slow-gw"), open(fast, "fast-gw"))
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.DiscoveryProbes = "auto", 2
	now := func() time.Time { return time.Unix(dNow, 0) }
	cl := trustClient(dir, slow.srv, fast.srv)
	defaultHistory = NewGatewayHistory()
	// Round 1: the fast gateway answered once only, so the node stays on the slow one.
	if _, pick, changed, err := ReselectAuto(ctx, cfg, slow.id, now, cl, true); err != nil || changed || pick.GatewayID != slow.id {
		t.Fatalf("one good round must not move the node: %v %v %+v", err, changed, pick)
	}
	// Round 2: answered twice in a row, so the clearly faster one wins.
	got, pick, changed, err := ReselectAuto(ctx, cfg, slow.id, now, cl, true)
	if err != nil || !changed || pick.GatewayID != fast.id || got.GatewayID != "fast-gw" {
		t.Fatalf("expected a switch to the fast gateway: %v %v %+v", err, changed, pick)
	}
	// On the best gateway nothing changes and the config is returned untouched.
	got, pick, changed, err = ReselectAuto(ctx, cfg, fast.id, now, cl, true)
	if err != nil || changed || pick.GatewayID != fast.id || got.GatewayID != "" {
		t.Fatalf("expected to stay: %v %v %+v", err, changed, got)
	}
	// The current gateway left the list: switch to whatever is best.
	if _, pick, changed, err = ReselectAuto(ctx, cfg, "gone", now, cl, true); err != nil || !changed || pick.GatewayID != fast.id {
		t.Fatalf("expected a switch when the current gateway is gone: %v %v %+v", err, changed, pick)
	}
	// Directory down: an error, so the caller keeps its gateway.
	cfg.DiscoveryDirectories = []string{"https://127.0.0.1:1"}
	if _, _, changed, err = ReselectAuto(ctx, cfg, fast.id, now, cl, true); err == nil || changed {
		t.Fatal("a failed discovery must not switch")
	}
}

// A gateway that failed a probe in the last 4 rounds is not switched to; a proven gateway beats a faster newcomer when the
// current one is gone; on first start the fastest open gateway is chosen as before; the store is bounded.
func TestSwitchCandidatesUseHistory(t *testing.T) {
	e := func(id string, ms float64) DiscoveryEntry {
		return DiscoveryEntry{GatewayID: id, MedianMS: ms, Enrollment: "open"}
	}
	h := NewGatewayHistory()
	up := []DiscoveryEntry{e("flaky", 5), e("steady", 100)}
	rounds := []struct {
		open []DiscoveryEntry
		rej  map[string]string
	}{{up, nil}, {up[1:], map[string]string{"flaky": "probe failed"}}, {up, nil}, {up, nil}, {up, nil}}
	for i, r := range rounds {
		h.record(r.open, r.rej)
		if p, _ := selectGateway("steady", switchCandidates("steady", r.open, h)); p.GatewayID != "steady" {
			t.Fatalf("round %d: moved to %s while its failure is recent (%q)", i, p.GatewayID, h.out["flaky"])
		}
	}
	h.record(up, nil)
	if h.out["flaky"] != "1111" {
		t.Fatalf("history %q", h.out["flaky"])
	}
	if p, _ := selectGateway("steady", switchCandidates("steady", up, h)); p.GatewayID != "flaky" {
		t.Fatal("after 4 clean rounds the faster gateway should win")
	}
	h2 := NewGatewayHistory()
	h2.record([]DiscoveryEntry{e("steady", 100)}, nil)
	h2.record([]DiscoveryEntry{e("new", 5), e("steady", 100)}, nil)
	if p, _ := selectGateway("gone", switchCandidates("gone", []DiscoveryEntry{e("new", 5), e("steady", 100)}, h2)); p.GatewayID != "steady" {
		t.Fatal("a proven gateway should beat an unproven newcomer when the current one is gone")
	}
	if p, _ := selectGateway("", switchCandidates("", []DiscoveryEntry{e("new", 5), e("other", 50)}, NewGatewayHistory())); p.GatewayID != "new" {
		t.Fatal("first start picks the fastest open gateway")
	}
	h3 := NewGatewayHistory()
	for i := 0; i < historyMaxGateways+10; i++ {
		h3.record([]DiscoveryEntry{e(fmt.Sprintf("g%d", i), 1)}, nil)
	}
	if len(h3.out) != historyMaxGateways || len(h3.order) != historyMaxGateways || h3.out["g0"] != "" {
		t.Fatalf("history not bounded: %d", len(h3.out))
	}
}

// TestAdvertReachVectors: ADR-026 (2026-11-16). The relayed advert verifies with its relays and rendezvous, and
// every refusal case of the shared vectors fails with the same code as in the TypeScript reference.
func TestAdvertReachVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Reach   string                               `json:"advert_reach"`
		Refused []struct{ Name, Error, Text string } `json:"advert_reach_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	a, code := verifyAdvert(v.Reach, v.Now, false)
	if a == nil {
		t.Fatalf("reach vector refused: %s", code)
	}
	if len(a.Relays) != 1 || a.Relays[0] != "https://relay.example.org/" || len(a.Rendezvous) != 1 ||
		!strings.HasSuffix(a.Attach, ".reach.p2p-ai.invalid:8090/") {
		t.Fatalf("reach fields: %+v", a)
	}
	if len(v.Refused) != 11 {
		t.Fatalf("%d refusal cases", len(v.Refused))
	}
	for _, c := range v.Refused {
		if _, code := verifyAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
}

// ADR-028 client side (2026-11-17): the listed-for-users vector verifies with its client_access fields; every refused
// client_access case fails with the reference code.
func TestClientAccessMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Plain   string                               `json:"advert"`
		Client  string                               `json:"advert_client"`
		Refused []struct{ Name, Error, Text string } `json:"advert_client_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	a, code := verifyAdvert(v.Client, v.Now, false)
	if a == nil || a.ClientAccess == nil {
		t.Fatalf("client vector refused: %s", code)
	}
	c := a.ClientAccess
	if c.Mode != "signup" || c.SignupURL != "https://gw.example.org/signup" || len(c.Features) != 2 || !c.LogsPrompts || c.RetentionDays != 30 {
		t.Fatalf("client fields: %+v", c)
	}
	if len(v.Refused) != 14 {
		t.Fatalf("want 14 refused cases, got %d", len(v.Refused))
	}
	for _, r := range v.Refused {
		if _, code := verifyAdvert(r.Text, v.Now, false); code != r.Error {
			t.Errorf("%s: got %q, want %q", r.Name, code, r.Error)
		}
	}
	if p, _ := verifyAdvert(v.Plain, v.Now, false); p == nil || p.ClientAccess != nil {
		t.Fatal("plain advert should verify without client_access")
	}
}

// ADR-037 P3c (2026-12-01): the own-sandbox vector verifies with offers.sandbox; every refused offers case fails with
// the reference code; a plain advert offers no sandbox.
func TestOffersMatchSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Plain   string                               `json:"advert"`
		Offers  string                               `json:"advert_offers"`
		Refused []struct{ Name, Error, Text string } `json:"advert_offers_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if a, code := verifyAdvert(v.Offers, v.Now, false); a == nil || !a.OffersSandbox {
		t.Fatalf("offers vector refused or without the sandbox offer: %s", code)
	}
	if len(v.Refused) != 5 {
		t.Fatalf("want 5 refused cases, got %d", len(v.Refused))
	}
	for _, r := range v.Refused {
		if _, code := verifyAdvert(r.Text, v.Now, false); code != r.Error {
			t.Errorf("%s: got %q, want %q", r.Name, code, r.Error)
		}
	}
	if p, _ := verifyAdvert(v.Plain, v.Now, false); p == nil || p.OffersSandbox {
		t.Fatal("plain advert should verify without a sandbox offer")
	}
}

// ADR-037 P4 (2026-12-01): the pinned vector verifies with its tls_pin_sha256; every malformed pin fails with the
// reference code; a plain advert has no pin.
func TestTLSPinMatchSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Plain   string                               `json:"advert"`
		Pinned  string                               `json:"advert_tls_pin"`
		Refused []struct{ Name, Error, Text string } `json:"advert_tls_pin_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if a, code := verifyAdvert(v.Pinned, v.Now, false); a == nil || a.TLSPin != strings.Repeat("ab", 32) || !a.OffersSandbox {
		t.Fatalf("pinned vector refused or without its pin: %s", code)
	}
	if len(v.Refused) != 6 {
		t.Fatalf("want 6 refused cases, got %d", len(v.Refused))
	}
	for _, r := range v.Refused {
		if _, code := verifyAdvert(r.Text, v.Now, false); code != r.Error {
			t.Errorf("%s: got %q, want %q", r.Name, code, r.Error)
		}
	}
	if p, _ := verifyAdvert(v.Plain, v.Now, false); p == nil || p.TLSPin != "" {
		t.Fatal("plain advert should verify without a pin")
	}
}

// ADR-037 P4 (2026-12-01): pin-only trust. A server whose certificate no root trusts is reached only with pin_only and
// the right leaf pin; a wrong pin or a chain check fails; the config rules refuse pin_only without a pin, with ca_file,
// and any operator pin in auto mode.
func TestPinOnlyTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("{}")) }))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	pin := hex.EncodeToString(sum[:])
	get := func(tc TLSConfig) error {
		c, err := NewClient(srv.URL, tc, 5*time.Second)
		if err != nil {
			return err
		}
		resp, err := c.hc.Get(srv.URL + "/")
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	if err := get(TLSConfig{PinSHA256: pin, PinOnly: true}); err != nil {
		t.Fatalf("pin-only with the right pin: %v", err)
	}
	if err := get(TLSConfig{PinSHA256: strings.Repeat("ab", 32), PinOnly: true}); err == nil {
		t.Fatal("pin-only accepted a wrong pin")
	}
	if err := get(TLSConfig{PinSHA256: pin}); err == nil {
		t.Fatal("a pin without pin_only skipped the chain check")
	}
	for name, tc := range map[string]TLSConfig{
		"no pin":       {PinOnly: true},
		"with ca_file": {PinOnly: true, PinSHA256: pin, CAFile: "ca.pem"},
	} {
		if err := validateTLSConfig("https://gw.example.org", tc); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	base := `{"node_name":"n","discovery":"auto","discovery_directories":["https://dir.example.org"],"ollama_url":"http://127.0.0.1:11434",`
	for _, tls := range []string{`"tls":{"pin_sha256":"` + pin + `"}}`, `"tls":{"pin_only":true}}`} {
		if _, err := ParseConfig([]byte(base + tls)); err == nil || !strings.Contains(err.Error(), "pin") {
			t.Errorf("auto mode with an operator pin %s: %v", tls, err)
		}
	}
}

// ADR-037 P4: auto mode joins a pinned gateway by its advertised pin (pin-only), the probe checks the same pin, and an
// advert whose pin does not match the served certificate fails its probe.
func TestResolveAutoUsesAdvertPin(t *testing.T) {
	gw := newTestGW(t, 4, 0)
	sum := sha256.Sum256(gw.srv.Certificate().Raw)
	pin := hex.EncodeToString(sum[:])
	mk := func(p string) string {
		return gw.advert(t, func(m map[string]any) {
			m["enrollment"], m["node_gateway_id"], m["node_public_key"] = "open", "pinned-gw", strings.Repeat("ab", 32)
			m["tls_pin_sha256"] = p
		})
	}
	now := func() time.Time { return time.Unix(dNow, 0) }
	dir := dirServer(t, mk(pin))
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.DiscoveryProbes = "auto", 2
	got, pick, err := ResolveAuto(context.Background(), cfg, now, trustClient(dir), true)
	if err != nil {
		t.Fatal(err)
	}
	if pick.TLSPin != pin || got.TLS.PinSHA256 != pin || !got.TLS.PinOnly || got.GatewayID != "pinned-gw" {
		t.Fatalf("pin not applied: %+v / %+v", got.TLS, pick)
	}
	if err := validateTLSConfig(got.GatewayURL, got.TLS); err != nil {
		t.Fatalf("resolved TLS settings invalid: %v", err)
	}
	// SECURITY: a pin that does not match the served leaf fails the probe, although the chain is trusted (CWE-295).
	wrong := dirServer(t, mk(strings.Repeat("cd", 32)))
	cfg.DiscoveryDirectories = []string{wrong.URL}
	list, rejected := Discover(context.Background(), cfg, now, trustClient(wrong), true)
	if len(list) != 0 || rejected[gw.id] != "probe failed" {
		t.Fatalf("mismatched pin not refused: %v %v", list, rejected)
	}
	// A later pick without a pin clears the earlier pin (no carry-over).
	plain := newTestGW(t, 5, 0)
	pdir := dirServer(t, plain.advert(t, func(m map[string]any) {
		m["enrollment"], m["node_gateway_id"], m["node_public_key"] = "open", "plain-gw", strings.Repeat("cd", 32)
	}))
	got.DiscoveryDirectories = []string{pdir.URL}
	again, _, changed, err := ReselectAutoWith(context.Background(), got, "", now, trustClient(pdir), true, NewGatewayHistory())
	if err != nil || !changed || again.TLS.PinSHA256 != "" || again.TLS.PinOnly {
		t.Fatalf("pin carried over: %+v changed=%v err=%v", again.TLS, changed, err)
	}
}

// ADR-037 P4: --join-pick prints exactly seven key=value lines from the verified pick, and refuses a value that is
// not in its exact format (a line break or shell text cannot reach the setup's parser, CWE-93).
func TestJoinPickLines(t *testing.T) {
	cfg := Defaults()
	cfg.GatewayURL, cfg.GatewayID, cfg.GatewayPublicKeyHex = "https://gw.example.org:8443", "gw-1", strings.Repeat("ab", 32)
	pick := DiscoveryEntry{GatewayID: strings.Repeat("0f", 20), TLSPin: strings.Repeat("cd", 32), MedianMS: 41.6,
		Relays: []string{"https://relay-a.example.org/", "https://relay-b.example.org:8443"}}
	got, err := JoinPickLines(cfg, pick)
	want := "attach=https://gw.example.org:8443\ngateway_id=gw-1\npublic_key=" + strings.Repeat("ab", 32) + "\ntls_pin=" + strings.Repeat("cd", 32) +
		"\nrelays=https://relay-a.example.org,https://relay-b.example.org:8443\nrendezvous=\nadvert_id=" + strings.Repeat("0f", 20) + "\nmedian_ms=42\n"
	if err != nil || got != want {
		t.Fatalf("lines:\n%s\nwant:\n%s\n(%v)", got, want, err)
	}
	bad := []func(c *Config, p *DiscoveryEntry){
		func(c *Config, _ *DiscoveryEntry) { c.GatewayURL = "https://gw.example.org\nx=1" },
		func(c *Config, _ *DiscoveryEntry) { c.GatewayURL = "https://gw.example.org/$(id)" },
		func(c *Config, _ *DiscoveryEntry) { c.GatewayURL = "http://gw.example.org" },
		func(c *Config, _ *DiscoveryEntry) { c.GatewayID = "gw 1" },
		func(_ *Config, p *DiscoveryEntry) { p.TLSPin = "AB" },
		func(_ *Config, p *DiscoveryEntry) { p.GatewayID = "x" },
		func(_ *Config, p *DiscoveryEntry) { p.Relays = []string{"https://r.example.org/;rm"} },
		func(_ *Config, p *DiscoveryEntry) { p.Rendezvous = []string{"https://h.example.org/\nrelays=x"} },
	}
	for i, mod := range bad {
		c, p := cfg, pick
		p.Relays = append([]string{}, pick.Relays...)
		mod(&c, &p)
		if _, err := JoinPickLines(c, p); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	// Without a pin and relays both lines are present and empty.
	pick.TLSPin, pick.Relays = "", nil
	if got, _ := JoinPickLines(cfg, pick); !strings.Contains(got, "\ntls_pin=\nrelays=\nrendezvous=\n") {
		t.Fatalf("empty values: %s", got)
	}
}

// ADR-037 P4: the gateway in use renewed its certificate (a new pin in its signed advert): re-selection reports a change
// so the node rejoins with the new pin; with the same pin nothing changes.
func TestReselectAutoFollowsANewPin(t *testing.T) {
	gw := newTestGW(t, 6, 0)
	sum := sha256.Sum256(gw.srv.Certificate().Raw)
	pin := hex.EncodeToString(sum[:])
	dir := dirServer(t, gw.advert(t, func(m map[string]any) {
		m["enrollment"], m["node_gateway_id"], m["node_public_key"] = "open", "pinned-gw", strings.Repeat("ab", 32)
		m["tls_pin_sha256"] = pin
	}))
	cfg := discCfg(dir.URL)
	cfg.Discovery, cfg.DiscoveryProbes = "auto", 1
	now := func() time.Time { return time.Unix(dNow, 0) }
	cur := cfg
	cur.TLS.PinSHA256, cur.TLS.PinOnly = pin, true
	if _, _, changed, err := ReselectAutoWith(context.Background(), cur, gw.id, now, trustClient(dir), true, NewGatewayHistory()); err != nil || changed {
		t.Fatalf("same pin must not rejoin: %v %v", changed, err)
	}
	cur.TLS.PinSHA256 = strings.Repeat("ee", 32) // the pin the node joined with before the renewal
	got, _, changed, err := ReselectAutoWith(context.Background(), cur, gw.id, now, trustClient(dir), true, NewGatewayHistory())
	if err != nil || !changed || got.TLS.PinSHA256 != pin {
		t.Fatalf("a new pin must rejoin with it: %v %v %+v", changed, err, got.TLS)
	}
}
