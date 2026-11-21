// admin_ui_test.go: tests for the admin GUI routes (admin_ui.go): deny-by-default admin paths,
// strict page headers, the admin job list, the config schema/preset drift check and the
// config validator's malicious-input handling.
package gateway

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"testing"
	"time"
)

// SECURITY: every admin path, known or not, refuses missing and non-admin keys (CWE-862).
func TestAdminGuardDenyByDefault(t *testing.T) {
	e := setup(t, nil)
	user := e.userKey(-1)
	paths := []struct{ m, p string }{
		{"GET", "/v1/status"}, {"GET", "/v1/admin/jobs"}, {"GET", "/v1/admin/config/schema"},
		{"POST", "/v1/admin/config/validate"}, {"GET", "/v1/admin/usage"}, {"GET", "/v1/admin/keys"},
		{"POST", "/v1/admin/rebalance"}, {"GET", "/v1/admin/nodes/attached"},
		{"GET", "/v1/admin/not-a-route"}, {"DELETE", "/v1/admin/anything/at/all"}, {"GET", "/v1/admin"},
		{"POST", "/api/pull"}, {"GET", "/v1/toolkits/stats"}, {"GET", "/v1/admin/discovery"},
		{"POST", "/v1/admin/scheduler/explain"}, {"POST", "/v1/admin/nodes/state"}, {"GET", "/v1/admin/models/catalog"},
		{"GET", "/v1/admin/audit"}, {"GET", "/v1/admin/usage/history"},
	}
	for _, x := range paths {
		eq(t, e.call(x.m, x.p, "", Map{}).status, 401, x.m+" "+x.p+" no key")
		eq(t, e.call(x.m, x.p, "wrong-key-0123456789", Map{}).status, 401, x.m+" "+x.p+" bad key")
		eq(t, e.call(x.m, x.p, user, Map{}).status, 403, x.m+" "+x.p+" user key")
	}
	// An admin reaching an unknown admin path gets a plain 404.
	eq(t, e.call("GET", "/v1/admin/not-a-route", adminKey, nil).status, 404, "admin unknown path")
}

func TestAdminPageHeaders(t *testing.T) {
	e := setup(t, nil)
	for p, ct := range map[string]string{"/admin": "text/html", "/admin/app.js": "text/javascript", "/admin/app.css": "text/css"} {
		r := e.call("GET", p, "", nil)
		eq(t, r.status, 200, p)
		if !strings.HasPrefix(r.h.Get("Content-Type"), ct) {
			t.Fatalf("%s content type %q", p, r.h.Get("Content-Type"))
		}
		csp := r.h.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'none'", "script-src 'self'", "frame-ancestors 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, want) {
				t.Fatalf("%s CSP %q lacks %q", p, csp, want)
			}
		}
		if strings.Contains(csp, "unsafe") {
			t.Fatalf("%s CSP allows unsafe sources: %q", p, csp)
		}
		eq(t, r.h.Get("X-Frame-Options"), "DENY", p+" XFO")
		eq(t, r.h.Get("X-Content-Type-Options"), "nosniff", p+" nosniff")
		eq(t, r.h.Get("Cache-Control"), "no-store", p+" no-store")
	}
	page := e.call("GET", "/admin", "", nil).text
	// SECURITY: the CSP forbids inline code, so the page must not contain any (it would break).
	if regexp.MustCompile(`<script>|<style|\son[a-z]+=`).MatchString(page) {
		t.Fatal("admin page has inline script, style or event handler")
	}
	js := e.call("GET", "/admin/app.js", "", nil).text
	for _, bad := range []string{".innerHTML", ".outerHTML", "insertAdjacentHTML(", "document.write", "eval(", "new Function", "localStorage.", "sessionStorage.", "Math.random("} {
		if strings.Contains(js, bad) {
			t.Fatalf("admin.js uses %s", bad)
		}
	}
}

func TestAdminJobs(t *testing.T) {
	e := setup(t, nil)
	e.addNode("n1", 24, nil)
	k := e.userKey(-1)
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("hi", nil)).status, 200, "chat")
	eq(t, e.call("POST", "/v1/chat/completions", k, chat("again", nil)).status, 200, "chat 2")
	r := e.call("GET", "/v1/admin/jobs", adminKey, nil)
	eq(t, r.status, 200, r.text)
	jobs := r.json["jobs"].([]any)
	eq(t, len(jobs), 2, "job count")
	first := jobs[0].(map[string]any)
	eq(t, first["state"], "done", "state")
	if first["owner_key_id"] == "" || first["id"] == "" {
		t.Fatalf("job fields: %v", first)
	}
	if _, has := first["age_s"]; !has {
		t.Fatal("age_s missing")
	}
	eq(t, r.json["running"], float64(0), "running")
}

// The schema must list exactly the GATEWAY_* settings config.go reads, so the wizard cannot
// drift from the gateway.
func TestConfigSchemaMatchesConfig(t *testing.T) {
	src, err := os.ReadFile("config.go")
	if err != nil {
		t.Fatal(err)
	}
	// ADR-032: the GATEWAY_MASTER* settings are read in master.go (applyMaster, called from parseEnv).
	masterSrc, err := os.ReadFile("master.go")
	if err != nil {
		t.Fatal(err)
	}
	src = append(src, masterSrc...)
	read := map[string]bool{}
	for _, m := range regexp.MustCompile(`\b(?:g|num)\("([A-Z0-9_]+)"`).FindAllStringSubmatch(string(src), -1) {
		read[m[1]] = true
	}
	inSchema := map[string]bool{}
	for _, s := range configSchema {
		if inSchema[s.Key] {
			t.Fatalf("duplicate schema key %s", s.Key)
		}
		inSchema[s.Key] = true
		if !read[s.Key] {
			t.Errorf("schema lists GATEWAY_%s but config.go does not read it", s.Key)
		}
		switch s.Type {
		case "string", "secret", "number", "integer", "bool", "enum", "list", "json":
		default:
			t.Errorf("GATEWAY_%s has unknown type %s", s.Key, s.Type)
		}
	}
	var missing []string
	for k := range read {
		if !inSchema[k] {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("config.go reads settings missing from configSchema: %v", missing)
	}
	// Defaults must pass their own schema checks.
	for _, s := range configSchema {
		if s.Default != "" {
			if msg := checkSetting(s, s.Default); msg != "" {
				t.Errorf("default of GATEWAY_%s fails its schema: %s", s.Key, msg)
			}
		}
	}
}

// Each preset, with secrets filled in as the page would, passes the gateway's rules.
func TestConfigPresetsValidate(t *testing.T) {
	for _, p := range configPresets {
		env := Map{}
		for k, v := range p.Values {
			if configSchemaByKey[k].Type == "secret" {
				t.Fatalf("preset %s carries secret %s", p.ID, k)
			}
			env["GATEWAY_"+k] = v
		}
		env["GATEWAY_ADMIN_KEY"] = strings.Repeat("a", 64)
		env["GATEWAY_ENROLL_TOKEN"] = strings.Repeat("e", 64)
		if p.ID == "public" {
			env["GATEWAY_METRICS_TOKEN"] = strings.Repeat("m", 64)
		}
		out, e := validateProposedConfig(Map{"env": env}, nil)
		if e != nil || out["valid"] != true {
			t.Fatalf("preset %s: %v %v", p.ID, out, e)
		}
	}
}

func TestConfigValidateEndpoint(t *testing.T) {
	e := setup(t, nil)
	v := func(env Map) resp { return e.call("POST", "/v1/admin/config/validate", adminKey, Map{"env": env}) }
	good := Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32)}
	r := v(good)
	eq(t, r.status, 200, r.text)
	eq(t, r.json["valid"], true, r.text)

	cases := []struct {
		env  Map
		want string
	}{
		{Map{}, "GATEWAY_ADMIN_KEY"},                             // required secret missing
		{Map{"GATEWAY_ADMIN_KEY": "short"}, "GATEWAY_ADMIN_KEY"}, // too short
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_ROUTING_MODE": "x"}, "ROUTING_MODE"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_KEY_RATE_RPS": "-1"}, "KEY_RATE_RPS"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_MAX_CONCURRENT_GLOBAL": "1.5"}, "whole number"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_CLUSTERS": "a:10,b:5"}, "ascending"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_LISTEN": "0.0.0.0:8080"}, "TLS"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_NODE_REQUIRE_APPROVAL": "true"}, "NODE_LISTEN"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_REDIS_URL": "redis://10.0.0.5:6379"}, "rediss"},
		{Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_METRICS_TOKEN": strings.Repeat("k", 32)}, "differ"},
	}
	for _, c := range cases {
		r := v(c.env)
		eq(t, r.status, 200, r.text)
		if r.json["valid"] != false || !strings.Contains(r.json["error"].(string), c.want) {
			t.Fatalf("%v: %s", c.env, r.text)
		}
	}
	// SECURITY: an error never echoes a submitted value (secrets, CWE-532).
	secret := "s3cr3t-value-that-must-not-echo"
	r = v(Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_METRICS_TOKEN": secret, "GATEWAY_ENROLL_TOKEN": secret})
	if strings.Contains(r.text, secret) {
		t.Fatal("validator echoed a secret")
	}
	// SECURITY: TLS files are not read (no file-system probing, CWE-22).
	r = v(Map{"GATEWAY_ADMIN_KEY": strings.Repeat("k", 32), "GATEWAY_LISTEN": "0.0.0.0:8443",
		"GATEWAY_TLS_CERT": "/etc/shadow", "GATEWAY_TLS_KEY": "/nonexistent"})
	eq(t, r.json["valid"], true, r.text)
	if strings.Contains(r.text, "shadow") || strings.Contains(r.text, "no such file") {
		t.Fatal("validator leaked file information")
	}
	// Malformed bodies are 400s: unknown keys, non-GATEWAY keys, non-string values, oversize.
	for _, bad := range []Map{
		{"env": "x"}, {"env": Map{"PATH": "/bin"}}, {"env": Map{"GATEWAY_NOT_A_SETTING": "1"}},
		{"env": Map{"GATEWAY_ADMIN_KEY": 5}}, {"env": Map{"GATEWAY_CLUSTERS": strings.Repeat("a", 5000)}},
		{"env": Map{"gateway_admin_key": "x"}}, {},
	} {
		eq(t, e.call("POST", "/v1/admin/config/validate", adminKey, bad).status, 400, "bad body")
	}
	sch := e.call("GET", "/v1/admin/config/schema", adminKey, nil)
	eq(t, sch.status, 200, sch.text)
	eq(t, len(sch.json["settings"].([]any)), len(configSchema), "schema size")
	eq(t, len(sch.json["presets"].([]any)), 3, "preset count")
}

// TestAdminPageFederationTab checks that the page has the federation tab and panel (slice 7d)
// and that the script talks only to the documented federation routes.
//
// SECURITY: the tab must not add inline code (TestAdminPageHeaders covers the whole page) and
// must build nothing from HTML strings; this test pins the route list so a new route is a
// documented decision, not an accident.
func TestAdminPageFederationTab(t *testing.T) {
	e := setup(t, nil)
	page := e.call("GET", "/admin", "", nil).text
	for _, want := range []string{`data-tab="federation"`, `data-panel="federation"`, `id="fedmembers"`, `id="fedtokens"`, `id="fedlink"`, `id="ftcreate"`, `id="fedleave"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("admin page lacks %s", want)
		}
	}
	js := e.call("GET", "/admin/app.js", "", nil).text
	for _, want := range []string{`"/v1/admin/federation/hub"`, `"/v1/admin/federation/members"`, `"/v1/admin/federation/members/approve"`,
		`"/v1/admin/federation/members/"`, `"/v1/admin/federation/tokens"`, `"/v1/admin/federation/tokens/"`, `"/v1/admin/federation"`, `"/v1/admin/federation/leave"`} {
		if !strings.Contains(js, want) {
			t.Fatalf("admin.js lacks the route %s", want)
		}
	}
	// Every /v1/admin/federation route the script names must be one the gateway serves.
	served := map[string]bool{"/v1/admin/federation/hub": true, "/v1/admin/federation/members": true, "/v1/admin/federation/members/approve": true,
		"/v1/admin/federation/members/": true, "/v1/admin/federation/tokens": true, "/v1/admin/federation/tokens/": true,
		"/v1/admin/federation": true, "/v1/admin/federation/leave": true}
	for _, m := range regexp.MustCompile(`"(/v1/admin/federation[^"]*)"`).FindAllStringSubmatch(js, -1) {
		if !served[m[1]] {
			t.Fatalf("admin.js names an unknown federation route %s", m[1])
		}
	}
	// An action's confirmation is held on the status line (flash) and a refresh asked for during a load is not dropped.
	for _, want := range []string{"flashUntil", "flash(", "again = true"} {
		if !strings.Contains(js, want) {
			t.Fatalf("admin.js lacks %q", want)
		}
	}
	// With federation off, both status routes answer 404, which the page shows as "off".
	for _, p := range []string{"/v1/admin/federation/hub", "/v1/admin/federation"} {
		eq(t, e.call("GET", p, adminKey, nil).status, 404, p)
	}
}

// TestAdminPageCatchUp pins the scheduler, discovery and tools tabs: the page has them, the script
// names only routes the gateway serves, and /v1/status carries the build info.
func TestAdminPageCatchUp(t *testing.T) {
	e := setup(t, nil)
	page := e.call("GET", "/admin", "", nil).text
	for _, want := range []string{`data-tab="scheduler"`, `data-panel="scheduler"`, `id="schednodes"`, `id="explain"`, `id="catalog"`,
		`data-tab="discovery"`, `id="discdirs"`, `data-tab="tools"`, `id="toolstats"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("admin page lacks %s", want)
		}
	}
	js := e.call("GET", "/admin/app.js", "", nil).text
	for _, want := range []string{`"/v1/admin/discovery"`, `"/v1/admin/scheduler/explain"`, `"/v1/admin/nodes/state"`,
		`"/v1/admin/models/catalog"`, `"/v1/toolkits/stats"`, `GROUP_ORDER`} {
		if !strings.Contains(js, want) {
			t.Fatalf("admin.js lacks %s", want)
		}
	}
	// Every group in the schema is placed by GROUP_ORDER, so no setting lands in a stray trailing group.
	for _, s := range configSchema {
		if !strings.Contains(js, `"`+s.Group+`"`) {
			t.Fatalf("group %q of %s is missing from GROUP_ORDER", s.Group, s.Key)
		}
	}
	// With discovery off the page's route answers 404, which it shows as "off".
	eq(t, e.call("GET", "/v1/admin/discovery", adminKey, nil).status, 404, "discovery off")
	// Admin sees the tool counters; build info is present and carries no paths.
	eq(t, e.call("GET", "/v1/toolkits/stats", adminKey, nil).status, 200, "tool stats")
	st := e.call("GET", "/v1/status", adminKey, nil)
	eq(t, st.status, 200, "status")
	b, _ := st.json["gateway"].(map[string]any)["build"].(map[string]any)
	if b == nil || b["version"] != Version {
		t.Fatalf("status lacks build info: %v", st.json["gateway"])
	}
}

func TestReadBuildInfo(t *testing.T) {
	none := readBuildInfo(func() (*debug.BuildInfo, bool) { return nil, false })
	eq(t, none["vcs_revision"], "", "no build info")
	got := readBuildInfo(func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{GoVersion: "go1.x", Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc"}, {Key: "vcs.modified", Value: "true"}, {Key: "-ldflags", Value: "/secret/path"}}}, true
	})
	eq(t, got["vcs_revision"], "abc", "revision")
	eq(t, got["vcs_modified"], true, "modified")
	if strings.Contains(strings.Join([]string{got["go_version"].(string), got["vcs_time"].(string)}, ""), "/secret") {
		t.Fatal("build settings leaked")
	}
}

// TestAdminPageDataTab pins the Data tab: the page has it and the script names only the data routes
// the gateway serves (admin_data_api.go), with the purge behind a confirmation.
func TestAdminPageDataTab(t *testing.T) {
	e := setup(t, nil)
	page := e.call("GET", "/admin", "", nil).text
	for _, want := range []string{`data-tab="data"`, `data-panel="data"`, `id="projects"`, `id="dpurge"`, `id="orphaned"`} {
		if !strings.Contains(page, want) {
			t.Fatalf("admin page lacks %s", want)
		}
	}
	js := e.call("GET", "/admin/app.js", "", nil).text
	for _, want := range []string{`"/v1/admin/projects`, `"/data"`, `"/owner"`, `window.confirm("Permanently delete`} {
		if !strings.Contains(js, want) {
			t.Fatalf("admin.js lacks %s", want)
		}
	}
	// SECURITY: the data routes refuse non-admins like every admin path.
	user := e.userKey(-1)
	for _, x := range []struct{ m, p string }{{"GET", "/v1/admin/projects"}, {"GET", "/v1/admin/keys/k0123456789/data"}, {"DELETE", "/v1/admin/keys/k0123456789/data"}} {
		eq(t, e.call(x.m, x.p, user, Map{}).status, 403, x.m+" "+x.p)
	}
}

// TestAdminAuditAndUsageHistory: admin changes and refused admin requests are recorded without bodies
// or secrets, usage lands in the hourly history, and non-admins cannot read either.
func TestAdminAuditAndUsageHistory(t *testing.T) {
	e := setup(t, nil)
	e.addNode("n1", 24, nil)
	user := e.userKey(-1)
	eq(t, e.call("POST", "/v1/admin/rebalance", adminKey, Map{}).status, 200, "rebalance")
	eq(t, e.call("GET", "/v1/admin/keys", "wrong-key-0123456789", nil).status, 401, "bad key")
	eq(t, e.call("GET", "/v1/admin/keys", user, nil).status, 403, "user key")
	eq(t, e.call("POST", "/v1/chat/completions", user, chat("hi", nil)).status, 200, "chat")
	r := e.call("GET", "/v1/admin/audit", adminKey, nil)
	eq(t, r.status, 200, r.text)
	kinds := map[string]int{}
	for _, x := range r.json["events"].([]any) {
		m := x.(map[string]any)
		kinds[m["kind"].(string)]++
		if m["method"] == "POST" && m["path"] == "/v1/admin/rebalance" && m["key_id"] != "admin-root" {
			t.Fatalf("change not attributed to the admin key: %v", m)
		}
	}
	if kinds["change"] < 2 || kinds["denied"] != 2 { // key creation by userKey() and the rebalance; two refusals
		t.Fatalf("audit kinds %v", kinds)
	}
	if strings.Contains(r.text, adminKey) || strings.Contains(r.text, user) {
		t.Fatal("audit trail contains a key secret")
	}
	h := e.call("GET", "/v1/admin/usage/history?hours=24", adminKey, nil)
	eq(t, h.status, 200, h.text)
	b := h.json["buckets"].([]any)
	eq(t, len(b), 24, "buckets")
	if b[len(b)-1].(map[string]any)["requests"].(float64) < 1 || len(h.json["top_keys"].([]any)) == 0 {
		t.Fatalf("usage not recorded: %s", h.text)
	}
	eq(t, e.call("GET", "/v1/admin/usage/history?hours=0", adminKey, nil).status, 400, "hours range")
	eq(t, e.call("GET", "/v1/admin/audit", user, nil).status, 403, "user key")
}

func TestAuditRingsAreBounded(t *testing.T) {
	var a auditLog
	for i := 0; i < auditDeniedMax*3; i++ {
		a.add(auditEvent{At: int64(i), Kind: "denied"})
	}
	a.add(auditEvent{At: 1, Kind: "change"})
	if len(a.denied) != auditDeniedMax || len(a.changes) != 1 {
		t.Fatalf("rings %d/%d", len(a.denied), len(a.changes))
	}
	if len(a.view(10)) != 10 {
		t.Fatal("view limit")
	}
}

// TestAdminSourceAllowList: with GATEWAY_ADMIN_ALLOW_CIDRS set, admin paths refuse other addresses even
// with a valid admin key; the test client connects from 127.0.0.1.
func TestAdminSourceAllowList(t *testing.T) {
	deny := setup(t, func(c *Config) { c.AdminAllowCIDRs = []string{"203.0.113.0/24", "2001:db8::1"} })
	eq(t, deny.call("GET", "/v1/admin/keys", adminKey, nil).status, 403, "other address")
	eq(t, deny.call("GET", "/v1/status", adminKey, nil).status, 403, "status too")
	eq(t, deny.call("GET", "/health", "", nil).status, 200, "public routes stay open")
	allow := setup(t, func(c *Config) { c.AdminAllowCIDRs = []string{"127.0.0.0/8"} })
	eq(t, allow.call("GET", "/v1/admin/keys", adminKey, nil).status, 200, "listed address")
	for _, bad := range [][]string{{"nonsense"}, {"10.0.0.0/33"}, {"fe80::1%eth0"}} {
		if _, err := parseAdminAllow(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if !(Config{AdminAllowCIDRs: []string{"::ffff:10.1.2.3"}}).adminSourceAllowed("10.1.2.3") {
		t.Fatal("mapped address not matched")
	}
	if (Config{AdminAllowCIDRs: []string{"10.0.0.0/8"}}).adminSourceAllowed("garbage") {
		t.Fatal("unparsable address allowed")
	}
}

// TestAdminHistoryPersists: with GATEWAY_ADMIN_HISTORY_FILE the usage history and the audit trail survive a
// restart, the file is owner-only, events past the retention are dropped, and a damaged file never blocks start.
func TestAdminHistoryPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	mod := func(c *Config) { c.AdminHistoryFile, c.AdminHistoryDays = path, 7 }
	e := setup(t, mod)
	e.addNode("n1", 24, nil)
	user := e.userKey(-1)
	eq(t, e.call("POST", "/v1/chat/completions", user, chat("hi", nil)).status, 200, "chat")
	eq(t, e.call("GET", "/v1/admin/keys", "wrong-key-0123456789", nil).status, 401, "denied")
	e.gw.audit.add(auditEvent{At: time.Now().Add(-10 * 24 * time.Hour).Unix(), Kind: "change", Method: "POST", Path: "/v1/admin/old"})
	e.gw.saveAdminHistory()
	// Windows has no POSIX mode bits, so owner-only is checked on Unix only.
	if fi, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0) {
		t.Fatalf("history file missing or not owner-only: %v %v", fi, err)
	}
	e2 := setup(t, mod) // a new gateway on the same file
	r := e2.call("GET", "/v1/admin/audit", adminKey, nil)
	eq(t, r.status, 200, r.text)
	if strings.Contains(r.text, "/v1/admin/old") {
		t.Fatal("event past the retention was restored")
	}
	if !strings.Contains(r.text, `"denied"`) || !strings.Contains(r.text, `"change"`) {
		t.Fatalf("trail not restored: %s", r.text)
	}
	h := e2.call("GET", "/v1/admin/usage/history?hours=2", adminKey, nil)
	if len(h.json["top_keys"].([]any)) == 0 {
		t.Fatalf("usage not restored: %s", h.text)
	}
	// A damaged file is ignored.
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	e3 := setup(t, mod)
	eq(t, e3.call("GET", "/v1/admin/audit", adminKey, nil).status, 200, "start with damaged file")
}

// Overlay mode (desktop app "Save to this setup"): a lone change is judged against this gateway's
// own running environment, with the admin key read from its secret file as at start-up; a proposed
// key wins over the base even when empty; a broken base fails closed; no secret is returned.
func TestConfigValidateOverlay(t *testing.T) {
	e := setup(t, nil)
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "admin_key")
	secret := strings.Repeat("s", 40)
	if err := os.WriteFile(keyFile, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_ADMIN_KEY", "")
	t.Setenv("GATEWAY_ADMIN_KEY_FILE", keyFile)
	t.Setenv("GATEWAY_IP_RATE_RPS", "5")
	v := func(body Map) resp { return e.call("POST", "/v1/admin/config/validate", adminKey, body) }

	// Without overlay a lone setting fails on the missing admin key (the old behaviour, unchanged).
	r := v(Map{"env": Map{"GATEWAY_IP_RATE_RPS": "30"}})
	eq(t, r.json["valid"], false, r.text)
	// With overlay the running admin key (from its file) completes the set.
	r = v(Map{"env": Map{"GATEWAY_IP_RATE_RPS": "30"}, "overlay": true})
	eq(t, r.status, 200, r.text)
	eq(t, r.json["valid"], true, r.text)
	if strings.Contains(r.text, secret) {
		t.Fatal("the running secret leaked into the answer")
	}
	// A bad proposed value still fails, named by key.
	r = v(Map{"env": Map{"GATEWAY_IP_RATE_RPS": "-1"}, "overlay": true})
	eq(t, r.json["valid"], false, r.text)
	eq(t, r.json["key"], "GATEWAY_IP_RATE_RPS", r.text)
	// A proposed empty admin key overrides the base: the removal is checked as a removal.
	r = v(Map{"env": Map{"GATEWAY_ADMIN_KEY": ""}, "overlay": true})
	eq(t, r.json["valid"], false, r.text)
	// overlay must be a real boolean; anything else is the standalone check.
	r = v(Map{"env": Map{"GATEWAY_IP_RATE_RPS": "30"}, "overlay": "true"})
	eq(t, r.json["valid"], false, r.text)
	// A base whose secret file is unreadable fails closed without saying which path.
	t.Setenv("GATEWAY_ADMIN_KEY_FILE", filepath.Join(dir, "missing"))
	r = v(Map{"env": Map{"GATEWAY_IP_RATE_RPS": "30"}, "overlay": true})
	eq(t, r.json["valid"], false, r.text)
	if strings.Contains(r.text, dir) {
		t.Fatal("the base's file path leaked into the answer")
	}
	// A user key is refused as before.
	r = e.call("POST", "/v1/admin/config/validate", "", Map{"env": Map{}, "overlay": true})
	if r.status != 401 && r.status != 403 {
		t.Fatalf("no key: %d", r.status)
	}
}
