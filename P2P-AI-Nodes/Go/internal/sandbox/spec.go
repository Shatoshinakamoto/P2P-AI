// Package sandbox implements the P2P-AI sandbox runner (docs/platform-roadmap.md phase 3,
// docs/features/sandbox-runner.md): it runs the steps of a gateway-signed run_job command in a
// fresh workspace inside a locked-down container and returns full execution evidence.
//
// spec.go parses and validates the run_job body. Every field comes from the network (through a
// gateway-signed envelope, but the gateway forwards user input), so it is treated as untrusted.
//
// Trust boundaries:
//   - The run_job body is written by the gateway from an API client's request. The signature
//     proves it came from the trusted gateway, not that its content is safe.
//   - The code it runs is untrusted by design. Isolation comes from the container
//     (no network, read-only root, no capabilities, non-root, cgroup limits) and from this
//     runner (no shell, cleared environment, rlimits, timeouts, output caps, process clean-up).
//
// Security controls in this file:
//   - CWE-20 / ASVS V5.1: allow-list validation of ids, paths, argv, env names and every limit.
//   - CWE-22: file paths must be relative, clean, without ".." or backslashes or control bytes.
//   - CWE-78: argv is an array passed to execve; no shell ever parses it.
//   - CWE-409 / CWE-770: decoded and decompressed sizes are bounded before any byte is written.
//   - CWE-345: each file's SHA-256 is checked against the value in the signed command, for
//     inline files and for inputs by reference (whose content the node downloads and supplies
//     next to the envelope, SupplyInputs) alike.
//   - Workspace snapshots (SupplyWorkspace, platform roadmap phase 5): the signed command names
//     the node's project copy and bounds its size; the node sends the copy's content. That
//     content is the node's own (it holds the copy), so it is bounded and path-checked here and
//     its manifest is recomputed and reported, but it cannot be checked against a signed hash
//     (docs/features/sandbox-workspace-tools.md, "How it is secure").
//
// Dependencies: Go standard library only.
package sandbox

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Limits are the runner-side ceilings. A job may ask for less, never for more.
type Limits struct {
	MaxSteps       int   // steps per job
	MaxArgs        int   // argv entries per step
	MaxArgBytes    int   // bytes per argv entry
	MaxFiles       int   // input files per job
	MaxFilesBytes  int64 // total decoded input bytes
	MaxWallS       int   // whole-job wall clock
	MaxStepS       int   // per-step wall clock
	MaxOutputBytes int   // kept bytes per stream (stdout, stderr) per step
	MaxCollect     int   // collect entries
	MaxArtifact    int64 // bytes of the output zip
	MaxArtifactN   int   // files in the output zip
	MaxEnv         int   // extra environment variables
	// Workspace snapshots (run_job.workspace): files and decoded bytes of one snapshot. They
	// have their own budget, apart from files and inputs, because a project copy (with a .git
	// folder, say) holds many more files than a run's inputs. 0 turns snapshots off.
	MaxWorkspaceFiles int
	MaxWorkspaceBytes int64
	// MaxSessionS is the longest a process session (session.go, session_open) may stay open.
	// 0 turns sessions off: a session_open is then refused (fail closed).
	MaxSessionS int
}

// DefaultLimits are sized so that a job's evidence fits the gateway's default node result limit
// (GATEWAY_RUN_MAX_RESULT_BYTES, 24 MiB): 16 steps x 2 streams x 128 KiB plus an 8 MiB zip.
func DefaultLimits() Limits {
	return Limits{MaxSteps: 16, MaxArgs: 64, MaxArgBytes: 4096, MaxFiles: 256, MaxFilesBytes: 8 << 20,
		MaxWallS: 600, MaxStepS: 600, MaxOutputBytes: 128 << 10, MaxCollect: 32, MaxArtifact: 8 << 20,
		MaxArtifactN: 1024, MaxEnv: 32, MaxWorkspaceFiles: 4096, MaxWorkspaceBytes: 32 << 20, MaxSessionS: 1800}
}

// File is one input file to place in the workspace before the first step.
type File struct {
	Path string
	Data []byte
}

// InputRef is one input file the gateway lists by reference: the workspace-sync file reference
// {path, sha256, bytes, file_id}. The node downloads the content from the gateway with a grant
// from the same signed command and sends it next to the envelope; SupplyInputs checks it.
type InputRef struct {
	Path   string
	SHA256 string
	Bytes  int64
	FileID string
}

// WorkspaceRef is the signed "workspace" field of a run_job: run the steps on a snapshot of the
// project copy the node holds under ID (a workspace-sync copy, "prj-" and 32 hex), with at most
// MaxFiles files and MaxBytes decoded bytes. The node reads the copy and sends it next to the
// envelope; SupplyWorkspace checks it.
type WorkspaceRef struct {
	ID       string
	MaxFiles int
	MaxBytes int64
}

// WorkspaceFile is one file of a workspace snapshot as the node sends it.
type WorkspaceFile struct {
	Path string `json:"path"`
	Data string `json:"data"` // standard base64 of the content
}

// WorkspaceSnapshot describes the snapshot the runner received, for the evidence. Manifest is
// the workspace-sync manifest digest (SHA-256 over path, SHA-256 and decimal size of every file
// in path order, each followed by a newline), so the gateway can compare it with the version it
// copied to the node.
type WorkspaceSnapshot struct {
	ID       string `json:"workspace_id"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	Manifest string `json:"manifest_sha256"`
}

// Step is one command. Argv[0] is looked up on the sandbox's fixed PATH; no shell is involved.
type Step struct {
	Argv     []string
	Cwd      string // relative to the workspace; "" = workspace root
	TimeoutS int
}

// Job is a validated run_job body.
type Job struct {
	JobID         string
	Files         []File
	Inputs        []InputRef // signed references; their content joins Files in SupplyInputs
	Steps         []Step
	Env           map[string]string
	Collect       []string
	WallS         int
	StopOnFailure bool
	Workspace     *WorkspaceRef      // signed; nil for a job without a workspace snapshot
	Snapshot      *WorkspaceSnapshot // set by SupplyWorkspace
	// IdleS is set for a session_open only (JobID is then the session id, WallS its lifetime):
	// the session closes after this many seconds without a session_op.
	IdleS int
	// Lab is set for an offline-lab job (ADR-063, lab.go): only a lab runner takes it.
	Lab *LabSpec
}

var (
	// SECURITY: allow-lists (CWE-20). Anchored; Go regexp is RE2 (linear time, CWE-1333).
	jobIDRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	envNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)
	// A path component: printable ASCII without '/', '\\' or ':' (no drive letters), 1-255 bytes.
	componentRe = regexp.MustCompile(`^[A-Za-z0-9 ._+@=,#%~()\[\]{}-]{1,255}$`)
	sha256Re    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	fileIDRe    = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// The node's workspace-sync copy ids (P2P-AI-Nodes/Go/internal/node/workspace_prune.go).
	workspaceIDRe = regexp.MustCompile(`^prj-[0-9a-f]{32}$`)
)

// Environment names a job may not set: the runner fixes them, or they change how every binary
// loads (CWE-427), which is never needed for build or test steps.
var reservedEnv = map[string]bool{"HOME": true, "TMPDIR": true, "PATH": true, "PWD": true, "SHELL": true, "USER": true}

// ErrInvalid is wrapped by every validation error; the message names the field, never echoes it.
var ErrInvalid = errors.New("invalid run_job")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// CleanRel validates a workspace-relative path and returns it with "/" separators.
//
// Security: refuses absolute paths, "..", ".", empty components, backslashes, NUL and control
// bytes, and more than 32 components (CWE-22, CWE-20). "" means the workspace root.
func CleanRel(p string) (string, error) {
	if p == "" || p == "." {
		return "", nil
	}
	if len(p) > 1024 || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") {
		return "", invalid("path must be relative")
	}
	parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
	if len(parts) > 32 {
		return "", invalid("path is too deep")
	}
	for _, c := range parts {
		if c == "." || c == ".." || !componentRe.MatchString(c) {
			return "", invalid("path has an invalid component")
		}
	}
	return strings.Join(parts, "/"), nil
}

func intIn(m map[string]any, k string, def, lo, hi int) (int, error) {
	v, ok := m[k]
	if !ok || v == nil {
		return def, nil
	}
	f, isNum := v.(float64)
	if !isNum || f != float64(int(f)) || int(f) < lo || int(f) > hi {
		return 0, invalid("%s must be a whole number in %d-%d", k, lo, hi)
	}
	return int(f), nil
}

// decodeFile turns one {name, gzip_b64, sha256} entry into a File. The shape is the one
// run_inference files use (NODE-SPEC section 3.2), with name as a workspace-relative path, so
// both can move to signed file references together later.
// budget is the decoded byte budget left for the job; it bounds decompression (CWE-409).
func decodeFile(m map[string]any, budget int64) (File, error) {
	p, _ := m["name"].(string)
	clean, err := CleanRel(p)
	if err != nil || clean == "" {
		return File{}, invalid("files[].name is invalid")
	}
	s, _ := m["gzip_b64"].(string)
	raw, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return File{}, invalid("files[].gzip_b64 is not valid base64")
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return File{}, invalid("files[].gzip_b64 is not gzip")
	}
	// SECURITY: read at most budget+1 bytes, so a gzip bomb stops at the limit (CWE-409).
	data, err := io.ReadAll(io.LimitReader(zr, budget+1))
	_ = zr.Close()
	if err != nil {
		return File{}, invalid("files[].gzip_b64 is not gzip")
	}
	if int64(len(data)) > budget {
		return File{}, invalid("files are larger than the job limit")
	}
	// SECURITY: the content must match the hash in the signed command (CWE-345).
	want, _ := m["sha256"].(string)
	sum := sha256.Sum256(data)
	if want != hex.EncodeToString(sum[:]) {
		return File{}, invalid("files[].sha256 does not match")
	}
	return File{Path: clean, Data: data}, nil
}

// parseInputRef validates one inputs[] entry {path, sha256, bytes, file_id}. budget is the
// decoded byte budget left for the job.
//
// SECURITY: the path must already be canonical (CleanRel returns it unchanged), so the path the
// gateway granted is the path written (CWE-22); the size is bounded before any content is read
// (CWE-770).
func parseInputRef(m map[string]any, budget int64) (InputRef, error) {
	p, _ := m["path"].(string)
	clean, err := CleanRel(p)
	if err != nil || clean == "" || clean != p {
		return InputRef{}, invalid("inputs[].path is invalid")
	}
	r := InputRef{Path: clean}
	r.SHA256, _ = m["sha256"].(string)
	r.FileID, _ = m["file_id"].(string)
	if !sha256Re.MatchString(r.SHA256) || !fileIDRe.MatchString(r.FileID) {
		return InputRef{}, invalid("inputs[] has an invalid sha256 or file_id")
	}
	size, isNum := m["bytes"].(float64)
	if !isNum || size < 0 || size != float64(int64(size)) {
		return InputRef{}, invalid("inputs[].bytes must be a whole number")
	}
	if r.Bytes = int64(size); r.Bytes > budget {
		return InputRef{}, invalid("files are larger than the job limit")
	}
	return r, nil
}

// SupplyInputs adds the content the node downloaded for j.Inputs to j.Files. data holds one
// standard base64 string per input, in the order of the signed list.
//
// SECURITY: the node is not trusted with the content: each entry must decode to exactly the
// signed size and SHA-256, so a node can withhold an input (the job is refused) but never change
// one (CWE-345, NIST SI-7). The decoded size is checked before decoding (CWE-770).
func (j *Job) SupplyInputs(data []string) error {
	if len(data) != len(j.Inputs) {
		return invalid("input content does not match the signed inputs")
	}
	for i, ref := range j.Inputs {
		if int64(base64.StdEncoding.DecodedLen(len(data[i]))) > ref.Bytes+3 {
			return invalid("input content does not match its signed size")
		}
		b, err := base64.StdEncoding.Strict().DecodeString(data[i])
		if err != nil {
			return invalid("input content is not valid base64")
		}
		sum := sha256.Sum256(b)
		if int64(len(b)) != ref.Bytes || hex.EncodeToString(sum[:]) != ref.SHA256 {
			return invalid("inputs[] content does not match its signed sha256")
		}
		j.Files = append(j.Files, File{Path: ref.Path, Data: b})
	}
	sort.Slice(j.Files, func(a, b int) bool { return j.Files[a].Path < j.Files[b].Path })
	return nil
}

// ParseJob validates a run_job body against lim.
//
// Parameters: body is the decoded "run_job" object of a verified GatewayCommand.
// Returns the job, or an error wrapping ErrInvalid that names the bad field (never its value,
// so logs and evidence cannot be forged through it, CWE-117).
func ParseJob(body map[string]any, lim Limits) (*Job, error) { return parseJob(body, lim, false) }

// Session idle bounds (seconds without a session_op before the session closes).
const (
	sessionIdleDefaultS = 300
	sessionIdleMinS     = 10
	sessionIdleMaxS     = 600
)

// ParseSession validates a session_open body (session.go): the same files, inputs, env and
// workspace fields as a run_job, a session_id instead of a job_id, wall_s bounded by
// Limits.MaxSessionS, idle_s, and no steps or collect (processes are started by session_op).
// SECURITY: the same allow-lists as a job (CWE-20, CWE-22, CWE-427); refused when the operator
// turned sessions off (MaxSessionS 0, fail closed, NIST CM-7).
func ParseSession(body map[string]any, lim Limits) (*Job, error) { return parseJob(body, lim, true) }

func parseJob(body map[string]any, lim Limits, session bool) (*Job, error) {
	if body == nil {
		return nil, invalid("command body missing")
	}
	j := &Job{Env: map[string]string{}, StopOnFailure: true}
	idKey, maxWall, defWall := "job_id", lim.MaxWallS, lim.MaxWallS
	if session {
		if lim.MaxSessionS < 1 {
			return nil, invalid("sessions are off on this runner")
		}
		idKey, maxWall, defWall = "session_id", lim.MaxSessionS, min(600, lim.MaxSessionS)
	}
	j.JobID, _ = body[idKey].(string)
	if !jobIDRe.MatchString(j.JobID) {
		return nil, invalid("%s is invalid", idKey)
	}
	var err error
	if j.WallS, err = intIn(body, "wall_s", defWall, 1, maxWall); err != nil {
		return nil, err
	}
	if session {
		if j.IdleS, err = intIn(body, "idle_s", sessionIdleDefaultS, sessionIdleMinS, sessionIdleMaxS); err != nil {
			return nil, err
		}
		// A session runs nothing until a session_op starts a process, and returns output only.
		if body["steps"] != nil || body["collect"] != nil {
			return nil, invalid("a session takes no steps or collect")
		}
	}
	if v, ok := body["stop_on_failure"]; ok && v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return nil, invalid("stop_on_failure must be true or false")
		}
		j.StopOnFailure = b
	}
	// Files (inline) and inputs (by reference) share one count, one byte budget and one path
	// namespace: a path may not repeat, nor be both a file and a directory of another file.
	budget := lim.MaxFilesBytes
	seen := map[string]bool{}
	if v, ok := body["files"]; ok && v != nil {
		l, isList := v.([]any)
		if !isList || len(l) > lim.MaxFiles {
			return nil, invalid("files must be a list of at most %d", lim.MaxFiles)
		}
		for _, x := range l {
			m, isMap := x.(map[string]any)
			if !isMap {
				return nil, invalid("files[] must be objects")
			}
			f, err := decodeFile(m, budget)
			if err != nil {
				return nil, err
			}
			if seen[f.Path] {
				return nil, invalid("files[].name repeats")
			}
			seen[f.Path] = true
			budget -= int64(len(f.Data))
			j.Files = append(j.Files, f)
		}
	}
	if v, ok := body["inputs"]; ok && v != nil {
		l, isList := v.([]any)
		if !isList || len(l)+len(j.Files) > lim.MaxFiles {
			return nil, invalid("files and inputs must be at most %d together", lim.MaxFiles)
		}
		for _, x := range l {
			m, isMap := x.(map[string]any)
			if !isMap {
				return nil, invalid("inputs[] must be objects")
			}
			ref, err := parseInputRef(m, budget)
			if err != nil {
				return nil, err
			}
			if seen[ref.Path] {
				return nil, invalid("inputs[].path repeats a file or input")
			}
			seen[ref.Path] = true
			budget -= ref.Bytes
			j.Inputs = append(j.Inputs, ref)
		}
	}
	for p := range seen {
		for q := range seen {
			if strings.HasPrefix(q, p+"/") {
				return nil, invalid("files[].name is both a file and a directory")
			}
		}
	}
	sort.Slice(j.Files, func(a, b int) bool { return j.Files[a].Path < j.Files[b].Path })
	// Steps.
	l, isList := body["steps"].([]any)
	if !session && (!isList || len(l) == 0 || len(l) > lim.MaxSteps) {
		return nil, invalid("steps must be a list of 1-%d", lim.MaxSteps)
	}
	for _, x := range l {
		m, isMap := x.(map[string]any)
		if !isMap {
			return nil, invalid("steps[] must be objects")
		}
		s, err := parseStep(m, lim, min(lim.MaxStepS, j.WallS), "steps[]")
		if err != nil {
			return nil, err
		}
		j.Steps = append(j.Steps, s)
	}
	// Environment.
	if v, ok := body["env"]; ok && v != nil {
		m, isMap := v.(map[string]any)
		if !isMap || len(m) > lim.MaxEnv {
			return nil, invalid("env must be an object of at most %d entries", lim.MaxEnv)
		}
		for k, val := range m {
			s, isStr := val.(string)
			// SECURITY: no loader variables (LD_*, CWE-427), no runner-owned names, no NUL.
			if !envNameRe.MatchString(k) || strings.HasPrefix(k, "LD_") || reservedEnv[k] ||
				!isStr || len(s) > lim.MaxArgBytes || strings.IndexByte(s, 0) >= 0 {
				return nil, invalid("env has an invalid entry")
			}
			j.Env[k] = s
		}
	}
	// Collect.
	if v, ok := body["collect"]; ok && v != nil {
		l, isList := v.([]any)
		if !isList || len(l) > lim.MaxCollect {
			return nil, invalid("collect must be a list of at most %d paths", lim.MaxCollect)
		}
		for _, x := range l {
			s, _ := x.(string)
			c, err := CleanRel(s)
			if err != nil {
				return nil, invalid("collect has an invalid path")
			}
			j.Collect = append(j.Collect, c)
		}
	}
	// Offline lab (ADR-063, lab.go). SECURITY: a session is never a lab (labs run the fixed driver).
	if v, ok := body["lab"]; ok && v != nil {
		if session {
			return nil, invalid("a session cannot be a lab")
		}
		if j.Lab, err = parseLabSpec(v); err != nil {
			return nil, err
		}
	}
	// Workspace snapshot (phase 5 sandbox tools).
	if v, ok := body["workspace"]; ok && v != nil {
		m, isMap := v.(map[string]any)
		if !isMap {
			return nil, invalid("workspace must be an object")
		}
		// SECURITY: an operator can turn snapshots off (P2P_SANDBOX_MAX_WORKSPACE_FILES=0);
		// a job that asks for one is then refused, never run without it (fail closed).
		if lim.MaxWorkspaceFiles < 1 || lim.MaxWorkspaceBytes < 1 {
			return nil, invalid("workspace snapshots are off on this runner")
		}
		w := &WorkspaceRef{}
		w.ID, _ = m["workspace_id"].(string)
		if !workspaceIDRe.MatchString(w.ID) {
			return nil, invalid("workspace.workspace_id is invalid")
		}
		if w.MaxFiles, err = intIn(m, "max_files", lim.MaxWorkspaceFiles, 1, lim.MaxWorkspaceFiles); err != nil {
			return nil, err
		}
		mb, err := intIn(m, "max_bytes", int(lim.MaxWorkspaceBytes), 1, int(lim.MaxWorkspaceBytes))
		if err != nil {
			return nil, err
		}
		w.MaxBytes = int64(mb)
		j.Workspace = w
	}
	return j, nil
}

// parseStep validates one command: argv (1-MaxArgs strings, no NUL), cwd (workspace-relative)
// and timeout_s (1-maxTimeout, default maxTimeout). field names the command in error messages.
// Used for run_job steps and for the processes a session starts (session.go).
//
// SECURITY: argv is an array for execve, never a shell string (CWE-78); NUL would truncate an
// argument at execve (CWE-158); cwd cannot leave the workspace (CWE-22).
func parseStep(m map[string]any, lim Limits, maxTimeout int, field string) (Step, error) {
	var s Step
	argv, isList := m["argv"].([]any)
	if !isList || len(argv) == 0 || len(argv) > lim.MaxArgs {
		return s, invalid("%s.argv must be a list of 1-%d strings", field, lim.MaxArgs)
	}
	for _, a := range argv {
		str, isStr := a.(string)
		if !isStr || len(str) > lim.MaxArgBytes || strings.IndexByte(str, 0) >= 0 {
			return s, invalid("%s.argv has an invalid entry", field)
		}
		s.Argv = append(s.Argv, str)
	}
	if s.Argv[0] == "" {
		return s, invalid("%s.argv[0] is invalid", field)
	}
	cwd, _ := m["cwd"].(string)
	var err error
	if s.Cwd, err = CleanRel(cwd); err != nil {
		return s, invalid("%s.cwd is invalid", field)
	}
	if s.TimeoutS, err = intIn(m, "timeout_s", maxTimeout, 1, maxTimeout); err != nil {
		return s, err
	}
	return s, nil
}

// SupplyWorkspace adds the snapshot the node sent for j.Workspace to j.Files and records it in
// j.Snapshot. It must run after SupplyInputs, so the snapshot's paths are checked against every
// file and input too. files may be empty (an empty copy) but the caller must refuse a job whose
// signed workspace came without any workspace_files field.
//
// SECURITY: the node holds the copy, so its content cannot be checked against a signed hash;
// what is checked is everything the signed command bounds: the count and decoded size (before
// decoding, CWE-770, CWE-409), canonical paths (CWE-22), no repeats and no file that is also a
// folder of another one, against inline files and inputs too, so a snapshot can never replace a
// signed input (CWE-345). The manifest is recomputed from the bytes received and reported, so
// what ran is on record (NIST AU-10 style evidence, labelled self-reported by the gateway).
func (j *Job) SupplyWorkspace(files []WorkspaceFile) error {
	if j.Workspace == nil {
		return invalid("workspace content without a signed workspace")
	}
	if len(files) > j.Workspace.MaxFiles {
		return invalid("the workspace has more files than the signed limit")
	}
	all := make(map[string]bool, len(j.Files)+len(j.Inputs)+len(files))
	for _, f := range j.Files {
		all[f.Path] = true
	}
	for _, r := range j.Inputs {
		all[r.Path] = true
	}
	type entry struct {
		path, sum string
		data      []byte
	}
	entries := make([]entry, 0, len(files))
	var total int64
	for _, f := range files {
		clean, err := CleanRel(f.Path)
		if err != nil || clean == "" || clean != f.Path {
			return invalid("workspace_files[].path is invalid")
		}
		if all[clean] {
			return invalid("workspace_files[].path repeats a file, an input or itself")
		}
		// SECURITY: the size is bounded before the content is decoded (CWE-770).
		if int64(base64.StdEncoding.DecodedLen(len(f.Data))) > j.Workspace.MaxBytes-total+3 {
			return invalid("the workspace is larger than the signed limit")
		}
		b, err := base64.StdEncoding.Strict().DecodeString(f.Data)
		if err != nil {
			return invalid("workspace content is not valid base64")
		}
		if total += int64(len(b)); total > j.Workspace.MaxBytes {
			return invalid("the workspace is larger than the signed limit")
		}
		all[clean] = true
		sum := sha256.Sum256(b)
		entries = append(entries, entry{path: clean, sum: hex.EncodeToString(sum[:]), data: b})
	}
	// SECURITY: no path may be a folder of another path (for example "a" and "a/b"), so one file
	// cannot stand where the runner must create a folder (CWE-22). Linear in total path bytes.
	for p := range all {
		for i := 0; i < len(p); i++ {
			if p[i] == '/' && all[p[:i]] {
				return invalid("workspace_files[].path is both a file and a directory")
			}
		}
	}
	sort.Slice(entries, func(a, b int) bool { return entries[a].path < entries[b].path })
	h := sha256.New()
	for _, e := range entries {
		io.WriteString(h, e.path+"\n"+e.sum+"\n"+strconv.Itoa(len(e.data))+"\n")
		j.Files = append(j.Files, File{Path: e.path, Data: e.data})
	}
	sort.Slice(j.Files, func(a, b int) bool { return j.Files[a].Path < j.Files[b].Path })
	j.Snapshot = &WorkspaceSnapshot{ID: j.Workspace.ID, Files: len(entries), Bytes: total, Manifest: hex.EncodeToString(h.Sum(nil))}
	return nil
}
