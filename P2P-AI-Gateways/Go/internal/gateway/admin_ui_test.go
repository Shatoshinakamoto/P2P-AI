// admin_ui_test.go: tests for the admin GUI routes (admin_ui.go): deny-by-default admin paths,
// strict page headers, the admin job list, the config schema/preset drift check and the
// config validator's malicious-input handling.
package gateway

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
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
		{"POST", "/api/pull"},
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
		out, e := validateProposedConfig(Map{"env": env})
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
