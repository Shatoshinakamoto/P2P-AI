// sandbox_workspace.go lets a signed run_job run on a snapshot of a project copy this node holds
// (platform roadmap phase 5, sandbox workspace tools; guide docs/features/sandbox-workspace-tools.md;
// NODE-SPEC section 3.2, run_job.workspace).
//
// How it works: the gateway's sandbox tools (run_command, run_tests, git_status, ...) run on the
// project's node copy, made by workspace sync (workspace_sync.go). The gateway signs a run_job
// whose "workspace" field names the copy ({workspace_id, max_files, max_bytes}). This node reads
// the copy and sends its files to the sandbox runner next to the unchanged envelope
// ("workspace_files"); the runner checks them against the signed bounds, writes them into the
// job's fresh workspace and reports their manifest. Changes the steps make stay in the sandbox and
// are discarded with it: the copy itself is never written here.
//
// Inputs / trust boundaries: the run_job body is gateway-signed (verified before this code runs);
// the copy is this node's own data on disk; the runner is a separate, less privileged container
// that receives only the files of this one copy (never the workspace root, so a job cannot read
// another project's copy).
//
// SECURITY controls:
//   - Deny by default: a job with a workspace runs only when workspace sync is on here and the
//     signed id is a workspace-sync copy ("prj-" and 32 hex), never a node folder (NIST AC-3,
//     CWE-22).
//   - No races: the copy is read under its workspace lock, so no sync, delta or tool call changes
//     it meanwhile (CWE-362); each file is re-opened as the same file the walk saw and must hash
//     to the same value (CWE-367).
//   - No links: links and special files are refused, never followed (walkCopy, CWE-59).
//   - Bounded: the signed count and byte limits are checked before any content is read
//     (CWE-400, CWE-770); names the runner would refuse are refused here with a clear reason.
//   - Errors are fixed codes and messages, never file names or content (CWE-209).
//
// Dependencies: Go standard library only.
package node

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// runWorkspaceFeature is listed under sandbox.node_features in capabilities: this node can
	// send a snapshot of a project copy with a run_job. The gateway runs sandbox tools only on a
	// node whose runner (sandbox.features) lists it too.
	runWorkspaceFeature = "workspace_v1"
	// maxRunWorkspaceFiles and maxRunWorkspaceBytes are this node's ceilings for a signed
	// run_job.workspace: the runner's highest P2P_SANDBOX_MAX_WORKSPACE_FILES and _BYTES. The
	// runner applies its own, usually lower, limits again.
	maxRunWorkspaceFiles = 65536
	maxRunWorkspaceBytes = 256 << 20
)

// sandboxComponentRe is the runner's path-component rule (internal/sandbox/spec.go componentRe,
// which this package cannot import: the runner imports this one). A copy may hold names that
// workspace sync allows and the runner does not (non-ASCII letters, say); such a copy is refused
// here, before anything is sent.
var sandboxComponentRe = regexp.MustCompile(`^[A-Za-z0-9 ._+@=,#%~()\[\]{}-]{1,255}$`)

// runWorkspace is a validated run_job.workspace.
type runWorkspace struct {
	id       string
	maxFiles int
	maxBytes int64
}

// workspaceFile is one entry of the snapshot sent to the runner.
type workspaceFile struct {
	Path string `json:"path"`
	Data string `json:"data"` // standard base64
}

// parseRunWorkspace validates the optional "workspace" field of a run_job body.
//
// Returns (nil, nil) when the field is absent.
// SECURITY: allow-listed id and whole-number bounds within this node's ceilings (CWE-20).
func parseRunWorkspace(body map[string]any) (*runWorkspace, *syncErr) {
	raw, has := body["workspace"]
	if !has || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, failSync("invalid_argument", "workspace must be an object")
	}
	w := &runWorkspace{id: str(m, "workspace_id")}
	if !syncCopyIDRe.MatchString(w.id) {
		return nil, failSync("invalid_argument", "invalid workspace id")
	}
	files, okFiles := m["max_files"].(float64)
	size, okSize := m["max_bytes"].(float64)
	if !okFiles || !okSize || files != math.Trunc(files) || size != math.Trunc(size) ||
		files < 1 || files > maxRunWorkspaceFiles || size < 1 || size > maxRunWorkspaceBytes {
		return nil, failSync("invalid_argument", "workspace limits are invalid")
	}
	w.maxFiles, w.maxBytes = int(files), int64(size)
	return w, nil
}

// sandboxPathOK reports whether the runner accepts p as a file path (spec.go CleanRel): at most
// 1024 bytes and 32 components, each allow-listed and neither "." nor "..".
func sandboxPathOK(p string) bool {
	parts := strings.Split(p, "/")
	if p == "" || len(p) > 1024 || len(parts) > 32 {
		return false
	}
	for _, c := range parts {
		if c == "." || c == ".." || !sandboxComponentRe.MatchString(c) {
			return false
		}
	}
	return true
}

// snapshotWorkspace reads the copy ws names: every regular file with its content, in path order.
//
// Errors (codes as for workspace commands): invalid_argument, not_found (no such copy),
// aborted (the copy is busy or changed while it was read), resource_exhausted (over the signed
// bounds or this node's workspace limits), failed_precondition (a link, special file or name the
// runner refuses), internal.
func (n *Node) snapshotWorkspace(ws *runWorkspace) ([]workspaceFile, *syncErr) {
	m := n.Workspaces
	if m == nil {
		return nil, failSync("failed_precondition", "workspace sync is off on this node")
	}
	release, ok := lockWorkspace(m, ws.id)
	if !ok {
		return nil, failSync("aborted", "workspace is busy")
	}
	defer release()
	tree, total, err := walkCopy(filepath.Join(m.rootPath, ws.id), m.limits)
	if err != nil {
		var se *syncErr
		if !errors.As(err, &se) {
			se = failSync("internal", "workspace snapshot failed")
		}
		return nil, se
	}
	// SECURITY: the signed bounds before any content is read (CWE-400).
	if len(tree) > ws.maxFiles || total > ws.maxBytes {
		return nil, failSync("resource_exhausted", "the workspace is larger than the sandbox accepts")
	}
	out := make([]workspaceFile, 0, len(tree))
	for _, f := range tree {
		if !sandboxPathOK(f.Path) {
			return nil, failSync("failed_precondition", "the workspace holds a name the sandbox does not accept")
		}
		b, serr := readSameFile(f)
		if serr != nil {
			return nil, serr
		}
		out = append(out, workspaceFile{Path: f.Path, Data: base64.StdEncoding.EncodeToString(b)})
	}
	return out, nil
}

// readSameFile reads the file the walk saw as f and checks it still has the size and SHA-256 the
// walk recorded.
//
// SECURITY: a file swapped or changed after the walk is refused (CWE-367); the read is bounded
// by the walked size plus one byte (CWE-400).
func readSameFile(f deltaFile) ([]byte, *syncErr) {
	fh, err := openSameFile(f.abs, f.info)
	if err != nil {
		return nil, failSync("aborted", "workspace changed while it was read")
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, f.Bytes+1))
	sum := sha256.Sum256(b)
	if err != nil || int64(len(b)) != f.Bytes || hex.EncodeToString(sum[:]) != f.SHA256 {
		return nil, failSync("aborted", "workspace changed while it was read")
	}
	return b, nil
}
