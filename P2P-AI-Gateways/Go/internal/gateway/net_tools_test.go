// net_tools_test.go covers the web toolkit (net_tools.go) with the fake node of
// node_attach_test.go, which verifies the gateway's signature on every command it is sent.
//
// What it checks: the address rules (public names only, no address in any spelling, no
// credentials, no other port) and that their messages never repeat the input; the "net"
// capability record (a runner that is not confined to the egress proxy is not used); the settings
// (off by default, the host list has no wildcard); the tool route (deny by default, the signed
// web_fetch command, the answer built from a node's result, hostile and failing answers, trust
// levels); and agent runs: a host the operator listed runs at once, a new host waits for the
// owner and is then approved for that run only, a rejected host is not, a bad address never
// reaches a node, and a run that holds web content gets no automatic approval.
package gateway

import (
	"regexp"
	"strings"
	"sync"
	"testing"
)

// webNode answers web_fetch and web_browse like a node with a web runner (or as reply says) and
// passes every other command to a toolNode.
type webNode struct {
	tn    *toolNode
	f     *fakeNode
	mu    sync.Mutex
	reqs  []Map
	kinds []string           // the command type of each entry of reqs
	reply func(body Map) Map // nil: an honest page; a nil answer: never answer
}

func (w *webNode) handle(cmd Map) {
	kind, _ := cmd["type"].(string)
	if kind != "web_fetch" && kind != "web_browse" {
		w.tn.handle(cmd)
		return
	}
	cid := cmd["command_id"].(string)
	body := cmd[kind].(Map)
	w.mu.Lock()
	w.reqs = append(w.reqs, body)
	w.kinds = append(w.kinds, kind)
	reply := w.reply
	w.mu.Unlock()
	go func() {
		res := honestPage(body)
		if kind == "web_browse" {
			res = honestSnapshot(body)
		}
		if reply != nil {
			res = reply(body)
		}
		if res == nil {
			return
		}
		res["command_id"] = cid
		w.f.post("/v1/node/command_result", w.f.token, res)
	}()
}

func (w *webNode) count() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.reqs)
}

func (w *webNode) last() Map {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reqs[len(w.reqs)-1]
}

func (w *webNode) set(reply func(body Map) Map) {
	w.mu.Lock()
	w.reply = reply
	w.mu.Unlock()
}

const pageText = "PAGE-TEXT-5d1e says hello."

// honestPage is a web runner's answer for body.
func honestPage(body Map) Map {
	return Map{"ok": true, "result": Map{"url": body["url"], "status": 200.0, "content_type": "text/html", "title": "Example page",
		"text": pageText, "bytes": 26.0, "truncated": false,
		"links": []any{Map{"url": "https://example.org/next", "text": "Next"}}}}
}

// netRecord is the "net" capability of a node whose web runner is confined to the egress proxy.
func netRecord() Map {
	return Map{"version": "0.1.0", "network": "internal", "tools": []any{"web_fetch"},
		"limits": Map{"max_body_bytes": 2097152.0, "max_concurrent": 4.0, "max_links": 40.0, "max_redirects": 5.0,
			"max_text_bytes": 204800.0, "max_url_bytes": 2048.0, "timeout_s": 20.0}}
}

// webSetup attaches a node with record as its net capability and copies a project to it.
func webSetup(t *testing.T, mode string, record Map, mod func(*Config)) (*attachEnv, *webNode, string, string, string) {
	t.Helper()
	ae := agentEnv(t, func(c *Config) {
		c.NetTools = mode
		if mod != nil {
			mod(c)
		}
	})
	f := newFakeNode(t, ae)
	wn := &webNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	caps := toolCaps(false)
	if record != nil {
		caps["net"] = record
	}
	f.extraCaps, f.onCmd = caps, wn.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	owner, viewer, pid := copiedProject(t, ae)
	newScript(f) // a run without a script gets no model step by accident
	return ae, wn, owner, viewer, pid
}

// webEntry returns the web_fetch entry of the project's tool list, or nil when it is not listed.
func webEntry(t *testing.T, ae *attachEnv, key, pid string) map[string]any {
	t.Helper()
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", key, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["name"] == "web_fetch" {
			return e
		}
	}
	return nil
}

func structuredOf(t *testing.T, r resp) map[string]any {
	t.Helper()
	s, _ := r.json["structured"].(map[string]any)
	if s == nil {
		t.Fatalf("no structured result: %s", r.text)
	}
	return s
}

func TestNetCheckURL(t *testing.T) {
	good := []struct{ in, out, host string }{
		{"https://docs.python.org/3/", "https://docs.python.org/3/", "docs.python.org"},
		{"http://example.org", "http://example.org", "example.org"},
		{"HTTPS://Example.ORG/Path?q=1#frag", "https://Example.ORG/Path?q=1", "example.org"},
		{"https://example.org:443/", "https://example.org:443/", "example.org"},
		{"http://example.org:80/x", "http://example.org:80/x", "example.org"},
		{"https://example.org./", "https://example.org./", "example.org"},
		{"https://xn--bcher-kva.example/", "https://xn--bcher-kva.example/", "xn--bcher-kva.example"},
		{"https://1.2.3.4.example.org/", "https://1.2.3.4.example.org/", "1.2.3.4.example.org"},
	}
	for _, c := range good {
		out, host, e := netCheckURL(c.in)
		if e != nil || out != c.out || host != c.host {
			t.Errorf("%q: got %q %q %v", c.in, out, host, e)
		}
	}
	// The example shown to small models (agent_examples.go) is an address this check accepts.
	if _, _, e := netCheckURL(agentToolExamples["web_fetch"]["url"]); e != nil {
		t.Errorf("the example address is refused: %s", e.msg)
	}
	const marker = "MARKER-9a7c"
	bad := []any{
		nil, 42.0, "", "https://example.org/" + strings.Repeat("a", 3000),
		"ftp://example.org/", "file:///etc/passwd", "javascript:alert(1)", "mailto:x@example.org", "//example.org/", "example.org/x",
		"https://user:" + marker + "@example.org/", "https://example.org:8443/", "http://example.org:443/", "https://example.org:80/",
		// SECURITY: addresses in every spelling, and names that never belong to the public internet (CWE-918).
		"https://127.0.0.1/", "https://[::1]/", "https://[::ffff:10.0.0.1]/", "https://2130706433/", "https://0x7f.0x0.0x0.0x1/",
		"https://127.1/", "https://10.0.0.5/admin", "https://192.168.1.1/", "https://169.254.169.254/latest/meta-data/",
		"https://localhost/", "https://intranet/", "https://printer.local/", "https://nas.lan/", "https://svc.internal/",
		"https://app.localhost/", "https://router.home.arpa/", "https://example.123/",
		"https://exa_mple.org/", "https://-bad.example.org/", "https://example..org/", "https:///path",
		"https://example.org/ " + marker, "https://exa\nmple.org/", "https://example.org/\x7f", "https://example.org\\@evil.example/",
	}
	for _, c := range bad {
		out, host, e := netCheckURL(c)
		if e == nil || e.status != 400 || out != "" || host != "" {
			t.Errorf("%q was accepted: %q %q", c, out, host)
			continue
		}
		// SECURITY: the message is a fixed sentence and never repeats the input (CWE-209).
		if strings.Contains(e.msg, marker) || strings.Contains(e.msg, "example") && !strings.Contains(e.msg, "docs.python.org") {
			t.Errorf("%q: the message repeats the input: %s", c, e.msg)
		}
	}
}

func TestParseNetCaps(t *testing.T) {
	if c, err := parseNetCaps(nil); c != nil || err != nil {
		t.Fatalf("absent record: %v %v", c, err)
	}
	c, err := parseNetCaps(netRecord())
	if err != nil || c.Version != "0.1.0" || c.TimeoutS != 20 {
		t.Fatalf("valid record: %+v %v", c, err)
	}
	huge := netRecord()
	huge["limits"] = Map{"timeout_s": 1e9}
	if c, err := parseNetCaps(huge); err != nil || c.TimeoutS != 60 {
		t.Fatalf("a node's timeout is clamped: %+v %v", c, err)
	}
	none := netRecord()
	delete(none, "limits")
	if c, err := parseNetCaps(none); err != nil || c.TimeoutS != 20 {
		t.Fatalf("no limits: %+v %v", c, err)
	}
	for name, mod := range map[string]func(Map){
		// SECURITY: a runner with a route of its own to the outside is refused (NIST SC-7).
		"network direct":  func(m Map) { m["network"] = "direct" },
		"network missing": func(m Map) { delete(m, "network") },
		"network none":    func(m Map) { m["network"] = "none" },
		"no tools":        func(m Map) { delete(m, "tools") },
		"other tools":     func(m Map) { m["tools"] = []any{"web_search"} },
		"tools a string":  func(m Map) { m["tools"] = "web_fetch" },
		"bad version":     func(m Map) { m["version"] = "1.0; rm -rf" },
		"no version":      func(m Map) { delete(m, "version") },
	} {
		m := netRecord()
		mod(m)
		if c, err := parseNetCaps(m); c != nil || err == nil {
			t.Errorf("%s: accepted %+v", name, c)
		} else if strings.Contains(err.Error(), "rm -rf") {
			t.Errorf("%s: the error repeats the value: %v", name, err)
		}
	}
	if c, err := parseNetCaps("internal"); c != nil || err == nil {
		t.Fatal("a record that is not an object was accepted")
	}
}

// The built-in web runner without its sandbox (ADR-057 NB7) reports network "unconfined": refused by default,
// accepted and marked only with GATEWAY_NET_ACCEPT_UNCONFINED.
func TestParseNetCapsUnconfined(t *testing.T) {
	m := netRecord()
	m["network"] = "unconfined"
	if c, err := parseNetCaps(m); c != nil || err == nil {
		t.Fatalf("unconfined accepted by default: %+v", c)
	}
	c, err := parseNetCapsOpt(m, true)
	if err != nil || c == nil || !c.Unconfined {
		t.Fatalf("opt-in: %+v %v", c, err)
	}
	if c, _ := parseNetCapsOpt(netRecord(), true); c == nil || c.Unconfined {
		t.Fatalf("an internal runner must not be marked unconfined: %+v", c)
	}
	m["network"] = "direct"
	if c, err := parseNetCapsOpt(m, true); c != nil || err == nil {
		t.Fatal("direct accepted with the unconfined opt-in")
	}
	cfg, err := parseEnv(func(k string) string {
		if k == "GATEWAY_NET_ACCEPT_UNCONFINED" {
			return "true"
		}
		return ""
	})
	if err != nil || !cfg.NetAcceptUnconfined {
		t.Fatalf("GATEWAY_NET_ACCEPT_UNCONFINED=true not read: %v", err)
	}
}

func TestNetConfig(t *testing.T) {
	hosts, err := parseNetAllowedHosts(" Docs.Python.org, .golang.org,,docs.python.org ,pkg.go.dev")
	if err != nil || strings.Join(hosts, " ") != ".golang.org docs.python.org pkg.go.dev" {
		t.Fatalf("host list: %v %v", hosts, err)
	}
	if hosts, err := parseNetAllowedHosts(""); err != nil || len(hosts) != 0 {
		t.Fatalf("empty list: %v %v", hosts, err)
	}
	// SECURITY: no wildcard for everything, no addresses, no local names, no URLs (CWE-183).
	for _, bad := range []string{"*", "*.example.org", ".", "..", ".org", "org", "10.0.0.1", ".10.0.0.1", "localhost", ".local", "printer.local",
		"http://example.org", "example.org/path", "example.org:443", "exa mple.org", "ok.example.org,*"} {
		if hosts, err := parseNetAllowedHosts(bad); err == nil {
			t.Errorf("%q was accepted: %v", bad, hosts)
		}
	}
	many := make([]string, 0, 257)
	for i := 0; i < 257; i++ {
		many = append(many, "h"+strings.Repeat("a", i%20)+strings.Repeat("b", i/20)+".example.org")
	}
	if _, err := parseNetAllowedHosts(strings.Join(many, ",")); err == nil {
		t.Error("257 entries were accepted")
	}
	g := &Gateway{Cfg: Config{NetAllowedHosts: hosts}}
	for host, want := range map[string]bool{"docs.python.org": true, "python.org": false, "evil-docs.python.org": false,
		"golang.org": true, "pkg.golang.org": true, "a.b.golang.org": true, "evilgolang.org": false, "golang.org.evil.example": false,
		"pkg.go.dev": true, "go.dev": false, "": false} {
		if got := g.netHostAllowed(host); got != want {
			t.Errorf("netHostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
	for role, want := range map[string]map[string]bool{"off": {"admin": false, "user": false}, "admin": {"admin": true, "user": false},
		"all": {"admin": true, "user": true}, "": {"admin": false, "user": false}} {
		g := &Gateway{Cfg: Config{NetTools: role}}
		for r, allowed := range want {
			if got := g.netAllowed(&APIKey{Role: r}); got != allowed {
				t.Errorf("GATEWAY_NET_TOOLS=%q, %s key: %v, want %v", role, r, got, allowed)
			}
		}
		if g.netAllowed(nil) {
			t.Errorf("GATEWAY_NET_TOOLS=%q allowed a call without a key", role)
		}
	}
	base := func() *Config {
		return &Config{NetTools: "all", NodeListen: "127.0.0.1:0", WorkspaceTools: true, NetMaxTextBytes: 65536}
	}
	if err := validNetConfig(base()); err != nil {
		t.Fatalf("valid settings: %v", err)
	}
	for name, mod := range map[string]func(*Config){
		"unknown mode":       func(c *Config) { c.NetTools = "yes" },
		"empty mode":         func(c *Config) { c.NetTools = "" },
		"no node listener":   func(c *Config) { c.NodeListen = "" },
		"no workspace tools": func(c *Config) { c.WorkspaceTools = false },
		"text cap too small": func(c *Config) { c.NetMaxTextBytes = 100 },
		"text cap too large": func(c *Config) { c.NetMaxTextBytes = 2 << 20 },
		"bad host entry":     func(c *Config) { c.NetAllowedHosts = []string{"docs.python.org", "*"} },
	} {
		c := base()
		mod(c)
		if err := validNetConfig(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Off is valid without the other settings, and the list is stored normalised.
	off := &Config{NetTools: "off", NetMaxTextBytes: 65536, NetAllowedHosts: []string{"B.example.org", "a.example.org", "b.example.org"}}
	if err := validNetConfig(off); err != nil || strings.Join(off.NetAllowedHosts, " ") != "a.example.org b.example.org" {
		t.Fatalf("off: %v %v", err, off.NetAllowedHosts)
	}
}

// TestWebFetchDenyByDefault: with GATEWAY_NET_TOOLS off (the default) the toolkit is not listed,
// cannot be named in a run and is refused when called; "admin" refuses user keys. Nothing reaches
// a node in either case.
func TestWebFetchDenyByDefault(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "off", netRecord(), nil)
	if e := webEntry(t, ae, owner, pid); e != nil {
		t.Fatalf("web_fetch is listed with the internet tools off: %v", e)
	}
	// SECURITY: MCP sessions have no approval path, so they never get the tool, whatever the switch says.
	allOn := &Gateway{Cfg: Config{NetTools: "all", WorkspaceTools: true}}
	if _, offered := mcpSessionTool(allOn, &mcpSession{Access: "write"}, "web_fetch"); offered || modelToolKindOK(toolKindNet) {
		t.Fatal("web_fetch is offered to MCP sessions")
	}
	body := Map{"arguments": Map{"url": "https://docs.python.org/3/"}}
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, body), 403, "off"); errCode(r) != "net_not_allowed" {
		t.Fatalf("off: %s", r.text)
	}
	if r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "web_fetch")), 400, "run, off"); errCode(r) != "unknown_tool" {
		t.Fatalf("run with the tool off: %s", r.text)
	}
	for _, kit := range mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits").json["data"].([]any) {
		if kit.(map[string]any)["name"] == netToolkit {
			t.Fatal("the web toolkit is in the registry view with the internet tools off")
		}
	}
	// The other tools are not affected.
	mustStatus(t, ae.call("POST", toolPath(pid, "read_file"), owner, Map{"arguments": Map{"path": "a.txt"}}), 200, "host tool")

	ae2, wn2, owner2, _, pid2 := webSetup(t, "admin", netRecord(), nil)
	if e := webEntry(t, ae2, owner2, pid2); e == nil || e["allowed"] != false || e["access"] != "net" || e["kind"] != toolKindNet {
		t.Fatalf("entry for a user key with admin mode: %v", e)
	}
	if r := mustStatus(t, ae2.call("POST", toolPath(pid2, "web_fetch"), owner2, body), 403, "admin mode, user key"); errCode(r) != "net_not_allowed" {
		t.Fatalf("admin mode: %s", r.text)
	}
	if r := mustStatus(t, ae2.call("POST", "/v1/agents/runs", owner2, runBody(pid2, "web_fetch")), 403, "run, admin mode"); errCode(r) != "net_not_allowed" {
		t.Fatalf("run in admin mode: %s", r.text)
	}
	if wn.count() != 0 || wn2.count() != 0 {
		t.Fatal("a web_fetch reached a node although the key may not use the internet tools")
	}
}

func TestWebFetchToolRoute(t *testing.T) {
	ae, wn, owner, viewer, pid := webSetup(t, "all", netRecord(), func(c *Config) { c.NetMaxTextBytes = 8192 })
	e := webEntry(t, ae, owner, pid)
	if e == nil || e["kind"] != toolKindNet || e["access"] != "net" || e["available"] != true || e["allowed"] != true || e["toolkit"] != netToolkit {
		t.Fatalf("list entry: %v", e)
	}
	// Reading the internet changes nothing in the project: a viewer may use it too.
	if v := webEntry(t, ae, viewer, pid); v == nil || v["allowed"] != true {
		t.Fatalf("list entry for a viewer: %v", v)
	}
	// The registry view names the class and the approval rule.
	found := false
	for _, kit := range mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits").json["data"].([]any) {
		k := kit.(map[string]any)
		if k["name"] != netToolkit {
			continue
		}
		var tool map[string]any
		for _, x := range k["tools"].([]any) {
			if x.(map[string]any)["name"] == "web_fetch" {
				tool = x.(map[string]any)
			}
		}
		found = k["kind"] == toolKindNet && k["version"] == netToolkitVersion && k["runner"] == true && tool != nil &&
			tool["access"] == "net" && tool["approval"] == "new_host" && tool["agent_runs"] == true
	}
	if !found {
		t.Fatal("the web toolkit is missing from /v1/toolkits or has the wrong class")
	}

	r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), viewer, Map{"arguments": Map{"url": "https://Docs.Python.org/3/#top"}}), 200, "fetch")
	// The signed command: the address without its fragment, no links, the caller's origin, a labelled request id.
	cmd := wn.last()
	if id, _ := cmd["request_id"].(string); !regexp.MustCompile(`^wf_[0-9a-f]{16}$`).MatchString(id) || len(cmd) != 4 ||
		cmd["url"] != "https://Docs.Python.org/3/" || cmd["links"] != false || cmd["origin"] != "public" {
		t.Fatalf("web_fetch command: %v", cmd)
	}
	s := structuredOf(t, r)
	if r.json["object"] != "workspace.tool_result" || r.json["tool"] != "web_fetch" || r.json["toolkit"] != netToolkit ||
		r.json["untrusted"] != true || r.json["is_error"] != false || r.json["project_id"] != pid {
		t.Fatalf("answer: %s", r.text)
	}
	if s["text"] != pageText || s["title"] != "Example page" || s["status"] != 200.0 || s["content_type"] != "text/html" ||
		s["url"] != "https://Docs.Python.org/3/" || s["truncated"] != false || s["notice"] != netNotice {
		t.Fatalf("page: %v", s)
	}
	if _, has := s["links"]; has {
		t.Fatalf("links were returned although not asked for: %v", s)
	}

	// links: true passes the wish on and returns clean links only.
	wn.set(func(body Map) Map {
		res := honestPage(body)
		res["result"].(Map)["links"] = []any{
			Map{"url": "https://example.org/a", "text": "A\nB\x07 C"},
			Map{"url": "javascript:alert(1)", "text": "script"},
			Map{"url": "https://example.org/ b", "text": "space"},
			Map{"url": 7.0}, "not an object",
			Map{"url": "http://example.org/c", "text": strings.Repeat("x", 500)},
		}
		return res
	})
	r = mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/", "links": true}}), 200, "links")
	if wn.last()["links"] != true {
		t.Fatalf("links wish not sent: %v", wn.last())
	}
	links := structuredOf(t, r)["links"].([]any)
	if len(links) != 2 || links[0].(map[string]any)["url"] != "https://example.org/a" || links[0].(map[string]any)["text"] != "A B  C" ||
		links[1].(map[string]any)["url"] != "http://example.org/c" || len(links[1].(map[string]any)["text"].(string)) != netMaxLinkTextBytes {
		t.Fatalf("links: %v", links)
	}

	// Size: max_chars cuts on a character boundary; the operator's cap lowers a larger wish.
	long := strings.Repeat("é", 20000) // 40,000 bytes
	wn.set(func(body Map) Map {
		res := honestPage(body)
		res["result"].(Map)["text"] = long
		return res
	})
	s = structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/", "max_chars": 501}}), 200, "max_chars"))
	if txt := s["text"].(string); len(txt) != 500 || s["truncated"] != true || !strings.HasPrefix(long, txt) {
		t.Fatalf("max_chars 501 gave %d bytes, truncated %v", len(txt), s["truncated"])
	}
	s = structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/", "max_chars": 1000000}}), 200, "operator cap"))
	if txt := s["text"].(string); len(txt) != 8192 || s["truncated"] != true {
		t.Fatalf("the operator's cap gave %d bytes", len(txt))
	}

	// SECURITY: a node's answer is untrusted. Fields of the wrong type or shape are dropped, a title is one bounded
	// line, a redirect target must be a web address, and an answer without text is refused.
	wn.set(func(body Map) Map {
		return Map{"ok": true, "result": Map{"url": "file:///etc/passwd", "status": 99999.0, "content_type": "text/html; <script>",
			"title": "T\r\nX-Injected: 1" + strings.Repeat("t", 1000), "text": "ok text", "truncated": "yes",
			"redirect_to": "javascript:alert(1)", "links": "none", "extra": Map{"secret": "NODE-SECRET-77"}}}
	})
	r = mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/", "links": true}}), 200, "hostile answer")
	s = structuredOf(t, r)
	title, _ := s["title"].(string)
	if s["text"] != "ok text" || s["url"] != nil || s["content_type"] != nil || s["redirect_to"] != nil || s["status"] != 599.0 ||
		s["truncated"] != false || len(title) != netMaxTitleBytes || strings.ContainsAny(title, "\r\n") || len(s["links"].([]any)) != 0 ||
		strings.Contains(r.text, "NODE-SECRET-77") {
		t.Fatalf("hostile answer passed through: %s", r.text)
	}
	wn.set(func(body Map) Map {
		res := honestPage(body)
		res["result"].(Map)["redirect_to"] = "https://other.example.net/landing"
		return res
	})
	if s = structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 200, "redirect")); s["redirect_to"] != "https://other.example.net/landing" {
		t.Fatalf("redirect target: %v", s)
	}
	for name, res := range map[string]Map{"text not a string": {"ok": true, "result": Map{"text": 5.0}}, "no result": {"ok": true},
		"result not an object": {"ok": true, "result": "page"}} {
		res := res
		wn.set(func(Map) Map { return res })
		if r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 502, name); errCode(r) != "node_error" {
			t.Fatalf("%s: %s", name, r.text)
		}
	}

	// A page that could not be fetched is a tool result with is_error; the node's own words never pass (CWE-209).
	for code := range netPageErrors {
		code := code
		wn.set(func(Map) Map {
			return Map{"ok": false, "error": Map{"code": code, "message": "NODE-WORDS-31 <b>"}, "error_reason": "not_listed"}
		})
		r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 200, code)
		d, _ := structuredOf(t, r)["error"].(map[string]any)
		if r.json["is_error"] != true || r.json["untrusted"] != true || d["code"] != code || d["reason"] != "not_listed" ||
			d["message"] != netPageErrors[code] || strings.Contains(r.text, "NODE-WORDS-31") {
			t.Fatalf("%s: %s", code, r.text)
		}
	}
	wn.set(func(Map) Map {
		return Map{"ok": false, "error": Map{"code": "refused", "message": "x"}, "error_reason": "Bad Reason! " + strings.Repeat("r", 100)}
	})
	if d := structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 200, "bad reason"))["error"].(map[string]any); d["reason"] != nil {
		t.Fatalf("a reason that is not a fixed word passed: %v", d)
	}
	// Refusals of the node itself, and codes this gateway does not know.
	for _, c := range []struct {
		code, msg string
		status    int
		want      string
	}{
		{"permission_denied", "net_tools_disabled", 409, "net_unavailable"},
		{"permission_denied", "disabled", 409, "net_unavailable"},
		{"permission_denied", "origin_denied", 403, "origin_denied"},
		{"resource_exhausted", "web runner busy", 503, "busy"},
		{"unavailable", "web runner unreachable or not confined", 503, "unavailable"},
		{"replay", "x", 502, "node_error"}, {"unauthenticated", "x", 502, "node_error"}, {"internal", "x", 502, "node_error"},
		{"something_new", "NODE-WORDS-31", 502, "node_error"}, {"", "", 502, "node_error"},
	} {
		c := c
		wn.set(func(Map) Map { return Map{"ok": false, "error": Map{"code": c.code, "message": c.msg}} })
		r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), c.status, c.code+" "+c.msg)
		if errCode(r) != c.want || strings.Contains(r.text, "NODE-WORDS-31") {
			t.Fatalf("%s %s: %s", c.code, c.msg, r.text)
		}
	}

	// Bad calls are refused before anything is sent.
	wn.set(nil)
	sent := wn.count()
	for name, args := range map[string]Map{
		"no url":            {},
		"unknown argument":  {"url": "https://example.org/", "method": "POST"},
		"a body":            {"url": "https://example.org/", "body": "data"},
		"headers":           {"url": "https://example.org/", "headers": Map{"Cookie": "a=b"}},
		"private address":   {"url": "http://192.168.1.1/"},
		"metadata address":  {"url": "http://169.254.169.254/latest/meta-data/"},
		"loopback":          {"url": "http://localhost/"},
		"credentials":       {"url": "https://user:pw@example.org/"},
		"other port":        {"url": "https://example.org:8443/"},
		"file scheme":       {"url": "file:///etc/passwd"},
		"url not a string":  {"url": 5},
		"links not a bool":  {"url": "https://example.org/", "links": "yes"},
		"max_chars small":   {"url": "https://example.org/", "max_chars": 10},
		"max_chars decimal": {"url": "https://example.org/", "max_chars": 600.5},
		"max_chars string":  {"url": "https://example.org/", "max_chars": "600"},
	} {
		if r := ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": args}); r.status != 400 || errCode(r) != "invalid_request" {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
	if wn.count() != sent {
		t.Fatalf("a refused call reached the node: %d commands, want %d", wn.count(), sent)
	}
}

// TestWebFetchNeedsAConfinedRunner: a node without a net record, or whose runner is not confined
// to the egress proxy, gets no fetch and the tool is listed as not available.
func TestWebFetchNeedsAConfinedRunner(t *testing.T) {
	direct := netRecord()
	direct["network"] = "direct"
	for name, record := range map[string]Map{"no record": nil, "runner with a route of its own": direct} {
		ae, wn, owner, _, pid := webSetup(t, "all", record, nil)
		if e := webEntry(t, ae, owner, pid); e == nil || e["available"] != false || e["allowed"] != true {
			t.Fatalf("%s: list entry %v", name, e)
		}
		r := mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 409, name)
		if errCode(r) != "net_unavailable" || wn.count() != 0 {
			t.Fatalf("%s: %s, %d commands", name, r.text, wn.count())
		}
	}
}

// TestWebFetchTrustLevels: an address can hold the caller's data, so it never goes to a node
// below the caller's level.
func TestWebFetchTrustLevels(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), nil)
	body := Map{"arguments": Map{"url": "https://example.org/"}}
	mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, body), 200, "trusted key, trusted node")
	eq(t, wn.count(), 1, "fetches")
	wantNoEligible(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, body, "X-P2P-Trust", "private"), "header raised to private")
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	eq(t, setTrust(ae.env, adminKey, nodes[0].ID, "public").status, 200, "lower")
	wantNoEligible(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, body), "lowered node")
	if e := webEntry(t, ae, owner, pid); e == nil || e["available"] != false {
		t.Fatalf("listed as available on a lowered node: %v", e)
	}
	eq(t, wn.count(), 1, "no fetch went to a node below the caller's level")
}

// TestAgentRunWebFetchApproval: in a run, a host the operator listed is fetched at once; a new
// host waits for the owner, who sees the address, and is then approved for this run only; a
// rejected host stays unapproved; a bad address never reaches a node.
func TestAgentRunWebFetchApproval(t *testing.T) {
	ae, wn, owner, viewer, pid := webSetup(t, "all", netRecord(), func(c *Config) { c.NetAllowedHosts = []string{".python.org"} })
	listed := Map{"url": "https://docs.python.org/3/"}
	first := Map{"url": "https://example.org/a?q=1"}
	second := Map{"url": "https://example.org/b"}
	other := Map{"url": "https://other.example.net/"}
	private := Map{"url": "http://192.168.1.1/admin"}
	var afterListed, afterFirst, afterSecond, afterOther, afterPrivate map[string]any
	m := newScript(wn.f,
		callTools(toolCallOf("web_fetch", listed)),
		func(b Map) []Map {
			afterListed = toolMessage(t, b)
			return callTools(toolCallOf("web_fetch", first))(b)
		},
		func(b Map) []Map {
			afterFirst = toolMessage(t, b)
			return callTools(toolCallOf("web_fetch", second))(b)
		},
		func(b Map) []Map {
			afterSecond = toolMessage(t, b)
			return callTools(toolCallOf("web_fetch", other))(b)
		},
		func(b Map) []Map {
			afterOther = toolMessage(t, b)
			return callTools(toolCallOf("web_fetch", private))(b)
		},
		func(b Map) []Map { afterPrivate = toolMessage(t, b); return answer("done") },
	)
	// A viewer may start it: the tool reads the internet and changes nothing in the project.
	id := startRun(t, ae, viewer, runBody(pid, "web_fetch"))

	// The listed host ran without a question; the new host waits, and nothing was sent for it.
	a := pendingOf(t, ae, viewer, id)
	if a["tool"] != "web_fetch" || a["access"] != "net" || a["arguments"].(map[string]any)["url"] != first["url"] || a["arguments_sha256"] != argsDigest(Map{"url": first["url"], "max_chars": netRunMaxChars}) {
		t.Fatalf("approval for a new host: %v", a)
	}
	if wn.count() != 1 || wn.last()["url"] != listed["url"] {
		t.Fatalf("commands before the decision: %d, last %v", wn.count(), wn.last())
	}
	if note := m.body(0)["messages"].([]any)[0].(map[string]any)["content"].(string); !strings.Contains(note, agentWebNote) {
		t.Fatalf("system note: %q", note)
	}
	// SECURITY: only the run's own key decides.
	if r := decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}); r.status != 404 {
		t.Fatalf("another key decided: %d %s", r.status, r.text)
	}
	mustStatus(t, decide(ae, viewer, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")

	// The second address on the approved host runs without a question; another host asks again and is rejected.
	b := pendingOf2(t, ae, viewer, id, a["id"].(string))
	if b["arguments"].(map[string]any)["url"] != other["url"] {
		t.Fatalf("second approval: %v", b)
	}
	if wn.count() != 3 || wn.last()["url"] != second["url"] {
		t.Fatalf("commands before the second decision: %d, last %v", wn.count(), wn.last())
	}
	mustStatus(t, decide(ae, viewer, id, Map{"approval_id": b["id"], "decision": "reject"}), 200, "reject")
	run := waitRun(t, ae, viewer, id)
	if run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	for name, c := range map[string]map[string]any{"listed host": afterListed, "approved host": afterFirst, "same host again": afterSecond} {
		res, _ := c["result"].(map[string]any)
		if c["is_error"] != false || c["untrusted"] != true || res["text"] != pageText || res["notice"] != netNotice {
			t.Fatalf("%s: %v", name, c)
		}
	}
	if toolErrCode(afterOther) != "approval_rejected" {
		t.Fatalf("rejected host: %v", afterOther)
	}
	// SECURITY: a private address is answered as a bad argument: no approval is asked and nothing is sent.
	if toolErrCode(afterPrivate) != "invalid_arguments" || wn.count() != 3 {
		t.Fatalf("private address: %v, %d commands", afterPrivate, wn.count())
	}
	hosts, _ := run["net_hosts"].([]any)
	if len(hosts) != 1 || hosts[0] != "example.org" || run["web_content"] != true {
		t.Fatalf("run record: net_hosts %v, web_content %v", run["net_hosts"], run["web_content"])
	}

	// The approval belongs to that run: a new run asks again for the same host.
	newScript(wn.f, callTools(toolCallOf("web_fetch", first)), func(Map) []Map { return answer("done") })
	id2 := startRun(t, ae, viewer, runBody(pid, "web_fetch"))
	c := pendingOf(t, ae, viewer, id2)
	if c["arguments"].(map[string]any)["url"] != first["url"] || wn.count() != 3 {
		t.Fatalf("a new run did not ask again: %v, %d commands", c, wn.count())
	}
	mustStatus(t, ae.call("POST", "/v1/agents/runs/"+id2+"/cancel", viewer, nil), 202, "cancel")
}

// pendingOf2 waits for a pending approval other than the one already decided.
func pendingOf2(t *testing.T, ae *attachEnv, key, id, not string) map[string]any {
	t.Helper()
	var a map[string]any
	waitUntil(t, "the next pending approval", func() bool {
		r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/approvals", key, nil), 200, "approvals")
		for _, x := range r.json["data"].([]any) {
			if e := x.(map[string]any); e["id"] != not && e["state"] == "pending" {
				a = e
			}
		}
		return a != nil
	})
	return a
}

// TestAutoApproveStopsForTheWeb: Autopilot's Auto-approve never opens a new website for a run and
// approves nothing for a run that holds web content, with its guard on or off.
func TestAutoApproveStopsForTheWeb(t *testing.T) {
	for _, guard := range []bool{true, false} {
		ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), func(c *Config) {
			c.Exec, c.RunProbe = "all", "off"
			c.Autopilot, c.AutopilotAutoApprove, c.AutopilotAutoApproveGuard = true, true, guard
			c.NetAllowedHosts = []string{"docs.python.org"}
		})
		if ae.gw.missions == nil || ae.gw.missions.autoApprove == nil {
			t.Fatal("the mission store is not on in this test setup")
		}
		write := Map{"path": "notes.txt", "text": "from the page"}
		newScript(wn.f,
			callTools(toolCallOf("web_fetch", Map{"url": "https://example.org/new"})),
			callTools(toolCallOf("web_fetch", Map{"url": "https://docs.python.org/3/"})),
			callTools(toolCallOf("write_file", write)),
			func(Map) []Map { return answer("done") },
		)
		id := startRun(t, ae, owner, runBody(pid, "web_fetch", "write_file"))
		// 1. A request to a new website is never approved automatically.
		a := pendingOf(t, ae, owner, id)
		tool, _, held, approved := ae.gw.missions.autoApprove(id)
		if approved || tool != "web_fetch" || !strings.Contains(held, "website") || strings.Contains(held, "example.org") {
			t.Fatalf("guard %v: auto-approve of a new host: approved %v, held %q", guard, approved, held)
		}
		if wn.count() != 0 {
			t.Fatalf("guard %v: a fetch was sent without a person's decision", guard)
		}
		mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "reject"}), 200, "reject")
		// 2. The listed host is fetched; from then on the run holds web content and its write stays with a person.
		b := pendingOf2(t, ae, owner, id, a["id"].(string))
		if b["tool"] != "write_file" {
			t.Fatalf("guard %v: second approval: %v", guard, b)
		}
		tool, path, held, approved := ae.gw.missions.autoApprove(id)
		if approved || tool != "write_file" || path != "notes.txt" || !strings.Contains(held, "web pages") {
			t.Fatalf("guard %v: auto-approve after web content: approved %v, held %q", guard, approved, held)
		}
		if still := pendingOf2(t, ae, owner, id, a["id"].(string)); still["id"] != b["id"] {
			t.Fatalf("guard %v: the write is no longer pending", guard)
		}
		mustStatus(t, ae.call("POST", "/v1/agents/runs/"+id+"/cancel", owner, nil), 202, "cancel")
	}
	// The comparison: without web content the same write is approved automatically.
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), func(c *Config) {
		c.Exec, c.RunProbe = "all", "off"
		c.Autopilot, c.AutopilotAutoApprove = true, true
	})
	newScript(wn.f, callTools(toolCallOf("write_file", Map{"path": "notes.txt", "text": "plain"})), func(Map) []Map { return answer("done") })
	id := startRun(t, ae, owner, runBody(pid, "web_fetch", "write_file"))
	pendingOf(t, ae, owner, id)
	if tool, _, held, approved := ae.gw.missions.autoApprove(id); !approved || tool != "write_file" || held != "" {
		t.Fatalf("a run without web content was not auto-approved: %v %q", approved, held)
	}
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted || run["web_content"] != nil {
		t.Fatalf("run: %v", run)
	}
}

// TestNetAnswerFields checks the small cleaners that every field of a node's answer passes.
//
// SECURITY: a title or a link text is one bounded line of valid UTF-8 (CWE-117, CWE-400), and an
// address field passes only as a plain http or https address (CWE-79, CWE-601). JSON decoding
// already replaces invalid bytes, so the byte-level case is checked here, directly.
func TestNetAnswerFields(t *testing.T) {
	if got := netPlainText("  a\xffb\r\nc\x07\x7fd  ", 100); got != "ab  c  d" {
		t.Errorf("netPlainText = %q", got)
	}
	if got := netPlainText(strings.Repeat("é", 10), 5); got != "éé" {
		t.Errorf("netPlainText cut inside a character: %q", got)
	}
	for in, want := range map[string]string{
		"https://example.org/a?b=1": "https://example.org/a?b=1", "http://example.org": "http://example.org",
		"javascript:alert(1)": "", "file:///etc/passwd": "", "//example.org/": "", "https://example.org/ a": "",
		"https://example.org/\n": "", "HTTPS://example.org/": "", "": "",
		"https://example.org/" + strings.Repeat("a", netMaxURLBytes): "",
	} {
		if got := netURLField(in); got != want {
			t.Errorf("netURLField(%.40q) = %q, want %q", in, got, want)
		}
	}
	for _, v := range []any{nil, 7.0, true, Map{"url": "https://example.org/"}} {
		if got := netURLField(v); got != "" {
			t.Errorf("netURLField(%v) = %q", v, got)
		}
	}
}

// TestWebFetchNotInChatCompletions checks that inline tool use in chat completions refuses an internet tool.
//
// SECURITY: a chat request has no approval path, so a tool whose call can wait for the owner (a request to a website
// the operator did not list) must not start there at all (CWE-862). The run route is the one that can ask.
func TestWebFetchNotInChatCompletions(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), func(c *Config) { c.NetAllowedHosts = []string{"example.org"} })
	for _, route := range []string{"/v1/chat/completions", "/api/chat"} {
		r := ae.call("POST", route, owner, Map{"model": "m", "messages": []Map{{"role": "user", "content": "read https://example.org/"}},
			"p2p": Map{"project_id": pid, "tools": []string{"read_file", "web_fetch"}}})
		if r.status != 400 || !strings.Contains(r.text, "only read tools") || !strings.Contains(r.text, "web_fetch") {
			t.Fatalf("%s with web_fetch: %d %s", route, r.status, r.text)
		}
	}
	if wn.count() != 0 {
		t.Fatalf("%d web_fetch command(s) were sent", wn.count())
	}
}
