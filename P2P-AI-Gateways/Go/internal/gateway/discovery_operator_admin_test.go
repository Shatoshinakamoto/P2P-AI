// discovery_operator_admin_test.go - NR-18 follow-up: the admin route that stores the operator refresh token
// ("Sign this gateway in" in the desktop app). Covers admin-only access (NIST AC-6), 404 when off, strict body and
// token shape (CWE-20), 0600 atomic write (CWE-732), no token in the answer or the logs (CWE-532), sign-out.
package gateway

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDiscoveryOperatorAdminStoresTheSignIn(t *testing.T) {
	const rt = "p2prt_CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
	e := setup(t, nil)
	// Off: the route does not exist for a gateway that did not opt in.
	if r := e.call("PUT", "/v1/admin/discovery/operator", adminKey, Map{"refresh_token": rt}); r.status != 404 {
		t.Fatalf("off: %d %s", r.status, r.text)
	}
	cfg := opCfg(t)
	d := testDiscovery(t, e.gw)
	e.gw.Cfg.DiscoveryOperator, e.gw.Cfg.DiscoveryOperatorAudience = cfg.DiscoveryOperator, cfg.DiscoveryOperatorAudience
	e.gw.Cfg.DiscoveryOperatorRefreshFile = filepath.Join(t.TempDir(), "sub", "..", "operator.rt")
	d.op = &operatorSigner{cfg: &e.gw.Cfg, client: d.client}
	e.gw.opSigner = d.op // the route reads the shared signer (its once already ran while off)
	e.gw.disc = d
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	// SECURITY: a user key cannot store an operator identity.
	if r := e.call("PUT", "/v1/admin/discovery/operator", e.userKey(0), Map{"refresh_token": rt}); r.status != 403 && r.status != 401 {
		t.Fatalf("user key: %d", r.status)
	}
	if r := e.call("PUT", "/v1/admin/discovery/operator", "", Map{"refresh_token": rt}); r.status != 401 {
		t.Fatalf("anonymous: %d", r.status)
	}
	for name, body := range map[string]any{
		"not a token":  Map{"refresh_token": "hello"},
		"extra field":  Map{"refresh_token": rt, "x": 1},
		"wrong type":   Map{"refresh_token": 5},
		"empty object": Map{},
		"huge":         Map{"refresh_token": strings.Repeat("A", 5000)},
	} {
		if r := e.call("PUT", "/v1/admin/discovery/operator", adminKey, body); r.status != 400 {
			t.Errorf("%s: %d", name, r.status)
		}
	}
	if _, err := os.Stat(e.gw.Cfg.DiscoveryOperatorRefreshFile); err == nil {
		t.Fatal("a refused body wrote the file")
	}
	r := e.call("PUT", "/v1/admin/discovery/operator", adminKey, Map{"refresh_token": rt})
	if r.status != 200 || r.json["stored"] != true || strings.Contains(r.text, rt) {
		t.Fatalf("store: %d %s", r.status, r.text)
	}
	b, err := os.ReadFile(e.gw.Cfg.DiscoveryOperatorRefreshFile)
	if err != nil || strings.TrimSpace(string(b)) != rt {
		t.Fatalf("file: %q %v", b, err)
	}
	if st, _ := os.Stat(e.gw.Cfg.DiscoveryOperatorRefreshFile); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", st.Mode().Perm())
	}
	// The signer reads it back (it is a valid secret file).
	if got, err := readSecretFile(e.gw.Cfg.DiscoveryOperatorRefreshFile, "x"); err != nil || got != rt {
		t.Fatalf("readSecretFile: %q %v", got, err)
	}
	if r := e.call("DELETE", "/v1/admin/discovery/operator", adminKey, nil); r.status != 200 || r.json["stored"] != false {
		t.Fatalf("delete: %d %s", r.status, r.text)
	}
	if _, err := os.Stat(e.gw.Cfg.DiscoveryOperatorRefreshFile); err == nil {
		t.Fatal("sign-out left the file")
	}
	if st := d.op.status(); st["last_error"] != "signed out on this gateway" {
		t.Fatalf("status: %v", st)
	}
	if strings.Contains(logs.String(), rt) {
		t.Fatal("token in logs (CWE-532)")
	}
	// The change is in the admin audit log.
	if a := e.call("GET", "/v1/admin/audit", adminKey, nil); a.status == 200 && !strings.Contains(a.text, "/v1/admin/discovery/operator") {
		t.Fatalf("audit log: %s", a.text)
	}
}
