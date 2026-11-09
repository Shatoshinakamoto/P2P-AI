package gateway

// public_offer_test.go -- tests of the discovery-driven hub choice (ADR-021 phase 3d): advert checks,
// latency ranking from our own measurement, filters (self, denylist, no hub, forged, bad probe), the
// random pick among the best few, rebinding after failures and the settings rules.
// INSECURE - DEV ONLY: the test client skips TLS verification for the local test server; production
// code uses offerClient(false, nil), which verifies certificates and refuses private addresses.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const offerNow = 1800000100

type offerGW struct {
	d      *discovery
	advert string
	delay  time.Duration
	badKey bool // probe answers signed by another key
	hubKey string
}

func newOfferGW(t *testing.T, srvURL, name string, seed byte, withHub bool, delay time.Duration) *offerGW {
	sd := make([]byte, 32)
	for i := range sd {
		sd[i] = seed
	}
	priv := ed25519.NewKeyFromSeed(sd)
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	cfg := discCfg()
	cfg.DiscoveryPublicURL, cfg.DiscoveryAttachURL = srvURL+"/"+name, srvURL+"/"+name+"-attach"
	g := &Gateway{Cfg: cfg}
	o := &offerGW{delay: delay}
	if withHub {
		hsd := make([]byte, 32)
		for i := range hsd {
			hsd[i] = seed + 100
		}
		hp := ed25519.NewKeyFromSeed(hsd).Public().(ed25519.PublicKey)
		g.hub = &fedHub{pub: hp}
		g.Cfg.DiscoveryHubURL = srvURL + "/" + name + "-hub"
		g.Cfg.DiscoveryEnrollment = "open"
		o.hubKey = hex.EncodeToString(hp)
	}
	o.d = &discovery{g: g, priv: priv, pub: pub, id: hex.EncodeToString(sum[:])[:40], now: func() time.Time { return time.Unix(offerNow, 0) }}
	text, err := o.d.buildAdvert(5, offerNow, "gw-"+name, strings.Repeat("11", 32), []string{"m"}, map[string]any{"private": 0, "trusted": 0, "public": 1})
	if err != nil {
		t.Fatal(err)
	}
	o.advert = text
	return o
}

func offerEnv(t *testing.T, build func(url string) []*offerGW) ([]*offerGW, *Config, *http.Client) {
	var gws []*offerGW
	var extra []string
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	gws = build(srv.URL)
	mux.HandleFunc("/v1/adverts", func(w http.ResponseWriter, _ *http.Request) {
		var list []string
		for _, g := range gws {
			list = append(list, g.advert)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"adverts": append(list, extra...)})
	})
	var mu sync.Mutex
	for _, gw := range gws {
		gw := gw
		name := strings.TrimPrefix(gw.d.g.Cfg.DiscoveryPublicURL, srv.URL)
		mux.HandleFunc(name+"/v1/probe", func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			time.Sleep(gw.delay)
			mu.Unlock()
			d := gw.d
			if gw.badKey {
				_, other, _ := ed25519.GenerateKey(nil)
				d = &discovery{priv: other, id: gw.d.id, now: gw.d.now}
			}
			p, _ := d.probe(r.URL.Query().Get("nonce"))
			_ = json.NewEncoder(w).Encode(p)
		})
	}
	cfg := DefaultConfig()
	cfg.PublicOfferDirectories, cfg.PublicOfferProbes, cfg.PublicOfferTop = []string{srv.URL}, 2, 2
	return gws, &cfg, offerClient(true, &tls.Config{InsecureSkipVerify: true}) // INSECURE - DEV ONLY
}

func TestRankOfferHubsByMeasuredLatencyAndFilters(t *testing.T) {
	gws, cfg, client := offerEnv(t, func(u string) []*offerGW {
		return []*offerGW{
			newOfferGW(t, u, "slow", 1, true, 40*time.Millisecond),
			newOfferGW(t, u, "fast", 2, true, 0),
			newOfferGW(t, u, "nohub", 3, false, 0),
			newOfferGW(t, u, "denied", 4, true, 0),
			newOfferGW(t, u, "self", 5, true, 0),
			newOfferGW(t, u, "liar", 6, true, 0),
		}
	})
	gws[5].badKey = true
	cfg.PublicOfferDenylist = []string{gws[3].d.id}
	now := func() time.Time { return time.Unix(offerNow, 0) } // adverts and probes are signed at this fixed time
	ranked, rejected := rankOfferHubs(context.Background(), cfg, gws[4].d.id, now, client, true)
	if len(ranked) != 2 || ranked[0].GatewayID != gws[1].d.id || ranked[1].GatewayID != gws[0].d.id {
		t.Fatalf("ranking: %+v rejected %v", ranked, rejected)
	}
	if ranked[0].Key != gws[1].hubKey || !strings.HasPrefix(ranked[0].URL, "https://") || strings.HasSuffix(ranked[0].URL, "/") {
		t.Fatalf("hub address or key wrong: %+v", ranked[0])
	}
	for id, want := range map[string]string{gws[2].d.id: "offers no hub", gws[3].d.id: "self or denylisted", gws[4].d.id: "self or denylisted", gws[5].d.id: "probe failed"} {
		if rejected[id] != want {
			t.Errorf("%s: %q want %q", id[:8], rejected[id], want)
		}
	}
}

func TestPickOfferHubStaysInTheBestFew(t *testing.T) {
	ranked := []offerHub{{GatewayID: "a"}, {GatewayID: "b"}, {GatewayID: "c"}}
	seen := map[string]int{}
	for i := 0; i < 300; i++ {
		h, ok := pickOfferHub(ranked, 2)
		if !ok {
			t.Fatal("no pick")
		}
		seen[h.GatewayID]++
	}
	if seen["c"] != 0 || seen["a"] == 0 || seen["b"] == 0 {
		t.Fatalf("pick spread: %v", seen)
	}
	if _, ok := pickOfferHub(nil, 3); ok {
		t.Fatal("picked from an empty list")
	}
	if h, _ := pickOfferHub(ranked[:1], 5); h.GatewayID != "a" {
		t.Fatalf("top larger than the list: %v", h)
	}
}

func TestVerifyOfferAdvertRejectsTampering(t *testing.T) {
	gw := newOfferGW(t, "https://x.example.org", "g", 9, true, 0)
	if a, code := verifyOfferAdvert(gw.advert, offerNow, true); a == nil || code != "" {
		t.Fatalf("good advert refused: %s", code)
	}
	cases := map[string]string{
		"expired":       "",
		"hub swapped":   strings.Replace(gw.advert, "g-hub", "evil-hub", 1),
		"unknown field": strings.Replace(gw.advert, `"v":1`, `"v":1,"x":1`, 1),
		"duplicate key": strings.Replace(gw.advert, `"v":1`, `"v":1,"v":1`, 1),
		"hub key only":  strings.Replace(gw.advert, `"hub_url":"https://x.example.org/g-hub/"`, `"hub_url":""`, 1),
		"float":         strings.Replace(gw.advert, `"seq":5`, `"seq":5.5`, 1),
		"not json":      "{",
	}
	for name, text := range cases {
		if text == "" {
			if a, code := verifyOfferAdvert(gw.advert, offerNow+86400+1, true); a != nil || code != "expired" {
				t.Errorf("expired: %v %s", a, code)
			}
			continue
		}
		if a, _ := verifyOfferAdvert(text, offerNow, true); a != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Private endpoints are refused unless the test switch is on.
	if a, _ := verifyOfferAdvert(newOfferGW(t, "https://127.0.0.1:1", "g", 9, true, 0).advert, offerNow, false); a != nil {
		t.Error("loopback endpoints accepted")
	}
}

func TestBindHubAndDropAfterFailures(t *testing.T) {
	gws, cfg, client := offerEnv(t, func(u string) []*offerGW {
		return []*offerGW{newOfferGW(t, u, "one", 1, true, 0), newOfferGW(t, u, "two", 2, true, 0)}
	})
	cfg.PublicOfferTop = 1
	cfg.PublicOffer, cfg.FederationOpen = true, true
	g := &Gateway{Cfg: *cfg}
	o := &offerSource{g: g, client: client, now: func() time.Time { return time.Unix(offerNow, 0) }, allowPrivate: true, avoid: map[string]time.Time{}}
	m := &fedMember{g: g, offer: o, state: "starting"}
	if err := m.bindHub(context.Background()); err != nil {
		t.Fatal(err)
	}
	first := m.hubGWID
	if first == "" || m.hubBase() == "" || m.hubVerifier() == nil {
		t.Fatalf("not bound: %q", m.hubBase())
	}
	// Four failures keep the hub; the fifth drops it and the next pick avoids it.
	for i := 0; i < offerMaxFails-1; i++ {
		m.noteFailure("hub_unreachable")
	}
	if m.hubBase() == "" {
		t.Fatal("dropped too early")
	}
	m.noteFailure("hub_unreachable")
	if m.hubBase() != "" || m.hubID != "" || m.session != "" {
		t.Fatal("hub kept after repeated failures")
	}
	if err := m.bindHub(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.hubGWID == first {
		t.Fatal("picked the hub that just failed")
	}
	// A refusal drops at once; with both hubs avoided there is nothing to join.
	m.noteFailure("enrollment_refused")
	if m.hubBase() != "" {
		t.Fatal("refusal did not drop the hub")
	}
	if err := m.bindHub(context.Background()); err == nil || err.Error() != "no_hub_found" {
		t.Fatalf("expected no_hub_found, got %v", err)
	}
	_ = gws
}

func TestPublicOfferConfig(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.Federation, c.FederationOpen, c.PublicOffer = "on", true, true
		c.FederationKeyFile = "/tmp/fk"
		c.PublicOfferDirectories = []string{"https://dir.example.org"}
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("good config refused: %v", c.Validate())
	}
	for name, mut := range map[string]func(*Config){
		"needs open":      func(c *Config) { c.FederationOpen = false },
		"fixed url":       func(c *Config) { c.FederationURL = "https://hub.example.org" },
		"fixed keys":      func(c *Config) { c.FederationHubKeys = []string{strings.Repeat("ab", 32)} },
		"pin":             func(c *Config) { c.FederationTLSPin = strings.Repeat("ab", 32) },
		"no directories":  func(c *Config) { c.PublicOfferDirectories = nil },
		"http directory":  func(c *Config) { c.PublicOfferDirectories = []string{"http://dir.example.org"} },
		"private dir":     func(c *Config) { c.PublicOfferDirectories = []string{"https://127.0.0.1"} },
		"bad denylist id": func(c *Config) { c.PublicOfferDenylist = []string{"xyz"} },
		"probes range":    func(c *Config) { c.PublicOfferProbes = 0 },
		"top range":       func(c *Config) { c.PublicOfferTop = 11 },
		"token file":      func(c *Config) { c.FederationTokenFile = "/tmp/t" },
	} {
		c := base()
		mut(&c)
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
