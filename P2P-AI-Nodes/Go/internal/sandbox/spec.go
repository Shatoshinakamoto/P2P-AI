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
//   - CWE-345: each file's SHA-256 is checked against the value in the signed command.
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
}

// DefaultLimits are sized so that a job's evidence fits the gateway's default node result limit
// (GATEWAY_RUN_MAX_RESULT_BYTES, 24 MiB): 16 steps x 2 streams x 128 KiB plus an 8 MiB zip.
func DefaultLimits() Limits {
	return Limits{MaxSteps: 16, MaxArgs: 64, MaxArgBytes: 4096, MaxFiles: 256, MaxFilesBytes: 8 << 20,
		MaxWallS: 600, MaxStepS: 600, MaxOutputBytes: 128 << 10, MaxCollect: 32, MaxArtifact: 8 << 20,
		MaxArtifactN: 1024, MaxEnv: 32}
}

// File is one input file to place in the workspace before the first step.
type File struct {
	Path string
	Data []byte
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
	Steps         []Step
	Env           map[string]string
	Collect       []string
	WallS         int
	StopOnFailure bool
}

var (
	// SECURITY: allow-lists (CWE-20). Anchored; Go regexp is RE2 (linear time, CWE-1333).
	jobIDRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	envNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)
	// A path component: printable ASCII without '/', '\\' or ':' (no drive letters), 1-255 bytes.
	componentRe = regexp.MustCompile(`^[A-Za-z0-9 ._+@=,#%~()\[\]{}-]{1,255}$`)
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

// ParseJob validates a run_job body against lim.
//
// Parameters: body is the decoded "run_job" object of a verified GatewayCommand.
// Returns the job, or an error wrapping ErrInvalid that names the bad field (never its value,
// so logs and evidence cannot be forged through it, CWE-117).
func ParseJob(body map[string]any, lim Limits) (*Job, error) {
	if body == nil {
		return nil, invalid("run_job body missing")
	}
	j := &Job{Env: map[string]string{}, StopOnFailure: true}
	j.JobID, _ = body["job_id"].(string)
	if !jobIDRe.MatchString(j.JobID) {
		return nil, invalid("job_id is invalid")
	}
	var err error
	if j.WallS, err = intIn(body, "wall_s", lim.MaxWallS, 1, lim.MaxWallS); err != nil {
		return nil, err
	}
	if v, ok := body["stop_on_failure"]; ok && v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return nil, invalid("stop_on_failure must be true or false")
		}
		j.StopOnFailure = b
	}
	// Files.
	if v, ok := body["files"]; ok && v != nil {
		l, isList := v.([]any)
		if !isList || len(l) > lim.MaxFiles {
			return nil, invalid("files must be a list of at most %d", lim.MaxFiles)
		}
		budget := lim.MaxFilesBytes
		seen := map[string]bool{}
		for _, x := range l {
			m, isMap := x.(map[string]any)
			if !isMap {
				return nil, invalid("files[] must be objects")
			}
			f, err := decodeFile(m, budget)
			if err != nil {
				return nil, err
			}
			// A path may not repeat, and may not be both a file and a directory of another file.
			if seen[f.Path] {
				return nil, invalid("files[].name repeats")
			}
			seen[f.Path] = true
			budget -= int64(len(f.Data))
			j.Files = append(j.Files, f)
		}
		for p := range seen {
			for q := range seen {
				if strings.HasPrefix(q, p+"/") {
					return nil, invalid("files[].name is both a file and a directory")
				}
			}
		}
		sort.Slice(j.Files, func(a, b int) bool { return j.Files[a].Path < j.Files[b].Path })
	}
	// Steps.
	l, isList := body["steps"].([]any)
	if !isList || len(l) == 0 || len(l) > lim.MaxSteps {
		return nil, invalid("steps must be a list of 1-%d", lim.MaxSteps)
	}
	for _, x := range l {
		m, isMap := x.(map[string]any)
		if !isMap {
			return nil, invalid("steps[] must be objects")
		}
		var s Step
		argv, isList := m["argv"].([]any)
		if !isList || len(argv) == 0 || len(argv) > lim.MaxArgs {
			return nil, invalid("steps[].argv must be a list of 1-%d strings", lim.MaxArgs)
		}
		for _, a := range argv {
			str, isStr := a.(string)
			// SECURITY: NUL would truncate the argument at execve (CWE-158).
			if !isStr || len(str) > lim.MaxArgBytes || strings.IndexByte(str, 0) >= 0 {
				return nil, invalid("steps[].argv has an invalid entry")
			}
			s.Argv = append(s.Argv, str)
		}
		if s.Argv[0] == "" || strings.ContainsAny(s.Argv[0], "\x00") {
			return nil, invalid("steps[].argv[0] is invalid")
		}
		cwd, _ := m["cwd"].(string)
		if s.Cwd, err = CleanRel(cwd); err != nil {
			return nil, invalid("steps[].cwd is invalid")
		}
		if s.TimeoutS, err = intIn(m, "timeout_s", min(lim.MaxStepS, j.WallS), 1, min(lim.MaxStepS, j.WallS)); err != nil {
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
	return j, nil
}
