//go:build linux || windows

package main

// packs.go -- toolchain packs for the desktop (native) backends (ADR-057 NB5, docs/features/toolchain-packs.md).
//
// Inputs: P2P_SANDBOX_PACKS_DIR (operator-set, absolute) and, for `--install-packs`, a comma list of pack names.
// The packs themselves are pinned by the manifest embedded in internal/packs; this file only puts installed packs on
// a job's PATH, adds their folder to the read-only roots, and reports them as toolchains in the capability record.
//
// Security: the packs folder is read-only for jobs (it is a read root, never a write root, NIST AC-6); only folders
// listed by a lock entry that matches the embedded pins are used (CWE-426); the record's toolchains are a routing
// hint, never a permission (docs/features/peer-capabilities.md).
// Dependencies: Go standard library; internal/packs.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/packs"
)

// packListRe is the only form --packs accepts: comma-separated pack names (CWE-20).
var packListRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}(,[a-z][a-z0-9-]{0,31}){0,15}$`)

// packsDir returns P2P_SANDBOX_PACKS_DIR ("" when unset) after checking it is absolute and clean.
func packsDir() (string, error) {
	d := os.Getenv("P2P_SANDBOX_PACKS_DIR")
	if d == "" {
		return "", nil
	}
	// SECURITY: the list separator (':' or ';') would split the read-root or PATH list (CWE-88).
	if !filepath.IsAbs(d) || filepath.Clean(d) != d || strings.ContainsAny(d, string(os.PathListSeparator)+"\x00") {
		return "", cfgError{"P2P_SANDBOX_PACKS_DIR must be an absolute, clean folder path without the PATH separator"}
	}
	return d, nil
}

// loadPacks returns the packs folder and the packs installed in it for this computer, or "" and nil when
// P2P_SANDBOX_PACKS_DIR is unset.
func loadPacks() (string, []packs.Installed, error) {
	d, err := packsDir()
	if err != nil || d == "" {
		return "", nil, err
	}
	in, err := packs.Load(d, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", nil, cfgError{"P2P_SANDBOX_PACKS_DIR: " + err.Error()}
	}
	return d, in, nil
}

// packPath puts the packs' bin folders in front of base (separated by the OS list separator). Packs come
// first so a job gets the pinned toolchain, not a same-named program elsewhere on PATH.
func packPath(in []packs.Installed, base string) string {
	var bins []string
	for _, i := range in {
		bins = append(bins, i.Bins...)
	}
	if len(bins) == 0 {
		return base
	}
	return strings.Join(bins, string(os.PathListSeparator)) + string(os.PathListSeparator) + base
}

// withToolchains adds the packs' toolchain entries to a capability record (nil record stays nil).
func withToolchains(rec map[string]any, in []packs.Installed) map[string]any {
	if rec == nil || len(in) == 0 {
		return rec
	}
	rec["toolchains"] = packs.Toolchains(in)
	return rec
}

// installPacks is `p2psandbox --install-packs [--packs a,b]`: download, verify and unpack the pinned packs for
// this computer into P2P_SANDBOX_PACKS_DIR, then print what is installed. Exit 0 ok, 1 install failed, 2 bad
// settings.
//
// SECURITY: runs as the same non-elevated account as the runner; downloads are HTTPS to allow-listed hosts and
// checked against pinned SHA-256 digests before anything is unpacked (NIST SI-7, CWE-494).
func installPacks(list string) int {
	d, err := packsDir()
	if err == nil && d == "" {
		err = cfgError{"set P2P_SANDBOX_PACKS_DIR to the folder packs go in"}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "p2psandbox:", err)
		return 2
	}
	var names []string
	if list != "" {
		if !packListRe.MatchString(list) {
			fmt.Fprintln(os.Stderr, "p2psandbox: --packs must be pack names separated by ','")
			return 2
		}
		names = strings.Split(list, ",")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	in, err := packs.Install(ctx, d, runtime.GOOS, runtime.GOARCH, names, packs.HTTPFetcher(20*time.Minute))
	if err != nil {
		fmt.Fprintln(os.Stderr, "p2psandbox: install packs:", err)
		return 1
	}
	for _, i := range in {
		fmt.Printf("%s %s %s\n", i.Pack.Name, i.Pack.Version, i.Root)
	}
	return 0
}
