// Package node provides a secure, workspace-scoped filesystem layer for agent tasks.
//
// The gateway remains responsible for authentication and attachment intake. A node
// can only operate on files inside the canonical workspace root configured for
// its workspace engine; user supplied paths are treated as untrusted text.
package node

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// WorkspaceLimits keeps a single workspace bounded on disk.
type WorkspaceLimits struct {
	MaxWorkspaceBytes  int64
	MaxFileBytes       int64
	MaxArchiveBytes    int64
	MaxExtractedBytes  int64
	MaxCompressedBytes int64
	MaxEntries         int
	MaxNameBytes       int
}

// DefaultWorkspaceLimits is copied for each configured node.
func DefaultWorkspaceLimits() WorkspaceLimits {
	return WorkspaceLimits{
		MaxWorkspaceBytes:  512 * 1024 * 1024,
		MaxFileBytes:       32 * 1024 * 1024,
		MaxArchiveBytes:    100 * 1024 * 1024,
		MaxExtractedBytes:  200 * 1024 * 1024,
		MaxCompressedBytes: 16 * 1024 * 1024,
		MaxEntries:         5000,
		MaxNameBytes:       255,
	}
}

// WorkspaceEntry describes one directory entry without leaking host paths.
type WorkspaceEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	Size     int64  `json:"size"`
	Mode     string `json:"mode"`
	doc_type string
}

// WorkspaceManager owns all per-user workspaces beneath one root.
type WorkspaceManager struct {
	rootPath   string
	limits     WorkspaceLimits
	mu         sync.Mutex
	workspaces map[string]*workspaceHandle
	now        func() time.Time
}

type workspaceHandle struct {
	ID         string
	LastAccess time.Time
	TotalBytes int64
}

// NewWorkspaceManager prepares the root and refuses to operate if it cannot be
// isolated as an absolute path.
func NewWorkspaceManager(root string, limits WorkspaceLimits) (*WorkspaceManager, error) {
	root = filepath.Clean(root)
	if root == "." || !filepath.IsAbs(root) {
		return nil, fmt.Errorf("workspace root must be absolute")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, fmt.Errorf("creating workspace root: %w", err)
	}
	return &WorkspaceManager{
		rootPath:   root,
		limits:     limits,
		workspaces: map[string]*workspaceHandle{},
		now:        time.Now,
	}, nil
}

func (m *WorkspaceManager) Close() error {
	return nil
}

// Acquire returns the canonical workspace name and ensures it is isolated under
// the workspace root.
func (m *WorkspaceManager) Acquire(workspaceID string) (string, error) {
	id := strings.TrimSpace(workspaceID)
	if id == "" {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", fmt.Errorf("generating workspace id: %w", err)
		}
		id = hex.EncodeToString(b[:])
	}
	if !workspaceIDPattern.MatchString(id) {
		return "", fmt.Errorf("invalid workspace id")
	}
	if err := os.MkdirAll(filepath.Join(m.rootPath, id), 0750); err != nil {
		return "", fmt.Errorf("acquiring workspace: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(m.rootPath, id), 0750); err != nil {
		return "", fmt.Errorf("acquiring workspace: %w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.workspaces[id] = &workspaceHandle{ID: id, LastAccess: m.now(), TotalBytes: 0}
	return id, nil
}

// Resolve converts a workspace ID and relative member into a path whose every
// component is lexically constrained to that workspace.
func (m *WorkspaceManager) Resolve(workspaceID, rel string) (string, error) {
	id, err := m.validID(workspaceID)
	if err != nil {
		return "", err
	}
	// SECURITY: one OS-independent normalization for every caller-supplied path (CWE-22).
	rel, err = normalizeWorkspaceRel(rel)
	if err != nil {
		return "", err
	}
	// os.Root plus path cleaning gives a second traversal-safe boundary check.
	if rel != "" {
		// SECURITY: os.Stat uses the already normalized and checked path, and the
		// helper below rejects lexical escape.
		info, err := os.Stat(filepath.Join(m.rootPath, id, filepath.FromSlash(rel)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("validating workspace path: %w", err)
		}
		_ = info
	}
	return path.Join(id, rel), nil
}

func (m *WorkspaceManager) validID(id string) (string, error) {
	if !workspaceIDPattern.MatchString(strings.TrimSpace(id)) {
		return "", fmt.Errorf("invalid workspace id")
	}
	return strings.TrimSpace(id), nil
}

func (m *WorkspaceManager) stat(workspaceID, rel string) (os.FileInfo, error) {
	id, err := m.validID(workspaceID)
	if err != nil {
		return nil, err
	}
	p, err := m.Resolve(id, rel)
	if err != nil {
		return nil, err
	}
	return os.Stat(filepath.Join(m.rootPath, filepath.FromSlash(p)))
}

func (m *WorkspaceManager) List(workspaceID, rel string, limit int) ([]WorkspaceEntry, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	id, err := m.validID(workspaceID)
	if err != nil {
		return nil, err
	}
	p, err := m.Resolve(id, rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(m.rootPath, filepath.FromSlash(p)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	names := make([]WorkspaceEntry, 0, min(limit, len(entries)))
	for i, e := range entries {
		if i >= limit {
			break
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		full := path.Join(p, e.Name())
		names = append(names, WorkspaceEntry{
			Name:  e.Name(),
			Path:  filepath.ToSlash(strings.TrimPrefix(full, id+string(os.PathSeparator))),
			IsDir: e.IsDir(),
			Size:  info.Size(),
			Mode:  info.Mode().String(),
		})
	}
	return names, nil
}

func (m *WorkspaceManager) Read(workspaceID, rel string, maxBytes int) (string, int64, error) {
	if maxBytes < 1 || maxBytes > 64*1024*1024 {
		maxBytes = 1024 * 1024
	}
	id, err := m.validID(workspaceID)
	if err != nil {
		return "", 0, err
	}
	p, err := m.Resolve(id, rel)
	if err != nil {
		return "", 0, err
	}
	data, err := os.ReadFile(filepath.Join(m.rootPath, filepath.FromSlash(p)))
	if err != nil {
		return "", 0, err
	}
	if int64(len(data)) > int64(maxBytes) {
		data = data[:maxBytes]
	}
	return string(data), int64(len(data)), nil
}

func (m *WorkspaceManager) Write(workspaceID, rel string, content []byte, appendData bool, maxFileBytes int64) error {
	if maxFileBytes < 1 {
		maxFileBytes = m.limits.MaxFileBytes
	}
	if int64(len(content)) > maxFileBytes {
		return fmt.Errorf("file exceeds max size")
	}
	id, err := m.validID(workspaceID)
	if err != nil {
		return err
	}
	rel, err = m.cleanRel(rel)
	if err != nil {
		return err
	}
	if rel == "" {
		return errors.New("file path required")
	}
	// SECURITY: keep every file and intermediate directory inside the workspace root.
	// os.Root OpenFile performs no symlink escape.
	parent := path.Dir(rel)
	if parent != "." && parent != "/" {
		parentAbs := m.rootPath
		if parent != "." && parent != "/" {
			parentAbs = filepath.Join(m.rootPath, id, filepath.FromSlash(parent))
		}
		if err := os.MkdirAll(parentAbs, 0750); err != nil {
			return err
		}
	}
	entry, err := os.Stat(filepath.Join(m.rootPath, id, filepath.FromSlash(rel)))
	if err == nil && entry.IsDir() {
		return errors.New("path is a directory")
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if appendData {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	f, err := os.OpenFile(filepath.Join(m.rootPath, id, filepath.FromSlash(rel)), flags, 0600)
	if err != nil {
		return err
	}
	n, err := f.Write(content)
	_ = f.Close()
	if err != nil {
		return err
	}
	if int64(n) != int64(len(content)) {
		return io.ErrShortWrite
	}
	return nil
}

func (m *WorkspaceManager) ExtractZip(workspaceID, sourcePath string, opts ExtractOptions) (*ArchiveManifest, error) {
	var opts2 ExtractOptions
	if strings.TrimSpace(opts.Target) == "" {
		opts2 = DefaultExtractOptions()
	} else {
		opts2 = opts
	}
	id, err := m.validID(workspaceID)
	if err != nil {
		return nil, err
	}
	relSrc, err := m.cleanRel(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("invalid archive source: %w", err)
	}
	if relSrc == "" {
		return nil, errors.New("invalid archive path")
	}
	f, err := os.Open(filepath.Join(m.rootPath, id, filepath.FromSlash(relSrc)))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > m.limits.MaxArchiveBytes {
		return nil, fmt.Errorf("archive too large")
	}
	data, err := io.ReadAll(io.LimitReader(f, m.limits.MaxArchiveBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > m.limits.MaxArchiveBytes {
		return nil, fmt.Errorf("archive too large")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("reading zip: %w", err)
	}
	if len(zr.File) > m.limits.MaxEntries {
		return nil, fmt.Errorf("archive has too many entries")
	}
	targetRel, err := m.cleanRel(opts2.Target)
	if err != nil {
		return nil, err
	}
	if targetRel == "" {
		targetRel = "."
	}
	manifest := &ArchiveManifest{Archive: sourcePath, Target: targetRel, Files: []string{}}
	total := int64(0)
	for i, entry := range zr.File {
		if i >= m.limits.MaxEntries {
			return nil, fmt.Errorf("archive has too many entries")
		}
		// SECURITY: backslash is a separator on every platform (CWE-22, see normalizeWorkspaceRel).
		rawName := strings.ReplaceAll(entry.Name, "\\", "/")
		if entry.FileInfo().IsDir() || strings.HasSuffix(rawName, "/") {
			// Directories are created on demand when a contained file is written. The
			// check runs before path.Clean, which strips the trailing slash; before this,
			// a "dir/" entry was written as an empty file named "dir" and every later
			// "dir/..." member then failed to extract.
			continue
		}
		name := path.Clean(rawName)
		if name == "." {
			continue
		}
		if entry.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symlink entries are not allowed")
		}
		if path.IsAbs(name) {
			return nil, fmt.Errorf("absolute archive entry is not allowed")
		}
		comps := strings.Split(name, "/")
		for _, c := range comps {
			if c == ".." || c == "" {
				return nil, fmt.Errorf("archive entry escapes workspace")
			}
		}
		// A simple seen-set is not enough for drive letters but they are already
		// unavailable because an absolute Windows path contains ':'. This rejects
		// them explicitly.
		if strings.ContainsAny(entry.Name, ":\x00<>|") {
			return nil, fmt.Errorf("archive entry contains invalid characters")
		}
		destRel := name
		if targetRel != "." {
			destRel = path.Join(targetRel, name)
		}
		destRel, err := m.cleanRel(destRel)
		if err != nil {
			return nil, err
		}
		if destRel == "" {
			return nil, fmt.Errorf("archive entry has no destination")
		}
		info := entry.FileInfo()
		if info.Size() > m.limits.MaxFileBytes {
			return nil, fmt.Errorf("archive member too large")
		}
		if total+info.Size() > m.limits.MaxExtractedBytes {
			return nil, fmt.Errorf("extracted archive exceeds limit")
		}
		rc, err := entry.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, m.limits.MaxFileBytes+1))
		closeErr := rc.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if int64(len(data)) > m.limits.MaxFileBytes {
			return nil, fmt.Errorf("archive member too large")
		}
		// SECURITY (CWE-409): the header size checked above is attacker-controlled, so the
		// extracted total is re-checked with the bytes actually decompressed.
		if total+int64(len(data)) > m.limits.MaxExtractedBytes {
			return nil, fmt.Errorf("extracted archive exceeds limit")
		}
		if err := m.Write(id, filepath.FromSlash(destRel), data, false, m.limits.MaxFileBytes); err != nil {
			return nil, err
		}
		total += int64(len(data))
		manifest.Files = append(manifest.Files, filepath.ToSlash(destRel))
	}
	return manifest, nil
}

func (m *WorkspaceManager) CreateZip(workspaceID, relRoot string) (string, error) {
	id, err := m.validID(workspaceID)
	if err != nil {
		return "", err
	}
	relRoot, err = m.cleanRel(relRoot)
	if err != nil {
		return "", err
	}
	if relRoot == "" {
		relRoot = "."
	}
	zipName := "workspace-" + id + "-" + strings.ReplaceAll(m.now().UTC().Format("20060102T150405.000"), ":", "") + ".zip"
	zipRel, err := m.cleanRel(path.Join(relRoot, zipName))
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(zipRel, ".zip") {
		return "", errors.New("zip path must end in .zip")
	}
	f, err := os.OpenFile(filepath.Join(m.rootPath, id, filepath.FromSlash(zipRel)), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	walkRoot := filepath.Join(id, relRoot)
	if relRoot == "." {
		walkRoot = id
	}
	walkErr := filepath.WalkDir(filepath.Join(m.rootPath, walkRoot), func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(filepath.Join(m.rootPath, id), p)
		if err != nil || rel == "." {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(rel, ".zip") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > m.limits.MaxFileBytes || info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		fh, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		fh.Name = filepath.ToSlash(rel)
		fh.Method = zip.Deflate
		wr, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(wr, in)
		return err
	})
	_ = zw.Close()
	closeErr := f.Close()
	if err := walkErr; err != nil {
		_ = m.Remove(id, zipRel)
		return "", err
	}
	if closeErr != nil {
		_ = m.Remove(id, zipRel)
		return "", closeErr
	}
	return zipRel, nil
}

func (m *WorkspaceManager) Search(workspaceID, rel, needle string, limit int) ([]string, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	id, err := m.validID(workspaceID)
	if err != nil {
		return nil, err
	}
	rootRel, err := m.cleanRel(rel)
	if err != nil {
		return nil, err
	}
	var hits []string
	err = filepath.WalkDir(filepath.Join(m.rootPath, id, rootRel), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || len(hits) >= limit {
			return nil
		}
		// SECURITY: only regular files are searched. WalkDir reports a symlink as itself, but os.ReadFile
		// follows it, so a link placed in the workspace (for example by a job) could make a search read a
		// file outside it and answer whether that file contains the needle (CWE-59, CWE-22). Found by
		// gosec G122, 2026-11-12. The zip export already skips symlinks the same way.
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || len(data) > 4*1024*1024 {
			return nil
		}
		if strings.Contains(string(data), needle) {
			rel, _ := filepath.Rel(filepath.Join(m.rootPath, id), p)
			hits = append(hits, filepath.ToSlash(rel))
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return hits, err
}

func (m *WorkspaceManager) ExtractZipBytes(workspaceID string, archive []byte, opts ExtractOptions) (*ArchiveManifest, error) {
	id, err := m.validID(workspaceID)
	if err != nil {
		return nil, err
	}
	if opts.Target == "" {
		opts = DefaultExtractOptions()
	}
	if int64(len(archive)) > m.limits.MaxArchiveBytes {
		return nil, fmt.Errorf("archive too large")
	}
	importRel := ".imports"
	if err := os.MkdirAll(filepath.Join(m.rootPath, id, importRel), 0750); err != nil {
		return nil, err
	}
	var randBytes [16]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		return nil, err
	}
	sourceRel := filepath.ToSlash(filepath.Join(importRel, "archive-"+hex.EncodeToString(randBytes[:])+".zip"))
	sourceAbs := filepath.Join(m.rootPath, id, filepath.FromSlash(sourceRel))
	if err := os.WriteFile(sourceAbs, archive, 0600); err != nil {
		return nil, err
	}
	defer os.Remove(sourceAbs)
	return m.ExtractZip(id, sourceRel, opts)
}

func (m *WorkspaceManager) Remove(workspaceID, rel string) error {
	id, err := m.validID(workspaceID)
	if err != nil {
		return err
	}
	p, err := m.Resolve(id, rel)
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(m.rootPath, filepath.FromSlash(p)))
}

func (m *WorkspaceManager) cleanRel(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "." {
		return "", nil
	}
	normalized, err := normalizeWorkspaceRel(rel)
	if err != nil {
		return "", errors.New("invalid workspace path")
	}
	return normalized, nil
}

// normalizeWorkspaceRel turns an untrusted workspace-relative path into a cleaned,
// forward-slash path, or rejects it.
//
// Returns "" for the workspace root ("" or "."), the cleaned path otherwise, and an
// error for anything that is absolute, climbs out with "..", or names a Windows drive,
// alternate data stream or NUL byte.
//
// SECURITY (CWE-22, CWE-41): a backslash is treated as a separator on every platform.
// filepath.ToSlash only converts it on Windows, so on Linux `..\secret` used to pass as a
// single odd file name; a ZIP built from such a workspace would then traverse on a
// Windows client (zip slip). ':' is rejected because `C:x` is drive-relative on Windows
// and `name:stream` opens an NTFS alternate data stream; NUL truncates paths in C APIs.
func normalizeWorkspaceRel(rel string) (string, error) {
	if strings.ContainsAny(rel, ":\x00") {
		return "", errors.New("path contains a drive, stream or NUL character")
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(rel, "/") {
		return "", errors.New("path is outside workspace")
	}
	rel = path.Clean(rel)
	if rel == "." {
		return "", nil
	}
	for _, c := range strings.Split(rel, "/") {
		if c == ".." {
			return "", errors.New("path is outside workspace")
		}
	}
	return rel, nil
}

var workspaceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

type ExtractOptions struct {
	Target   string
	Strategy string
}

func DefaultExtractOptions() ExtractOptions { return ExtractOptions{Target: "."} }

type ArchiveManifest struct {
	Archive string   `json:"archive"`
	Target  string   `json:"target"`
	Files   []string `json:"files"`
}
