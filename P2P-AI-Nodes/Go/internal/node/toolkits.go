package node

// toolkits.go - the built-in MCP toolkits the Go node can run (MASTER-TODO section 4, slice
// F1; design record decision D10; guide docs/features/node-workspace-tools.md).
//
// A toolkit is a fixed MCP server shipped inside this binary: its files are embedded with
// go:embed, written to a private folder when the tool host starts, and its tool manifest
// (the tools/list answer) must hash to the digest pinned here. There is no way to add a
// toolkit from configuration, download one, or install packages at run time.
//
// Inputs / trust boundaries: none at run time; the embedded files are part of the signed,
// reproducible release binary.
//
// SECURITY controls:
//   - Integrity: the toolkit's code comes from the node binary itself, so it cannot be
//     swapped on disk before start (files are written 0400 into a fresh 0700 folder), and
//     its manifest is compared with a pinned SHA-256 (NIST SI-7, SLSA, CWE-494).
//   - Fixed, versioned manifest (OWASP ASVS V1.14; no "plugin install").
//   - The Go-side table of path arguments and write tools lets the node check every path
//     and refuse changes in read-only mode before a call reaches the toolkit (defense in
//     depth, CWE-22).
//
// Dependencies: Go standard library only (embed).

import (
	"embed"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

//go:embed toolkits/fs-workspace/server.mjs toolkits/fs-workspace/tools.mjs toolkits/fs-workspace/paths.mjs
//go:embed toolkits/fs-workspace/extract.mjs toolkits/fs-workspace/zip.mjs toolkits/fs-workspace/glob.mjs toolkits/fs-workspace/pdf.mjs
//go:embed toolkits/fs-workspace/snapshots.mjs toolkits/fs-workspace/diff.mjs
var fsWorkspaceFiles embed.FS

// fsWorkspaceManifestSHA256 pins the fs-workspace 1.4.0 tool manifest (manifestDigest of
// its tools/list answer). TestFsWorkspaceManifestPinned fails when tools.mjs changes, so a
// manifest change always comes with a new toolkit version and a reviewed digest.
const fsWorkspaceManifestSHA256 = "e1c293fe5ab3a532af0e131788914604c79ff9927d1949d48e0cf25fa045a5a3"

// toolSpec is what the Go node knows about one tool before forwarding a call.
type toolSpec struct {
	// Write is true for tools that change the workspace (refused in read-only mode).
	Write bool
	// PathArgs names the arguments that hold workspace-relative paths.
	PathArgs []string
	// RootOK names the path arguments that may be "" (the workspace folder itself).
	RootOK map[string]bool
	// CopyOnly is true for tools that keep data outside the workspace folder (the snapshot
	// tools). They run only on a project copy made by workspace sync, whose removal
	// (drop, prune, a newer version) also removes that data (workspace_sync.go, dropSnapshots).
	CopyOnly bool
}

// toolkit is one built-in MCP server.
type toolkit struct {
	Name       string            // toolkit name in capabilities, e.g. "fs-workspace"
	Version    string            // toolkit version, also the server's serverInfo.version
	ServerName string            // serverInfo.name the server must report
	Entry      string            // entry file among Files
	Files      map[string][]byte // file name -> content, written to the toolkit folder
	Manifest   string            // pinned manifestDigest of tools/list
	Tools      map[string]toolSpec
}

// toolNames returns the toolkit's tool names in sorted order.
func (k *toolkit) toolNames() []string {
	names := make([]string, 0, len(k.Tools))
	for n := range k.Tools {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// extract writes the toolkit's files into a new private folder under base and returns it.
//
// SECURITY: a fresh folder from os.MkdirTemp (0700, random name), files created O_EXCL and
// 0400, so nothing else on the machine can pre-create or change them (CWE-377, CWE-732).
func (k *toolkit) extract(base string) (string, error) {
	dir, err := os.MkdirTemp(base, "p2p-toolkit-")
	if err != nil {
		return "", errors.New("cannot create the toolkit folder")
	}
	for name, data := range k.Files {
		if filepath.Base(name) != name {
			_ = os.RemoveAll(dir)
			return "", errors.New("invalid toolkit file name")
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
		if err != nil {
			_ = os.RemoveAll(dir)
			return "", errors.New("cannot write the toolkit files")
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			_ = os.RemoveAll(dir)
			return "", errors.New("cannot write the toolkit files")
		}
	}
	return dir, nil
}

// fsWorkspaceKit builds the fs-workspace toolkit from the embedded files.
func fsWorkspaceKit() *toolkit {
	files := map[string][]byte{}
	for _, name := range []string{"server.mjs", "tools.mjs", "paths.mjs", "extract.mjs", "zip.mjs", "glob.mjs", "pdf.mjs", "snapshots.mjs", "diff.mjs"} {
		b, err := fsWorkspaceFiles.ReadFile("toolkits/fs-workspace/" + name)
		if err != nil {
			panic("fs-workspace toolkit file missing from the binary: " + name) // build error
		}
		files[name] = b
	}
	root := map[string]bool{"path": true}
	return &toolkit{
		Name: "fs-workspace", Version: "1.4.0", ServerName: "p2p-fs-workspace", Entry: "server.mjs",
		Files: files, Manifest: fsWorkspaceManifestSHA256,
		Tools: map[string]toolSpec{
			"list_files":     {PathArgs: []string{"path"}, RootOK: root},
			"stat_file":      {PathArgs: []string{"path"}, RootOK: root},
			"read_file":      {PathArgs: []string{"path"}},
			"search_text":    {PathArgs: []string{"path"}, RootOK: root},
			"find_files":     {PathArgs: []string{"path"}, RootOK: root},
			"file_info":      {PathArgs: []string{"path"}},
			"extract_text":   {PathArgs: []string{"path"}},
			"write_file":     {Write: true, PathArgs: []string{"path"}},
			"make_directory": {Write: true, PathArgs: []string{"path"}},
			"move_path":      {Write: true, PathArgs: []string{"from", "to"}},
			"delete_path":    {Write: true, PathArgs: []string{"path"}},
			// 1.3.0: snapshots, kept beside the copy (toolkits/fs-workspace/snapshots.mjs). Saving
			// and dropping one do not change the workspace but write to this node's disk, so a
			// read-only node refuses them as well.
			"workspace_snapshot":      {Write: true, CopyOnly: true},
			"workspace_restore":       {Write: true, CopyOnly: true},
			"workspace_snapshots":     {CopyOnly: true},
			"workspace_snapshot_drop": {Write: true, CopyOnly: true},
			// 1.4.0: what changed since a snapshot (snapshots.mjs, diff.mjs); read only, but it reads the
			// snapshot store, so it runs only on a project copy like the other snapshot tools.
			"workspace_diff": {PathArgs: []string{"path"}, RootOK: root, CopyOnly: true},
		},
	}
}
