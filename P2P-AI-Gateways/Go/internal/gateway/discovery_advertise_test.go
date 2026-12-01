package gateway

// discovery_advertise_test.go -- tests of the discovery advertiser (phase 1c): byte-exact match with
// the TypeScript protocol library through the shared vectors, probe signing, hostile settings, the
// publisher against a fake directory (redirects, replies, sequence) and the 404 when discovery is off.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testDiscovery(t *testing.T, g *Gateway) *discovery {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = 7
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(pub)
	d := &discovery{g: g, priv: priv, pub: pub, id: hex.EncodeToString(sum[:])[:40], now: func() time.Time { return time.Unix(1800000100, 0) }, done: make(chan struct{})}
	d.client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return d
}

func discCfg() Config {
	c := DefaultConfig()
	c.AdminKey = adminKey
	c.DiscoveryAdvertise, c.DiscoveryDirectories = "on", []string{"https://dir.example.org"}
	c.DiscoveryKeyFile, c.DiscoveryPublicURL, c.DiscoveryAttachURL = "/k", "https://gw.example.org", "https://gw.example.org:8090"
	c.DiscoveryEnrollment, c.DiscoveryRegion = "approval", "eu"
	c.NodeRequireApproval = true
	c.NodeListen, c.NodeKeyFile = "127.0.0.1:8090", "/nk"
	return c
}

// The Go advertisement and probe must equal the bytes the TypeScript library produced (same seed,
// same fields): canonical JSON and Ed25519 are deterministic.
func TestDiscoveryMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Advert string
		Probe  Map
	}
	if err := json.Unmarshal([]byte(strings.NewReplacer("\"advert\"", "\"Advert\"", "\"probe\"", "\"Probe\"").Replace(string(raw))), &v); err != nil {
		t.Fatal(err)
	}
	cfg := discCfg()
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	got, err := d.buildAdvert(1, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != v.Advert {
		t.Fatalf("advertisement bytes differ from the TypeScript vector:\n go %s\n ts %s", got, v.Advert)
	}
	p, e := d.probe("00112233445566778899aabbccddeeff")
	if e != nil {
		t.Fatal(e)
	}
	if p["sig"] != v.Probe["sig"] || p["gateway_id"] != v.Probe["gateway_id"] {
		t.Fatalf("probe differs from the vector: %v vs %v", p, v.Probe)
	}
}

func TestCanonJSONEscapesLikeJavaScript(t *testing.T) {
	got, err := canonJSON(map[string]any{"b": "<&> \"\\\n\x01é", "a": []string{"x"}, "n": int64(5), "z": nil, "t": true})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"a\":[\"x\"],\"b\":\"<&> \\\"\\\\\\n\\u0001é\",\"n\":5,\"t\":true,\"z\":null}"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if _, err := canonJSON(1.5); err == nil {
		t.Fatal("a float must be refused")
	}
}

func TestDiscoveryConfigValidation(t *testing.T) {
	good := discCfg()
	if err := validDiscoveryConfig(&good); err != nil {
		t.Fatalf("good config refused: %v", err)
	}
	bad := map[string]func(c *Config){
		"loopback public url":  func(c *Config) { c.DiscoveryPublicURL = "https://127.0.0.1" },
		"private attach url":   func(c *Config) { c.DiscoveryAttachURL = "https://10.1.2.3:8090" },
		"localhost":            func(c *Config) { c.DiscoveryPublicURL = "https://localhost" },
		"metadata address":     func(c *Config) { c.DiscoveryPublicURL = "https://169.254.169.254" },
		"ipv6 literal":         func(c *Config) { c.DiscoveryPublicURL = "https://[2001:db8::1]" },
		"decimal ip":           func(c *Config) { c.DiscoveryPublicURL = "https://2130706433" },
		"plain http directory": func(c *Config) { c.DiscoveryDirectories = []string{"http://dir.example.org"} },
		"user info":            func(c *Config) { c.DiscoveryDirectories = []string{"https://u:p@dir.example.org"} },
		"no directory":         func(c *Config) { c.DiscoveryDirectories = nil },
		"too many directories": func(c *Config) {
			c.DiscoveryDirectories = strings.Split(strings.Repeat("https://d.example.org,", 9), ",")[:9]
		},
		"no key file":         func(c *Config) { c.DiscoveryKeyFile = "" },
		"no node port":        func(c *Config) { c.NodeListen = "" },
		"shared key file":     func(c *Config) { c.NodeKeyFile = "/k" },
		"open enrollment":     func(c *Config) { c.DiscoveryEnrollment = "open" },
		"approval without it": func(c *Config) { c.NodeRequireApproval = false },
		"interval too short":  func(c *Config) { c.DiscoveryIntervalSec = 5 },
		"interval over ttl/2": func(c *Config) { c.DiscoveryIntervalSec = 1801 },
		"bad switch":          func(c *Config) { c.DiscoveryAdvertise = "yes" },
		"newline in contact":  func(c *Config) { c.DiscoveryContact = "a\nb" },
		"http terms url":      func(c *Config) { c.DiscoveryTermsURL = "http://x.example.org" },
	}
	for name, mod := range bad {
		c := discCfg()
		mod(&c)
		if err := validDiscoveryConfig(&c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c := discCfg()
	c.DiscoveryAdvertise = "off"
	c.DiscoveryPublicURL = "garbage"
	if err := validDiscoveryConfig(&c); err != nil {
		t.Errorf("off must not check anything: %v", err)
	}
	// The environment parser reads every setting.
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_DISCOVERY_ADVERTISE": "ON", "GATEWAY_DISCOVERY_DIRECTORIES": "https://a.example.org, https://b.example.org",
		"GATEWAY_DISCOVERY_KEY_FILE": "/k", "GATEWAY_DISCOVERY_PUBLIC_URL": "https://gw.example.org", "GATEWAY_DISCOVERY_ATTACH_URL": "https://gw.example.org:8090",
		"GATEWAY_DISCOVERY_INTERVAL_SEC": "120", "GATEWAY_DISCOVERY_REGION": "eu"}
	pc, err := parseEnv(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if pc.DiscoveryAdvertise != "on" || len(pc.DiscoveryDirectories) != 2 || pc.DiscoveryIntervalSec != 120 || pc.DiscoveryEnrollment != "closed" {
		t.Fatalf("parsed: %+v", pc)
	}
}

func TestProbeRouteOffAndOn(t *testing.T) {
	off := setup(t, nil)
	if r := off.call("GET", "/v1/probe?nonce="+strings.Repeat("a", 32), "", nil); r.status != 404 {
		t.Fatalf("off: %d", r.status)
	}
	if r := off.call("GET", "/v1/admin/discovery", adminKey, nil); r.status != 404 {
		t.Fatalf("admin off: %d", r.status)
	}
	dir := t.TempDir()
	on := setup(t, func(c *Config) {
		c.DiscoveryAdvertise, c.DiscoveryKeyFile = "on", filepath.Join(dir, "disc-key")
		c.DiscoveryDirectories = []string{"https://dir.example.org"}
		c.DiscoveryPublicURL, c.DiscoveryAttachURL = "https://gw.example.org", "https://gw.example.org:8090"
		c.DiscoveryEnrollment, c.DiscoveryIntervalSec = "closed", 600
		c.NodeListen, c.NodeKeyFile = "127.0.0.1:0", filepath.Join(dir, "node-key")
	})
	if err := on.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	d := on.gw.disc
	nonce := strings.Repeat("ab", 16)
	r := on.call("GET", "/v1/probe?nonce="+nonce, "", nil)
	if r.status != 200 {
		t.Fatalf("on: %d %s", r.status, r.text)
	}
	sig, _ := base64.StdEncoding.DecodeString(r.json["sig"].(string))
	msg := fmt.Sprintf("%s%s\n%d\n%s", discoveryProbePrefix, nonce, int64(r.json["ts"].(float64)), d.id)
	if r.json["gateway_id"] != d.id || !ed25519.Verify(d.pub, []byte(msg), sig) {
		t.Fatal("probe signature does not verify")
	}
	for _, n := range []string{"", "zz", strings.Repeat("A", 32), strings.Repeat("a", 31), strings.Repeat("a", 33), "../" + strings.Repeat("a", 29)} {
		if r := on.call("GET", "/v1/probe?nonce="+n, "", nil); r.status != 400 {
			t.Errorf("nonce %q: %d", n, r.status)
		}
	}
	if st, _ := os.Stat(filepath.Join(dir, "disc-key")); st == nil || (os.Getenv("OS") != "Windows_NT" && st.Mode().Perm() != 0o600) {
		t.Errorf("key file mode: %v", st)
	}
	if r := on.call("GET", "/v1/admin/discovery", "", nil); r.status != 401 && r.status != 403 {
		t.Errorf("admin view without key: %d", r.status)
	}
	if r := on.call("GET", "/v1/admin/discovery", adminKey, nil); r.status != 200 || r.json["gateway_id"] != d.id {
		t.Errorf("admin view: %d %s", r.status, r.text)
	}
	if strings.Contains(r.text, "private_key") {
		t.Error("no key material in answers")
	}
}

func TestDiscoveryPublishesAndHandlesHostileDirectories(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	redirTarget := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ok/v1/adverts", func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 8192)
		n, _ := r.Body.Read(b)
		mu.Lock()
		bodies = append(bodies, string(b[:n]))
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/redir/v1/adverts", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/target", http.StatusFound) })
	mux.HandleFunc("/target", func(w http.ResponseWriter, r *http.Request) { mu.Lock(); redirTarget++; mu.Unlock() })
	mux.HandleFunc("/stale/v1/adverts", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(409) })
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	cfg := discCfg()
	e := setup(t, func(c *Config) { c.NodeListen, c.NodeKeyFile = "127.0.0.1:0", filepath.Join(t.TempDir(), "node-key") })
	d := testDiscovery(t, e.gw)
	d.g.Cfg = cfg
	d.client = srv.Client()
	d.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, p := range []string{"/ok", "/redir", "/stale", "/dead"} {
		u := srv.URL + p
		if p == "/dead" {
			u = "https://127.0.0.1:1"
		}
		d.dirs = append(d.dirs, &discoveryDirState{URL: u})
	}
	d.publishOnce(t.Context())
	d.publishOnce(t.Context())
	codes := map[string]int{}
	for _, s := range d.dirs {
		codes[strings.TrimPrefix(s.URL, srv.URL)] = s.LastCode
	}
	if codes["/ok"] != 200 || codes["/redir"] != 302 || codes["/stale"] != 409 || codes["https://127.0.0.1:1"] != 0 {
		t.Fatalf("codes: %v", codes)
	}
	if redirTarget != 0 {
		t.Fatal("a redirect was followed")
	}
	if len(bodies) != 2 {
		t.Fatalf("bodies: %d", len(bodies))
	}
	var a1, a2 Map
	json.Unmarshal([]byte(bodies[0]), &a1)
	json.Unmarshal([]byte(bodies[1]), &a2)
	if a1["node_gateway_id"] != cfg.GatewayID || a1["node_public_key"] == "" || a1["node_public_key"] != e.gw.NodePublicKeyHex() {
		t.Fatalf("the record must carry the node identity: %v %v", a1["node_gateway_id"], a1["node_public_key"])
	}
	if a2["seq"].(float64) <= a1["seq"].(float64) {
		t.Fatalf("seq must rise on every publication: %v then %v", a1["seq"], a2["seq"])
	}
	// The name is quoted: a bare n1 can occur in a base64 signature (1 run in 60 failed).
	if strings.Contains(bodies[0], "127.0.0.1") || strings.Contains(bodies[0], `"n1"`) {
		t.Error("the advertisement must not carry node addresses or names")
	}
	// The record verifies under its own key.
	var raw map[string]any
	json.Unmarshal([]byte(bodies[0]), &raw)
	sigText := raw["sig"].(string)
	delete(raw, "sig")
	canon, err := canonJSON(intsOf(raw))
	if err != nil {
		t.Fatal(err)
	}
	sig, _ := base64.StdEncoding.DecodeString(sigText)
	if !ed25519.Verify(d.pub, []byte(discoverySigPrefix+canon), sig) {
		t.Fatal("published record does not verify")
	}
	if len(d.status()["directories"].([]discoveryDirState)) != 4 {
		t.Fatal("status lists every directory")
	}
}

func TestDiscoverySummaryCountsOnly(t *testing.T) {
	e := setup(t, nil)
	e.addNode("secret-node-name", 24, nil)
	d := testDiscovery(t, e.gw)
	models, nodes := d.summary()
	text, err := d.advertText(1800000000, models, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, `"models":["m"]`) || strings.Contains(text, "secret-node-name") || strings.Contains(text, "127.0.0.1") {
		t.Fatalf("summary leaks or lacks data: %s", text)
	}
}

// intsOf turns the float64 numbers of a decoded JSON value into int64 so canonJSON accepts them.
func intsOf(v any) any {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case map[string]any:
		for k, e := range x {
			x[k] = intsOf(e)
		}
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, e.(string))
		}
		return out
	}
	return v
}

// TestDiscoveryReachMatchesSharedVectors: ADR-026 (2026-11-16). A gateway behind NAT (relays set, no public URLs)
// builds exactly the TypeScript vector's bytes, with relay-name endpoints; the hub choice's parser accepts that advert
// as relayed and refuses every shared refusal case with the reference code.
func TestDiscoveryReachMatchesSharedVectors(t *testing.T) {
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
	cfg := discCfg()
	cfg.DiscoveryPublicURL, cfg.DiscoveryAttachURL = "", ""
	cfg.DiscoveryReachRelays, cfg.DiscoveryReachRendezvous = []string{"https://relay.example.org/"}, []string{"https://hub.example.org/"}
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("relayed config refused: %v", err)
	}
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	got, err := d.buildAdvert(2, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != v.Reach {
		t.Fatalf("relayed advert differs from the TypeScript vector:\n go %s\n ts %s", got, v.Reach)
	}
	a, code := verifyOfferAdvert(v.Reach, v.Now, false)
	if a == nil || !a.Relayed {
		t.Fatalf("relayed advert: %v %q", a, code)
	}
	for _, c := range v.Refused {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
	// A plain advert is not relayed.
	plain := discCfg()
	d2 := testDiscovery(t, &Gateway{Cfg: plain})
	text, _ := d2.buildAdvert(1, 1800000000, "gw-1", strings.Repeat("11", 32), nil, map[string]any{"private": 0, "trusted": 0, "public": 0})
	if a, code := verifyOfferAdvert(text, v.Now, false); a == nil || a.Relayed {
		t.Fatalf("plain advert: %v %q", a, code)
	}
}

func TestDiscoveryReachConfigValidation(t *testing.T) {
	relayed := func() Config {
		c := discCfg()
		c.DiscoveryReachRelays = []string{"https://relay.example.org/"}
		return c
	}
	for name, mod := range map[string]func(c *Config){
		"rendezvous without relays": func(c *Config) {
			c.DiscoveryReachRelays = nil
			c.DiscoveryReachRendezvous = []string{"https://hub.example.org/"}
		},
		"five relays": func(c *Config) {
			c.DiscoveryReachRelays = []string{"https://a.example.org", "https://b.example.org", "https://c.example.org", "https://d.example.org", "https://e.example.org"}
		},
		"private relay":         func(c *Config) { c.DiscoveryReachRelays = []string{"https://192.168.1.2/"} },
		"http relay":            func(c *Config) { c.DiscoveryReachRelays = []string{"http://relay.example.org/"} },
		"duplicate relay":       func(c *Config) { c.DiscoveryReachRelays = []string{"https://r.example.org/", "https://r.example.org/"} },
		"relay name as relay":   func(c *Config) { c.DiscoveryReachRelays = []string{"https://x.reach.p2p-ai.invalid/"} },
		"relay name public url": func(c *Config) { c.DiscoveryPublicURL = "https://x.reach.p2p-ai.invalid/" },
	} {
		c := relayed()
		mod(&c)
		if err := validDiscoveryConfig(&c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Empty public URLs are fine only with relays.
	c := discCfg()
	c.DiscoveryPublicURL = ""
	if err := validDiscoveryConfig(&c); err == nil {
		t.Error("empty public URL without relays accepted")
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_DISCOVERY_REACH_RELAYS": "https://r1.example.org, https://r2.example.org",
		"GATEWAY_DISCOVERY_REACH_RENDEZVOUS": "https://hub.example.org"}
	pc, err := parseEnv(func(k string) string { return env[k] })
	if err != nil || len(pc.DiscoveryReachRelays) != 2 || len(pc.DiscoveryReachRendezvous) != 1 {
		t.Fatalf("parsed: %v %+v", err, pc.DiscoveryReachRelays)
	}
}

// ADR-028 client side (2026-11-17): with client access configured, the Go advertiser builds exactly the TypeScript
// client vector's bytes; the hub choice's parser accepts that advert and refuses every shared client_access case
// with the reference code; the settings refuse every way of promising what the gateway does not offer.
func TestClientAccessMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Client  string                               `json:"advert_client"`
		Refused []struct{ Name, Error, Text string } `json:"advert_client_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	cfg := clientCfg()
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("client access config refused: %v", err)
	}
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	got, err := d.buildAdvert(3, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != v.Client {
		t.Fatalf("client advert differs from the TypeScript vector:\n go %s\n ts %s", got, v.Client)
	}
	if a, code := verifyOfferAdvert(v.Client, v.Now, false); a == nil {
		t.Fatalf("client advert refused by the hub parser: %q", code)
	}
	if len(v.Refused) != 14 {
		t.Fatalf("want 14 refused cases, got %d", len(v.Refused))
	}
	for _, c := range v.Refused {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
}

// clientCfg is discCfg with client access set as in the shared client vector.
func clientCfg() Config {
	c := discCfg()
	c.DiscoveryClientAccess, c.DiscoveryClientSignupURL = "signup", "https://gw.example.org/signup"
	c.DiscoveryClientFeatures = []string{"openai_api", "chat"} // advertised in the fixed order
	c.DiscoveryClientTermsURL, c.DiscoveryClientLogsPrompts, c.DiscoveryClientRetentionDays = "https://gw.example.org/terms", "true", 30
	return c
}

func TestClientAccessSettings(t *testing.T) {
	// Off by default: no block, and no client settings without it.
	off := discCfg()
	if err := validDiscoveryConfig(&off); err != nil || clientAccessBody(&off) != nil {
		t.Fatalf("default: %v", err)
	}
	cases := map[string]func(*Config){
		"unknown mode":                  func(c *Config) { c.DiscoveryClientAccess = "open" },
		"logs not stated":               func(c *Config) { c.DiscoveryClientLogsPrompts = "" },
		"retention without logs":        func(c *Config) { c.DiscoveryClientLogsPrompts = "false" },
		"retention too long":            func(c *Config) { c.DiscoveryClientRetentionDays = 3651 },
		"signup without page":           func(c *Config) { c.DiscoveryClientSignupURL = "" },
		"key with signup page":          func(c *Config) { c.DiscoveryClientAccess = "key" },
		"private api":                   func(c *Config) { c.DiscoveryClientAPIURL = "https://10.0.0.5/" },
		"http signup":                   func(c *Config) { c.DiscoveryClientSignupURL = "http://gw.example.org/signup" },
		"relay name api":                func(c *Config) { c.DiscoveryClientAPIURL = "https://" + strings.Repeat("a", 40) + reachSuffix + "/" },
		"unknown feature":               func(c *Config) { c.DiscoveryClientFeatures = []string{"train"} },
		"repeated feature":              func(c *Config) { c.DiscoveryClientFeatures = []string{"chat", "chat"} },
		"no features":                   func(c *Config) { c.DiscoveryClientFeatures = nil },
		"agent_runs without runs":       func(c *Config) { c.DiscoveryClientFeatures = []string{"agent_runs"} },
		"client access, no advertising": func(c *Config) { c.DiscoveryAdvertise = "off" },
	}
	for name, mut := range cases {
		c := clientCfg()
		mut(&c)
		if err := validDiscoveryConfig(&c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	stray := discCfg()
	stray.DiscoveryClientSignupURL = "https://gw.example.org/signup"
	if err := validDiscoveryConfig(&stray); err == nil {
		t.Error("a sign-up page without client access was accepted")
	}
	runs := clientCfg()
	runs.AgentRuns, runs.DiscoveryClientFeatures = true, []string{"agent_runs", "chat"}
	if err := validDiscoveryConfig(&runs); err != nil {
		t.Fatalf("agent_runs with GATEWAY_AGENT_RUNS: %v", err)
	}
	if f := clientAccessBody(&runs)["features"].([]string); len(f) != 2 || f[0] != "chat" || f[1] != "agent_runs" {
		t.Fatalf("features order: %v", f)
	}
	// From the environment: off unless asked, and every variable reaches the config.
	env := map[string]string{"GATEWAY_DISCOVERY_CLIENT_ACCESS": "KEY", "GATEWAY_DISCOVERY_CLIENT_FEATURES": "chat",
		"GATEWAY_DISCOVERY_CLIENT_LOGS_PROMPTS": "false", "GATEWAY_DISCOVERY_CLIENT_RETENTION_DAYS": "0"}
	c, _ := ConfigFromEnv(func(k string) string { return env[k] })
	if c.DiscoveryClientAccess != "key" || len(c.DiscoveryClientFeatures) != 1 || c.DiscoveryClientLogsPrompts != "false" {
		t.Fatalf("env: %+v", c.DiscoveryClientAccess)
	}
	d, _ := ConfigFromEnv(func(string) string { return "" })
	if d.DiscoveryClientAccess != "off" {
		t.Fatalf("default env: %q", d.DiscoveryClientAccess)
	}
}

// ADR-037 P3c (2026-12-01): a gateway with its own tools node advertises offers.sandbox, byte for byte as the
// TypeScript vector; the hub choice's parser accepts it and refuses every shared offers case; without an own sandbox
// the field is absent (older parsers refuse records that carry it).
func TestOffersSandboxMatchesSharedVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Offers  string                               `json:"advert_offers"`
		Refused []struct{ Name, Error, Text string } `json:"advert_offers_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	cfg := discCfg()
	cfg.LocalToolPeers = []string{strings.Repeat("ab", 20)}
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	got, err := d.buildAdvert(4, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil {
		t.Fatal(err)
	}
	if got != v.Offers {
		t.Fatalf("offers advert differs from the TypeScript vector:\n go %s\n ts %s", got, v.Offers)
	}
	if a, code := verifyOfferAdvert(v.Offers, v.Now, false); a == nil {
		t.Fatalf("offers advert refused by the hub parser: %q", code)
	}
	if len(v.Refused) != 5 {
		t.Fatalf("want 5 refused cases, got %d", len(v.Refused))
	}
	for _, c := range v.Refused {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}
	plain := testDiscovery(t, &Gateway{Cfg: discCfg()})
	text, err := plain.buildAdvert(4, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	if err != nil || strings.Contains(text, `"offers"`) {
		t.Fatalf("offers emitted without an own sandbox: %s (%v)", text, err)
	}
}

// ADR-037 P4 (2026-12-01): with GATEWAY_DISCOVERY_TLS_PIN=auto the advert carries the SHA-256 of the served leaf
// (re-read on every advert, so a renewed certificate is advertised next time); the hub parser accepts the shared
// pinned vector and refuses every malformed pin; auto without a certificate is refused; a missing certificate stops
// the advert instead of publishing one without the pin.
func TestTLSPinAdvert(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "decentralized", "protocol", "vectors", "vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Now     int64                                `json:"now"`
		Pinned  string                               `json:"advert_tls_pin"`
		Refused []struct{ Name, Error, Text string } `json:"advert_tls_pin_refused"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if a, code := verifyOfferAdvert(v.Pinned, v.Now, false); a == nil {
		t.Fatalf("pinned advert refused by the hub parser: %q", code)
	}
	if len(v.Refused) != 6 {
		t.Fatalf("want 6 refused cases, got %d", len(v.Refused))
	}
	for _, c := range v.Refused {
		if _, code := verifyOfferAdvert(c.Text, v.Now, false); code != c.Error {
			t.Errorf("%s: got %q, want %q", c.Name, code, c.Error)
		}
	}

	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	writePair(t, certFile, keyFile, "gw.example.org")
	want := func() string {
		pemBytes, err := os.ReadFile(certFile)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := pem.Decode(pemBytes)
		sum := sha256.Sum256(b.Bytes)
		return hex.EncodeToString(sum[:])
	}
	cfg := discCfg()
	cfg.TLSCert, cfg.TLSKey, cfg.DiscoveryTLSPin = certFile, keyFile, "auto"
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("valid pin config refused: %v", err)
	}
	d := testDiscovery(t, &Gateway{Cfg: cfg})
	build := func() (string, error) {
		return d.buildAdvert(5, 1800000000, "gw-1", strings.Repeat("11", 32), []string{"llama3.2:1b"}, map[string]any{"private": 0, "trusted": 1, "public": 2})
	}
	text, err := build()
	if err != nil || !strings.Contains(text, `"tls_pin_sha256":"`+want()+`"`) {
		t.Fatalf("advert without the leaf pin: %s (%v)", text, err)
	}
	if a, code := verifyOfferAdvert(text, 1800000100, false); a == nil {
		t.Fatalf("own pinned advert refused: %q", code)
	}
	// A renewed certificate is advertised on the next advert.
	first := want()
	writePair(t, certFile, keyFile, "gw.example.org")
	if text, err = build(); err != nil || want() == first || !strings.Contains(text, want()) {
		t.Fatalf("renewed certificate not advertised: %v", err)
	}
	// SECURITY: fail closed when the certificate is gone (CWE-636).
	if err := os.Remove(certFile); err != nil {
		t.Fatal(err)
	}
	if _, err := build(); err == nil {
		t.Fatal("advert built without a readable certificate")
	}
	// Config rules.
	bad := discCfg()
	bad.DiscoveryTLSPin = "auto"
	if err := validDiscoveryConfig(&bad); err == nil || !strings.Contains(err.Error(), "GATEWAY_TLS_CERT") {
		t.Fatalf("auto without a certificate: %v", err)
	}
	bad.DiscoveryTLSPin = "yes"
	if err := validDiscoveryConfig(&bad); err == nil {
		t.Fatal("unknown pin mode accepted")
	}
	off := testDiscovery(t, &Gateway{Cfg: discCfg()})
	if text, err := off.buildAdvert(5, 1800000000, "gw-1", strings.Repeat("11", 32), nil, map[string]any{"private": 0, "trusted": 0, "public": 0}); err != nil || strings.Contains(text, "tls_pin_sha256") {
		t.Fatalf("pin emitted while off: %s (%v)", text, err)
	}
	env := map[string]string{"GATEWAY_DISCOVERY_TLS_PIN": " AUTO "}
	if c, _ := ConfigFromEnv(func(k string) string { return env[k] }); c.DiscoveryTLSPin != "auto" {
		t.Fatalf("env: %q", c.DiscoveryTLSPin)
	}
	if c, _ := ConfigFromEnv(func(string) string { return "" }); c.DiscoveryTLSPin != "off" {
		t.Fatalf("default: %q", c.DiscoveryTLSPin)
	}
}

// ADR-037 P4: the node port answers the same signed probe (a volunteer gateway's API stays on loopback), and 404
// while discovery is off.
func TestProbeOnNodePort(t *testing.T) {
	dir := t.TempDir()
	on := setup(t, func(c *Config) {
		c.DiscoveryAdvertise, c.DiscoveryKeyFile = "on", filepath.Join(dir, "disc-key")
		c.DiscoveryDirectories = []string{"https://dir.example.org"}
		c.DiscoveryPublicURL, c.DiscoveryAttachURL = "https://gw.example.org:8090", "https://gw.example.org:8090"
		c.DiscoveryEnrollment, c.DiscoveryIntervalSec = "closed", 600
		c.NodeListen, c.NodeKeyFile = "127.0.0.1:0", filepath.Join(dir, "node-key")
	})
	if err := on.gw.InitErr(); err != nil {
		t.Fatal(err)
	}
	h := on.gw.NodeAttachHandler()
	nonce := strings.Repeat("cd", 16)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/probe?nonce="+nonce, nil))
	if rec.Code != 200 {
		t.Fatalf("node port probe: %d %s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	d := on.gw.disc
	sig, _ := base64.StdEncoding.DecodeString(got["sig"].(string))
	msg := fmt.Sprintf("%s%s\n%d\n%s", discoveryProbePrefix, nonce, int64(got["ts"].(float64)), d.id)
	if got["gateway_id"] != d.id || !ed25519.Verify(d.pub, []byte(msg), sig) {
		t.Fatal("node port probe signature does not verify")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/probe?nonce=zz", nil))
	if rec.Code != 400 {
		t.Fatalf("bad nonce: %d", rec.Code)
	}
	off := setup(t, func(c *Config) { c.NodeListen, c.NodeKeyFile = "127.0.0.1:0", filepath.Join(t.TempDir(), "node-key") })
	rec = httptest.NewRecorder()
	off.gw.NodeAttachHandler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/probe?nonce="+nonce, nil))
	if rec.Code != 404 {
		t.Fatalf("off: %d", rec.Code)
	}
}
