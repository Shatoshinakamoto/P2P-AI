package gateway

// desktop_commander_tools.go -- toolkit dc-upstream 0.1.0: four read-only tools that call the real, upstream
// Desktop Commander MCP server (@wonderwhy-er/desktop-commander 0.3.1) inside the sandbox runner. Opt-in: only a
// runner built from deploy/Dockerfile.sandbox.desktop-commander-debian12 has the server, and its probe lists the
// javascript tool "desktop-commander"; on every other runner these tools answer 409 tool_unavailable.
// Decision of 2026-11-14 ("ours now, upstream opt-in later"): the desktop-commander bundle (tool_bundles.go) stays
// the default way to give a model Desktop Commander's tools; docs/features/desktop-commander-upstream.md.
//
//	dc_read_file      {path, offset?, length?, sheet?}   a file as text, including PDF, Word and Excel files
//	dc_list_directory {path?, depth?}                    files and folders, up to five levels deep
//	dc_get_file_info  {path}                             size, times, line count, Excel sheets
//	dc_search         {pattern, path?, search_type?, file_pattern?, ignore_case?, literal?, max_results?}
//
// Inputs: arguments written by a caller or a model (untrusted). Output: one sandboxStep running the image's fixed
// client, `desktop-commander <tool> <json>` (deploy/desktop-commander/desktop-commander-call.py), on a snapshot of
// the project copy with no network. The answer is the upstream server's text: untrusted, self-reported data.
//
// SECURITY controls:
//   - Least functionality (NIST CM-7): only these four read-only upstream tools can be reached; the server's write,
//     process, settings, telemetry and feedback tools are not offered here and the client refuses them too.
//   - Fixed program (ExecFixed, read class, no approval; the exec policy and the editor role still apply): the
//     caller chooses only typed, bounded values; the gateway builds the JSON itself, so no caller text becomes a
//     flag or a key (CWE-78, CWE-88, CWE-20). read_file's URL mode is never set, so the server fetches nothing.
//   - No path escape (CWE-22, CWE-59): paths are clean workspace paths here; the client resolves them again inside
//     the snapshot, follows symbolic links and refuses any that leave it; the server's own allowedDirectories is the
//     snapshot as well.
//   - Supply chain (CWE-494, OWASP LLM03): the server and its 630 packages come from a lockfile with integrity
//     hashes, install scripts off; the client refuses a server whose tool list (names and schemas) is not the
//     reviewed one. Accepted risk: zod 3 (GHSA-mrhx-c7xc-m3w5), mitigated by the bounds below (docs/SECURITY-LOG.md).
//   - Resource bounds (CWE-400, CWE-770): string and number arguments have maximums (patterns 256 bytes, at most
//     5000 lines, 200 results, depth 5); the run and per-key slots, the runner's limits and the client's 50 s
//     deadline and 1 MiB output cap apply.
//   - Opt-in, deny by default: a runner that does not report the tool gets no job (sandboxPeerLocked).
//
// Dependencies: standard library only.

import (
	"encoding/json"
	"strings"
)

const (
	dcToolkit        = "dc-upstream"
	dcToolkitVersion = "0.1.0"
	dcRunnerTool     = "desktop-commander" // the javascript tool the runner's probe lists (deploy/probe-platform.sh)
	dcProgram        = "desktop-commander" // /usr/local/bin/desktop-commander in the opt-in image
	dcMaxPattern     = 256
	dcMaxSheet       = 128
)

func init() {
	toolkitVersions[dcToolkit] = dcToolkitVersion
	path := func(desc string) Map { return Map{"type": "string", "maxLength": 4096, "description": desc} }
	schema := func(props Map, required ...string) Map {
		m := Map{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	rootOK := map[string]bool{"path": true}
	specs := []sandboxToolSpec{
		{tool: workspaceTool{Name: "dc_read_file", PathArgs: []string{"path"},
			Desc: "Read a file of the workspace as text with the upstream Desktop Commander server (read only). " +
				"Also reads PDF, Word (.docx) and Excel (.xlsx) files. Lines from offset (negative: from the end), at most length lines.",
			Params: schema(Map{
				"path":   path("The file, relative to the workspace root."),
				"offset": Map{"type": "integer", "minimum": -100000, "maximum": 10000000, "description": "First line, 0-based; negative counts from the end (default 0)."},
				"length": Map{"type": "integer", "minimum": 1, "maximum": 5000, "description": "Most lines to read (default 1000)."},
				"sheet":  Map{"type": "string", "maxLength": dcMaxSheet, "description": "Excel files only: the sheet name."}}, "path")},
			args: map[string]bool{"path": true, "offset": true, "length": true, "sheet": true}, build: buildDCReadFile},
		{tool: workspaceTool{Name: "dc_list_directory", PathArgs: []string{"path"}, RootOK: rootOK,
			Desc: "List the files and folders of a workspace folder with the upstream Desktop Commander server (read only), " +
				"marked [FILE] and [DIR], up to depth levels deep.",
			Params: schema(Map{
				"path":  path("The folder, relative to the workspace root; empty for the root."),
				"depth": Map{"type": "integer", "minimum": 1, "maximum": 5, "description": "Levels to list (default 2)."}})},
			args: map[string]bool{"path": true, "depth": true}, build: buildDCListDirectory},
		{tool: workspaceTool{Name: "dc_get_file_info", PathArgs: []string{"path"}, RootOK: rootOK,
			Desc: "Show a file's or folder's size, times, permissions and, for text files, the line count, with the upstream " +
				"Desktop Commander server (read only). Excel files also list their sheets.",
			Params: schema(Map{"path": path("The file or folder, relative to the workspace root.")}, "path")},
			args: map[string]bool{"path": true}, build: buildDCGetFileInfo},
		{tool: workspaceTool{Name: "dc_search", PathArgs: []string{"path"}, RootOK: rootOK,
			Desc: "Search the workspace with the upstream Desktop Commander server (read only, ripgrep): file contents " +
				"(search_type content, the default) or file names (search_type files, glob patterns such as *.py).",
			Params: schema(Map{
				"pattern":      Map{"type": "string", "minLength": 1, "maxLength": dcMaxPattern, "description": "Text or regular expression to find; with search_type files a file name pattern."},
				"path":         path("Only this folder, relative to the workspace root (default the root)."),
				"search_type":  Map{"type": "string", "enum": []string{"content", "files"}, "description": "content (default) or files."},
				"file_pattern": Map{"type": "string", "maxLength": dcMaxPattern, "description": "Only files matching this glob, for example *.go."},
				"ignore_case":  Map{"type": "boolean", "description": "Ignore upper and lower case (default true)."},
				"literal":      Map{"type": "boolean", "description": "Take pattern as plain text, not a regular expression (default false)."},
				"max_results":  Map{"type": "integer", "minimum": 1, "maximum": 200, "description": "Most results (default 50)."}}, "pattern")},
			args: map[string]bool{"pattern": true, "path": true, "search_type": true, "file_pattern": true,
				"ignore_case": true, "literal": true, "max_results": true}, build: buildDCSearch},
	}
	for _, s := range specs {
		s.tool.Toolkit, s.tool.Kind, s.tool.Exec, s.tool.ExecFixed = dcToolkit, toolKindSandbox, true, true
		s.needTool = dcRunnerTool
		sandboxTools[s.tool.Name] = s
		workspaceTools[s.tool.Name] = s.tool
	}
}

// dcPath returns the "path" argument as a clean workspace path ("" for the root when rootOK).
//
// SECURITY: parseToolRequest checked it as a workspace path; the runner's narrower rule is applied again here,
// and the client checks it a third time inside the snapshot (CWE-22).
func dcPath(args Map, rootOK bool) (string, *apiErr) {
	v, given := args["path"]
	if !given {
		if rootOK {
			return "", nil
		}
		return "", badToolArg("path is required")
	}
	p, isStr := v.(string)
	clean, okPath := cleanRunPath(p)
	if !isStr || !okPath || clean != p || (clean == "" && !rootOK) {
		return "", badToolArg("invalid path in argument path")
	}
	return clean, nil
}

// dcText returns an optional string argument of 1..max bytes without NUL ("" when absent).
func dcText(args Map, key string, max int, required bool) (string, *apiErr) {
	v, given := args[key]
	if !given && !required {
		return "", nil
	}
	s, isStr := v.(string)
	if !isStr || s == "" || len(s) > max || strings.IndexByte(s, 0) >= 0 {
		return "", badToolArg(key + " must be a string of 1 to " + itoa(max) + " bytes")
	}
	return s, nil
}

// dcStep builds the fixed step: desktop-commander <tool> <json of the checked values>, run at the workspace root.
//
// SECURITY: the JSON is marshalled from values this file checked, never copied from the request (CWE-20); it is one
// argv entry for execve, never a shell string (CWE-78).
func dcStep(tool string, vals Map) (sandboxStep, *apiErr) {
	raw, err := json.Marshal(vals)
	if err != nil || len(raw) > runMaxArgBytes {
		return sandboxStep{}, badToolArg("the arguments are too long")
	}
	return sandboxStep{argv: []string{dcProgram, tool, string(raw)}, cwd: "", env: Map{}}, nil
}

// buildDCReadFile: dc_read_file {path, offset?, length?, sheet?}.
func buildDCReadFile(args Map) (sandboxStep, *apiErr) {
	p, e := dcPath(args, false)
	if e != nil {
		return sandboxStep{}, e
	}
	off, okOff := wholeIn(args, "offset", -100000, 10000000, 0)
	n, okLen := wholeIn(args, "length", 1, 5000, 1000)
	if !okOff || !okLen {
		return sandboxStep{}, badToolArg("offset must be from -100000 to 10000000 and length from 1 to 5000")
	}
	vals := Map{"path": p, "offset": off, "length": n}
	sheet, e := dcText(args, "sheet", dcMaxSheet, false)
	if e != nil {
		return sandboxStep{}, e
	}
	if sheet != "" {
		vals["sheet"] = sheet
	}
	return dcStep("read_file", vals)
}

// buildDCListDirectory: dc_list_directory {path?, depth?}.
func buildDCListDirectory(args Map) (sandboxStep, *apiErr) {
	p, e := dcPath(args, true)
	if e != nil {
		return sandboxStep{}, e
	}
	d, okDepth := wholeIn(args, "depth", 1, 5, 2)
	if !okDepth {
		return sandboxStep{}, badToolArg("depth must be a whole number from 1 to 5")
	}
	return dcStep("list_directory", Map{"path": p, "depth": d})
}

// buildDCGetFileInfo: dc_get_file_info {path}.
func buildDCGetFileInfo(args Map) (sandboxStep, *apiErr) {
	if _, given := args["path"]; !given {
		return sandboxStep{}, badToolArg("path is required")
	}
	p, e := dcPath(args, true)
	if e != nil {
		return sandboxStep{}, e
	}
	return dcStep("get_file_info", Map{"path": p})
}

// buildDCSearch: dc_search {pattern, path?, search_type?, file_pattern?, ignore_case?, literal?, max_results?}.
//
// SECURITY: the pattern is a regular expression for ripgrep, whose engine has no backtracking, so a hostile pattern
// cannot cause catastrophic backtracking (CWE-1333); the client also passes the server's own 20 s search limit.
func buildDCSearch(args Map) (sandboxStep, *apiErr) {
	p, e := dcPath(args, true)
	if e != nil {
		return sandboxStep{}, e
	}
	pat, e := dcText(args, "pattern", dcMaxPattern, true)
	if e != nil {
		return sandboxStep{}, e
	}
	vals := Map{"path": p, "pattern": pat}
	if v, given := args["search_type"]; given {
		s, _ := v.(string)
		if s != "content" && s != "files" {
			return sandboxStep{}, badToolArg("search_type must be content or files")
		}
		vals["search_type"] = s
	}
	fp, e := dcText(args, "file_pattern", dcMaxPattern, false)
	if e != nil {
		return sandboxStep{}, e
	}
	if fp != "" {
		vals["file_pattern"] = fp
	}
	for _, k := range []string{"ignore_case", "literal"} {
		if _, given := args[k]; given {
			b, e := optBool(args, k)
			if e != nil {
				return sandboxStep{}, e
			}
			vals[k] = b
		}
	}
	m, okMax := wholeIn(args, "max_results", 1, 200, 50)
	if !okMax {
		return sandboxStep{}, badToolArg("max_results must be a whole number from 1 to 200")
	}
	vals["max_results"] = m
	return dcStep("search", vals)
}

// runnerHasTool reports whether the runner's capability record lists tool under any toolchain. The record is the
// runner's own claim (probe.go checks family and architecture only): a runner without the tool that claims it gets
// a job that fails with exit 127, nothing more.
func runnerHasTool(p *attachedPeer, tool string) bool {
	if p == nil || p.sandbox == nil || p.sandbox.Platform == nil {
		return false
	}
	for _, tc := range p.sandbox.Platform.Toolchains {
		for _, t := range tc.Tools {
			if t == tool {
				return true
			}
		}
	}
	return false
}
