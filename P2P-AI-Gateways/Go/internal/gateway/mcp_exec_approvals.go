// mcp_exec_approvals.go lets MCP clients call sandbox tools (toolkit phase T4, ADR-019; guide
// docs/features/remote-mcp-endpoint.md#exec-sessions-sandbox-tools-with-approvals).
//
// Until now an MCP session offered host and gateway tools only (modelToolKinds), because the MCP
// endpoint had no approval path and sandbox tools such as run_command run code the caller chose.
// This file adds that path. It mirrors agent-run approvals (agent_runs_approvals.go) so a client
// such as the P2P-AI IDE handles both the same way:
//
//	POST /v1/projects/{id}/mcp?access=exec            an exec session: write tools plus sandbox tools
//	GET  /v1/projects/{id}/mcp/approvals              the session's pending calls (Mcp-Session-Id header)
//	POST /v1/projects/{id}/mcp/approvals              {approval_id, decision: approve|reject, arguments_sha256}
//
// How it works (two steps, no long-held request):
//  1. The model asks for an exec-class tool (run_command, run_tests, test_matrix, run_python,
//     process_start, process_write). The gateway checks the call as usual, records a pending
//     approval bound to the tool and the SHA-256 of the checked arguments, and answers with a tool
//     error "approval_pending" that carries approval_id, arguments_sha256 and expires_at.
//  2. The person approves (or rejects) in the client, which POSTs the decision. When the model
//     calls the same tool with the same arguments again, the approved record is used once and the
//     tool runs. A rejected record answers "approval_rejected" once; an expired one is gone.
//
// Tools whose class is read (fixed git reads, diagnostics, lookup_docs, os info) run at once in an
// exec session, like in agent runs; they still need the exec policy and the editor role.
//
// Inputs / trust boundaries: the tool call comes from an MCP client driven by a model
// (untrusted); the decision comes from the session's own key over the API (authenticated, rate
// limited by handleProjects); the session id comes from a header and is checked like on the MCP
// endpoint itself.
//
// SECURITY controls:
//   - Off by default: GATEWAY_MCP_EXEC, which needs GATEWAY_MCP_ENDPOINT and GATEWAY_EXEC (admin or
//     all); config validation fails closed at start (CISA Secure by Design, NIST CM-7).
//   - Least privilege: an exec session needs the editor role and the exec policy for the key when it
//     opens, at every call, when a decision is made and again before the tool runs (NIST AC-3 on
//     every access, AC-6, CWE-613).
//   - Human approval for code execution: no exec-class call runs without an approve for that exact
//     tool and argument digest (OWASP LLM06, NIST AC-3). An approval is used once (CWE-294).
//   - What you see is what you approve: the approve must carry the SHA-256 the GET showed (CWE-345,
//     CWE-367); the digest is of the arguments after parseToolRequest, so path canonicalisation
//     cannot turn an approved call into another one.
//   - Ownership: only the key and the session that asked see and decide its approvals; another key
//     or another session gets the same 404 as an unknown one (CWE-639, OWASP API1).
//   - One decision, under the store lock; a late or repeated decision gets 409 (CWE-362).
//   - Bounded: at most mcpMaxApprovals records per session, each expiring after
//     agentDefaultApprovalTimeout; they live in memory only and end with the session (CWE-400,
//     CWE-770).
//   - Privacy: arguments are shown only to the owner key; logs carry key, session, tool and
//     decision only (NIST AU-2, AU-3, CWE-532).
//
// Limitation (documented): the approving key is the session's own key, as for agent runs. The
// gateway proves the client asked for each exact call; it cannot prove a person, not a program,
// pressed the button. Operators who need that keep GATEWAY_MCP_EXEC off and use agent runs from
// the gateway's own UI.
//
// Dependencies: Go standard library only.
package gateway

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
)

// mcpMaxApprovals bounds the approval records one session holds at once (pending, approved but
// not yet used, or rejected but not yet told to the model). A variable so tests can shorten it.
var mcpMaxApprovals = 8

// Errors of the approval store.
var errMCPApprovalsFull = errors.New("too many approvals in this session")

// mcpApproval is one exec-class call that waits for, or has, a decision.
type mcpApproval struct {
	ID       string
	Tool     string
	Args     Map
	ArgsSHA  string
	Created  time.Time
	Expires  time.Time
	decision string // "" (pending), approvalApproved or approvalRejected; set once under the lock
}

// mcpExecSession reports whether s may use sandbox tools (an exec session).
func mcpExecSession(s *mcpSession) bool { return s != nil && s.Access == "exec" }

// mcpExecAllowed reports whether key k may use an exec session now: the gateway's switch and its
// exec policy for the key, and the editor role on the project.
//
// SECURITY: checked when the session opens, at every call, at every decision and before a tool
// runs (NIST AC-3 on every access, CWE-613).
func (g *Gateway) mcpExecAllowed(k *APIKey, role string) bool {
	return g.Cfg.MCPExec && g.execAllowed(k) && roleAtLeast(role, roleEditor)
}

// mcpNeedsApproval reports whether a call of t in an MCP session waits for an approval: tools that
// run code the caller chose (access class "exec"). Write tools keep the session-level consent of
// ?access=write, as before; fixed read-only sandbox tools run at once.
func mcpNeedsApproval(t workspaceTool) bool { return toolAccessClass(t) == "exec" }

// pruneApprovalsLocked drops the expired approvals of s.
func (m *mcpStore) pruneApprovalsLocked(s *mcpSession, now time.Time) {
	kept := s.approvals[:0]
	for _, a := range s.approvals {
		if now.Before(a.Expires) {
			kept = append(kept, a)
		}
	}
	for i := len(kept); i < len(s.approvals); i++ {
		s.approvals[i] = nil // let the dropped records (and their arguments) be collected
	}
	s.approvals = kept
}

// approvalFor is the one store step of a call that needs an approval. It returns:
//   - run=true when an approved record for this tool and digest exists; the record is used up;
//   - otherwise the record the client must decide (an existing pending one for the same call, or a
//     new one), or a rejected record (told once, then dropped: rejected=true).
//
// SECURITY: matching is on tool name and the digest of the checked arguments, so an approval cannot
// be spent on another tool or other arguments (CWE-345); a used record is removed under the lock,
// so two calls cannot both spend it (CWE-362, CWE-294).
func (m *mcpStore) approvalFor(s *mcpSession, tool string, args Map) (a *mcpApproval, run, rejected bool, err error) {
	digest := argsDigest(args)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sessions[s.ID] != s {
		return nil, false, false, errMCPApprovalsFull // the session ended meanwhile; the caller refuses
	}
	now := m.now()
	m.pruneApprovalsLocked(s, now)
	for i, x := range s.approvals {
		if x.Tool != tool || x.ArgsSHA != digest {
			continue
		}
		switch x.decision {
		case approvalApproved, approvalRejected:
			s.approvals = append(s.approvals[:i], s.approvals[i+1:]...)
			c := *x
			return &c, x.decision == approvalApproved, x.decision == approvalRejected, nil
		default:
			c := *x
			return &c, false, false, nil // still pending: the same id again, no duplicate
		}
	}
	if len(s.approvals) >= mcpMaxApprovals {
		return nil, false, false, errMCPApprovalsFull
	}
	x := &mcpApproval{ID: "apr_" + randHex(16), Tool: tool, Args: args, ArgsSHA: digest,
		Created: now, Expires: now.Add(agentDefaultApprovalTimeout)}
	s.approvals = append(s.approvals, x)
	c := *x
	return &c, false, false, nil
}

// pendingApprovals returns copies of the session's pending approvals, oldest first.
func (m *mcpStore) pendingApprovals(s *mcpSession) []mcpApproval {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneApprovalsLocked(s, m.now())
	out := []mcpApproval{}
	for _, a := range s.approvals {
		if a.decision == "" {
			out = append(out, *a)
		}
	}
	return out
}

// decideApproval records the owner's decision on a pending approval of s. An approve starts a fresh
// window of agentDefaultApprovalTimeout in which the model's repeated call may use it.
//
// SECURITY: only a pending, unexpired record with this id; an approve must name the digest of the
// arguments that were shown (CWE-345); one decision only (CWE-362).
func (m *mcpStore) decideApproval(s *mcpSession, approvalID, decision, digest string) (*mcpApproval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	m.pruneApprovalsLocked(s, now)
	for _, a := range s.approvals {
		if a.ID != approvalID {
			continue
		}
		if a.decision != "" {
			return nil, errApprovalNotPending
		}
		if decision == approvalApproved && digest != a.ArgsSHA {
			return nil, errApprovalMismatch
		}
		a.decision = decision
		a.Expires = now.Add(agentDefaultApprovalTimeout)
		c := *a
		return &c, nil
	}
	return nil, errApprovalNotPending
}

// mcpApprovalView is the API form of an approval, the same fields as an agent-run approval
// (approvalView) with session_id in place of run_id, step and call.
func mcpApprovalView(s *mcpSession, a *mcpApproval, state string) Map {
	return Map{"object": "mcp.session.approval", "id": a.ID, "session_id": s.ID, "tool": a.Tool,
		"access": toolAccessClass(workspaceTools[a.Tool]), "arguments": a.Args, "arguments_sha256": a.ArgsSHA,
		"created_at": a.Created.Unix(), "expires_at": a.Expires.Unix(), "state": state}
}

// mcpApprovalGate decides what a call that needs an approval does now. It returns ran=false after it
// has written the tool error the client gets (approval_pending, approval_rejected or
// approval_limit); ran=true means the approval was used and the caller runs the tool.
func (g *Gateway) mcpApprovalGate(w http.ResponseWriter, k *APIKey, s *mcpSession, pr *Project, t workspaceTool,
	args Map, id json.RawMessage) (ran bool) {
	a, run, rejected, err := g.mcp.approvalFor(s, t.Name, args)
	switch {
	case err != nil:
		mcpToolError(w, id, "approval_limit", "this session has the most calls waiting for a decision it may hold; "+
			"decide or let them expire first")
		return false
	case run:
		g.tstats.approval(t.Name, "approved")
		log.Printf("mcp: key %s runs approved call %s (%s) in %s on project %s", k.ID, a.ID, t.Name, s.ID, pr.ID)
		return true
	case rejected:
		g.tstats.approval(t.Name, "rejected")
		mcpToolErrorWith(w, id, "approval_rejected", "the user rejected this call, so it did not run", Map{"approval_id": a.ID})
		return false
	}
	// SECURITY: the answer carries the id and digest (so a client can show the prompt without a
	// second request) but not the arguments, which the model already has (CWE-200).
	mcpToolErrorWith(w, id, "approval_pending",
		"this call runs code and waits for the user's approval; once the user approved it, call the same tool "+
			"with the same arguments again", Map{"approval_id": a.ID, "arguments_sha256": a.ArgsSHA, "tool": t.Name,
			"expires_at": a.Expires.Unix(), "decide": "/v1/projects/" + pr.ID + "/mcp/approvals"})
	return false
}

// handleMCPApprovals serves GET and POST /v1/projects/{id}/mcp/approvals for the session named by
// the Mcp-Session-Id header.
//
// SECURITY: the session's own key only (a session of another key or project is reported like an
// unknown one, CWE-639); body fields allow-listed (CWE-20); the editor role and the exec policy are
// re-checked before a decision is recorded (NIST AC-3); every decision is logged without its
// arguments (NIST AU-2, AU-3).
func (g *Gateway) handleMCPApprovals(w http.ResponseWriter, r *http.Request, k *APIKey, projectID string) *apiErr {
	if g.mcp == nil || !g.Cfg.MCPExec {
		return newErr(503, "MCP exec sessions are not enabled on this gateway", "service_unavailable")
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		return newErr(405, "use GET to list and POST to decide", "method_not_allowed")
	}
	s := g.mcp.get(r.Header.Get("Mcp-Session-Id"), k.ID, projectID, "exec")
	if s == nil {
		return newErr(404, "no such MCP exec session (send its id in Mcp-Session-Id)", "not_found")
	}
	_, role, err := g.projects.Get(k.ID, projectID)
	if err != nil {
		g.mcp.remove(s.ID)
		return projectErr(err)
	}
	if r.Method == http.MethodGet {
		data := []Map{}
		for _, a := range g.mcp.pendingApprovals(s) {
			data = append(data, mcpApprovalView(s, &a, "pending"))
		}
		return ok(w, Map{"object": "list", "data": data})
	}
	if !g.mcpExecAllowed(k, role) {
		return newErr(403, "deciding a call that runs code needs the editor role and the gateway's exec policy for this key", "exec_not_allowed")
	}
	body, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	bad := func(msg string) *apiErr { return newErr(400, msg, "invalid_request") }
	for key := range body {
		switch key {
		case "approval_id", "decision", "arguments_sha256":
		default:
			return bad("unknown field " + safeField(key))
		}
	}
	id, _ := body["approval_id"].(string)
	if !agentApprovalIDRe.MatchString(id) {
		return bad("approval_id must be an approval id")
	}
	digest, _ := body["arguments_sha256"].(string)
	var decision string
	switch body["decision"] {
	case "approve":
		decision = approvalApproved
		if !agentDigestRe.MatchString(digest) {
			return bad("arguments_sha256 (64 lowercase hex digits, from the GET) is required to approve")
		}
	case "reject":
		decision = approvalRejected
	default:
		return bad(`decision must be "approve" or "reject"`)
	}
	a, err := g.mcp.decideApproval(s, id, decision, digest)
	switch {
	case errors.Is(err, errApprovalMismatch):
		return newErr(409, "the arguments differ from the ones this approval was shown with; read the approval again", "arguments_mismatch")
	case err != nil:
		return newErr(409, "no such pending approval (decided, expired, or the session has ended)", "approval_not_pending")
	}
	// SECURITY: an audit record of every decision, without the arguments (NIST AU-2, AU-3).
	log.Printf("mcp: key %s %s call %s (%s) in %s on project %s", k.ID, decision, a.ID, a.Tool, s.ID, projectID)
	view := mcpApprovalView(s, a, decision)
	delete(view, "arguments")
	return ok(w, view)
}
