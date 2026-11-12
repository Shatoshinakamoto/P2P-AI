package node

// sandbox_session.go -- forwards gateway-signed process-session commands (session_open,
// session_op) to the p2psandbox runner (docs/features/sandbox-sessions.md).
//
// A session lets a model start long-running processes in the sandbox (a server, a REPL, a
// debugger), read their output, write to their input and stop them. The runner holds the session;
// the node only relays: it passes the gateway's signed envelope unchanged over the runner's Unix
// socket, adds the content of a session_open (inputs by reference and the snapshot of a project
// copy, exactly as for a run_job) and relays the runner's answer as the command result.
//
// Trust boundaries: the envelope comes from the gateway (verified by HandleEnvelope, and again by
// the runner); the runner's answer is data, size-bounded here and re-validated by the gateway.
//
// Security controls: opt-in only, like run_job (no sandbox socket: refused, NIST CM-7); the node's
// mode and origin policy apply to every operation that starts or feeds work, while close and stop
// are accepted in every mode, so a node switched to DISABLED can still end a session; bounded
// answers (CWE-770); only known error codes and short runner texts pass through (CWE-209). The
// node never chooses which session an operation reaches: the runner checks the signed session id
// (CWE-345, CWE-284).

import (
	"bytes"
	"encoding/json"
	"io"
	"time"
)

const (
	// sessionsFeature is listed under sandbox.node_features: this node forwards session_open and
	// session_op. The gateway opens sessions only when the node and the runner (sandbox.features,
	// "sessions_v1") both list it.
	sessionsFeature = "sessions_v1"
	// maxSessionAnswer bounds a session_op answer: a read returns at most 64 KiB of output, which
	// JSON escaping can grow about six times, plus the process list.
	maxSessionAnswer = 1 << 20
	// sessionOpTimeout bounds one forwarded operation: a read waits at most 5 s, a stop at most
	// about 4 s, a close a little longer while every process is reaped.
	sessionOpTimeout = 30 * time.Second
	// sessionOpenTimeout bounds a session_open, which writes the session's files first.
	sessionOpenTimeout = 2 * time.Minute
)

// handleSession applies the node's own policy to a session_open or session_op, then forwards it
// to the runner in the background.
func (n *Node) handleSession(e *Envelope, cmd map[string]any) {
	cid, typ := str(cmd, "command_id"), str(cmd, "type")
	body := sub(cmd, typ)
	if n.Cfg.SandboxSocket == "" {
		// SECURITY: deny by default; this node has no sandbox (CM-7).
		n.result(cid, false, "permission_denied", "sandbox_disabled", nil)
		return
	}
	// Ending work is always allowed; anything that starts or feeds work follows the node's mode
	// and origin rule, as run_job does (PRIVATE serves owner, TRUSTED owner|trusted, ADMIN_ONLY
	// admin, PUBLIC anyone).
	ending := typ == "session_op" && (str(body, "op") == "close" || str(body, "op") == "stop")
	if !ending {
		if n.Cfg.Mode == "DISABLED" {
			n.result(cid, false, "permission_denied", "disabled", nil)
			return
		}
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
	}
	if typ == "session_op" {
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			out, code, msg := n.sandboxCall("/v1/sandbox/session/op", map[string]any{"envelope": e}, sessionOpTimeout, maxSessionAnswer, "sandbox refused the command")
			if out == nil {
				n.result(cid, false, code, msg, nil)
				return
			}
			n.result(cid, true, "", "", map[string]any{"result": out["result"]})
		}()
		return
	}
	// session_open: the same inputs by reference and project-copy snapshot as a run_job.
	inputs, grant, serr := parseRunInputs(body)
	if serr != nil {
		n.result(cid, false, "invalid_argument", serr.msg, nil)
		return
	}
	ws, serr := parseRunWorkspace(body)
	if serr != nil {
		n.result(cid, false, serr.code, serr.msg, nil)
		return
	}
	if ws != nil && n.Workspaces == nil {
		// SECURITY: no copies without workspace sync; refused before the runner is asked (AC-3).
		n.result(cid, false, "failed_precondition", "workspace sync is off on this node", nil)
		return
	}
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		msg := map[string]any{"envelope": e}
		if len(inputs) > 0 {
			data, ferr := n.fetchRunInputs(inputs, grant)
			if ferr != nil {
				n.result(cid, false, ferr.code, ferr.msg, nil)
				return
			}
			msg["input_data"] = data
		}
		if ws != nil {
			files, werr := n.snapshotWorkspace(ws)
			if werr != nil {
				n.result(cid, false, werr.code, werr.msg, nil)
				return
			}
			msg["workspace_files"] = files
		}
		out, code, text := n.sandboxCall("/v1/sandbox/session/open", msg, sessionOpenTimeout, maxSessionAnswer, "sandbox refused the session")
		if out == nil {
			n.result(cid, false, code, text, nil)
			return
		}
		n.result(cid, true, "", "", map[string]any{"result": map[string]any{"session": out["session"]}})
	}()
}

// sandboxCall posts msg to the runner's path and returns its decoded answer, or nil with a wire
// code and a short message (refused when the runner gave none usable). SECURITY: the answer is bounded before it is decoded (CWE-770); only
// known codes and texts of at most 200 bytes pass through, never raw output (CWE-209).
func (n *Node) sandboxCall(path string, msg map[string]any, timeout time.Duration, maxBytes int64, refused string) (map[string]any, string, string) {
	req, _ := json.Marshal(msg)
	res, err := n.sandboxHTTP(timeout).Post("http://sandbox"+path, "application/json", bytes.NewReader(req))
	if err != nil {
		return nil, "unavailable", "sandbox unreachable"
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil || int64(len(data)) > maxBytes {
		return nil, "internal", "sandbox answer too large"
	}
	var out map[string]any
	if json.Unmarshal(data, &out) != nil {
		return nil, "internal", "sandbox answer invalid"
	}
	if ok, _ := out["ok"].(bool); !ok || res.StatusCode != 200 {
		code, text := "internal", refused
		if em, _ := out["error"].(map[string]any); em != nil {
			if c, _ := em["code"].(string); validCodes[c] {
				code = c
			}
			if m, _ := em["message"].(string); m != "" && len(m) <= 200 {
				text = m
			}
		}
		return nil, code, text
	}
	return out, "", ""
}
