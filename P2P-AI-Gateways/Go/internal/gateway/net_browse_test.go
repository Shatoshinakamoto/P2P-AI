// net_browse_test.go covers web_browse (net_browse.go) with the fake web node of net_tools_test.go.
//
// What it checks: the "browser" part of a node's net record (no browser job for a runner without a
// valid one); the step grammar (the runner's allow-list, element references only, bounded text)
// and that its messages never repeat the input; which steps count as data sent to a page; the tool
// route (listed only with a browser, the signed web_browse command, the answer built from a
// node's result, hostile and failing answers, a node without a browser gets nothing); and agent
// runs: a click on a listed host runs at once, a call that types waits for the owner, who sees the
// text, and only then is it sent.
package gateway

import (
	"regexp"
	"strings"
	"testing"
)

const snapText = "- heading \"Example\" [ref=e1]\n- link \"Next\" [ref=e2]\n- textbox \"Search\" [ref=e3]"

// honestSnapshot is a browser runner's answer for body.
func honestSnapshot(body Map) Map {
	steps := []any{}
	list, _ := body["steps"].([]any)
	for _, x := range list {
		steps = append(steps, Map{"action": x.(Map)["action"], "ok": true})
	}
	return Map{"ok": true, "result": Map{"url": body["url"], "title": "Example page", "text": snapText,
		"steps": steps, "truncated": false, "left_site": false}}
}

// browserRecord is the "net" record of a node whose web runner is the browser image.
func browserRecord() Map {
	r := netRecord()
	r["version"] = "0.2.0"
	r["tools"] = []any{"web_fetch", "web_browse"}
	r["browser"] = Map{"engine": "playwright-mcp", "engine_version": "0.0.83", "max_steps": 8.0,
		"max_text_bytes": 204800.0, "timeout_s": 60.0, "max_concurrent": 1.0}
	return r
}

// toolEntry returns the named entry of the project's tool list, or nil.
func toolEntry(t *testing.T, ae *attachEnv, key, pid, name string) map[string]any {
	t.Helper()
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", key, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["name"] == name {
			return e
		}
	}
	return nil
}

func TestParseNetCapsBrowser(t *testing.T) {
	nc, err := parseNetCaps(browserRecord())
	if err != nil || !nc.Browser || nc.BrowseTimeoutS != 60 || nc.BrowseMaxConcurrent != 1 || nc.BrowseMaxSteps != 8 {
		t.Fatalf("browser record: %+v %v", nc, err)
	}
	// SECURITY: a browser part that is missing or out of range means "no browser", never an error
	// that would also take web_fetch away (fail closed for the browser only).
	for name, mod := range map[string]func(Map){
		"no web_browse in tools": func(r Map) { r["tools"] = []any{"web_fetch"} },
		"no browser record":      func(r Map) { delete(r, "browser") },
		"other engine":           func(r Map) { r["browser"].(Map)["engine"] = "selenium" },
		"timeout too long":       func(r Map) { r["browser"].(Map)["timeout_s"] = 600.0 },
		"timeout not whole":      func(r Map) { r["browser"].(Map)["timeout_s"] = 30.5 },
		"too many at once":       func(r Map) { r["browser"].(Map)["max_concurrent"] = 9.0 },
		"too many steps":         func(r Map) { r["browser"].(Map)["max_steps"] = 50.0 },
		"steps as text":          func(r Map) { r["browser"].(Map)["max_steps"] = "8" },
		"record not an object":   func(r Map) { r["browser"] = "yes" },
	} {
		r := browserRecord()
		mod(r)
		nc, err := parseNetCaps(r)
		if err != nil || nc == nil || nc.Browser {
			t.Errorf("%s: %+v %v", name, nc, err)
		}
	}
	// A browser record does not rescue a runner that has a route of its own.
	r := browserRecord()
	r["network"] = "direct"
	if nc, err := parseNetCaps(r); err == nil || nc != nil {
		t.Errorf("direct runner with a browser: %+v %v", nc, err)
	}
}

func TestNetBrowseSteps(t *testing.T) {
	got, e := netBrowseSteps([]any{
		Map{"action": "click", "target": "e2"},
		Map{"action": "type", "target": "f1e3", "text": "json módulo", "submit": true},
		Map{"action": "press", "key": "Control+a"},
		Map{"action": "select", "target": "e9", "values": []any{"de", "en"}},
		Map{"action": "wait", "seconds": 2.0},
		Map{"action": "wait", "text": "Results"},
		Map{"action": "hover", "target": "e4"},
		Map{"action": "back"},
	}, 8)
	if e != nil || len(got) != 8 {
		t.Fatalf("valid steps: %v %v", got, e)
	}
	if s := got[1].(Map); s["text"] != "json módulo" || s["submit"] != true || s["target"] != "f1e3" || len(s) != 4 {
		t.Fatalf("type step: %v", s)
	}
	if s, _ := netBrowseSteps(nil, 8); len(s) != 0 {
		t.Fatalf("no steps: %v", s)
	}
	nine := make([]any, 9)
	for i := range nine {
		nine[i] = Map{"action": "back"}
	}
	secret := "SECRET-77f1"
	for name, steps := range map[string]any{
		"not a list":                      "click e2",
		"nine steps":                      nine,
		"step not an object":              []any{"click"},
		"unknown action":                  []any{Map{"action": "evaluate", "target": "e1"}},
		"navigate is not a step":          []any{Map{"action": "navigate", "url": "https://example.org/"}},
		"field the action does not take":  []any{Map{"action": "click", "target": "e2", "text": secret}},
		"selector instead of a reference": []any{Map{"action": "click", "target": "#" + secret}},
		"no target":                       []any{Map{"action": "click"}},
		"typed text with a newline":       []any{Map{"action": "type", "target": "e3", "text": secret + "\n"}},
		"typed text too long":             []any{Map{"action": "type", "target": "e3", "text": strings.Repeat("a", 513)}},
		"empty typed text":                []any{Map{"action": "type", "target": "e3", "text": ""}},
		"submit as text":                  []any{Map{"action": "type", "target": "e3", "text": "a", "submit": "yes"}},
		"key with a command":              []any{Map{"action": "press", "key": "Enter;" + secret}},
		"no values":                       []any{Map{"action": "select", "target": "e9", "values": []any{}}},
		"value not text":                  []any{Map{"action": "select", "target": "e9", "values": []any{7.0}}},
		"wait with both":                  []any{Map{"action": "wait", "seconds": 1.0, "text": "x"}},
		"wait too long":                   []any{Map{"action": "wait", "seconds": 11.0}},
		"wait not whole":                  []any{Map{"action": "wait", "seconds": 1.5}},
	} {
		_, e := netBrowseSteps(steps, 8)
		if e == nil || e.status != 400 {
			t.Errorf("%s: accepted", name)
			continue
		}
		// SECURITY: the message never repeats the input (CWE-209).
		if strings.Contains(e.msg, secret) || strings.Contains(e.msg, "evaluate") {
			t.Errorf("%s: message repeats the input: %q", name, e.msg)
		}
	}
	// A node's own lower limit lowers the gateway's.
	if _, e := netBrowseSteps([]any{Map{"action": "back"}, Map{"action": "back"}}, 1); e == nil {
		t.Error("two steps accepted for a node that takes one")
	}
}

func TestNetBrowseInput(t *testing.T) {
	for name, want := range map[string]struct {
		args Map
		in   bool
	}{
		"no steps":    {Map{"url": "https://example.org/"}, false},
		"null steps":  {Map{"steps": nil}, false},
		"clicks only": {Map{"steps": []any{Map{"action": "click", "target": "e1"}, Map{"action": "wait", "seconds": 1.0}, Map{"action": "press", "key": "Enter"}, Map{"action": "back"}, Map{"action": "hover", "target": "e2"}}}, false},
		"type":        {Map{"steps": []any{Map{"action": "click", "target": "e1"}, Map{"action": "type", "target": "e3", "text": "x"}}}, true},
		"select":      {Map{"steps": []any{Map{"action": "select", "target": "e3", "values": []any{"a"}}}}, true},
		// SECURITY: anything unusual counts as input, so it is shown to the owner (fail closed).
		"unknown action": {Map{"steps": []any{Map{"action": "fill", "target": "e3"}}}, true},
		"no action":      {Map{"steps": []any{Map{"target": "e3"}}}, true},
		"not a list":     {Map{"steps": "type e3 hello"}, true},
		"not an object":  {Map{"steps": []any{"type"}}, true},
	} {
		if got := netBrowseInput(want.args); got != want.in {
			t.Errorf("%s: %v, want %v", name, got, want.in)
		}
	}
}

func TestWebBrowseToolRoute(t *testing.T) {
	ae, wn, owner, viewer, pid := webSetup(t, "all", browserRecord(), func(c *Config) { c.NetMaxTextBytes = 8192 })
	if e := toolEntry(t, ae, viewer, pid, "web_browse"); e == nil || e["kind"] != toolKindNet || e["access"] != "net" ||
		e["available"] != true || e["allowed"] != true || e["toolkit"] != netToolkit {
		t.Fatalf("list entry: %v", e)
	}
	steps := []any{Map{"action": "type", "target": "e3", "text": "json", "submit": true}, Map{"action": "click", "target": "e2"}}
	r := mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), viewer,
		Map{"arguments": Map{"url": "https://Example.org/search#top", "steps": steps}}), 200, "browse")
	cmd := wn.last()
	if id, _ := cmd["request_id"].(string); !regexp.MustCompile(`^wb_[0-9a-f]{16}$`).MatchString(id) || len(cmd) != 4 ||
		cmd["url"] != "https://Example.org/search" || cmd["origin"] != "public" || wn.kinds[len(wn.kinds)-1] != "web_browse" {
		t.Fatalf("web_browse command: %v", cmd)
	}
	sent := cmd["steps"].([]any)
	if len(sent) != 2 || sent[0].(Map)["text"] != "json" || sent[0].(Map)["submit"] != true || sent[1].(Map)["target"] != "e2" {
		t.Fatalf("steps sent: %v", sent)
	}
	s := structuredOf(t, r)
	if r.json["tool"] != "web_browse" || r.json["untrusted"] != true || r.json["is_error"] != false || s["text"] != snapText ||
		s["title"] != "Example page" || s["url"] != "https://Example.org/search" || s["left_site"] != false || s["notice"] != netBrowseNotice {
		t.Fatalf("answer: %s", r.text)
	}
	if got := s["steps"].([]any); len(got) != 2 || got[0].(map[string]any)["action"] != "type" || got[1].(map[string]any)["ok"] != true {
		t.Fatalf("steps: %v", got)
	}

	// SECURITY: a node's answer is untrusted: unknown step actions are dropped, a step error is one bounded line,
	// a page that left the site carries no text of the gateway's making and a redirect target must be an address.
	wn.set(func(body Map) Map {
		return Map{"ok": true, "result": Map{"url": "https://other.example.net/x", "text": "", "left_site": true,
			"redirect_to": "https://other.example.net/x", "title": "T\nitle\x07",
			"steps": []any{Map{"action": "click", "ok": false, "error": "Error: boom\nat line 2 " + strings.Repeat("x", 400)},
				Map{"action": "evaluate", "ok": true}, "junk"}}}
	})
	s = structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), owner,
		Map{"arguments": Map{"url": "https://example.org/", "steps": []any{Map{"action": "click", "target": "e2"}}}}), 200, "left site"))
	got := s["steps"].([]any)
	if s["left_site"] != true || s["redirect_to"] != "https://other.example.net/x" || s["title"] != "T itle" || len(got) != 1 ||
		len(got[0].(map[string]any)["error"].(string)) != netBrowseMaxStepError || strings.Contains(got[0].(map[string]any)["error"].(string), "\n") {
		t.Fatalf("hostile answer: %v", s)
	}
	// Size: max_chars cuts the snapshot.
	wn.set(func(body Map) Map {
		res := honestSnapshot(body)
		res["result"].(Map)["text"] = strings.Repeat("é", 5000)
		return res
	})
	s = structuredOf(t, mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), owner,
		Map{"arguments": Map{"url": "https://example.org/", "max_chars": 501}}), 200, "max_chars"))
	if txt := s["text"].(string); len(txt) != 500 || s["truncated"] != true {
		t.Fatalf("max_chars: %d bytes, truncated %v", len(txt), s["truncated"])
	}
	// Failures: the browser could not start is a 503 to retry; a refused page is a tool result the model can read.
	wn.set(func(Map) Map {
		return Map{"ok": false, "error": Map{"code": "browser_unavailable", "message": "chromium: /secret/path crashed"}}
	})
	r = mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 503, "browser down")
	if errCode(r) != "unavailable" || strings.Contains(r.text, "secret") {
		t.Fatalf("browser down: %s", r.text)
	}
	wn.set(func(Map) Map {
		return Map{"ok": false, "error": Map{"code": "refused", "message": "x"}, "error_reason": "host_blocked"}
	})
	r = mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 200, "refused")
	if r.json["is_error"] != true || structuredOf(t, r)["error"].(map[string]any)["reason"] != "host_blocked" {
		t.Fatalf("refused: %s", r.text)
	}
	wn.set(nil)

	// SECURITY: bad arguments never reach a node.
	n := wn.count()
	for name, args := range map[string]Map{
		"unknown argument": {"url": "https://example.org/", "links": true},
		"private address":  {"url": "http://192.168.1.1/"},
		"bad step":         {"url": "https://example.org/", "steps": []any{Map{"action": "evaluate"}}},
		"steps not a list": {"url": "https://example.org/", "steps": Map{"action": "back"}},
	} {
		if r := ae.call("POST", toolPath(pid, "web_browse"), owner, Map{"arguments": args}); r.status != 400 {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
	eq(t, wn.count(), n, "commands after refused calls")
}

// TestWebBrowseNeedsABrowser: a node whose runner has no browser keeps web_fetch but gets no
// browser job, and web_browse is listed as not available.
func TestWebBrowseNeedsABrowser(t *testing.T) {
	ae, wn, owner, _, pid := webSetup(t, "all", netRecord(), nil)
	if e := toolEntry(t, ae, owner, pid, "web_browse"); e == nil || e["available"] != false {
		t.Fatalf("web_browse entry: %v", e)
	}
	if e := toolEntry(t, ae, owner, pid, "web_fetch"); e == nil || e["available"] != true {
		t.Fatalf("web_fetch entry: %v", e)
	}
	r := mustStatus(t, ae.call("POST", toolPath(pid, "web_browse"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 409, "no browser")
	if errCode(r) != "net_unavailable" || wn.count() != 0 {
		t.Fatalf("no browser: %s, %d commands", r.text, wn.count())
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "web_fetch"), owner, Map{"arguments": Map{"url": "https://example.org/"}}), 200, "fetch still works")
}

// TestAgentRunWebBrowseTypedText: on a host the operator listed, a click runs at once; a call that
// types waits for the owner, who sees the exact text, and only then reaches the node.
func TestAgentRunWebBrowseTypedText(t *testing.T) {
	ae, wn, _, viewer, pid := webSetup(t, "all", browserRecord(), func(c *Config) { c.NetAllowedHosts = []string{"example.org"} })
	click := Map{"url": "https://example.org/", "steps": []any{Map{"action": "click", "target": "e2"}}}
	typed := Map{"url": "https://example.org/", "steps": []any{Map{"action": "type", "target": "e3", "text": "PROJECT-NOTE-31", "submit": true}}}
	var afterClick, afterTyped map[string]any
	newScript(wn.f,
		callTools(toolCallOf("web_browse", click)),
		func(b Map) []Map {
			afterClick = toolMessage(t, b)
			return callTools(toolCallOf("web_browse", typed))(b)
		},
		func(b Map) []Map { afterTyped = toolMessage(t, b); return answer("done") },
	)
	id := startRun(t, ae, viewer, runBody(pid, "web_browse"))
	a := pendingOf(t, ae, viewer, id)
	shown := a["arguments"].(map[string]any)["steps"].([]any)[0].(map[string]any)
	if a["tool"] != "web_browse" || a["access"] != "net" || shown["text"] != "PROJECT-NOTE-31" {
		t.Fatalf("approval: %v", a)
	}
	// The click ran without a question; the typed text was not sent before the decision.
	if wn.count() != 1 || len(wn.last()["steps"].([]any)) != 1 || wn.last()["steps"].([]any)[0].(Map)["action"] != "click" {
		t.Fatalf("commands before the decision: %d %v", wn.count(), wn.last())
	}
	mustStatus(t, decide(ae, viewer, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	run := waitRun(t, ae, viewer, id)
	if run["state"] != agentCompleted || run["web_content"] != true {
		t.Fatalf("run: %v", run)
	}
	if wn.count() != 2 || wn.last()["steps"].([]any)[0].(Map)["text"] != "PROJECT-NOTE-31" {
		t.Fatalf("typed command: %d %v", wn.count(), wn.last())
	}
	for name, c := range map[string]map[string]any{"click": afterClick, "typed": afterTyped} {
		res, _ := c["result"].(map[string]any)
		if c["is_error"] != false || c["untrusted"] != true || res["text"] != snapText || res["notice"] != netBrowseNotice {
			t.Fatalf("%s: %v", name, c)
		}
	}
}
