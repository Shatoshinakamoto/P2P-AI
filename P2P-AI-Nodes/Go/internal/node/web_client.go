package node

// web_client.go -- forwards gateway-signed web_fetch commands to a p2pweb runner
// (docs/features/web-fetch.md; step 3 of docs/features/node-net-compose-desktop-design.md).
//
// The node never fetches a page itself: it sits on the volunteer's network (it must reach the
// gateway and Ollama), so a fetch made here could reach the LAN. With web_socket set it passes
// the gateway's signed envelope, unchanged, over a Unix socket to the web runner container. That
// container is attached only to an internal Docker network whose single way out is the egress
// proxy (internal/egress), which refuses private addresses. Without web_socket every web_fetch
// is refused.
//
// Trust boundaries: the envelope comes from the gateway (verified by HandleEnvelope); the runner
// verifies the same signature again, so the node can withhold a fetch but cannot change one; the
// page text it returns is data from the internet, size-bounded here and treated as untrusted by
// the gateway.
//
// Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin policy
// apply as for run_job; the runner must report network "internal" (it has no route of its own
// out) before every forwarded fetch, else the fetch is refused (NIST SC-7, fail closed); a fixed
// number of fetches at a time (CWE-400); bounded answer (CWE-770); only known error codes and
// short fixed messages pass through, never the runner's raw text (CWE-209); nothing about the
// URL is logged here (CWE-532).

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"time"
)

const (
	// maxWebFetches is how many fetches this node forwards at the same time.
	maxWebFetches = 4
	// webFetchTimeout bounds one forwarded fetch: the runner's own limit is at most 60 s.
	webFetchTimeout = 75 * time.Second
	// maxWebResponse bounds the runner's answer: at most 1 MiB of text plus links and JSON.
	maxWebResponse = 4 << 20
	// maxWebURL is the longest URL a web_fetch may carry (the runner's limit).
	maxWebURL = 2048
)

// webCodes are the error codes of the web runner that pass through to the gateway.
var webCodes = map[string]bool{"invalid_argument": true, "permission_denied": true, "unauthenticated": true,
	"expired": true, "replay": true, "resource_exhausted": true, "internal": true, "unavailable": true,
	"invalid_url": true, "refused": true, "timeout": true, "unreachable": true,
	"unsupported_content_type": true, "too_many_redirects": true}

// webReasonRe is the shape of an error reason: one of the runner's or the proxy's fixed words.
var webReasonRe = regexp.MustCompile(`^[a-z_]{1,40}$`)

func (n *Node) webHTTP(timeout time.Duration) *http.Client {
	sock := n.Cfg.WebSocket
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		DisableKeepAlives: true,
	}}
}

// webInfo returns the runner's GET /v1/web/info, or nil when there is no runner, it does not
// answer, or it is not confined to the proxy. Sent as "net" in capabilities, so the gateway
// knows this peer can fetch pages.
//
// SECURITY: a runner that reports any network but "internal" has a route of its own to the
// outside (it was started with P2P_WEB_ALLOW_DIRECT=1, DEV ONLY). It is not offered and not
// used (NIST SC-7, fail closed).
func (n *Node) webInfo() map[string]any {
	if n.Cfg.WebSocket == "" {
		return nil
	}
	res, err := n.webHTTP(3 * time.Second).Get("http://web/v1/web/info")
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var info map[string]any
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&info) != nil {
		return nil
	}
	if str(info, "network") != "internal" {
		return nil
	}
	return info
}

// refreshWeb re-sends capabilities when the web runner has appeared or gone since they were last
// sent. At most one info request per sandboxRecheck.
func (n *Node) refreshWeb() {
	if n.Cfg.WebSocket == "" {
		return
	}
	now := time.Now().UnixNano()
	if last := n.webCheck.Load(); last != 0 && now-last < int64(sandboxRecheck) {
		return
	}
	n.webCheck.Store(now)
	if (n.webInfo() != nil) != n.webUp.Load() {
		_, _ = n.authed("/v1/node/capabilities", n.Capabilities()) // best effort; retried next check
	}
}

// handleWebFetch applies the node's own policy, then forwards e to the web runner in the
// background and reports {"result": {...}} or a fixed error.
func (n *Node) handleWebFetch(e *Envelope, cmd map[string]any) {
	cid := str(cmd, "command_id")
	body := sub(cmd, "web_fetch")
	if n.Cfg.WebSocket == "" {
		// SECURITY: deny by default; this node has no web runner (CM-7).
		n.result(cid, false, "permission_denied", "net_tools_disabled", nil)
		return
	}
	if n.Cfg.Mode == "DISABLED" {
		n.result(cid, false, "permission_denied", "disabled", nil)
		return
	}
	// The same origin rule as run_inference and run_job.
	if allowed, ok := originAllowed[n.Cfg.Mode]; ok {
		o := str(body, "origin")
		if o == "" {
			o = "public"
		}
		if !contains(allowed, o) {
			n.result(cid, false, "permission_denied", "origin_denied", nil)
			return
		}
	}
	// SECURITY: a first bound before anything is sent on; the runner validates the URL in full.
	if u, ok := body["url"].(string); !ok || u == "" || len(u) > maxWebURL {
		n.result(cid, false, "invalid_argument", "url is missing or too long", nil)
		return
	}
	if n.webBusy.Add(1) > maxWebFetches {
		n.webBusy.Add(-1)
		n.result(cid, false, "resource_exhausted", "web runner busy", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer n.webBusy.Add(-1)
		n.forwardWebFetch(cid, e)
	}()
}

// forwardWebFetch sends the signed envelope to the runner and relays its answer.
func (n *Node) forwardWebFetch(cid string, e *Envelope) {
	// SECURITY: asked before every fetch, not once: a runner restarted without its confinement
	// must not get a single request (fail closed).
	if n.webInfo() == nil {
		n.result(cid, false, "unavailable", "web runner unreachable or not confined", nil)
		return
	}
	req, _ := json.Marshal(map[string]any{"envelope": e})
	res, err := n.webHTTP(webFetchTimeout).Post("http://web/v1/web/fetch", "application/json", bytes.NewReader(req))
	if err != nil {
		n.result(cid, false, "unavailable", "web runner unreachable", nil)
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxWebResponse+1))
	if err != nil || len(data) > maxWebResponse {
		n.result(cid, false, "internal", "web runner answer too large", nil)
		return
	}
	var out map[string]any
	if json.Unmarshal(data, &out) != nil {
		n.result(cid, false, "internal", "web runner answer invalid", nil)
		return
	}
	if ok, _ := out["ok"].(bool); !ok || res.StatusCode != 200 {
		code, msg := "internal", "web runner refused the fetch"
		var extra map[string]any
		if em, _ := out["error"].(map[string]any); em != nil {
			// Only known codes and fixed words pass through; the message is a fixed text of the runner.
			if c, _ := em["code"].(string); webCodes[c] {
				code = c
			}
			if m, _ := em["message"].(string); m != "" && len(m) <= 200 {
				msg = m
			}
			if r, _ := em["reason"].(string); webReasonRe.MatchString(r) {
				extra = map[string]any{"error_reason": r}
			}
		}
		n.result(cid, false, code, msg, extra)
		return
	}
	result, _ := out["result"].(map[string]any)
	if result == nil {
		n.result(cid, false, "internal", "web runner answer invalid", nil)
		return
	}
	n.result(cid, true, "", "", map[string]any{"result": result})
}
