// File: hub_test.go — tests of the hub API (hub.go, ADR-030 phase A2b): the hub key check and its
// rate limit, the audience list and its bounds, fail-closed token issuing with ACCOUNTS_AUDIENCES=hub,
// pairwise subjects in revocations, and the settings.
package accounts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const hubKey = "test-hub-key-0123456789abcdefghijklmnop"

func TestHubAPI(t *testing.T) {
	f := newFixture(t, func(c *Config) { c.AudiencesHub, c.HubKeyFile = true, "x" })
	// Not enabled yet: the routes do not exist.
	if r, _ := f.do("GET", "/v1/hub/revocations?since=0", hubKey, "", ""); r.StatusCode != 404 && r.StatusCode != 405 {
		t.Fatalf("hub API answered before EnableHub: %d", r.StatusCode)
	}
	f.h.EnableHub(hubKey)
	for _, k := range []string{"", "wrong", adminKey} {
		if r, _ := f.do("PUT", "/v1/hub/audiences", k, "application/json", `{"audiences":["gw-a"]}`); r.StatusCode != 401 {
			t.Fatalf("hub API with key %q: %d", k, r.StatusCode)
		}
	}
	// The hub key cannot use the admin API (least privilege).
	if r, _ := f.do("GET", "/v1/admin/accounts", hubKey, "", ""); r.StatusCode != 401 {
		t.Fatalf("hub key on the admin API: %d", r.StatusCode)
	}
	id, _ := f.createAccount("hub@example.org")
	a := f.h.S.Store.accounts[id]
	_, x, serr := f.h.S.NewSession(a, "p2p-ai-ide", "t", DefaultScopes, "127.0.0.1")
	if serr != nil {
		t.Fatal(serr)
	}
	// Fail closed: nothing listed yet, no gateway token; the service's own audience still works.
	if _, _, e := f.h.S.IssueAccess(x, "gw-a", nil); e == nil || e.Code != "invalid_target" {
		t.Fatalf("token before the list: %v", e)
	}
	// Bad lists.
	long := make([]string, MaxHubAudiences+1)
	for i := range long {
		long[i] = fmt.Sprintf("gw-%d", i)
	}
	lb, _ := json.Marshal(map[string]any{"audiences": long})
	for name, body := range map[string]string{
		"bad id":     `{"audiences":["Bad Id"]}`,
		"issuer":     `{"audiences":["http://accounts.test"]}`,
		"extra":      `{"audiences":[],"x":1}`,
		"too many":   string(lb),
		"not a list": `{"audiences":"gw-a"}`,
	} {
		if r, b := f.do("PUT", "/v1/hub/audiences", hubKey, "application/json", body); r.StatusCode != 400 {
			t.Fatalf("%s: %d %s", name, r.StatusCode, b)
		}
	}
	if r, b := f.do("PUT", "/v1/hub/audiences", hubKey, "application/json", `{"audiences":["gw-a","gw-b","gw-a"]}`); r.StatusCode != 200 {
		t.Fatalf("list: %d %s", r.StatusCode, b)
	}
	if _, _, e := f.h.S.IssueAccess(x, "gw-a", nil); e != nil {
		t.Fatalf("listed gateway refused: %v", e)
	}
	if _, _, e := f.h.S.IssueAccess(x, "gw-c", nil); e == nil {
		t.Fatal("unlisted gateway got a token")
	}
	// Revocations come back per listed gateway, as pairwise subjects, never the account id.
	f.now = f.now.Add(time.Minute)
	if e := f.h.S.SetDisabled(id, true, "127.0.0.1"); e != nil {
		t.Fatal(e)
	}
	r, body := f.do("GET", "/v1/hub/revocations?since=0", hubKey, "", "")
	if r.StatusCode != 200 || strings.Contains(body, id) {
		t.Fatalf("revocations: %d %s", r.StatusCode, body)
	}
	var out struct {
		Now         int64           `json:"now"`
		More        bool            `json:"more"`
		Revocations []HubRevocation `json:"revocations"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	if len(out.Revocations) != 2 || out.More || out.Now != f.now.Unix() {
		t.Fatalf("revocations: %s", body)
	}
	for _, rv := range out.Revocations {
		if rv.Sub != f.h.S.Keys.PairwiseSubject(id, rv.Aud) || rv.At != f.now.Unix() {
			t.Fatalf("revocation %+v", rv)
		}
	}
	if out.Revocations[0].Sub == out.Revocations[1].Sub {
		t.Fatal("subjects are not pairwise")
	}
	if r, _ := f.do("GET", "/v1/hub/revocations?since="+fmt.Sprint(f.now.Unix()+1), hubKey, "", ""); r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	if r, _ := f.do("GET", "/v1/hub/revocations?since=-1", hubKey, "", ""); r.StatusCode != 400 {
		t.Fatalf("negative since: %d", r.StatusCode)
	}
	// Wrong keys are rate limited like admin failures (CWE-307).
	blocked := false
	for i := 0; i < 40 && !blocked; i++ {
		r, _ := f.do("GET", "/v1/hub/revocations?since=0", "wrong-key", "", "")
		blocked = r.StatusCode == 429
	}
	if !blocked {
		t.Fatal("hub key guessing is not rate limited")
	}
}

func TestHubConfig(t *testing.T) {
	env := map[string]string{"ACCOUNTS_DATA_DIR": "/d", "ACCOUNTS_ADMIN_KEY_FILE": "/k", "ACCOUNTS_ISSUER": "http://127.0.0.1:8095",
		"ACCOUNTS_ALLOW_INSECURE_HTTP": "on", "ACCOUNTS_AUDIENCES": "hub"}
	get := func(k string) string { return env[k] }
	if _, err := ConfigFromEnv(get); err == nil || !strings.Contains(err.Error(), "ACCOUNTS_HUB_KEY_FILE") {
		t.Fatalf("hub audiences without the hub key: %v", err)
	}
	env["ACCOUNTS_HUB_KEY_FILE"] = "/h"
	if c, err := ConfigFromEnv(get); err != nil || !c.AudiencesHub || c.HubKeyFile != "/h" {
		t.Fatalf("hub settings: %+v %v", c, err)
	}
	env["ACCOUNTS_AUDIENCES"] = "some"
	if _, err := ConfigFromEnv(get); err == nil {
		t.Fatal("bad ACCOUNTS_AUDIENCES accepted")
	}
	env["ACCOUNTS_AUDIENCES"] = ""
	if c, err := ConfigFromEnv(get); err != nil || c.AudiencesHub {
		t.Fatalf("default must be any: %v", err)
	}
	// The hub key file: owner-only, long enough, not the admin key.
	dir := t.TempDir()
	p := filepath.Join(dir, "hub.key")
	_ = os.WriteFile(p, []byte(hubKey+"\n"), 0o600)
	if k, err := LoadHubKey(p, adminKey); err != nil || k != hubKey {
		t.Fatalf("hub key: %v", err)
	}
	if _, err := LoadHubKey(p, hubKey); err == nil {
		t.Fatal("hub key equal to the admin key accepted")
	}
	_ = os.Chmod(p, 0o644)
	if _, err := LoadHubKey(p, adminKey); err == nil {
		t.Fatal("world-readable hub key accepted")
	}
}
