package sandbox

// server.go -- the runner's HTTP API on a Unix socket shared with the node container.
//
//	GET  /v1/sandbox/info    -> {version, network, limits, features, platform}
//	POST /v1/sandbox/run     {"envelope": SignedEnvelope, "input_data"?: [base64, ...]} -> {ok, evidence | error}
//	POST /v1/sandbox/cancel  {"envelope": SignedEnvelope of a cancel_run} -> {ok, cancelled}
//	POST /v1/sandbox/session/open {"envelope": session_open, "input_data"?, "workspace_files"?} -> {ok, session}
//	POST /v1/sandbox/session/op   {"envelope": session_op} -> {ok, result}
//
// Sessions (session.go, feature "sessions_v1"): a session_open holds the runner for one process
// session; each session_op (start | read | write | stop | list | close) is its own signed
// envelope naming the session, so the node can relay, delay or drop operations but never make
// one up (CWE-345).
//
// Inputs / trust boundaries:
//   - Only the node container can reach the socket (a tmpfs volume shared by the two containers,
//     mode 0660). The node is still not trusted to choose what runs: the runner verifies the
//     gateway's Ed25519 envelope itself (same rules as NODE-SPEC section 3.1, its own replay
//     cache), so a compromised node, or a job that reaches the socket, cannot run anything the
//     gateway did not sign (CWE-345, CWE-294, NIST SC-8(1) for integrity).
//
// Security controls: request body bounded before parsing (CWE-770); one job at a time (429 when
// busy); errors are fixed codes and short messages that never echo input (CWE-209, CWE-117);
// evidence output is the only data returned. input_data (the content of the job's inputs by
// reference, which the node downloaded from the gateway) is outside the signature, so every
// entry is checked against the size and SHA-256 in the signed inputs list (spec.go SupplyInputs,
// CWE-345).
//
// Dependencies: Go standard library; internal/node for the envelope verifier shared with the node.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

// Server serves the sandbox API for one Runner.
type Server struct {
	Runner   *Runner
	Verifier *node.EnvelopeVerifier
	// Platform is the sandbox's capability record v1 (docs/features/peer-capabilities.md), or nil.
	Platform map[string]any
	// Network is "none" when the runner checked that its namespace has only loopback, or
	// "present" when P2P_SANDBOX_ALLOW_NETWORK=1 let it start anyway (INSECURE, DEV ONLY).
	// SECURITY: reported as-is, so a gateway can refuse a runner whose jobs could reach the
	// network (gateways only send run_job to "none"). Empty is reported as "present": the
	// value must be proven, not assumed (fail closed).
	Network string
	// Isolation, Backend and Backends describe how a Windows runner isolates jobs (ADR-036,
	// NODE-SPEC section 3): "container" + "vm" for the VM's runner, "host-os" + "codex-elevated"
	// for a desktop runner on the Codex backend. Left empty on Linux, where the record stays as
	// before (a record without isolation means container). Backends must contain Backend.
	Isolation string
	Backend   string
	Backends  []string
	// CopyKind is the project copy kind this runner serves (ADR-035 U2): "universal" for the
	// universal sandbox container, "" for an OS runner. Reported in info as "copy_kind"; the
	// gateway places universal copies only on such runners and other copies never there.
	CopyKind string
	// AfterJob runs once the job's processes are gone and before the response is written. A
	// non-nil error means the sandbox can no longer be trusted (for example its socket was
	// replaced): the response is still sent, then Fatal is called.
	AfterJob func() error
	Fatal    func(error)
	Now      func() time.Time
	// Lab is set on an offline-lab runner (ADR-063, lab.go): it then takes lab jobs only.
	Lab *Lab
}

// maxRequestBytes bounds a run request: the envelope's payload is base64 JSON carrying gzip+
// base64 files (two base64 expansions of the file budget), input_data is base64 once, plus
// 1 MiB of JSON.
func (s *Server) maxRequestBytes() int64 {
	l := s.Runner.Limits
	// Workspace snapshots: base64 of their bytes plus up to about 1.1 KiB of path and JSON per file.
	return l.MaxFilesBytes*16/9 + l.MaxFilesBytes*4/3 + l.MaxWorkspaceBytes*4/3 + int64(l.MaxWorkspaceFiles)*1200 + (1 << 20)
}

// Features are the optional parts of the API this runner implements, listed in info:
// "inputs_v1" = run_job inputs by reference with their content in input_data;
// "workspace_v1" = run_job.workspace, a snapshot of the node's project copy in workspace_files.
var Features = []string{"inputs_v1", "workspace_v1"}

// maxSessionOpBytes bounds a session_op request: an envelope whose body carries at most
// sessionWriteMax bytes of stdin data (JSON escaping and base64 included) or one argv.
func (s *Server) maxSessionOpBytes() int64 {
	l := s.Runner.Limits
	return int64(l.MaxArgs)*int64(l.MaxArgBytes)*8 + (64 << 10)
}

// Info is the body of GET /v1/sandbox/info.
func (s *Server) Info() map[string]any {
	l := s.Runner.Limits
	network := s.Network
	if network != "none" {
		network = "present"
	}
	features := append([]string{}, Features...)
	if l.MaxSessionS > 0 {
		features = append(features, SessionFeature)
	}
	info := map[string]any{"version": Version, "network": network,
		"limits": map[string]any{"max_wall_s": l.MaxWallS, "max_step_s": l.MaxStepS, "max_steps": l.MaxSteps,
			"max_output_bytes": l.MaxOutputBytes, "max_files": l.MaxFiles, "max_files_bytes": l.MaxFilesBytes,
			"max_artifact_bytes": l.MaxArtifact, "max_artifact_files": l.MaxArtifactN,
			"max_workspace_files": l.MaxWorkspaceFiles, "max_workspace_bytes": l.MaxWorkspaceBytes,
			"max_session_s": l.MaxSessionS},
		"features": features, "platform": s.Platform,
		// Job confinement (confine_linux.go): "landlock" with its kernel ABI, or "none".
		"confinement": s.Runner.Confinement(), "landlock_abi": s.Runner.ConfineABI}
	if s.Backend != "" {
		// SECURITY: the gateway allow-lists these and refuses a record whose backend does not match its
		// isolation, so a runner cannot claim a stronger backend by accident (NIST AC-4).
		info["isolation"], info["backend"], info["backends"] = s.Isolation, s.Backend, s.Backends
	}
	if s.CopyKind != "" {
		info["copy_kind"] = s.CopyKind
	}
	if s.Lab != nil {
		// The gateway pins lab.pubkey and verifies every lab attestation against it (labs.go).
		info["lab"] = s.Lab.Info()
	}
	return info
}

// CopyKinds are the values of P2P_SANDBOX_COPY_KIND besides "" (an OS runner).
var CopyKinds = []string{"universal"}

// ParseCopyKind checks P2P_SANDBOX_COPY_KIND. SECURITY: allow-list, fail closed (CWE-20).
func ParseCopyKind(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	for _, k := range CopyKinds {
		if v == k {
			return v, nil
		}
	}
	return "", errors.New("P2P_SANDBOX_COPY_KIND must be universal or empty")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": map[string]any{"code": code, "message": msg}})
}

// ServeHTTP implements the three routes; anything else is 404.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1/sandbox/info":
		writeJSON(w, 200, s.Info())
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandbox/run":
		s.run(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandbox/cancel":
		s.cancel(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandbox/session/open":
		s.sessionOpen(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sandbox/session/op":
		s.sessionOp(w, r)
	default:
		fail(w, 404, "not_found", "not found")
	}
}

// maxCancelBytes bounds a cancel request: an envelope with a one-field body.
const maxCancelBytes = 64 << 10

// verified decodes a sandboxRequest from r (at most limit bytes) and verifies the gateway's
// signature. It returns the command and the request when the command's type is want; otherwise
// it writes the error and returns nil.
//
// SECURITY: the runner trusts only the gateway's signature, not the node (CWE-345), and the
// verifier's replay cache allows each envelope once (CWE-294). The body is bounded before it is
// decoded (CWE-770).
func (s *Server) verified(w http.ResponseWriter, r *http.Request, limit int64, want string) (map[string]any, *sandboxRequest) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	var req sandboxRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Envelope == nil {
		fail(w, 400, "invalid_argument", "body must be {\"envelope\": SignedEnvelope}")
		return nil, nil
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	cmd, err := s.Verifier.Verify(req.Envelope, now().Unix())
	if err != nil {
		code := "unauthenticated"
		var ee *node.EnvelopeError
		if errors.As(err, &ee) {
			code = map[string]string{"untrusted_gateway": "permission_denied", "expired": "expired", "replay": "replay"}[ee.Code]
			if code == "" {
				code = "unauthenticated"
			}
		}
		fail(w, 403, code, "envelope refused")
		return nil, nil
	}
	if t, _ := cmd["type"].(string); t != want {
		fail(w, 400, "invalid_argument", "only "+want+" commands are accepted here")
		return nil, nil
	}
	return cmd, &req
}

// sandboxRequest is the body of POST /v1/sandbox/run and /v1/sandbox/cancel (which uses only
// the envelope). Everything but the envelope is content the node supplies for the signed job.
type sandboxRequest struct {
	Envelope  *node.Envelope `json:"envelope"`
	InputData []string       `json:"input_data"`
	// WorkspaceFiles is the node's snapshot for a signed run_job.workspace. A pointer, so that
	// an absent field (refused when a workspace is signed) differs from an empty copy.
	WorkspaceFiles *[]WorkspaceFile `json:"workspace_files"`
}

// cancel stops the running job named by a gateway-signed cancel_run. It answers
// {"ok": true, "cancelled": false} when no job of that id is running (it already ended), so a
// late cancel is harmless. SECURITY: a node, or a job that reaches the socket, cannot stop a job
// without a cancel the gateway signed for that job id (CWE-345, CWE-284).
func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	cmd, _ := s.verified(w, r, maxCancelBytes, "cancel_run")
	if cmd == nil {
		return
	}
	body, _ := cmd["cancel_run"].(map[string]any)
	id, _ := body["job_id"].(string)
	if !jobIDRe.MatchString(id) {
		fail(w, 400, "invalid_argument", "job_id is invalid")
		return
	}
	stopped := s.Runner.Cancel(id)
	if stopped {
		log.Printf("sandbox: job %s cancelled by the gateway", id)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "cancelled": stopped})
}

// supply adds the content the node sent next to the envelope (input_data, workspace_files) to a
// parsed run_job or session_open.
//
// SECURITY: inputs are checked against the signed list (CWE-345); a snapshot only for a signed
// workspace, and a signed workspace only with its snapshot: nothing runs on a missing or
// unasked-for copy (fail closed).
func supply(job *Job, req *sandboxRequest) error {
	if len(job.Inputs) > 0 || req.InputData != nil {
		if err := job.SupplyInputs(req.InputData); err != nil {
			return err
		}
	}
	if job.Workspace != nil || req.WorkspaceFiles != nil {
		if req.WorkspaceFiles == nil {
			return invalid("workspace content is missing")
		}
		return job.SupplyWorkspace(*req.WorkspaceFiles)
	}
	return nil
}

// afterCheck runs the integrity check after a session closed; a failure stops the runner.
func (s *Server) afterCheck() {
	if s.AfterJob == nil {
		return
	}
	if err := s.AfterJob(); err != nil && s.Fatal != nil {
		s.Fatal(err)
	}
}

// sessionOpen opens a process session for a gateway-signed session_open (session.go).
//
// SECURITY: the same envelope, content and size checks as a run_job (CWE-345, CWE-770); one
// session or job at a time (429 when busy), so no two runs share the runner (NIST SC-4).
func (s *Server) sessionOpen(w http.ResponseWriter, r *http.Request) {
	if s.Lab != nil {
		// SECURITY: a lab runner keeps no process sessions; labs run the fixed driver only (ADR-063).
		fail(w, 400, "failed_precondition", "this runner runs offline labs only")
		return
	}
	cmd, req := s.verified(w, r, s.maxRequestBytes(), "session_open")
	if cmd == nil {
		return
	}
	body, _ := cmd["session_open"].(map[string]any)
	job, err := ParseSession(body, s.Runner.Limits)
	if err == nil {
		err = supply(job, req)
	}
	if err != nil {
		fail(w, 400, "invalid_argument", err.Error())
		return
	}
	if !s.Runner.TryAcquire() {
		fail(w, 429, "resource_exhausted", "sandbox busy")
		return
	}
	sess, err := s.Runner.OpenSession(job, s.afterCheck)
	if err != nil {
		s.Runner.Release()
		switch {
		case errors.Is(err, errSessionCancelled):
			fail(w, 409, "aborted", "the session was cancelled")
		case errors.Is(err, ErrInvalid):
			fail(w, 400, "invalid_argument", err.Error())
		default:
			log.Printf("sandbox: session %s could not open", job.JobID)
			fail(w, 500, "internal", "session could not open")
		}
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "session": sess.Info()})
}

// sessionOp runs one gateway-signed session_op on the open session it names.
//
// SECURITY: each operation is its own signed envelope (replay cache, CWE-294) naming the session
// (CWE-345, CWE-284); a session that ended answers not_found with the reason it ended.
func (s *Server) sessionOp(w http.ResponseWriter, r *http.Request) {
	cmd, _ := s.verified(w, r, s.maxSessionOpBytes(), "session_op")
	if cmd == nil {
		return
	}
	body, _ := cmd["session_op"].(map[string]any)
	id, _ := body["session_id"].(string)
	if !jobIDRe.MatchString(id) {
		fail(w, 400, "invalid_argument", "session_id is invalid")
		return
	}
	op, _ := body["op"].(string)
	sess, ended := s.Runner.Session(id)
	if sess == nil {
		msg := "no such session"
		if ended != "" {
			msg = "the session ended (" + ended + ")" // ended is one of four fixed words
		}
		fail(w, 404, "not_found", msg)
		return
	}
	if op == "close" {
		procs := sess.Close()
		writeJSON(w, 200, map[string]any{"ok": true, "result": map[string]any{"closed": true, "procs": procs}})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		s.afterCheck()
		return
	}
	res, err := sess.Op(op, body)
	if err != nil {
		var oe *OpError
		if errors.As(err, &oe) {
			fail(w, oe.Status, oe.Code, oe.Msg)
		} else {
			fail(w, 500, "internal", "session operation failed")
		}
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "result": res})
}

func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	// SECURITY: bounded body before decoding (CWE-770).
	cmd, req := s.verified(w, r, s.maxRequestBytes(), "run_job")
	if cmd == nil {
		return
	}
	body, _ := cmd["run_job"].(map[string]any)
	job, err := ParseJob(body, s.Runner.Limits)
	if err == nil {
		err = supply(job, req)
	}
	if err != nil {
		// The message names the field only (spec.go), never its value.
		fail(w, 400, "invalid_argument", err.Error())
		return
	}
	// SECURITY: lab runners take lab jobs only, ordinary runners never (lab.go, NIST CM-7).
	if code, msg := s.checkLabJob(job); code != "" {
		fail(w, 400, code, msg)
		return
	}
	if !s.Runner.TryAcquire() {
		fail(w, 429, "resource_exhausted", "sandbox busy")
		return
	}
	defer s.Runner.Release()
	// The job is not tied to the node's connection: if the node goes away, the job still ends
	// within its own wall clock and is cleaned up the same way.
	var ev *Evidence
	var att map[string]any
	labCode := ""
	if s.Lab != nil {
		ev, att, labCode, err = s.runLab(job, func() (*Evidence, error) { return s.Runner.Run(context.Background(), job) })
	} else {
		ev, err = s.Runner.Run(context.Background(), job)
	}
	var after error
	if s.AfterJob != nil {
		after = s.AfterJob()
	}
	if labCode != "" {
		// SECURITY: an egress canary failed: no evidence and no output leave the lab (NIST IR-4).
		log.Printf("sandbox: lab %s stopped: %s; lab service is off until the runner restarts", job.JobID, labCode)
		fail(w, 409, labCode, "an egress canary failed; the lab output was withheld")
	} else if err != nil {
		code, msg := "internal", "job could not run"
		if errors.Is(err, ErrInvalid) {
			code, msg = "invalid_argument", err.Error()
		}
		log.Printf("sandbox: job %s refused: %s", job.JobID, code)
		fail(w, 400, code, msg)
	} else {
		out := map[string]any{"ok": true, "evidence": ev}
		if ev.Artifact != nil {
			// zip_b64 travels next to the evidence, not inside it, so the gateway can store the
			// archive and hand the client the rest.
			out["artifact_zip_b64"] = base64.StdEncoding.EncodeToString(ev.Artifact.Zip)
		}
		if att != nil {
			out["lab_attestation"] = att
		}
		log.Printf("sandbox: job %s %s in %d ms (%d steps)", job.JobID, ev.Status, ev.DurationMS, len(ev.Steps))
		writeJSON(w, 200, out)
	}
	if after != nil && s.Fatal != nil {
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		s.Fatal(after)
	}
}
