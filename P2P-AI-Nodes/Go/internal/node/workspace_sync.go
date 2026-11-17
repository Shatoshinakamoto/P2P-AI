package node

// workspace_sync.go builds a gateway project's workspace on this node (MASTER-TODO section
// 4, slice D1; guide docs/features/node-workspace-sync.md; NODE-SPEC section 3.4).
//
// Commands (Go node extension of NODE-SPEC section 3.2, signed like every command):
//
//	workspace_materialize {workspace_id, project_id, version, files:[{path, sha256, bytes, file_id}],
//	                       total_bytes, manifest_sha256, grant, origin}
//	workspace_drop        {workspace_id, origin}
//	workspace_prune       {keep:[workspace ids], origin}   (workspace_prune.go)
//	workspace_delta       {workspace_id, version, manifest_sha256, grant, limits, origin}
//	                      (workspace_delta.go: send the copy's changes back)
//	workspace_tool        {workspace_id, tool, arguments, timeout_ms, origin}
//	                      (workspace_tool.go: one call of the built-in toolkit)
//
// It also puts every workspace_* and archive_* command through authorizeWorkspace, which
// they used to skip.
//
// How materialize works: the file list is validated, then a fresh hidden folder is filled.
// A file the current workspace already holds with the same size and SHA-256 is copied
// locally; any other file is downloaded from the gateway (GET /v1/node/files/{file_id} with
// the session token and the command's grant). Every byte is hashed and compared with the
// signed list. Only a complete, verified tree is swapped in; on any error the old workspace
// stays as it was and the hidden folder is removed.
//
// Inputs / trust boundaries: the command is Ed25519-signed by the trusted gateway (verified
// before this file runs), but its paths and sizes are still checked here (defense in
// depth); downloaded bytes are untrusted until their digest matches the signed one.
//
// SECURITY controls:
//   - Policy gate for all workspace commands: node enabled, not DISABLED, trusted gateway,
//     origin allowed by the mode (NODE-SPEC section 4 rules, Go-only op WORKSPACE).
//   - Paths: one normalization (normalizeWorkspaceRel), canonical form required, no control
//     characters, Windows device names and trailing dots or spaces refused, no duplicates
//     even ignoring case, no file used as a directory (CWE-22, CWE-41, CWE-67, CWE-178).
//   - Limits from WorkspaceLimits on file count, file size and total size; downloads read at
//     most the declared size plus one byte (CWE-400, CWE-770).
//   - Integrity: SHA-256 and size of every file against the signed list, and a manifest
//     digest returned to the gateway (NIST SI-7, CWE-345, CWE-354).
//   - The new tree is built in a folder no command can address (its name starts with '.'),
//     created by this code alone, with files opened O_EXCL and mode 0600 (CWE-59, CWE-732).
//   - One materialize or drop per workspace at a time; errors are fixed codes and messages,
//     never paths or OS errors (CWE-362, CWE-209).
//
// Dependencies: Go standard library only.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// workspaceSyncFeature is advertised in capabilities under "workspace.features".
	workspaceSyncFeature = "sync_v1"
	// maxFetchAttempts and maxRetryWait bound retries of one download after 429 or 503.
	maxFetchAttempts = 5
	maxRetryWait     = 30 * time.Second
	// minFetchRate is the slowest download (bytes per second) a deadline allows for.
	minFetchRate = 64 << 10
)

var (
	syncSHA256Re = regexp.MustCompile(`^[0-9a-f]{64}$`)
	syncFileIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// windowsDevices are names Windows maps to devices whatever the extension (CWE-67).
	windowsDevices = func() map[string]bool {
		m := map[string]bool{"con": true, "prn": true, "aux": true, "nul": true}
		for _, p := range []string{"com", "lpt"} {
			for _, d := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"} {
				m[p+d] = true
			}
		}
		return m
	}()
	// syncLocks holds one entry per workspace being materialized or dropped.
	syncLocks sync.Map
)

// syncFile is one validated entry of a materialize command.
type syncFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
	FileID string `json:"file_id"`
}

// syncMeta is what the node remembers about a materialized workspace
// (<root>/.meta-<workspace id>.json); workspace_delta compares the folder with it.
type syncMeta struct {
	WorkspaceID string     `json:"workspace_id"`
	ProjectID   string     `json:"project_id"`
	Version     int64      `json:"version"`
	Manifest    string     `json:"manifest_sha256"`
	Files       []syncFile `json:"files"`
	SyncedAt    int64      `json:"synced_at"`
}

// syncErr is a failure with a NODE-SPEC error code and a fixed, client-safe message.
type syncErr struct{ code, msg string }

func (e *syncErr) Error() string { return e.code + ": " + e.msg }

func failSync(code, msg string) *syncErr { return &syncErr{code, msg} }

// authorizeWorkspace is the policy decision for workspace commands (op WORKSPACE, a Go node
// extension of NODE-SPEC section 4): "ok" or the reason for refusing.
//
// SECURITY: the same deny-by-default order as Authorize, and the RUN_INFERENCE origin rule,
// because a workspace holds the same kind of user data as a prompt (NIST AC-3).
func authorizeWorkspace(p Policy, gatewayID, origin string) string {
	if !p.Enabled || p.Mode == "DISABLED" {
		return "disabled"
	}
	if !contains(p.TrustedGateways, gatewayID) {
		return "untrusted_gateway"
	}
	if allowed, ok := originAllowed[p.Mode]; ok {
		if origin == "" {
			origin = "public"
		}
		if !contains(allowed, origin) {
			return "origin_denied"
		}
	}
	return "ok"
}

// workspaceCaps is the "workspace" entry of the capabilities this node reports.
func (n *Node) workspaceCaps() map[string]any {
	if n.Workspaces == nil {
		return map[string]any{"features": []string{}}
	}
	l := n.Workspaces.limits
	feats := []string{workspaceSyncFeature, workspacePruneFeature, workspaceDeltaFeature}
	caps := map[string]any{"max_files": l.MaxEntries, "max_bytes": l.MaxWorkspaceBytes, "max_file_bytes": l.MaxFileBytes}
	if n.Tools != nil && n.Tools.Ready() {
		// Advertised only while the toolkit runs (workspace_tool.go).
		feats = append(feats, workspaceToolsFeature)
		caps["tools"] = n.Tools.Describe()
	}
	caps["features"] = feats
	return caps
}

// handleWorkspaceFamily checks policy, then runs one workspace_* or archive_* command.
func (n *Node) handleWorkspaceFamily(cid, typ string, body map[string]any) {
	// The policy needs only the mode and the trusted gateway; building it here avoids the
	// Ollama model listing that n.policy does for model commands.
	pol := Policy{Enabled: true, Mode: n.Cfg.Mode, TrustedGateways: []string{n.Cfg.GatewayID}}
	if v := authorizeWorkspace(pol, n.Cfg.GatewayID, str(body, "origin")); v != "ok" {
		n.result(cid, false, "permission_denied", v, nil)
		return
	}
	if n.Workspaces == nil {
		n.result(cid, false, "internal", "workspace unavailable", nil)
		return
	}
	switch typ {
	case "workspace_materialize":
		// Downloads can take minutes: run outside the heartbeat loop.
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			res, err := n.materialize(body)
			if err != nil {
				var se *syncErr
				if !errors.As(err, &se) {
					se = failSync("internal", "workspace copy failed")
				}
				n.result(cid, false, se.code, se.msg, nil)
				return
			}
			n.result(cid, true, "", "", res)
		}()
	case "workspace_delta":
		// Hashing and uploads can take minutes: run outside the heartbeat loop.
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			res, err := n.collectDelta(body)
			if err != nil {
				var se *syncErr
				if !errors.As(err, &se) {
					se = failSync("internal", "workspace delta failed")
				}
				n.result(cid, false, se.code, se.msg, nil)
				return
			}
			n.result(cid, true, "", "", res)
		}()
	case "workspace_tool":
		// A tool call can take up to call_timeout_s: run outside the heartbeat loop.
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			res, err := n.runWorkspaceTool(body)
			if err != nil {
				var se *syncErr
				if !errors.As(err, &se) {
					se = failSync("internal", "the tool call failed")
				}
				n.result(cid, false, se.code, se.msg, nil)
				return
			}
			n.result(cid, true, "", "", res)
		}()
	case "workspace_prune":
		// Synchronous, so it finishes before any later command of the same heartbeat starts.
		res, err := n.pruneWorkspaces(body)
		if err != nil {
			var se *syncErr
			if !errors.As(err, &se) {
				se = failSync("internal", "workspace prune failed")
			}
			n.result(cid, false, se.code, se.msg, nil)
			return
		}
		n.result(cid, true, "", "", res)
	case "workspace_drop":
		if err := n.dropWorkspace(str(body, "workspace_id")); err != nil {
			var se *syncErr
			if !errors.As(err, &se) {
				se = failSync("internal", "workspace drop failed")
			}
			n.result(cid, false, se.code, se.msg, nil)
			return
		}
		n.result(cid, true, "", "", nil)
	default:
		n.handleWorkspaceCommand(cid, typ, body)
	}
}

// lockWorkspace takes the per-workspace sync lock without waiting; release must be called.
func lockWorkspace(m *WorkspaceManager, id string) (release func(), ok bool) {
	key := m.rootPath + "\x00" + id
	if _, busy := syncLocks.LoadOrStore(key, true); busy {
		return nil, false
	}
	return func() { syncLocks.Delete(key) }, true
}

// parseSyncFiles validates the file list of a materialize command and returns it sorted by
// path with its total size.
//
// SECURITY: every check the gateway made is repeated, so a node never depends on the
// gateway's validation alone (defense in depth, CWE-22, CWE-20).
func parseSyncFiles(raw any, l WorkspaceLimits) ([]syncFile, int64, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, 0, failSync("invalid_argument", "files must be a list")
	}
	if len(list) > l.MaxEntries {
		return nil, 0, failSync("resource_exhausted", "too many files for this node")
	}
	files := make([]syncFile, 0, len(list))
	exact, folded := map[string]bool{}, map[string]bool{}
	var total int64
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, 0, failSync("invalid_argument", "bad file entry")
		}
		f := syncFile{Path: str(m, "path"), SHA256: str(m, "sha256"), FileID: str(m, "file_id")}
		size, okSize := m["bytes"].(float64)
		if !okSize || size < 0 || size != float64(int64(size)) {
			return nil, 0, failSync("invalid_argument", "bad file size")
		}
		f.Bytes = int64(size)
		if !syncSHA256Re.MatchString(f.SHA256) || !syncFileIDRe.MatchString(f.FileID) {
			return nil, 0, failSync("invalid_argument", "bad file digest or id")
		}
		if !validSyncPath(f.Path, l.MaxNameBytes) {
			return nil, 0, failSync("invalid_argument", "bad file path")
		}
		if f.Bytes > l.MaxFileBytes {
			return nil, 0, failSync("resource_exhausted", "file too large for this node")
		}
		if total += f.Bytes; total > l.MaxWorkspaceBytes {
			return nil, 0, failSync("resource_exhausted", "workspace too large for this node")
		}
		key := strings.ToLower(f.Path)
		if exact[f.Path] || folded[key] {
			return nil, 0, failSync("invalid_argument", "duplicate file path")
		}
		exact[f.Path], folded[key] = true, true
		files = append(files, f)
	}
	// SECURITY: a file must not also be used as a directory ("a" and "a/b"), which would
	// fail half way on disk (CWE-41).
	for _, f := range files {
		segs := strings.Split(strings.ToLower(f.Path), "/")
		for i := 1; i < len(segs); i++ {
			if folded[strings.Join(segs[:i], "/")] {
				return nil, 0, failSync("invalid_argument", "a file is used as a directory")
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, total, nil
}

// validSyncPath reports whether p is a canonical, portable, workspace-relative file path.
func validSyncPath(p string, maxName int) bool {
	if p == "" || len(p) > 4096 {
		return false
	}
	if norm, err := normalizeWorkspaceRel(p); err != nil || norm != p {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || len(seg) > maxName || strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			return false
		}
		for _, r := range seg {
			// SECURITY: control characters, and characters Windows refuses in names.
			if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>"|?*`, r) {
				return false
			}
		}
		base := seg
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		if windowsDevices[strings.ToLower(strings.TrimRight(base, " "))] {
			return false
		}
	}
	return true
}

// manifestDigest matches the gateway's: sha256 over path, sha256 and decimal size of every
// file in path order, each followed by a newline.
func manifestDigest(files []syncFile) string {
	h := sha256.New()
	for _, f := range files {
		io.WriteString(h, f.Path+"\n"+f.SHA256+"\n"+strconv.FormatInt(f.Bytes, 10)+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// materialize runs workspace_materialize and returns the result fields.
func (n *Node) materialize(body map[string]any) (map[string]any, error) {
	m := n.Workspaces
	id, err := m.validID(str(body, "workspace_id"))
	if err != nil {
		return nil, failSync("invalid_argument", "invalid workspace id")
	}
	grant := str(body, "grant")
	if !syncSHA256Re.MatchString(grant) {
		return nil, failSync("invalid_argument", "invalid grant")
	}
	version, okVer := body["version"].(float64)
	if !okVer || version < 0 || version != float64(int64(version)) {
		return nil, failSync("invalid_argument", "invalid version")
	}
	files, total, err := parseSyncFiles(body["files"], m.limits)
	if err != nil {
		return nil, err
	}
	digest := manifestDigest(files)
	// The signed totals must agree with the list itself.
	if tb, _ := body["total_bytes"].(float64); int64(tb) != total || str(body, "manifest_sha256") != digest {
		return nil, failSync("invalid_argument", "file list does not match its totals")
	}
	release, ok := lockWorkspace(m, id)
	if !ok {
		return nil, failSync("aborted", "workspace is busy")
	}
	defer release()
	cleanSyncLeftovers(m.rootPath, id)

	suffix := randSuffix()
	staging := filepath.Join(m.rootPath, ".sync-"+id+"-"+suffix)
	// SECURITY: a new folder this code alone creates; its name is not a valid workspace id,
	// so no other command can reach it while it is filled (CWE-59).
	if err := os.Mkdir(staging, 0o750); err != nil {
		return nil, failSync("internal", "workspace copy failed")
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(staging)
		}
	}()
	live := filepath.Join(m.rootPath, id)
	fetched, reused := 0, 0
	for _, f := range files {
		select {
		case <-n.stop:
			return nil, failSync("aborted", "node is stopping")
		default:
		}
		dst := filepath.Join(staging, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return nil, failSync("internal", "workspace copy failed")
		}
		if copyIfSame(filepath.Join(live, filepath.FromSlash(f.Path)), dst, f) {
			reused++
			continue
		}
		if err := n.fetchSyncFile(dst, f, grant); err != nil {
			return nil, err
		}
		fetched++
	}
	meta, _ := json.Marshal(syncMeta{WorkspaceID: id, ProjectID: str(body, "project_id"), Version: int64(version),
		Manifest: digest, Files: files, SyncedAt: time.Now().Unix()})
	metaTmp := filepath.Join(m.rootPath, ".meta-"+id+".json.tmp-"+suffix)
	if err := os.WriteFile(metaTmp, meta, 0o600); err != nil {
		return nil, failSync("internal", "workspace copy failed")
	}
	defer os.Remove(metaTmp) // gone after the rename; removes it on failure
	// Swap: move the old tree aside, put the new one in place, then delete the old one.
	old := filepath.Join(m.rootPath, ".old-"+id+"-"+suffix)
	hadOld := false
	if _, err := os.Lstat(live); err == nil {
		if err := os.Rename(live, old); err != nil {
			return nil, failSync("internal", "workspace copy failed")
		}
		hadOld = true
	}
	if err := os.Rename(staging, live); err != nil {
		if hadOld {
			_ = os.Rename(old, live)
		}
		return nil, failSync("internal", "workspace copy failed")
	}
	done = true
	if err := os.Rename(metaTmp, filepath.Join(m.rootPath, ".meta-"+id+".json")); err != nil {
		log.Printf("workspace sync: workspace %s copied but its manifest was not saved", id)
	}
	if hadOld {
		_ = os.RemoveAll(old)
	}
	// The tree was replaced: snapshots of the previous one no longer apply.
	dropSnapshots(m.rootPath, id)
	m.mu.Lock()
	m.workspaces[id] = &workspaceHandle{ID: id, LastAccess: m.now(), TotalBytes: total}
	m.mu.Unlock()
	log.Printf("workspace sync: workspace %s version %d ready (%d file(s), %d fetched, %d reused)", id, int64(version), len(files), fetched, reused)
	// The file history goes on across versions (file_history.go): one entry for the refresh.
	recordChanges(m.rootPath, id, m.now(), []FileChange{{Kind: "synced", Files: len(files), Version: int64(version), Source: "sync"}})
	return map[string]any{"workspace_id": id, "version": int64(version), "files": len(files), "bytes": total,
		"fetched": fetched, "reused": reused, "manifest_sha256": digest}, nil
}

// randSuffix returns 16 random hex characters for hidden folder names.
func randSuffix() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // CSPRNG failure is unrecoverable
	}
	return hex.EncodeToString(b[:])
}

// snapshotStorePrefix starts the name of a copy's snapshot store under the workspace root
// (".snap-<workspace id>"), written by the fs-workspace toolkit (toolkits/fs-workspace/snapshots.mjs).
const snapshotStorePrefix = ".snap-"

// dropSnapshots deletes the snapshots kept for workspace id. The caller holds the workspace's
// sync lock. It runs when the copy is dropped or pruned, and when a new version replaces it:
// a snapshot describes the tree of one version, and restoring it over a newer one would
// present other people's changes as deletions.
//
// SECURITY: no data of a removed or replaced copy stays on the node (NIST SI-12, CWE-459).
func dropSnapshots(root, id string) {
	_ = os.RemoveAll(filepath.Join(root, snapshotStorePrefix+id))
}

// cleanSyncLeftovers removes hidden folders an interrupted copy of id left behind. The
// caller holds the workspace's sync lock.
func cleanSyncLeftovers(root, id string) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".sync-"+id+"-") || strings.HasPrefix(name, ".old-"+id+"-") ||
			strings.HasPrefix(name, ".meta-"+id+".json.tmp-") {
			_ = os.RemoveAll(filepath.Join(root, name))
		}
	}
}

// copyIfSame copies src to dst when src is a regular file with f's size and digest. It
// reports whether dst now holds the verified content; on false dst does not exist.
//
// SECURITY: content is used only when its SHA-256 equals the signed one, so whatever the
// old tree holds, nothing but the expected bytes can enter the new tree (NIST SI-7).
func copyIfSame(src, dst string, f syncFile) bool {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() != f.Bytes {
		return false
	}
	in, err := os.Open(src)
	if err != nil {
		return false
	}
	defer in.Close()
	if writeVerified(dst, io.LimitReader(in, f.Bytes+1), f) != nil {
		_ = os.Remove(dst)
		return false
	}
	return true
}

// writeVerified writes r to a new file dst and checks size and digest against f.
func writeVerified(dst string, r io.Reader, f syncFile) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return failSync("internal", "workspace copy failed")
	}
	h := sha256.New()
	nw, err := io.Copy(io.MultiWriter(out, h), r)
	cerr := out.Close()
	if err != nil {
		return failSync("unavailable", "file transfer interrupted")
	}
	if cerr != nil {
		return failSync("internal", "workspace copy failed")
	}
	if nw != f.Bytes || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return failSync("data_loss", "file does not match its signed digest")
	}
	return nil
}

// fetchSyncFile downloads one granted file from the gateway into dst and verifies it.
func (n *Node) fetchSyncFile(dst string, f syncFile, grant string) error {
	hdr := n.authHdr()
	hdr["X-P2P-Grant"] = grant
	for attempt := 1; ; attempt++ {
		timeout := 60*time.Second + time.Duration(f.Bytes/minFetchRate)*time.Second
		res, cancel, err := n.gw.download("/v1/node/files/"+f.FileID, hdr, timeout)
		if err != nil {
			return failSync("unavailable", "gateway unreachable")
		}
		if res.StatusCode == http.StatusOK {
			// SECURITY: read at most the declared size plus one byte (CWE-400).
			err = writeVerified(dst, io.LimitReader(res.Body, f.Bytes+1), f)
			res.Body.Close()
			cancel()
			if err != nil {
				_ = os.Remove(dst)
			}
			return err
		}
		wait := retryAfter(res.Header.Get("Retry-After"))
		status := res.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		cancel()
		switch {
		case (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable) && attempt < maxFetchAttempts:
			select {
			case <-time.After(wait):
				continue
			case <-n.stop:
				return failSync("aborted", "node is stopping")
			}
		case status == http.StatusUnauthorized:
			n.mu.Lock()
			n.registered = false // re-register on the next cycle
			n.mu.Unlock()
			return failSync("unavailable", "gateway session expired")
		case status == http.StatusForbidden:
			return failSync("permission_denied", "gateway refused the file")
		case status == http.StatusConflict || status == http.StatusNotFound:
			return failSync("aborted", "the workspace changed on the gateway")
		default:
			return failSync("unavailable", "gateway could not send the file")
		}
	}
}

// retryAfter reads a Retry-After header in seconds, defaulting to 1 s and capped.
func retryAfter(v string) time.Duration {
	s, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || s < 1 {
		return time.Second
	}
	return min(time.Duration(s)*time.Second, maxRetryWait)
}

// download sends a GET with its own deadline (the client's 30 s timeout is too short for a
// large file) on the same TLS transport and with redirects still refused.
func (c *Client) download(path string, headers map[string]string, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	hc := &http.Client{Transport: c.hc.Transport, CheckRedirect: c.hc.CheckRedirect}
	res, err := hc.Do(req)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return res, cancel, nil
}

// dropWorkspace deletes a materialized workspace and its manifest.
func (n *Node) dropWorkspace(raw string) error {
	m := n.Workspaces
	id, err := m.validID(raw)
	if err != nil {
		return failSync("invalid_argument", "invalid workspace id")
	}
	release, ok := lockWorkspace(m, id)
	if !ok {
		return failSync("aborted", "workspace is busy")
	}
	defer release()
	cleanSyncLeftovers(m.rootPath, id)
	dropSnapshots(m.rootPath, id)
	dropHistory(m.rootPath, id) // SECURITY: no history outlives its copy (NIST SI-12)
	if err := os.RemoveAll(filepath.Join(m.rootPath, id)); err != nil {
		return failSync("internal", "workspace drop failed")
	}
	_ = os.Remove(filepath.Join(m.rootPath, ".meta-"+id+".json"))
	m.mu.Lock()
	delete(m.workspaces, id)
	m.mu.Unlock()
	log.Printf("workspace sync: workspace %s dropped", id)
	return nil
}
