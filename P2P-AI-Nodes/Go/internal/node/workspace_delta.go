package node

// workspace_delta.go sends the changes made to a workspace copy back to the gateway
// (MASTER-TODO section 4, slice D2b; guide docs/features/node-workspace-sync.md, section
// "Bringing changes back"; NODE-SPEC section 3.4).
//
// Command (Go node extension, signed like every command):
//
//	workspace_delta {workspace_id, project_id, version, manifest_sha256, grant, max_changes,
//	                 max_bytes, max_file_bytes, origin}
//
// The node compares the copy's folder with the manifest it built (.meta-<id>.json, written by
// workspace_materialize). Each file that is new, or whose size or SHA-256 differs, is uploaded
// to POST /v1/node/files with the session token, the grant, its SHA-256 and its path; each
// manifest file that is gone is reported as deleted. The answer lists {path, file_id} for
// every upload, the deleted paths, and the manifest digest of the whole tree, which the
// gateway recomputes. The gateway commits the changes as a new project version and then
// copies that version back here (the node reuses its own files).
//
// Inputs / trust boundaries: the command is Ed25519-signed by the trusted gateway and
// policy-checked (op WORKSPACE) before this file runs. The copy's folder is the input to
// distrust: tools may have written anything into it.
//
// SECURITY controls:
//   - Only a copy made by workspace sync (prj-<32 hex>) whose manifest names exactly the
//     version and digest of the signed command (CWE-345).
//   - The walk never follows links: a link, device or other special entry anywhere in the copy
//     stops the collection, and each file must still be the same regular file when it is
//     opened for hashing and for upload (CWE-59, CWE-367).
//   - Paths must be canonical and portable (validSyncPath) and unique ignoring case, and no
//     file may also be a folder ignoring case (CWE-22, CWE-178).
//   - Bounded: this node's workspace limits for the walk; the command's limits, capped by this
//     node's, for changes and upload sizes; the manifest file is read with a size cap
//     (CWE-400, CWE-770).
//   - Holds the copy's sync lock, so materialize, drop and prune cannot change it meanwhile
//     (CWE-362). Errors are fixed codes and messages, never paths or OS errors (CWE-209).
//
// Dependencies: Go standard library only.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// workspaceDeltaFeature is advertised in capabilities under "workspace.features".
	workspaceDeltaFeature = "delta_v1"
	// maxSyncMetaBytes caps the manifest file a delta reads (10000 entries fit easily).
	maxSyncMetaBytes = 32 << 20
)

// deltaFile is one regular file found in a copy, with the Lstat result the walk saw.
type deltaFile struct {
	syncFile
	abs  string
	info os.FileInfo
}

// commandLimit reads a positive whole-number limit from a command, capped by the node's own
// limit; 0 means missing or invalid.
func commandLimit(v any, nodeMax int64) int64 {
	f, ok := v.(float64)
	if !ok || f < 1 || f != float64(int64(f)) {
		return 0
	}
	if f > float64(nodeMax) {
		return nodeMax
	}
	return int64(f)
}

// collectDelta runs workspace_delta and returns the result fields.
func (n *Node) collectDelta(body map[string]any) (map[string]any, error) {
	m := n.Workspaces
	id := str(body, "workspace_id")
	// SECURITY: only copies workspace sync made have a manifest to compare with (CWE-20).
	if !syncCopyIDRe.MatchString(id) {
		return nil, failSync("invalid_argument", "invalid workspace id")
	}
	grant, manifest := str(body, "grant"), str(body, "manifest_sha256")
	if !syncSHA256Re.MatchString(grant) {
		return nil, failSync("invalid_argument", "invalid grant")
	}
	version, okVer := body["version"].(float64)
	if !okVer || version < 0 || version != float64(int64(version)) || !syncSHA256Re.MatchString(manifest) {
		return nil, failSync("invalid_argument", "invalid version or manifest digest")
	}
	maxChanges := commandLimit(body["max_changes"], int64(m.limits.MaxEntries))
	maxBytes := commandLimit(body["max_bytes"], m.limits.MaxWorkspaceBytes)
	maxFile := commandLimit(body["max_file_bytes"], m.limits.MaxFileBytes)
	if maxChanges == 0 || maxBytes == 0 || maxFile == 0 {
		return nil, failSync("invalid_argument", "invalid limits")
	}
	release, ok := lockWorkspace(m, id)
	if !ok {
		return nil, failSync("aborted", "workspace is busy")
	}
	defer release()
	meta, err := readSyncMeta(m.rootPath, id)
	if err != nil {
		return nil, failSync("not_found", "no copy of this workspace")
	}
	// SECURITY: the folder is compared with exactly the version the gateway names (CWE-345).
	if meta.WorkspaceID != id || meta.Version != int64(version) || meta.Manifest != manifest || manifestDigest(meta.Files) != manifest {
		return nil, failSync("aborted", "workspace copy is not the expected version")
	}
	tree, total, err := walkCopy(filepath.Join(m.rootPath, id), m.limits)
	if err != nil {
		return nil, err
	}

	base := make(map[string]syncFile, len(meta.Files))
	for _, f := range meta.Files {
		base[f.Path] = f
	}
	present := make(map[string]bool, len(tree))
	var changes []deltaFile
	var upload int64
	for _, f := range tree {
		present[f.Path] = true
		if b, had := base[f.Path]; had && b.SHA256 == f.SHA256 && b.Bytes == f.Bytes {
			continue
		}
		if f.Bytes > maxFile {
			return nil, failSync("resource_exhausted", "a changed file is too large to send")
		}
		upload += f.Bytes
		changes = append(changes, f)
	}
	deleted := make([]any, 0)
	for _, f := range meta.Files {
		if !present[f.Path] {
			deleted = append(deleted, f.Path)
		}
	}
	switch {
	case int64(len(changes)+len(deleted)) > maxChanges:
		return nil, failSync("resource_exhausted", "too many changes to send")
	case upload > maxBytes:
		return nil, failSync("resource_exhausted", "changes too large to send")
	}
	out := make([]any, 0, len(changes))
	for _, f := range changes {
		select {
		case <-n.stop:
			return nil, failSync("aborted", "node is stopping")
		default:
		}
		fid, err := n.uploadDeltaFile(f, grant)
		if err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"path": f.Path, "file_id": fid})
	}
	files := make([]syncFile, len(tree))
	for i, f := range tree {
		files[i] = f.syncFile
	}
	log.Printf("workspace sync: workspace %s version %d: sent %d changed file(s), %d deleted", id, int64(version), len(out), len(deleted))
	return map[string]any{"workspace_id": id, "version": int64(version), "base_manifest_sha256": manifest,
		"manifest_sha256": manifestDigest(files), "files": len(files), "bytes": total,
		"changes": out, "deleted": deleted}, nil
}

// readSyncMeta reads the manifest workspace_materialize saved for copy id.
func readSyncMeta(root, id string) (*syncMeta, error) {
	f, err := os.Open(filepath.Join(root, ".meta-"+id+".json"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// SECURITY: bounded read (CWE-400).
	data, err := io.ReadAll(io.LimitReader(f, maxSyncMetaBytes+1))
	if err != nil || len(data) > maxSyncMetaBytes {
		return nil, os.ErrInvalid
	}
	var meta syncMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// walkCopy lists every regular file under root with its SHA-256, sorted by path, and the
// total size. Folders are not listed (an empty folder is not sent).
func walkCopy(root string, l WorkspaceLimits) ([]deltaFile, int64, error) {
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return nil, 0, failSync("not_found", "no copy of this workspace")
	}
	var files []deltaFile
	var total int64
	folded := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return failSync("internal", "workspace delta failed")
		}
		if p == root || d.IsDir() {
			return nil // WalkDir reports a link to a folder as a link, never as a folder
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return failSync("internal", "workspace delta failed")
		}
		rel = filepath.ToSlash(rel)
		// SECURITY: links and special files are never followed or sent (CWE-59).
		if !d.Type().IsRegular() {
			return failSync("failed_precondition", "workspace holds a link or special file")
		}
		if !validSyncPath(rel, l.MaxNameBytes) {
			return failSync("failed_precondition", "workspace holds a name that cannot be sent")
		}
		key := strings.ToLower(rel)
		if folded[key] {
			return failSync("failed_precondition", "workspace holds two names that differ only in case")
		}
		folded[key] = true
		if len(files) >= l.MaxEntries {
			return failSync("resource_exhausted", "too many files in the workspace")
		}
		info, ierr := d.Info()
		if ierr != nil {
			return failSync("aborted", "workspace changed while it was read")
		}
		if info.Size() > l.MaxFileBytes {
			return failSync("resource_exhausted", "a file is too large")
		}
		if total += info.Size(); total > l.MaxWorkspaceBytes {
			return failSync("resource_exhausted", "workspace too large")
		}
		sum, herr := hashSameFile(p, info)
		if herr != nil {
			return herr
		}
		files = append(files, deltaFile{syncFile: syncFile{Path: rel, SHA256: sum, Bytes: info.Size()}, abs: p, info: info})
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	// SECURITY: a file must not also be a folder ignoring case ("A" and "a/b"), which a
	// case-insensitive file system could not hold (CWE-178).
	for _, f := range files {
		segs := strings.Split(strings.ToLower(f.Path), "/")
		for i := 1; i < len(segs); i++ {
			if folded[strings.Join(segs[:i], "/")] {
				return nil, 0, failSync("failed_precondition", "workspace holds a file and a folder of the same name")
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, total, nil
}

// openSameFile opens p and checks it is still the regular file lst describes.
//
// SECURITY: a file swapped for a link between the walk and the open is refused (CWE-367).
func openSameFile(p string, lst os.FileInfo) (*os.File, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, failSync("aborted", "workspace changed while it was read")
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || !os.SameFile(fi, lst) || fi.Size() != lst.Size() {
		f.Close()
		return nil, failSync("aborted", "workspace changed while it was read")
	}
	return f, nil
}

// hashSameFile returns the SHA-256 of the regular file at p that the walk saw as lst.
func hashSameFile(p string, lst os.FileInfo) (string, error) {
	f, err := openSameFile(p, lst)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	// SECURITY: read at most the size seen plus one byte (CWE-400).
	nr, err := io.Copy(h, io.LimitReader(f, lst.Size()+1))
	if err != nil || nr != lst.Size() {
		return "", failSync("aborted", "workspace changed while it was read")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// uploadDeltaFile sends one changed file to the gateway and returns the file id it was
// stored under. The gateway hashes what it receives, so a file that changes after the walk
// is refused (409) rather than stored under the wrong digest.
func (n *Node) uploadDeltaFile(f deltaFile, grant string) (string, error) {
	for attempt := 1; ; attempt++ {
		file, err := openSameFile(f.abs, f.info)
		if err != nil {
			return "", err
		}
		hdr := n.authHdr()
		hdr["X-P2P-Grant"] = grant
		hdr["X-Content-SHA256"] = f.SHA256
		hdr["X-P2P-Path"] = url.PathEscape(f.Path)
		hdr["Content-Type"] = "application/octet-stream"
		timeout := 60*time.Second + time.Duration(f.Bytes/minFetchRate)*time.Second
		res, cancel, err := n.gw.upload("/v1/node/files", hdr, file, f.Bytes, timeout)
		if err != nil {
			file.Close()
			return "", failSync("unavailable", "gateway unreachable")
		}
		status := res.StatusCode
		var ans struct {
			FileID string `json:"file_id"`
		}
		// SECURITY: bounded read of the answer (CWE-400).
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		wait := retryAfter(res.Header.Get("Retry-After"))
		res.Body.Close()
		cancel()
		file.Close()
		if status == http.StatusOK {
			if json.Unmarshal(raw, &ans) != nil || !syncFileIDRe.MatchString(ans.FileID) {
				return "", failSync("unavailable", "gateway sent an invalid answer")
			}
			return ans.FileID, nil
		}
		switch {
		case (status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable) && attempt < maxFetchAttempts:
			select {
			case <-time.After(wait):
				continue
			case <-n.stop:
				return "", failSync("aborted", "node is stopping")
			}
		case status == http.StatusUnauthorized:
			n.mu.Lock()
			n.registered = false // re-register on the next cycle
			n.mu.Unlock()
			return "", failSync("unavailable", "gateway session expired")
		case status == http.StatusForbidden:
			return "", failSync("permission_denied", "gateway refused the upload")
		case status == http.StatusConflict:
			return "", failSync("aborted", "a file changed while it was sent")
		case status == http.StatusRequestEntityTooLarge || status == http.StatusInsufficientStorage:
			return "", failSync("resource_exhausted", "gateway refused the size")
		case status == http.StatusUnsupportedMediaType:
			return "", failSync("failed_precondition", "gateway refused a file type")
		case status == http.StatusBadRequest:
			return "", failSync("invalid_argument", "gateway refused a file name")
		default:
			return "", failSync("unavailable", "gateway could not store the file")
		}
	}
}

// upload sends a POST with a body of exactly size bytes and its own deadline (the client's
// 30 s timeout is too short for a large file), on the same TLS transport and with redirects
// still refused.
func (c *Client) upload(path string, headers map[string]string, body io.Reader, size int64, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	if size == 0 {
		body = http.NoBody // a zero length with a body would be sent chunked
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, body)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	req.ContentLength = size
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
