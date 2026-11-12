// Command p2pweb-probe checks a running web runner (p2pweb) the way a node and an attacker
// would reach it: over its Unix socket (docs/commands/p2pweb.md, "The probe";
// deploy/compose.egress.yml runs it). TEST ONLY: it is not part of a node.
//
// It plays the gateway. `keygen` makes a throw-away Ed25519 key pair for the test stack; `check`
// signs web_fetch commands with it, sends them to the socket and compares what comes back with
// what the rules say: an allowed page arrives as text, everything else is refused with the right
// code, and nothing is accepted without the gateway's signature.
//
// Usage:
//
//	p2pweb-probe keygen   write the public key and the seed
//	p2pweb-probe check    run the checks, print one line per check
//
// Environment (trust boundary: the person who runs the test):
//
//	P2P_WEB_PROBE_PUBKEY_FILE   keygen: where the public key (64 hex) is written (default /keys/gateway_public_key_hex)
//	P2P_WEB_PROBE_SEED_FILE     keygen and check: the private seed, 64 hex, mode 0600 (default /probe/seed)
//	P2P_WEB_PROBE_SOCKET        check: the web runner's socket (default /run/p2p-web/web.sock)
//	P2P_WEB_PROBE_GATEWAY_ID    check: the gateway id the runner trusts (default p2p-gateway)
//	P2P_WEB_PROBE_MODE          check: docs (default) or open, the mode of the egress proxy
//	P2P_WEB_PROBE_ALLOWED_URL   check: a page the proxy lets through (default https://docs.python.org/3/);
//	                            "-" skips the checks that need the internet
//	P2P_WEB_PROBE_UNLISTED_URL  check: a public page that mode docs must refuse (default https://example.com/)
//	P2P_WEB_PROBE_PRIVATE_URL   check: optional, a URL whose public name resolves to a private address
//	P2P_WEB_PROBE_BROWSE_URL    check, browser image only: a page the browser opens (default the allowed
//	                            URL); "-" skips the browser checks that need the internet
//	P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL  check, browser image only: optional, an https page whose certificate
//	                            the runner must not trust (the browser must refuse it: TLS verification is on)
//
// When the runner's info lists web_browse (the browser image, docs/features/web-browse.md), the probe
// also signs web_browse commands: a page opens as an accessibility snapshot with element references,
// a click on one of its links works or stops at another host, and steps, addresses, command types and
// replays outside the rules are refused.
//
// Output: `ok` or `FAIL`, the check and what was seen. Exit 0 when no check failed, 1 otherwise,
// 2 for a wrong call.
//
// Security: the seed is a test key made for one throw-away stack; it is never a real gateway
// key and never leaves its volume (CWE-321: no key in the image or the repository). No page
// text is printed, only lengths and codes.
package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

func env(name, def string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

func keygen() int {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: no random numbers")
		return 1
	}
	// SECURITY: the seed is readable by this user only; the public key by everyone.
	if err := os.WriteFile(env("P2P_WEB_PROBE_SEED_FILE", "/probe/seed"), []byte(hex.EncodeToString(priv.Seed())+"\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: cannot write the seed file")
		return 1
	}
	if err := os.WriteFile(env("P2P_WEB_PROBE_PUBKEY_FILE", "/keys/gateway_public_key_hex"), []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: cannot write the public key file")
		return 1
	}
	fmt.Println("p2pweb-probe: test key pair written")
	return 0
}

// prober signs commands and talks to the socket.
type prober struct {
	id     string
	priv   ed25519.PrivateKey
	client *http.Client
	failed int
	n      int
}

// envelope signs cmd as gatewayID with key.
func envelope(gatewayID string, key ed25519.PrivateKey, cmd map[string]any) *node.Envelope {
	payload, _ := json.Marshal(cmd)
	nonce := make([]byte, 16)
	_, _ = rand.Read(nonce)
	now := time.Now().Unix()
	sig := ed25519.Sign(key, node.EnvelopeBytes(gatewayID, now, now+60, nonce, payload))
	return &node.Envelope{PayloadB64: base64.StdEncoding.EncodeToString(payload), SignatureHex: hex.EncodeToString(sig),
		GatewayID: gatewayID, IssuedAtUnix: now, ExpiresAtUnix: now + 60, NonceHex: hex.EncodeToString(nonce)}
}

func fetchCmd(url string, links bool) map[string]any {
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	return map[string]any{"type": "web_fetch", "command_id": "probe",
		"web_fetch": map[string]any{"request_id": "wf_" + hex.EncodeToString(id), "url": url, "links": links, "origin": "owner"}}
}

func browseCmd(url string, steps []any) map[string]any {
	id := make([]byte, 8)
	_, _ = rand.Read(id)
	body := map[string]any{"request_id": "wb_" + hex.EncodeToString(id), "url": url, "origin": "owner"}
	if steps != nil {
		body["steps"] = steps
	}
	return map[string]any{"type": "web_browse", "command_id": "probe", "web_browse": body}
}

// post sends body to the fetch route and returns the status and the decoded answer.
func (p *prober) post(body any) (int, map[string]any) {
	return p.postTo("/v1/web/fetch", body)
}

// postTo sends body to route and returns the status and the decoded answer.
func (p *prober) postTo(route string, body any) (int, map[string]any) {
	b, _ := json.Marshal(body)
	res, err := p.client.Post("http://web"+route, "application/json", bytes.NewReader(b))
	if err != nil {
		return 0, map[string]any{"error": map[string]any{"code": "socket", "message": "the socket did not answer"}}
	}
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	if m == nil {
		m = map[string]any{}
	}
	return res.StatusCode, m
}

func (p *prober) fetch(url string, links bool) (int, map[string]any) {
	return p.post(map[string]any{"envelope": envelope(p.id, p.priv, fetchCmd(url, links))})
}

func (p *prober) report(ok bool, name, seen string) {
	p.n++
	word := "ok  "
	if !ok {
		word = "FAIL"
		p.failed++
	}
	fmt.Printf("%s %-58s %s\n", word, name, seen)
}

func errOf(m map[string]any) (code, reason string) {
	e, _ := m["error"].(map[string]any)
	code, _ = e["code"].(string)
	reason, _ = e["reason"].(string)
	return
}

// expectError checks that a URL is refused with the given code and reason.
func (p *prober) expectError(name, url, code, reason string) {
	status, m := p.fetch(url, false)
	c, r := errOf(m)
	p.report(m["ok"] != true && c == code && r == reason, name, fmt.Sprintf("status %d, %s/%s", status, c, r))
}

func check() int {
	seedHex, err := os.ReadFile(env("P2P_WEB_PROBE_SEED_FILE", "/probe/seed"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: cannot read the seed file (run keygen first)")
		return 2
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(seedHex)))
	if err != nil || len(seed) != ed25519.SeedSize {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: the seed file must hold 64 hex characters")
		return 2
	}
	mode := env("P2P_WEB_PROBE_MODE", "docs")
	if mode != "docs" && mode != "open" {
		fmt.Fprintln(os.Stderr, "p2pweb-probe: P2P_WEB_PROBE_MODE must be docs or open")
		return 2
	}
	sock := env("P2P_WEB_PROBE_SOCKET", "/run/p2p-web/web.sock")
	p := &prober{id: env("P2P_WEB_PROBE_GATEWAY_ID", "p2p-gateway"), priv: ed25519.NewKeyFromSeed(seed),
		client: &http.Client{Timeout: 150 * time.Second, Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			}, DisableKeepAlives: true}}}

	// 1. The runner says that it is confined.
	res, err := p.client.Get("http://web/v1/web/info")
	var info map[string]any
	if err == nil {
		_ = json.NewDecoder(res.Body).Decode(&info)
		res.Body.Close()
	}
	p.report(info["network"] == "internal", "runner reports that it has no route of its own", fmt.Sprintf("network=%v version=%v", info["network"], info["version"]))

	// 2. Pages that must arrive (need the internet).
	allowed := env("P2P_WEB_PROBE_ALLOWED_URL", "https://docs.python.org/3/")
	if allowed != "-" {
		status, m := p.fetch(allowed, true)
		r, _ := m["result"].(map[string]any)
		text, _ := r["text"].(string)
		title, _ := r["title"].(string)
		links, _ := r["links"].([]any)
		p.report(status == 200 && r["status"] == 200.0 && len(text) > 200 && title != "", "an allowed page arrives as text with a title",
			fmt.Sprintf("status %v, %d bytes of text, title %d bytes, %d links", r["status"], len(text), len(title), len(links)))
		good := len(links) > 0
		for _, l := range links {
			lm, _ := l.(map[string]any)
			u, _ := lm["url"].(string)
			good = good && (strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://"))
		}
		p.report(good, "its links are absolute http(s) addresses", fmt.Sprintf("%d links", len(links)))
		if strings.HasPrefix(allowed, "https://") {
			// The same page over http: the site redirects to https on the same host, which is followed.
			status, m = p.fetch("http://"+strings.TrimPrefix(allowed, "https://"), false)
			r, _ = m["result"].(map[string]any)
			final, _ := r["url"].(string)
			p.report(status == 200 && r["status"] == 200.0 && strings.HasPrefix(final, "https://"), "a redirect on the same site is followed (http to https)",
				fmt.Sprintf("status %v, final address starts %.8s", r["status"], final))
		}
	} else {
		fmt.Println("skip the checks that need the internet (P2P_WEB_PROBE_ALLOWED_URL=-)")
	}

	// 3. Hosts the proxy must refuse.
	if mode == "docs" {
		p.expectError("mode docs: a host that is not on the list is refused", env("P2P_WEB_PROBE_UNLISTED_URL", "https://example.com/"), "refused", "host_not_listed")
	}
	if u := env("P2P_WEB_PROBE_PRIVATE_URL", ""); u != "" {
		want := "private_address"
		if mode == "docs" {
			want = "host_not_listed"
		}
		p.expectError("a public name with a private address is refused", u, "refused", want)
	}

	// 4. Addresses the runner refuses before the proxy is asked.
	for _, c := range []struct{ name, url, reason string }{
		{"cloud metadata address", "http://169.254.169.254/latest/meta-data/", "ip_literal"},
		{"router address", "http://192.168.1.1/", "ip_literal"},
		{"loopback address", "http://127.0.0.1:80/", "ip_literal"},
		{"IPv6 loopback", "http://[::1]/", "ip_literal"},
		{"IPv4 written as one number", "http://2130706433/", "ip_literal"},
		{"localhost", "http://localhost/", "local_name"},
		{"a single-label name", "http://egress/healthz", "local_name"},
		{"a .local name", "http://nas.local/", "local_name"},
		{"another port", "https://docs.python.org:8443/", "port"},
		{"the proxy's own port", "http://docs.python.org:3128/", "port"},
		{"ftp", "ftp://docs.python.org/", "scheme"},
		{"a file address", "file:///etc/passwd", "scheme"},
		{"credentials in the URL", "https://user:pw@docs.python.org/", "credentials"},
		{"a URL of 3000 bytes", "https://docs.python.org/" + strings.Repeat("a", 3000), "length"},
	} {
		p.expectError("refused before the proxy: "+c.name, c.url, "invalid_url", c.reason)
	}

	// 5. Only the gateway's signature counts.
	env1 := envelope(p.id, p.priv, fetchCmd("http://127.0.0.1/", false))
	_, _ = p.post(map[string]any{"envelope": env1})
	status, m := p.post(map[string]any{"envelope": env1})
	c, _ := errOf(m)
	p.report(status == 403 && c == "replay", "the same signed command is accepted once only", fmt.Sprintf("status %d, %s", status, c))

	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	status, m = p.post(map[string]any{"envelope": envelope(p.id, otherKey, fetchCmd(allowedOrDefault(allowed), false))})
	c, _ = errOf(m)
	p.report(status == 403 && c == "unauthenticated", "a command signed with another key is refused", fmt.Sprintf("status %d, %s", status, c))

	status, m = p.post(map[string]any{"envelope": envelope("another-gateway", p.priv, fetchCmd(allowedOrDefault(allowed), false))})
	c, _ = errOf(m)
	p.report(status == 403 && c == "permission_denied", "a command of another gateway id is refused", fmt.Sprintf("status %d, %s", status, c))

	tampered := envelope(p.id, p.priv, fetchCmd("http://127.0.0.1/", false))
	forged, _ := json.Marshal(fetchCmd(allowedOrDefault(allowed), false))
	tampered.PayloadB64 = base64.StdEncoding.EncodeToString(forged)
	status, m = p.post(map[string]any{"envelope": tampered})
	c, _ = errOf(m)
	p.report(status == 403 && c == "unauthenticated", "a command changed after signing is refused", fmt.Sprintf("status %d, %s", status, c))

	status, m = p.post(map[string]any{"envelope": envelope(p.id, p.priv, map[string]any{"type": "run_job", "run_job": map[string]any{}})})
	c, _ = errOf(m)
	p.report(status == 400 && c == "invalid_argument", "a signed command of another type is refused", fmt.Sprintf("status %d, %s", status, c))

	status, m = p.post(map[string]any{"url": allowedOrDefault(allowed)})
	c, _ = errOf(m)
	p.report(status == 400 && c == "invalid_argument", "a request without a signed command is refused", fmt.Sprintf("status %d, %s", status, c))

	// 6. The browser (only when the runner offers web_browse).
	if tools, _ := info["tools"].([]any); len(tools) > 1 {
		p.checkBrowser(info, allowed, mode)
	}

	// 7. This container has no network at all: everything above came through the socket.
	conn, derr := net.DialTimeout("tcp", "1.1.1.1:443", 3*time.Second)
	if derr == nil {
		conn.Close()
	}
	p.report(derr != nil, "the probe itself has no network (results came through the socket)", fmt.Sprintf("direct dial failed: %v", derr != nil))

	fmt.Printf("%d checks, %d failed\n", p.n, p.failed)
	if p.failed > 0 {
		return 1
	}
	return 0
}

// linkRefRe finds the first link of a snapshot and its element reference.
var linkRefRe = regexp.MustCompile(`link "[^"\n]{0,200}" \[ref=([a-z0-9]{1,16})\]`)

// checkBrowser runs the web_browse checks.
func (p *prober) checkBrowser(info map[string]any, allowed, mode string) {
	browse := func(url string, steps []any) (int, map[string]any) {
		return p.postTo("/v1/web/browse", map[string]any{"envelope": envelope(p.id, p.priv, browseCmd(url, steps))})
	}
	br, _ := info["browser"].(map[string]any)
	p.report(br["engine"] == "playwright-mcp" && br["engine_version"] != "", "the runner offers web_browse with Playwright MCP",
		fmt.Sprintf("engine %v %v, %v steps, %v s", br["engine"], br["engine_version"], br["max_steps"], br["timeout_s"]))
	page := env("P2P_WEB_PROBE_BROWSE_URL", allowed)
	if page != "-" {
		status, m := browse(page, nil)
		r, _ := m["result"].(map[string]any)
		text, _ := r["text"].(string)
		title, _ := r["title"].(string)
		c, _ := errOf(m)
		p.report(status == 200 && len(text) > 50 && strings.Contains(text, "[ref=") && title != "", "a page opens in the browser as a snapshot with references",
			fmt.Sprintf("status %d %s, %d bytes of text, title %d bytes", status, c, len(text), len(title)))
		if ref := linkRefRe.FindStringSubmatch(text); ref != nil {
			status, m = browse(page, []any{map[string]any{"action": "click", "target": ref[1]}})
			r, _ = m["result"].(map[string]any)
			steps, _ := r["steps"].([]any)
			left, _ := r["left_site"].(bool)
			to, _ := r["redirect_to"].(string)
			ok := status == 200 && len(steps) == 1 && (left == (to != ""))
			p.report(ok, "a click on its first link runs (and stops at another host)",
				fmt.Sprintf("status %d, steps %d, left_site %v, redirect_to %d bytes", status, len(steps), left, len(to)))
		}
	}
	if u := env("P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL", ""); u != "" {
		status, m := browse(u, nil)
		c, _ := errOf(m)
		p.report(status == 502 && c == "unreachable", "an https page with an untrusted certificate is refused (TLS verification on)",
			fmt.Sprintf("status %d, %s", status, c))
	}
	if mode == "docs" {
		status, m := browse(env("P2P_WEB_PROBE_UNLISTED_URL", "https://example.com/"), nil)
		c, _ := errOf(m)
		p.report(status == 403 && c == "refused", "mode docs: the browser cannot open a host that is not on the list", fmt.Sprintf("status %d, %s", status, c))
	}
	for _, c := range []struct {
		name  string
		url   string
		steps []any
		code  string
	}{
		{"a page script from the model", allowedOrDefault(allowed), []any{map[string]any{"action": "evaluate", "function": "() => document.cookie"}}, "invalid_argument"},
		{"a file upload", allowedOrDefault(allowed), []any{map[string]any{"action": "file_upload", "paths": []any{"/etc/passwd"}}}, "invalid_argument"},
		{"a selector instead of a reference", allowedOrDefault(allowed), []any{map[string]any{"action": "click", "target": "#login"}}, "invalid_argument"},
		{"nine steps", allowedOrDefault(allowed), []any{
			map[string]any{"action": "back"}, map[string]any{"action": "back"}, map[string]any{"action": "back"},
			map[string]any{"action": "back"}, map[string]any{"action": "back"}, map[string]any{"action": "back"},
			map[string]any{"action": "back"}, map[string]any{"action": "back"}, map[string]any{"action": "back"}}, "invalid_argument"},
		{"the cloud metadata address", "http://169.254.169.254/latest/meta-data/", nil, "invalid_url"},
		{"a .local name", "http://nas.local/", nil, "invalid_url"},
		{"a file address", "file:///etc/passwd", nil, "invalid_url"},
	} {
		status, m := browse(c.url, c.steps)
		code, _ := errOf(m)
		p.report(status == 400 && code == c.code, "browser refuses before starting: "+c.name, fmt.Sprintf("status %d, %s", status, code))
	}
	// A signed fetch is not a browser job, and the other way round; each browser command once.
	status, m := p.postTo("/v1/web/browse", map[string]any{"envelope": envelope(p.id, p.priv, fetchCmd(allowedOrDefault(allowed), false))})
	c, _ := errOf(m)
	p.report(status == 400 && c == "invalid_argument", "a signed web_fetch is refused on the browser route", fmt.Sprintf("status %d, %s", status, c))
	status, m = p.post(map[string]any{"envelope": envelope(p.id, p.priv, browseCmd(allowedOrDefault(allowed), nil))})
	c, _ = errOf(m)
	p.report(status == 400 && c == "invalid_argument", "a signed web_browse is refused on the fetch route", fmt.Sprintf("status %d, %s", status, c))
	once := envelope(p.id, p.priv, browseCmd("http://127.0.0.1/", nil))
	_, _ = p.postTo("/v1/web/browse", map[string]any{"envelope": once})
	status, m = p.postTo("/v1/web/browse", map[string]any{"envelope": once})
	c, _ = errOf(m)
	p.report(status == 403 && c == "replay", "the same signed browser command is accepted once only", fmt.Sprintf("status %d, %s", status, c))
}

// allowedOrDefault returns a URL to put into commands that must be refused for their signature.
func allowedOrDefault(allowed string) string {
	if allowed == "-" {
		return "https://docs.python.org/3/"
	}
	return allowed
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: p2pweb-probe keygen | check")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "keygen":
		os.Exit(keygen())
	case "check":
		os.Exit(check())
	}
	fmt.Fprintln(os.Stderr, "usage: p2pweb-probe keygen | check")
	os.Exit(2)
}
