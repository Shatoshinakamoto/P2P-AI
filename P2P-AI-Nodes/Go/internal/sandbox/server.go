package sandbox

// server.go -- the runner's HTTP API on a Unix socket shared with the node container.
//
//	GET  /v1/sandbox/info    -> {version, network, limits, features, platform}
//	POST /v1/sandbox/run     {"envelope": SignedEnvelope, "input_data"?: [base64, ...]} -> {ok, evidence | error}
//	POST /v1/sandbox/cancel  {"envelope": SignedEnvelope of a cancel_run} -> {ok, cancelled}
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
	// AfterJob runs once the job's processes are gone and before the response is written. A
	// non-nil error means the sandbox can no longer be trusted (for example its socket was
	// replaced): the response is still sent, then Fatal is called.
	AfterJob func() error
	Fatal    func(error)
	Now      func() time.Time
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

// Info is the body of GET /v1/sandbox/info.
func (s *Server) Info() map[string]any {
	l := s.Runner.Limits
	network := s.Network
	if network != "none" {
		network = "present"
	}
	return map[string]any{"version": Version, "network": network,
		"limits": map[string]any{"max_wall_s": l.MaxWallS, "max_step_s": l.MaxStepS, "max_steps": l.MaxSteps,
			"max_output_bytes": l.MaxOutputBytes, "max_files": l.MaxFiles, "max_files_bytes": l.MaxFilesBytes,
			"max_artifact_bytes": l.MaxArtifact, "max_artifact_files": l.MaxArtifactN,
			"max_workspace_files": l.MaxWorkspaceFiles, "max_workspace_bytes": l.MaxWorkspaceBytes},
		"features": Features, "platform": s.Platform}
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

func (s *Server) run(w http.ResponseWriter, r *http.Request) {
	// SECURITY: bounded body before decoding (CWE-770).
	cmd, req := s.verified(w, r, s.maxRequestBytes(), "run_job")
	if cmd == nil {
		return
	}
	body, _ := cmd["run_job"].(map[string]any)
	job, err := ParseJob(body, s.Runner.Limits)
	if err == nil && (len(job.Inputs) > 0 || req.InputData != nil) {
		// SECURITY: content from the node, checked against the signed list (CWE-345).
		err = job.SupplyInputs(req.InputData)
	}
	if err == nil && (job.Workspace != nil || req.WorkspaceFiles != nil) {
		// SECURITY: a snapshot only for a signed workspace, and a signed workspace only with
		// its snapshot: the steps never run on a missing or unasked-for copy (fail closed).
		if req.WorkspaceFiles == nil {
			err = invalid("workspace content is missing")
		} else {
			err = job.SupplyWorkspace(*req.WorkspaceFiles)
		}
	}
	if err != nil {
		// The message names the field only (spec.go), never its value.
		fail(w, 400, "invalid_argument", err.Error())
		return
	}
	if !s.Runner.TryAcquire() {
		fail(w, 429, "resource_exhausted", "sandbox busy")
		return
	}
	defer s.Runner.Release()
	// The job is not tied to the node's connection: if the node goes away, the job still ends
	// within its own wall clock and is cleaned up the same way.
	ev, err := s.Runner.Run(context.Background(), job)
	var after error
	if s.AfterJob != nil {
		after = s.AfterJob()
	}
	if err != nil {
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
