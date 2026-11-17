package gateway

// net_lookup_test.go -- web_search and docs_lookup (net_lookup.go): the operator's templates are
// checked at start; the caller's words are escaped for their place, so they cannot change the host,
// add parameters or climb the path; the tools exist only where GATEWAY_NET_TOOLS is on and a
// template is set; a call becomes a signed web_fetch of the filled-in address with links; the
// answer is untrusted like any page; the approval rule is "new_host" for the provider's host.
//
// SECURITY: hostile input (host injection, "..", control characters, extra parameters) must be
// refused or neutralised before anything is sent (CWE-20, CWE-22, CWE-74, CWE-918).

import (
	"strings"
	"testing"
)

func TestNetLookupConfig(t *testing.T) {
	base := func() *Config { return &Config{NetTools: "all"} }
	ok := []struct{ search, docs string }{
		{"https://html.duckduckgo.com/html/?q={query}", ""},
		{"https://searx.example.org/search?format=html&q={query}", "https://context7.com/api/v1/{library}?type=txt&topic={topic}"},
		{"", "https://docs.example.org/lookup?lib={library}"},
		{"", ""},
	}
	for _, c := range ok {
		cfg := base()
		cfg.NetSearchURL, cfg.NetDocsURL = c.search, c.docs
		if err := validNetLookupConfig(cfg); err != nil {
			t.Errorf("%v: unexpected error %v", c, err)
		}
	}
	bad := []struct{ search, docs string }{
		{"http://html.duckduckgo.com/html/?q={query}", ""},       // not https
		{"https://html.duckduckgo.com/html/", ""},                // no placeholder
		{"https://html.duckduckgo.com/{query}", ""},              // query in the path
		{"https://{query}.example.org/?q=x", ""},                 // placeholder in the host
		{"https://html.duckduckgo.com/?q={query}&r={query}", ""}, // twice
		{"https://127.0.0.1/?q={query}", ""},                     // not a public host
		{"https://searx.lan/?q={query}", ""},                     // local name
		{"https://example.org:8443/?q={query}", ""},              // port
		{"https://example.org/?q={query}#x", ""},                 // fragment
		{"", "https://context7.com/api/v1/?topic={topic}"},       // no library
		{"", "https://context7.com/api/v1/{library}/{topic}"},    // topic in the path
		{"", "https://user@context7.com/api/v1/{library}"},       // user name
	}
	for _, c := range bad {
		cfg := base()
		cfg.NetSearchURL, cfg.NetDocsURL = c.search, c.docs
		if err := validNetLookupConfig(cfg); err == nil {
			t.Errorf("%v: accepted", c)
		}
	}
	// A template without the internet tools switched on is a configuration mistake.
	cfg := &Config{NetTools: "off", NetSearchURL: "https://html.duckduckgo.com/html/?q={query}"}
	if err := validNetLookupConfig(cfg); err == nil {
		t.Error("a search template with GATEWAY_NET_TOOLS=off was accepted")
	}
}

func TestNetLookupAddresses(t *testing.T) {
	g := &Gateway{Cfg: Config{NetTools: "all",
		NetSearchURL: "https://html.duckduckgo.com/html/?q={query}",
		NetDocsURL:   "https://context7.com/api/v1/{library}?type=txt&topic={topic}"}}
	addr, host, e := g.netToolAddress(webSearchTool, Map{"query": "python json & dump=indent?x#y"})
	if e != nil || host != "html.duckduckgo.com" ||
		addr != "https://html.duckduckgo.com/html/?q=python+json+%26+dump%3Dindent%3Fx%23y" {
		t.Fatalf("search address: %q %q %v", addr, host, e)
	}
	addr, host, e = g.netToolAddress(docsLookupTool, Map{"library": "/vercel/next.js", "topic": "app router"})
	if e != nil || host != "context7.com" || addr != "https://context7.com/api/v1/vercel/next.js?type=txt&topic=app+router" {
		t.Fatalf("docs address: %q %q %v", addr, host, e)
	}
	addr, _, e = g.netToolAddress(docsLookupTool, Map{"library": "requests"})
	if e != nil || addr != "https://context7.com/api/v1/requests?type=txt&topic=" {
		t.Fatalf("docs address without topic: %q %v", addr, e)
	}
	// Hostile values are refused before any address is built.
	for _, args := range []Map{
		{"query": ""}, {"query": strings.Repeat("a", lookupMaxQueryBytes+1)}, {"query": "a\nb"}, {"query": 7.0},
		{"query": "ok\x00"},
	} {
		if _, _, e := g.netToolAddress(webSearchTool, args); e == nil || e.status != 400 {
			t.Errorf("search %v: %v", args, e)
		}
	}
	for _, args := range []Map{
		{"library": "../../admin"}, {"library": "a/../b"}, {"library": "a//b"}, {"library": "evil.com@x"},
		{"library": "a b"}, {"library": "a?x=1"}, {"library": "a%2f"}, {"library": ""}, {"library": "ok", "topic": "x\ny"},
		{"library": "/a/b/c/d/e/f/g"},
	} {
		if _, _, e := g.netToolAddress(docsLookupTool, args); e == nil || e.status != 400 {
			t.Errorf("docs %v: %v", args, e)
		}
	}
	// A tool whose template is not set answers 409, never a guess.
	g2 := &Gateway{Cfg: Config{NetTools: "all"}}
	if _, _, e := g2.netToolAddress(webSearchTool, Map{"query": "x"}); e == nil || e.status != 409 {
		t.Fatalf("no template: %v", e)
	}
	// web_fetch still reads its url argument.
	if _, host, e := g.netToolAddress(webFetchTool, Map{"url": "https://docs.python.org/3/"}); e != nil || host != "docs.python.org" {
		t.Fatalf("web_fetch address: %q %v", host, e)
	}
	if toolApproval(webSearchTool) != "new_host" || toolApproval(docsLookupTool) != "new_host" || toolAccessClass(webSearchTool) != "net" {
		t.Fatal("the lookup tools must be net tools that ask once per new host")
	}
}

func TestNetLookupToolRoute(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), func(c *Config) {
		c.NetSearchURL = "https://html.duckduckgo.com/html/?q={query}"
		c.NetDocsURL = "https://context7.com/api/v1/{library}?type=txt&topic={topic}"
	})
	listed := map[string]map[string]any{}
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		e := x.(map[string]any)
		listed[e["name"].(string)] = e
	}
	for _, name := range []string{"web_search", "docs_lookup"} {
		if e := listed[name]; e == nil || e["available"] != true || e["access"] != "net" {
			t.Fatalf("%s list entry: %v", name, e)
		}
	}
	r := mustStatus(t, ae.call("POST", toolPath(pid, "web_search"), owner, Map{"arguments": Map{"query": "json indent"}}), 200, "search")
	if cmd := wn.last(); cmd["url"] != "https://html.duckduckgo.com/html/?q=json+indent" || cmd["links"] != true {
		t.Fatalf("search command: %v", cmd)
	}
	s := structuredOf(t, r)
	if r.json["tool"] != "web_search" || r.json["toolkit"] != lookupSearchToolkit || r.json["untrusted"] != true ||
		s["text"] != pageText || s["notice"] != netNotice || len(s["links"].([]any)) != 1 {
		t.Fatalf("search answer: %s", r.text)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "docs_lookup"), owner, Map{"arguments": Map{"library": "/psf/requests", "topic": "timeouts"}}), 200, "docs")
	if cmd := wn.last(); cmd["url"] != "https://context7.com/api/v1/psf/requests?type=txt&topic=timeouts" {
		t.Fatalf("docs command: %v", cmd)
	}
	// Unknown arguments are refused, nothing is sent.
	n := wn.count()
	mustStatus(t, ae.call("POST", toolPath(pid, "web_search"), owner, Map{"arguments": Map{"query": "x", "url": "https://evil.example/"}}), 400, "extra argument")
	if wn.count() != n {
		t.Fatal("a refused call reached the node")
	}
}

func TestNetLookupOffWithoutTemplate(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), nil)
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		if n := x.(map[string]any)["name"]; n == "web_search" || n == "docs_lookup" {
			t.Fatalf("%v is listed without a template", n)
		}
	}
	r := ae.call("POST", toolPath(pid, "web_search"), owner, Map{"arguments": Map{"query": "x"}})
	if r.status < 400 || wn.count() != 0 {
		t.Fatalf("web_search without a template: %d %s", r.status, r.text)
	}
}
