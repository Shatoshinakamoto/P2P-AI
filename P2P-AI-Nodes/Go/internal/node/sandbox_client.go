package node

// sandbox_client.go -- forwards gateway-signed run_job and cancel_run commands to a p2psandbox
// runner (docs/features/sandbox-runner.md, NODE-SPEC section 3.2).
//
// The node never runs job code itself. With sandbox_socket set it passes the gateway's signed
// envelope, unchanged, over a Unix socket to the runner container, which verifies the signature
// again and runs the steps; the node relays the evidence to the gateway as the command result.
// Without sandbox_socket every run_job is refused. A cancel_run (the gateway gave up on a run:
// its client went away or the wait timed out) is forwarded the same way and stops the job.
//
// Trust boundaries: the envelope comes from the gateway (verified by HandleEnvelope); the runner
// is a separate, locked-down container reached only through the shared socket; the evidence it
// returns is treated as data and size-bounded here and re-validated by the gateway.
//
// Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin policy
// apply as for run_inference (ADMIN_ONLY etc.); one forwarded job at a time; bounded response
// (CWE-770); fixed error codes, never the runner's raw output, in failures (CWE-209).

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"time"
)

// maxSandboxResponse bounds the runner's answer: evidence plus a base64 zip (default limits give
// about 20 MiB; this leaves room for operator-raised limits).
const maxSandboxResponse = 96 << 20

func (n *Node) sandboxHTTP(timeout time.Duration) *http.Client {
	sock := n.Cfg.SandboxSocket
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		DisableKeepAlives: true,
	}}
}

// sandboxInfo returns the runner's GET /v1/sandbox/info, or nil when there is no runner or it
// does not answer. Sent as "sandbox" in capabilities, so the gateway knows this peer can run jobs.
func (n *Node) sandboxInfo() map[string]any {
	if n.Cfg.SandboxSocket == "" {
		return nil
	}
	res, err := n.sandboxHTTP(3 * time.Second).Get("http://sandbox/v1/sandbox/info")
	if err != nil {
		return nil
	}
	defer res.Body.Close()
	var info map[string]any
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&info) != nil {
		return nil
	}
	return info
}

// sandboxRecheck is how often Cycle asks the runner whether it is still there.
const sandboxRecheck = 30 * time.Second

// refreshSandbox re-sends capabilities when the runner has appeared or gone since they were last
// sent, so the gateway stops routing runs to a runner that stopped (or starts once it is up,
// whichever container started first). At most one info request per sandboxRecheck.
func (n *Node) refreshSandbox() {
	if n.Cfg.SandboxSocket == "" {
		return
	}
	now := time.Now().UnixNano()
	if last := n.sandboxCheck.Load(); last != 0 && now-last < int64(sandboxRecheck) {
		return
	}
	n.sandboxCheck.Store(now)
	if (n.sandboxInfo() != nil) != n.sandboxUp.Load() {
		_, _ = n.authed("/v1/node/capabilities", n.Capabilities()) // best effort; retried next check
	}
}

// handleRunJob applies the node's own policy, then forwards e to the runner in the background.
func (n *Node) handleRunJob(e *Envelope, cmd map[string]any) {
	cid := str(cmd, "command_id")
	body := sub(cmd, "run_job")
	if n.Cfg.SandboxSocket == "" {
		// SECURITY: deny by default; this node has no sandbox (CM-7).
		n.result(cid, false, "permission_denied", "sandbox_disabled", nil)
		return
	}
	if n.Cfg.Mode == "DISABLED" {
		n.result(cid, false, "permission_denied", "disabled", nil)
		return
	}
	// The same origin rule as run_inference: PRIVATE serves owner, TRUSTED owner|trusted,
	// ADMIN_ONLY admin, PUBLIC anyone.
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
	if !n.sandboxBusy.CompareAndSwap(false, true) {
		n.result(cid, false, "resource_exhausted", "sandbox busy", nil)
		return
	}
	wall := int(num(body, "wall_s"))
	if wall <= 0 || wall > 3600 {
		wall = 3600
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		defer n.sandboxBusy.Store(false)
		n.forwardRunJob(cid, e, time.Duration(wall+30)*time.Second)
	}()
}

func (n *Node) forwardRunJob(cid string, e *Envelope, timeout time.Duration) {
	req, _ := json.Marshal(map[string]any{"envelope": e})
	res, err := n.sandboxHTTP(timeout).Post("http://sandbox/v1/sandbox/run", "application/json", bytes.NewReader(req))
	if err != nil {
		n.result(cid, false, "unavailable", "sandbox unreachable", nil)
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxSandboxResponse+1))
	if err != nil || len(data) > maxSandboxResponse {
		n.result(cid, false, "internal", "sandbox answer too large", nil)
		return
	}
	var out map[string]any
	if json.Unmarshal(data, &out) != nil {
		n.result(cid, false, "internal", "sandbox answer invalid", nil)
		return
	}
	if ok, _ := out["ok"].(bool); !ok || res.StatusCode != 200 {
		code, msg := "internal", "sandbox refused the job"
		if em, _ := out["error"].(map[string]any); em != nil {
			// Only known codes pass through; the message is a fixed text from the runner.
			if c, _ := em["code"].(string); validCodes[c] {
				code = c
			}
			if m, _ := em["message"].(string); len(m) <= 200 {
				msg = m
			}
		}
		n.result(cid, false, code, msg, nil)
		return
	}
	n.result(cid, true, "", "", map[string]any{"result": map[string]any{
		"evidence": out["evidence"], "artifact_zip_b64": out["artifact_zip_b64"]}})
}

// cancelTimeout bounds a forwarded cancel_run: the runner answers at once (it only signals the
// running job), so a slow answer means the runner is stuck and the node gives up.
const cancelTimeout = 10 * time.Second

// handleCancelRun forwards a gateway-signed cancel_run to the runner in the background and
// reports {"cancelled": bool} (false when that job is not running, for example because it already
// ended). It is accepted in every mode: stopping a job never starts work, and a node switched to
// DISABLED while a job runs must still be able to stop it.
//
// SECURITY: the node does not decide which job stops. It passes the signed envelope unchanged and
// the runner verifies the signature, the replay cache and the job id (CWE-345, CWE-284). Deny by
// default without a sandbox socket (CM-7). The answer is size-bounded (CWE-770).
func (n *Node) handleCancelRun(e *Envelope, cmd map[string]any) {
	cid := str(cmd, "command_id")
	if n.Cfg.SandboxSocket == "" {
		n.result(cid, false, "permission_denied", "sandbox_disabled", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		req, _ := json.Marshal(map[string]any{"envelope": e})
		res, err := n.sandboxHTTP(cancelTimeout).Post("http://sandbox/v1/sandbox/cancel", "application/json", bytes.NewReader(req))
		if err != nil {
			n.result(cid, false, "unavailable", "sandbox unreachable", nil)
			return
		}
		defer res.Body.Close()
		var out map[string]any
		if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out) != nil {
			n.result(cid, false, "internal", "sandbox answer invalid", nil)
			return
		}
		if ok, _ := out["ok"].(bool); !ok || res.StatusCode != 200 {
			code := "internal"
			if em, _ := out["error"].(map[string]any); em != nil {
				if c, _ := em["code"].(string); validCodes[c] {
					code = c
				}
			}
			// A fixed message: never the runner's raw text (CWE-209).
			n.result(cid, false, code, "sandbox refused the cancel", nil)
			return
		}
		cancelled, _ := out["cancelled"].(bool)
		n.result(cid, true, "", "", map[string]any{"result": map[string]any{"cancelled": cancelled}})
	}()
}

var validCodes = map[string]bool{"invalid_argument": true, "permission_denied": true, "unauthenticated": true,
	"expired": true, "replay": true, "resource_exhausted": true, "internal": true, "unavailable": true}
