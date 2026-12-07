// discovery_operator_test.go - NR-18: the gateway sends its operator's identity token with each advert.
// Covers: settings validation (CWE-20, https only), the refresh-token rotation written to disk before use, the header
// reaching every directory, fail-closed rounds (signed out, unsafe file mode, bad answers), and no token in logs.
package gateway

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func opCfg(t *testing.T) Config {
	c := discCfg()
	c.DiscoveryOperator, c.DiscoveryOperatorIssuer, c.DiscoveryOperatorClient = "on", "https://accounts.example", "p2pai-cli"
	c.DiscoveryOperatorAudience, c.DiscoveryOperatorRefreshFile = "p2p-ai-directory", filepath.Join(t.TempDir(), "operator.rt")
	return c
}

func TestDiscoveryOperatorSettings(t *testing.T) {
	if err := validDiscoveryOperator(&Config{}); err != nil {
		t.Fatalf("off needs nothing: %v", err)
	}
	good := opCfg(t)
	if err := validDiscoveryOperator(&good); err != nil {
		t.Fatal(err)
	}
	for name, mod := range map[string]func(*Config){
		"bad mode":     func(c *Config) { c.DiscoveryOperator = "yes" },
		"no advertise": func(c *Config) { c.DiscoveryAdvertise = "off" },
		"http issuer":  func(c *Config) { c.DiscoveryOperatorIssuer = "http://accounts.example" },
		"userinfo":     func(c *Config) { c.DiscoveryOperatorIssuer = "https://u:p@accounts.example" },
		"query":        func(c *Config) { c.DiscoveryOperatorIssuer = "https://accounts.example/?x=1" },
		"bad client":   func(c *Config) { c.DiscoveryOperatorClient = "Bad Client" },
		"bad audience": func(c *Config) { c.DiscoveryOperatorAudience = "A" },
		"no file":      func(c *Config) { c.DiscoveryOperatorRefreshFile = "" },
	} {
		c := opCfg(t)
		mod(&c)
		if validDiscoveryOperator(&c) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// The env names reach the config.
	env := map[string]string{"GATEWAY_DISCOVERY_OPERATOR": "on", "GATEWAY_DISCOVERY_OPERATOR_ISSUER": "https://a.example",
		"GATEWAY_DISCOVERY_OPERATOR_CLIENT": "p2pai-cli", "GATEWAY_DISCOVERY_OPERATOR_AUDIENCE": "p2p-ai-directory",
		"GATEWAY_DISCOVERY_OPERATOR_REFRESH_FILE": "/x/rt"}
	var c Config
	operatorConfigFromEnv(&c, func(k, d string) string {
		if v, ok := env["GATEWAY_"+k]; ok {
			return v
		}
		return d
	})
	if c.DiscoveryOperator != "on" || c.DiscoveryOperatorIssuer != "https://a.example" || c.DiscoveryOperatorRefreshFile != "/x/rt" {
		t.Fatalf("env: %+v", c)
	}
}

func TestDiscoveryOperatorTokenRidesWithTheAdvert(t *testing.T) {
	const rt1, rt2 = "p2prt_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "p2prt_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	const access = "eyJhbGciOiJFZERTQSJ9.eyJzdWIiOiJ1In0.c2ln"
	var mu sync.Mutex
	refusing := false
	var forms []map[string]string
	var headers []string
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		f := map[string]string{}
		for k := range r.PostForm {
			f[k] = r.PostForm.Get(k)
		}
		forms = append(forms, f)
		if refusing || f["refresh_token"] != rt1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Write([]byte(`{"access_token":"` + access + `","refresh_token":"` + rt2 + `","scope":"operate","token_type":"Bearer"}`))
	})
	mux.HandleFunc("/dir/v1/adverts", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		headers = append(headers, r.Header.Get("X-P2P-Operator"))
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	cfg := opCfg(t)
	cfg.DiscoveryOperatorIssuer = srv.URL
	if err := os.WriteFile(cfg.DiscoveryOperatorRefreshFile, []byte(rt1+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := setup(t, func(c *Config) { c.NodeListen, c.NodeKeyFile = "127.0.0.1:0", filepath.Join(t.TempDir(), "node-key") })
	d := testDiscovery(t, e.gw)
	d.g.Cfg = cfg
	d.client = srv.Client()
	d.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	d.op = &operatorSigner{cfg: &d.g.Cfg, client: d.client}
	d.dirs = []*discoveryDirState{{URL: srv.URL + "/dir"}, {URL: srv.URL + "/dir"}}
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	d.publishOnce(t.Context())
	if len(headers) != 2 || headers[0] != access || headers[1] != access {
		t.Fatalf("every directory gets the operator token: %q", headers)
	}
	f := forms[0]
	if f["grant_type"] != "refresh_token" || f["scope"] != "operate" || f["resource"] != "p2p-ai-directory" || f["client_id"] != "p2pai-cli" {
		t.Fatalf("token request: %v", f)
	}
	// SECURITY: the rotated refresh token is on disk, still owner-only.
	b, _ := os.ReadFile(cfg.DiscoveryOperatorRefreshFile)
	if strings.TrimSpace(string(b)) != rt2 {
		t.Fatalf("rotated token not saved: %q", b)
	}
	if st, _ := os.Stat(cfg.DiscoveryOperatorRefreshFile); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("refresh file mode %v", st.Mode().Perm())
	}
	// The next round uses rt2; the fake service signs it out: nothing is published (fail closed).
	d.publishOnce(t.Context())
	if len(headers) != 2 {
		t.Fatalf("published without an operator token: %d", len(headers))
	}
	if st := d.op.status(); st["last_error"] != "the account service refused the operator sign-in: invalid_grant" {
		t.Fatalf("status: %v", st)
	}
	// An unsafe file mode is refused before any request.
	if runtime.GOOS != "windows" {
		os.WriteFile(cfg.DiscoveryOperatorRefreshFile, []byte(rt1), 0o644)
		os.Chmod(cfg.DiscoveryOperatorRefreshFile, 0o644)
		n := len(forms)
		d.publishOnce(t.Context())
		if len(forms) != n || len(headers) != 2 {
			t.Fatal("a group-readable refresh file was used")
		}
	}
	// SECURITY: no token text in the logs (CWE-532).
	for _, s := range []string{rt1, rt2, access} {
		if strings.Contains(logs.String(), s) {
			t.Fatalf("log carries a token: %s", logs.String())
		}
	}
	if status := d.status(); status["operator"].(Map)["on"] != true {
		t.Fatalf("admin status: %v", status["operator"])
	}
}
