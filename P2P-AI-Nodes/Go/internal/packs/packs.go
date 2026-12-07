// Package packs installs and loads toolchain packs for the built-in native sandbox (ADR-057 NB5,
// docs/features/toolchain-packs.md).
//
// A pack is a pinned, prebuilt toolchain (Node.js, an embeddable Python) that the native runner puts
// on a job's PATH, so a machine with no Docker and no developer tools can still run code jobs without
// exposing the person's own installed programs (ADR-057 decision N2: packs by default, host tools
// opt-in).
//
// Inputs and trust boundaries:
//   - manifest.json is embedded at build time; it is the only list of packs, URLs and SHA-256 digests
//     the code accepts (reviewed in the pull request, NIST SSDF PS.2/PW.4).
//   - Downloaded archives are untrusted until their SHA-256 matches the manifest; extraction treats
//     every entry name as hostile (path traversal CWE-22, symlink escape CWE-59, zip bombs CWE-409).
//   - packs.lock.json in the packs folder is written by Install; Load re-checks every entry against
//     the embedded manifest, so editing the lock cannot add an unpinned pack (CWE-345).
//
// Security controls: allow-listed HTTPS hosts and no plain-HTTP redirects (NIST SC-8, CWE-319);
// size caps on downloads, entry counts and extracted bytes (CWE-400, CWE-409); owner-only files and
// folders (CWE-732); atomic install by rename so a half-written pack is never loaded (CWE-367).
//
// Dependencies: the Go standard library only (archive/tar, archive/zip, compress/gzip, crypto/sha256).
package packs

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

//go:embed manifest.json
var manifestJSON []byte

// LockFile is the name of the record of installed packs inside the packs folder.
const LockFile = "packs.lock.json"

// Limits. SECURITY: bound every resource an archive can make us spend (CWE-400, CWE-409).
const (
	maxDownloadBytes  = 256 << 20 // largest pinned archive is ~60 MB
	maxExtractedBytes = 1 << 30   // whole pack after extraction
	maxEntries        = 50000     // files, folders and links in one archive
	maxLockBytes      = 64 << 10
)

// allowedHosts are the only download hosts. SECURITY: a manifest change pointing elsewhere fails
// the package's own test and, at run time, Install (defence in depth, NIST SC-7).
var allowedHosts = map[string]bool{"nodejs.org": true, "www.python.org": true}

var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	versionRe = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,6}){0,3}$`)
	toolRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]{0,31}$`)
	hashRe    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Pack is one manifest entry: a toolchain for one operating system and CPU.
type Pack struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	OS       string   `json:"os"`
	Arch     string   `json:"arch"`
	Language string   `json:"language"`
	Runtime  string   `json:"runtime"`
	Tools    []string `json:"tools"`
	URL      string   `json:"url"`
	SHA256   string   `json:"sha256"`
	Format   string   `json:"format"` // tar.gz | zip
	Strip    int      `json:"strip"`  // leading path parts removed from every entry
	Bin      []string `json:"bin"`    // folders, relative to the pack root, that go on PATH
}

// Dir is the folder name the pack is installed under, e.g. node-26.14.0-linux-amd64.
func (p Pack) Dir() string { return p.Name + "-" + p.Version + "-" + p.OS + "-" + p.Arch }

// Installed is a pack found in a packs folder by Load.
type Installed struct {
	Pack Pack
	Root string   // absolute pack folder
	Bins []string // absolute folders to put on PATH, in manifest order
}

type manifest struct {
	Version int    `json:"version"`
	Packs   []Pack `json:"packs"`
}

type lockEntry struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	SHA256  string `json:"sha256"`
	Dir     string `json:"dir"`
}

type lock struct {
	Version int         `json:"version"`
	Packs   []lockEntry `json:"packs"`
}

// Manifest returns every pinned pack, validated. It fails only if the embedded manifest is broken,
// which the package tests catch before release.
func Manifest() ([]Pack, error) {
	var m manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return nil, fmt.Errorf("packs manifest: %w", err)
	}
	if m.Version != 1 {
		return nil, errors.New("packs manifest: version must be 1")
	}
	seen := map[string]bool{}
	for _, p := range m.Packs {
		if err := validPack(p); err != nil {
			return nil, fmt.Errorf("packs manifest: %s: %w", p.Dir(), err)
		}
		if seen[p.Dir()] {
			return nil, fmt.Errorf("packs manifest: %s listed twice", p.Dir())
		}
		seen[p.Dir()] = true
	}
	return m.Packs, nil
}

// validPack checks one manifest entry. SECURITY: allow-list validation of every field (CWE-20).
func validPack(p Pack) error {
	switch {
	case !nameRe.MatchString(p.Name) || !versionRe.MatchString(p.Version):
		return errors.New("bad name or version")
	case p.OS != "linux" && p.OS != "windows" && p.OS != "darwin":
		return errors.New("bad os")
	case p.Arch != "amd64" && p.Arch != "arm64":
		return errors.New("bad arch")
	case !nameRe.MatchString(p.Language) || (p.Runtime != "" && !nameRe.MatchString(p.Runtime)):
		return errors.New("bad language or runtime")
	case len(p.Tools) == 0 || len(p.Tools) > 16:
		return errors.New("tools must list 1-16 names")
	case !hashRe.MatchString(p.SHA256):
		return errors.New("sha256 must be 64 lowercase hex")
	case p.Format != "tar.gz" && p.Format != "zip":
		return errors.New("format must be tar.gz or zip")
	case p.Strip < 0 || p.Strip > 4:
		return errors.New("strip must be 0-4")
	case len(p.Bin) == 0 || len(p.Bin) > 4:
		return errors.New("bin must list 1-4 folders")
	}
	for _, t := range p.Tools {
		if !toolRe.MatchString(t) {
			return errors.New("bad tool name")
		}
	}
	for _, b := range p.Bin {
		if b != "." && (!fsValid(b) || strings.Contains(b, "/")) {
			return errors.New("bin folders must be '.' or one plain folder name")
		}
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "https" || !allowedHosts[u.Host] || u.User != nil || u.RawQuery != "" {
		// SECURITY: HTTPS to an allow-listed host only (CWE-319, CWE-918).
		return errors.New("url must be https on an allowed host")
	}
	return nil
}

// fsValid reports whether s is one safe path part: no separators, not "." or "..".
func fsValid(s string) bool {
	return s != "" && s != "." && s != ".." && len(s) <= 64 && !strings.ContainsAny(s, `\:`+"\x00")
}

// For returns the pinned packs for one OS and CPU, sorted by name.
func For(goos, goarch string) ([]Pack, error) {
	all, err := Manifest()
	if err != nil {
		return nil, err
	}
	var out []Pack
	for _, p := range all {
		if p.OS == goos && p.Arch == goarch {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Fetcher opens a download. The default is an HTTPS client; tests pass their own.
type Fetcher func(ctx context.Context, rawURL string) (io.ReadCloser, error)

// HTTPFetcher downloads over HTTPS with a whole-request timeout and refuses any redirect that is not
// HTTPS to an allowed host.
//
// SECURITY: TLS verification stays on (Go default, TLS 1.2+); redirects are re-checked against the
// host allow-list so a compromised mirror cannot send us elsewhere (CWE-601, CWE-918).
func HTTPFetcher(timeout time.Duration) Fetcher {
	c := &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || !allowedHosts[req.URL.Host] {
			return errors.New("redirect refused")
		}
		return nil
	}}
	return func(ctx context.Context, rawURL string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		resp, err := c.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("download: HTTP %d", resp.StatusCode)
		}
		return resp.Body, nil
	}
}

// Install downloads, verifies and unpacks the named packs (all packs for the OS when names is empty)
// into dir, then records them in dir/packs.lock.json. A pack already recorded with the same digest
// and present on disk is kept. dir is created owner-only if missing.
//
// Errors: an unknown pack name, a digest mismatch, an unsafe archive entry or a download failure stop
// the install; packs installed before the failure stay recorded.
//
// SECURITY: nothing from the archive is written until its SHA-256 matches the pinned digest
// (NIST SI-7, CWE-494); extraction goes to a fresh temporary folder that is renamed into place only
// when complete (CWE-367).
func Install(ctx context.Context, dir, goos, goarch string, names []string, fetch Fetcher) ([]Installed, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("packs folder must be an absolute path")
	}
	avail, err := For(goos, goarch)
	if err != nil {
		return nil, err
	}
	want := avail
	if len(names) > 0 {
		want = nil
		for _, n := range names {
			var found *Pack
			for i := range avail {
				if avail[i].Name == n {
					found = &avail[i]
				}
			}
			if found == nil {
				return nil, fmt.Errorf("no pack %q for %s/%s", n, goos, goarch)
			}
			want = append(want, *found)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := checkFolder(dir); err != nil {
		return nil, err
	}
	lk, _ := readLock(dir) // a missing or broken lock means "nothing installed yet"
	for _, p := range want {
		if hasEntry(lk, p) && isDir(filepath.Join(dir, p.Dir())) {
			continue
		}
		if err := installOne(ctx, dir, p, fetch); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Dir(), err)
		}
		lk = setEntry(lk, p)
		if err := writeLock(dir, lk); err != nil {
			return nil, err
		}
	}
	return Load(dir, goos, goarch)
}

// installOne downloads p to a temporary file, checks its digest, extracts it to a temporary folder
// and renames the folder into place (replacing an older copy of the same folder name).
func installOne(ctx context.Context, dir string, p Pack, fetch Fetcher) error {
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return err
	}
	defer func() { tmp.Close(); os.Remove(tmp.Name()) }()
	body, err := fetch(ctx, p.URL)
	if err != nil {
		return err
	}
	h := sha256.New()
	// SECURITY: read one byte past the cap so an oversized body is detected, not truncated (CWE-400).
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(body, maxDownloadBytes+1))
	body.Close()
	if err != nil {
		return err
	}
	if n > maxDownloadBytes {
		return errors.New("download too large")
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != p.SHA256 {
		// SECURITY: integrity check against the reviewed pin (NIST SI-7, CWE-494).
		return fmt.Errorf("sha256 mismatch: got %s", got)
	}
	stage, err := os.MkdirTemp(dir, ".stage-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	root := filepath.Join(stage, "root")
	if err := os.Mkdir(root, 0o700); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	switch p.Format {
	case "tar.gz":
		err = extractTarGz(tmp, root, p.Strip)
	case "zip":
		err = extractZip(tmp, n, root, p.Strip)
	}
	if err != nil {
		return err
	}
	for _, b := range p.Bin {
		if !isDir(filepath.Join(root, b)) {
			return fmt.Errorf("bin folder %q missing from archive", b)
		}
	}
	final := filepath.Join(dir, p.Dir())
	// Move an old copy aside first: rename onto a non-empty folder fails on every OS.
	if isDir(final) {
		old := filepath.Join(stage, "old")
		if err := os.Rename(final, old); err != nil {
			return err
		}
	}
	return os.Rename(root, final)
}

// entryPath turns an archive entry name into a path under root after stripping strip leading parts.
// It returns "" for entries that strip away entirely (the archive's top folder).
//
// SECURITY: rejects absolute names, drive letters, backslashes, NUL and any ".." part, so no entry can
// land outside root (CWE-22, "zip slip").
func entryPath(root, name string, strip int) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\\x00:") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	for _, s := range parts {
		if s == ".." {
			return "", fmt.Errorf("unsafe archive entry %q", name)
		}
	}
	var keep []string
	for _, s := range parts {
		if s != "" && s != "." {
			keep = append(keep, s)
		}
	}
	if len(keep) <= strip {
		return "", nil
	}
	rel := filepath.FromSlash(path.Join(keep[strip:]...))
	full := filepath.Join(root, rel)
	if !within(root, full) {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}
	return full, nil
}

// within reports whether p is root or below it (both cleaned, same volume).
func within(root, p string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r)
}

// fileMode keeps only the owner's execute bit. SECURITY: owner-only permissions (CWE-732).
func fileMode(m os.FileMode) os.FileMode {
	if m&0o111 != 0 {
		return 0o700
	}
	return 0o600
}

// budget counts entries and bytes across one archive.
type budget struct{ entries, bytes int64 }

func (b *budget) entry() error {
	b.entries++
	if b.entries > maxEntries {
		return errors.New("archive has too many entries")
	}
	return nil
}

// writeFile copies at most the remaining byte budget from r to a new file at dst.
// SECURITY: O_EXCL refuses to write through an existing file or link (CWE-59); the budget stops
// decompression bombs (CWE-409).
func writeFile(dst string, r io.Reader, mode os.FileMode, b *budget) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode(mode))
	if err != nil {
		return err
	}
	left := maxExtractedBytes - b.bytes
	n, err := io.Copy(f, io.LimitReader(r, left+1))
	b.bytes += n
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && b.bytes > maxExtractedBytes {
		err = errors.New("archive expands past the size limit")
	}
	return err
}

type link struct{ path, target string }

// extractTarGz unpacks regular files, folders and in-root relative symlinks. Symlinks are created
// last, so no file of the archive is ever written through one (CWE-59).
func extractTarGz(r io.Reader, root string, strip int) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var b budget
	var links []link
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if err := b.entry(); err != nil {
			return err
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		dst, err := entryPath(root, h.Name, strip)
		if err != nil {
			return err
		}
		if dst == "" {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(dst, tr, h.FileInfo().Mode(), &b); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// SECURITY: only relative targets that resolve inside the pack (CWE-59, CWE-22).
			t := h.Linkname
			if t == "" || strings.HasPrefix(t, "/") || strings.ContainsAny(t, "\\\x00:") ||
				!within(root, filepath.Join(filepath.Dir(dst), filepath.FromSlash(t))) {
				return fmt.Errorf("unsafe symlink %q -> %q", h.Name, t)
			}
			links = append(links, link{dst, filepath.FromSlash(t)})
		default:
			// SECURITY: hard links, devices and FIFOs are refused (CWE-59, CWE-73).
			return fmt.Errorf("unsupported archive entry type in %q", h.Name)
		}
	}
	for _, l := range links {
		if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
			return err
		}
		if err := os.Symlink(l.target, l.path); err != nil {
			return err
		}
	}
	return nil
}

// extractZip unpacks regular files and folders; symlink entries are refused.
func extractZip(r io.ReaderAt, size int64, root string, strip int) error {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return err
	}
	if len(zr.File) > maxEntries {
		return errors.New("archive has too many entries")
	}
	var b budget
	for _, f := range zr.File {
		if err := b.entry(); err != nil {
			return err
		}
		dst, err := entryPath(root, f.Name, strip)
		if err != nil {
			return err
		}
		if dst == "" {
			continue
		}
		m := f.Mode()
		switch {
		case m.IsDir():
			if err := os.MkdirAll(dst, 0o700); err != nil {
				return err
			}
		case m.IsRegular():
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = writeFile(dst, rc, m, &b)
			rc.Close()
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported archive entry type in %q", f.Name)
		}
	}
	return nil
}

// Load returns the packs recorded in dir/packs.lock.json for this OS and CPU. A missing lock means
// no packs (nil, nil).
//
// SECURITY: every lock entry must match the embedded manifest exactly (name, version, OS, CPU,
// digest and folder), so a tampered lock cannot point PATH at an unpinned folder (CWE-345, CWE-426);
// the packs folder must be a real folder, not a link, and not writable by group or others (CWE-732).
func Load(dir, goos, goarch string) ([]Installed, error) {
	if !filepath.IsAbs(dir) {
		return nil, errors.New("packs folder must be an absolute path")
	}
	if err := checkFolder(dir); err != nil {
		return nil, err
	}
	lk, err := readLock(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	avail, err := For(goos, goarch)
	if err != nil {
		return nil, err
	}
	var out []Installed
	for _, p := range avail {
		if !hasEntry(lk, p) {
			continue
		}
		root := filepath.Join(dir, p.Dir())
		if err := checkFolder(root); err != nil {
			return nil, err
		}
		in := Installed{Pack: p, Root: root}
		for _, b := range p.Bin {
			bin := filepath.Join(root, b)
			if err := checkFolder(bin); err != nil {
				return nil, err
			}
			in.Bins = append(in.Bins, bin)
		}
		out = append(out, in)
	}
	for _, e := range lk.Packs {
		found := false
		for _, p := range avail {
			found = found || (e.Name == p.Name && e.OS == p.OS && e.Arch == p.Arch)
		}
		if !found && e.OS == goos && e.Arch == goarch {
			return nil, fmt.Errorf("packs lock lists %q, which this build does not pin", e.Dir)
		}
	}
	return out, nil
}

// checkFolder fails unless p is a real folder (not a link) that group and others cannot write.
func checkFolder(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a folder", p)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is writable by group or others", p)
	}
	return nil
}

func isDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

func hasEntry(lk lock, p Pack) bool {
	for _, e := range lk.Packs {
		if e == (lockEntry{p.Name, p.Version, p.OS, p.Arch, p.SHA256, p.Dir()}) {
			return true
		}
	}
	return false
}

// setEntry records p, replacing any entry for the same name, OS and CPU.
func setEntry(lk lock, p Pack) lock {
	out := lock{Version: 1}
	for _, e := range lk.Packs {
		if !(e.Name == p.Name && e.OS == p.OS && e.Arch == p.Arch) {
			out.Packs = append(out.Packs, e)
		}
	}
	out.Packs = append(out.Packs, lockEntry{p.Name, p.Version, p.OS, p.Arch, p.SHA256, p.Dir()})
	return out
}

func readLock(dir string) (lock, error) {
	var lk lock
	f, err := os.Open(filepath.Join(dir, LockFile))
	if err != nil {
		return lk, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLockBytes+1))
	if err != nil {
		return lk, err
	}
	if len(data) > maxLockBytes {
		return lk, errors.New("packs lock too large")
	}
	if err := json.Unmarshal(data, &lk); err != nil || lk.Version != 1 {
		return lock{}, errors.New("packs lock is not valid")
	}
	return lk, nil
}

// writeLock replaces the lock atomically (temp file + rename).
func writeLock(dir string, lk lock) error {
	data, err := json.MarshalIndent(lk, "", "  ")
	if err != nil {
		return err
	}
	var rnd [6]byte
	_, _ = rand.Read(rnd[:])
	tmp := filepath.Join(dir, ".lock-"+hex.EncodeToString(rnd[:]))
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, LockFile)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Toolchains returns capability-record toolchain entries (docs/features/peer-capabilities.md) for
// the installed packs, so the gateway can route jobs that need them.
func Toolchains(in []Installed) []map[string]any {
	var out []map[string]any
	for _, i := range in {
		t := map[string]any{"language": i.Pack.Language, "version": i.Pack.Version, "tools": i.Pack.Tools}
		if i.Pack.Runtime != "" {
			t["runtime"] = i.Pack.Runtime
		}
		out = append(out, t)
	}
	return out
}
