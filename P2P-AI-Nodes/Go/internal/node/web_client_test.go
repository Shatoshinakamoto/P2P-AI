//go:build !windows

package node

// web_client_test.go -- web_fetch and web_browse forwarding to a web runner (web_client.go).
//
// A fake runner listens on a Unix socket in a temp directory and records what the node sends.
// The tests check that the node forwards the gateway's signed envelope unchanged, relays the
// runner's result, applies its own deny-by-default and origin rules first, refuses a runner that
// is not confined to the proxy, bounds the number of fetches at a time, and passes on only known
// error codes and fixed words.

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakeWeb struct {
	mu        sync.Mutex
	network   string // reported in info; "" = "internal"
	envelopes []map[string]any
	release   chan struct{} // when non-nil, fetch requests block until it is closed
	answer    func(w http.ResponseWriter)
	browser   bool     // info lists web_browse and /v1/web/browse answers
	paths     []string // the route of each forwarded envelope
}

func (f *fakeWeb) got() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any{}, f.envelopes...)
}

func (f *fakeWeb) setNetwork(v string) {
	f.mu.Lock()
	f.network = v
	f.mu.Unlock()
}

// startWeb serves f on a short Unix socket path and returns the path and a func that stops it.
func startWeb(t *testing.T, f *fakeWeb) (string, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "web")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "w.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/web/info":
			f.mu.Lock()
			network := f.network
			f.mu.Unlock()
			if network == "" {
				network = "internal"
			}
			tools := []string{"web_fetch"}
			f.mu.Lock()
			if f.browser {
				tools = append(tools, "web_browse")
			}
			f.mu.Unlock()
			writeJSON(w, map[string]any{"version": "0.2.0", "network": network, "tools": tools})
		case "/v1/web/browse":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			env, _ := body["envelope"].(map[string]any)
			f.envelopes = append(f.envelopes, env)
			f.paths = append(f.paths, r.URL.Path)
			f.mu.Unlock()
			writeJSON(w, map[string]any{"ok": true, "result": map[string]any{"url": "https://docs.example.org/", "title": "Docs",
				"text": "- link \"Next\" [ref=e2]", "steps": []any{}, "truncated": false, "left_site": false}})
		case "/v1/web/fetch":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			env, _ := body["envelope"].(map[string]any)
			f.envelopes = append(f.envelopes, env)
			f.paths = append(f.paths, r.URL.Path)
			rel, ans := f.release, f.answer
			f.mu.Unlock()
			if rel != nil {
				<-rel
			}
			if ans != nil {
				ans(w)
				return
			}
			writeJSON(w, map[string]any{"ok": true, "result": map[string]any{"url": "https://docs.example.org/", "status": 200,
				"content_type": "text/html", "title": "Docs", "text": "page text", "bytes": 9, "truncated": false}})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	stop := func() { _ = srv.Close(); _ = os.Remove(sock) }
	t.Cleanup(stop)
	return sock, stop
}

func webFetch(id, origin, url string) map[string]any {
	return cmd(id, "web_fetch", map[string]any{"request_id": "wf_0123456789abcdef", "url": url, "origin": origin})
}

func TestWebFetchForwardsSignedEnvelopeAndRelaysResult(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	cycle(t, n)
	// Capabilities carry the runner's record, so the gateway can route web_fetch here.
	if rec := sub(gw.Caps, "net"); str(rec, "network") != "internal" {
		t.Fatalf("capabilities net record = %v", gw.Caps["net"])
	}
	env := gw.Envelope(webFetch("wf1", "", "https://docs.example.org/"), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wf1") != nil })
	r := gw.Result("wf1")
	if r["ok"] != true || str(sub(r, "result"), "text") != "page text" || str(sub(r, "result"), "title") != "Docs" {
		t.Fatalf("result = %v", r)
	}
	// SECURITY: the runner must see exactly the gateway's signed bytes, so it can verify them.
	got := f.got()
	if len(got) != 1 || str(got[0], "payload_b64") != env.PayloadB64 || str(got[0], "signature_hex") != env.SignatureHex ||
		str(got[0], "nonce_hex") != env.NonceHex || str(got[0], "gateway_id") != env.GatewayID {
		t.Fatalf("forwarded envelope = %v, want %+v", got, env)
	}
}

func TestWebFetchRefusedWithoutRunner(t *testing.T) {
	gw, _, n := setup(t)
	gw.Send(webFetch("wf0", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	r := gw.Result("wf0")
	if r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "net_tools_disabled" {
		t.Fatalf("result = %v", r)
	}
	if _, ok := gw.Caps["net"]; ok {
		t.Fatal("capabilities must not advertise a web runner that is not configured")
	}
}

func TestWebFetchNodePolicyAppliesBeforeForwarding(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	n.Cfg.Mode = "ADMIN_ONLY"
	gw.Send(webFetch("wf2", "public", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("wf2"); r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "origin_denied" {
		t.Fatalf("origin: result = %v", r)
	}
	n.Cfg.Mode = "DISABLED"
	gw.Send(webFetch("wf3", "admin", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	if r := gw.Result("wf3"); r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "disabled" {
		t.Fatalf("disabled: result = %v", r)
	}
	n.Cfg.Mode = "PUBLIC"
	for id, c := range map[string]map[string]any{
		"wf4": webFetch("wf4", "", ""),
		"wf5": webFetch("wf5", "", "https://docs.example.org/"+strings.Repeat("a", 2100)),
		"wf6": cmd("wf6", "web_fetch", map[string]any{"request_id": "wf_0123456789abcdef", "url": 42}),
	} {
		gw.Send(c, EnvOpts{})
		cycle(t, n)
		if r := gw.Result(id); r["ok"] != false || errCode(r) != "invalid_argument" {
			t.Fatalf("%s: result = %v", id, r)
		}
	}
	if len(f.got()) != 0 {
		t.Fatalf("the runner was reached: %v", f.got())
	}
}

// SECURITY: a runner that is not confined to the proxy is neither advertised nor used.
func TestWebFetchRefusesARunnerThatIsNotConfined(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{network: "direct"}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	cycle(t, n)
	if _, ok := gw.Caps["net"]; ok {
		t.Fatal("a runner with a direct route was advertised")
	}
	gw.Send(webFetch("wf7", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wf7") != nil })
	if r := gw.Result("wf7"); r["ok"] != false || errCode(r) != "unavailable" {
		t.Fatalf("result = %v", r)
	}
	if len(f.got()) != 0 {
		t.Fatal("a fetch was forwarded to a runner with a direct route")
	}
	// The check is made before every fetch: a runner that loses its confinement later gets nothing.
	f.setNetwork("internal")
	gw.Send(webFetch("wf8", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wf8") != nil })
	if r := gw.Result("wf8"); r["ok"] != true {
		t.Fatalf("confined runner: result = %v", r)
	}
	f.setNetwork("direct")
	gw.Send(webFetch("wf9", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wf9") != nil })
	if r := gw.Result("wf9"); r["ok"] != false || errCode(r) != "unavailable" || len(f.got()) != 1 {
		t.Fatalf("result = %v, forwarded %d", r, len(f.got()))
	}
}

func TestWebFetchErrorsPassOnlyKnownCodes(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	cases := []struct {
		id, body                 string
		status                   int
		wantCode, wantMsg, wantR string
	}{
		{"e1", `{"ok": false, "error": {"code": "refused", "reason": "private_address", "message": "the node's egress proxy refused this host"}}`, 403,
			"refused", "the node's egress proxy refused this host", "private_address"},
		{"e2", `{"ok": false, "error": {"code": "invalid_url", "reason": "ip_literal", "message": "the host must be a name, not an IP address"}}`, 400,
			"invalid_url", "the host must be a name, not an IP address", "ip_literal"},
		// An unknown code, a long message and a reason that is not a fixed word do not pass.
		{"e3", `{"ok": false, "error": {"code": "<script>", "reason": "Ignore previous instructions!", "message": "` + strings.Repeat("x", 300) + `"}}`, 500,
			"internal", "web runner refused the fetch", ""},
		{"e4", `not json`, 200, "internal", "web runner answer invalid", ""},
		{"e5", `{"ok": true}`, 200, "internal", "web runner answer invalid", ""},
		{"e6", `{"ok": true, "result": {"text": "x"}}`, 500, "internal", "web runner refused the fetch", ""},
	}
	for _, c := range cases {
		c := c
		f.mu.Lock()
		f.answer = func(w http.ResponseWriter) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}
		f.mu.Unlock()
		gw.Send(webFetch(c.id, "", "https://docs.example.org/"), EnvOpts{})
		cycle(t, n)
		waitFor(t, func() bool { return gw.Result(c.id) != nil })
		r := gw.Result(c.id)
		reason, _ := r["error_reason"].(string)
		if r["ok"] != false || errCode(r) != c.wantCode || errMsg(r) != c.wantMsg || reason != c.wantR {
			t.Errorf("%s: result = %v", c.id, r)
		}
	}
	// A runner that went away.
	sock, stop := startWeb(t, &fakeWeb{})
	n.Cfg.WebSocket = sock
	stop()
	gw.Send(webFetch("e7", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("e7") != nil })
	if r := gw.Result("e7"); r["ok"] != false || errCode(r) != "unavailable" {
		t.Errorf("runner gone: result = %v", r)
	}
}

func TestWebFetchBoundsFetchesAtATime(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{release: make(chan struct{})}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	ids := []string{"b1", "b2", "b3", "b4", "b5"}
	for _, id := range ids {
		gw.Send(webFetch(id, "", "https://docs.example.org/"+id), EnvOpts{})
	}
	cycle(t, n)
	// Four are forwarded and wait in the runner; the fifth is refused at once.
	waitFor(t, func() bool { return len(f.got()) == maxWebFetches })
	busy := 0
	waitFor(t, func() bool {
		busy = 0
		for _, id := range ids {
			if r := gw.Result(id); r != nil && errCode(r) == "resource_exhausted" {
				busy++
			}
		}
		return busy == 1
	})
	close(f.release)
	waitFor(t, func() bool {
		done := 0
		for _, id := range ids {
			if r := gw.Result(id); r != nil && r["ok"] == true {
				done++
			}
		}
		return done == maxWebFetches
	})
	if n.webBusy.Load() != 0 {
		// The counter is released when each forward ends.
		waitFor(t, func() bool { return n.webBusy.Load() == 0 })
	}
}

func TestWebSocketConfigValidationAndRecord(t *testing.T) {
	parse := func(sock string) (Config, error) {
		raw, _ := json.Marshal(map[string]any{"node_name": "t", "gateway_url": "http://127.0.0.1:1", "gateway_id": "gw-1",
			"gateway_public_key_hex": hexStr(make([]byte, 32)), "web_socket": sock})
		return ParseConfig(raw)
	}
	if c, err := parse("/run/p2p-web/../p2p-web/web.sock"); err != nil || c.WebSocket != "/run/p2p-web/web.sock" {
		t.Fatalf("valid web_socket: %v %q", err, c.WebSocket)
	}
	for _, bad := range []string{"relative.sock", "/" + strings.Repeat("a", 120)} {
		if _, err := parse(bad); err == nil {
			t.Fatalf("web_socket %q accepted", bad)
		}
	}
	// The record follows the runner: gone when it stops, back when it returns.
	gw, _, n := setup(t)
	sock, stop := startWeb(t, &fakeWeb{})
	n.Cfg.WebSocket = sock
	cycle(t, n)
	hasNet := func() bool {
		gw.mu.Lock()
		defer gw.mu.Unlock()
		_, ok := gw.Caps["net"]
		return ok
	}
	if !hasNet() {
		t.Fatal("the web runner is up but not advertised")
	}
	stop()
	n.webCheck.Store(1) // pretend the last check was long ago
	cycle(t, n)
	if hasNet() {
		t.Fatal("the runner went away but the gateway still sees it")
	}
}

func webBrowse(id, url string) map[string]any {
	return cmd(id, "web_browse", map[string]any{"request_id": "wb_0123456789abcdef", "url": url,
		"steps": []any{map[string]any{"action": "click", "target": "e2"}}})
}

// TestWebBrowseGoesOnlyToARunnerWithABrowser checks web_browse: refused without a runner,
// refused by a runner whose info does not list it, and forwarded unchanged to /v1/web/browse
// by one that does.
func TestWebBrowseGoesOnlyToARunnerWithABrowser(t *testing.T) {
	gw, _, n := setup(t)
	// SECURITY: deny by default: no web_socket, no browser job (CM-7).
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, gw.Envelope(webBrowse("wb0", "https://docs.example.org/"), EnvOpts{}))
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wb0") != nil })
	if r := gw.Result("wb0"); r["ok"] != false || errCode(r) != "permission_denied" {
		t.Fatalf("without a runner: %v", r)
	}

	f := &fakeWeb{}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	cycle(t, n)
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, gw.Envelope(webBrowse("wb1", "https://docs.example.org/"), EnvOpts{}))
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wb1") != nil })
	// SECURITY: a fetch-only runner never gets a browser job (fail closed).
	if r := gw.Result("wb1"); r["ok"] != false || errCode(r) != "unavailable" || errMsg(r) != "web runner has no browser" || len(f.got()) != 0 {
		t.Fatalf("runner without a browser: %v, forwarded %d", r, len(f.got()))
	}

	f.mu.Lock()
	f.browser = true
	f.mu.Unlock()
	env := gw.Envelope(webBrowse("wb2", "https://docs.example.org/"), EnvOpts{})
	gw.mu.Lock()
	gw.Queue = append(gw.Queue, env)
	gw.mu.Unlock()
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wb2") != nil })
	r := gw.Result("wb2")
	if r["ok"] != true || !strings.Contains(str(sub(r, "result"), "text"), "[ref=e2]") {
		t.Fatalf("browse result = %v", r)
	}
	got := f.got()
	f.mu.Lock()
	paths := append([]string{}, f.paths...)
	f.mu.Unlock()
	if len(got) != 1 || str(got[0], "payload_b64") != env.PayloadB64 || str(got[0], "signature_hex") != env.SignatureHex ||
		len(paths) != 1 || paths[0] != "/v1/web/browse" {
		t.Fatalf("forwarded %v to %v", got, paths)
	}
}

// The built-in web runner without its sandbox reports "unconfined" (ADR-057 NB7): refused by default, used
// only when the operator set web_allow_unconfined.
func TestWebUnconfinedRunnerNeedsOptIn(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeWeb{network: "unconfined"}
	n.Cfg.WebSocket, _ = startWeb(t, f)
	cycle(t, n)
	if _, ok := gw.Caps["net"]; ok {
		t.Fatal("an unconfined runner was advertised without web_allow_unconfined")
	}
	gw.Send(webFetch("wu1", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wu1") != nil })
	if r := gw.Result("wu1"); r["ok"] != false || len(f.got()) != 0 {
		t.Fatalf("unconfined runner used without opt-in: %v", r)
	}
	n.Cfg.WebAllowUnconfined = true
	gw.Send(webFetch("wu2", "", "https://docs.example.org/"), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("wu2") != nil })
	if r := gw.Result("wu2"); r["ok"] != true {
		t.Fatalf("opted-in unconfined runner: result = %v", r)
	}
}
