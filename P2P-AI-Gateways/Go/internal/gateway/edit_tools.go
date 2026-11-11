// edit_tools.go -- the "edit" gateway toolkit: replace_in_file, a search-and-replace edit for agent runs.
//
// Purpose: small models fail at rewriting a whole file with write_file (they drop lines or truncate), but they manage a
// small "replace this text with that text" edit. replace_in_file reads the file from the node copy (read_file), replaces
// one exact occurrence of old_text (or every one, when all is true), and writes the result back with write_file pinned to
// the SHA-256 of what it read, so a file that changed in between is never overwritten (CWE-367).
//
// Inputs / trust boundary: the arguments come from a model (untrusted). The path goes through the same path checks as the
// node tools (PathArgs, node-side checkRel); old_text and new_text are bounded strings. The tool is a write tool: the tool
// route, MCP and agent runs require the editor role and, in runs, an approval of this exact call (OWASP LLM06), which shows
// old_text and new_text to the reviewer. The inner read_file and write_file run as the same key, trust level and deadline.
// Security controls: deny by default (registered only through registerGatewayToolkit, write toolkit allow-list), bounded
// sizes (CWE-400), precondition hash (CWE-367), no shell (CWE-78). Standards: ASVS V5, NIST AC-3/AC-6, SI-10.
// Syntax guard (after SWE-agent's lint-checked edit): for Go and JSON files the edited text is parsed in process (go/parser,
// encoding/json; parse only, nothing is executed, CWE-94) and an edit that breaks a file which parsed before is refused with
// the parser's message, so a small model fixes its edit in the same run instead of a whole cycle later. A successful edit
// answers with the numbered lines around the change, so the model sees the result without another read_file.
// Dependencies: standard library only.
package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/parser"
	"go/token"
	"strings"
	"unicode/utf8"
)

const (
	editToolkitVersion = "0.3.1"
	editMaxFileBytes   = 256 << 10 // the node's read_file limit: larger files are refused, not cut
	editMaxTextBytes   = 64 << 10  // old_text / new_text
)

func init() {
	text := func(d string) Map { return Map{"type": "string", "maxLength": editMaxTextBytes, "description": d} }
	tools := []workspaceTool{{Name: "replace_in_file", Write: true, PathArgs: []string{"path"},
		Desc: "Edit a text file by replacing exact text: old_text must appear exactly once (copy it from read_file, with its spaces and line breaks) " +
			"unless all is true. Prefer this over write_file for small changes. Needs the user's approval.",
		Params: Map{"type": "object", "additionalProperties": false, "required": []string{"path", "old_text", "new_text"}, "properties": Map{
			"path":     Map{"type": "string", "maxLength": 1024, "description": "File, relative to the workspace root."},
			"old_text": text("Exact text to replace (at least 1 character)."),
			"new_text": text("Replacement text (may be empty to delete)."),
			"all":      Map{"type": "boolean", "description": "Replace every occurrence (default false: exactly one must exist)."}}}},
		// apply_patch (patch_tools.go): several files in one call, whole or not at all.
		{Name: "apply_patch", Write: true,
			Desc: "Change one or several text files with a unified diff (the format of `git diff`): each file starts with `--- a/path` and `+++ b/path`, " +
				"then `@@` hunks whose lines start with a space (unchanged), - (removed) or + (added). Copy the unchanged and removed lines exactly from read_file; " +
				"the line numbers may be approximate. All hunks are checked first and nothing is written unless every one fits. " +
				"Set dry_run to true to only check the patch (no approval needed). Applying needs the user's approval.",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"patch"}, "properties": Map{
				"patch":   Map{"type": "string", "minLength": 1, "maxLength": editMaxTextBytes, "description": "The unified diff, at most 64 KB, 10 files and 100 hunks."},
				"dry_run": Map{"type": "boolean", "description": "Only check that the patch fits and report what it would change; write nothing (default false)."}}}}}
	gatewayWriteToolkits["edit"] = true
	gatewayToolNeeds["replace_in_file"] = []string{"read_file", "write_file"}
	gatewayToolNeeds["apply_patch"] = []string{"read_file", "write_file", "delete_path"}
	registerGatewayToolkit("edit", editToolkitVersion, tools,
		map[string]gatewayToolHandler{"replace_in_file": editReplace, "apply_patch": editApplyPatch})
	// Offered wherever the node file tools are: it only combines read_file and write_file.
	toolkitGates["edit"] = func(g *Gateway) bool { return g.toolOffered(workspaceTools["write_file"]) }
}

// editErr is a tool-level error answer for the model (is_error true), with a fixed code and a short hint.
func editErr(code, msg string) (Map, bool, *apiErr) {
	return Map{"error": Map{"code": code, "message": msg}}, true, nil
}

// editSub returns a function that runs a node tool (read_file, write_file, delete_path) for the gateway tool via, as
// the same key, trust level and deadline as call c. A tool that ran but failed comes back as its structured answer
// together with the error code "tool_error"; every other error is the gateway's or the node's refusal.
func editSub(g *Gateway, c *toolCall, via string) func(name string, args Map) (Map, *apiErr) {
	return func(name string, args Map) (Map, *apiErr) {
		call := *c
		call.tool, call.args = workspaceTools[name], args
		res, e := g.execWorkspaceTool(&call, via)
		if e != nil {
			return nil, e
		}
		st, _ := res["structured"].(Map)
		if res["is_error"] == true {
			return st, newErr(422, "the node refused "+name, "tool_error")
		}
		return st, nil
	}
}

// editReplace runs replace_in_file. See the file header for the contract and controls.
func editReplace(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	path, _ := c.args["path"].(string)
	oldText, _ := c.args["old_text"].(string)
	newText, _ := c.args["new_text"].(string)
	all, _ := c.args["all"].(bool)
	// SECURITY: allow-list the argument shapes again here (the schema check ran already; defence in depth, CWE-20).
	if path == "" || oldText == "" || len(oldText) > editMaxTextBytes || len(newText) > editMaxTextBytes ||
		!utf8.ValidString(oldText) || !utf8.ValidString(newText) {
		return editErr("invalid_argument", "path and old_text are required; old_text and new_text are UTF-8 text of at most 64 KB")
	}
	sub := editSub(g, c, "replace_in_file")
	got, e := sub("read_file", Map{"path": path, "length": editMaxFileBytes})
	if e != nil {
		if e.code == "tool_error" {
			return editErr("read_failed", "could not read the file (it may not exist or not be UTF-8 text); check the path with list_files")
		}
		return nil, false, e
	}
	content, _ := got["text"].(string)
	if eof, _ := got["eof"].(bool); !eof {
		return editErr("file_too_large", "the file is larger than 256 KB; replace_in_file cannot edit it")
	}
	n := strings.Count(content, oldText)
	switch {
	case n == 0:
		// Help a small model recover: say how big the file is, never echo more of it than it asked for.
		return editErr("old_text_not_found", "old_text does not appear in the file ("+itoa(strings.Count(content, "\n")+1)+
			" lines); read the file again and copy the text exactly, including spaces and line breaks")
	case n > 1 && !all:
		return editErr("old_text_ambiguous", "old_text appears "+itoa(n)+" times; add surrounding lines to make it unique, or set all to true")
	}
	updated := strings.Replace(content, oldText, newText, map[bool]int{true: -1, false: 1}[all])
	if len(updated) > editMaxFileBytes {
		return editErr("file_too_large", "the edited file would be larger than 256 KB")
	}
	if msg := syntaxBroken(path, content, updated); msg != "" {
		return editErr("edit_breaks_syntax", "the edit was NOT written because it breaks the file's syntax: "+msg+
			"; fix old_text/new_text and try again")
	}
	sum := sha256.Sum256([]byte(content))
	// SECURITY: pinned to what was read: a file that changed meanwhile is not overwritten (CWE-367).
	wrote, e := sub("write_file", Map{"path": path, "text": updated, "expected_sha256": hex.EncodeToString(sum[:])})
	if e != nil {
		if e.code == "tool_error" {
			return editErr("write_failed", "the file changed while editing or could not be written; read it again and retry")
		}
		return nil, false, e
	}
	res := Map{"path": path, "replaced": map[bool]int{true: n, false: 1}[all], "bytes": wrote["bytes"], "sha256": wrote["sha256"],
		"context": editContext(updated, strings.Index(content, oldText), newText)}
	// Lint gate: what the checker for this file type says about the file as it is now (edit_lint.go).
	if d := g.editLint(c, "replace_in_file", []string{path}); d != nil {
		res["diagnostics"] = d
	}
	return res, false, nil
}

// syntaxBroken parses before and after for the file types the gateway can check without running anything (Go, JSON) and
// returns the parser message when the edit broke a file that parsed before; "" otherwise (unknown type, or already broken).
func syntaxBroken(path, before, after string) string {
	switch {
	case strings.HasSuffix(path, ".go"):
		check := func(src string) error {
			_, err := parser.ParseFile(token.NewFileSet(), "edit.go", src, parser.SkipObjectResolution)
			return err
		}
		if check(before) == nil {
			if err := check(after); err != nil {
				return cleanText(err.Error(), 300)
			}
		}
	case strings.HasSuffix(path, ".json"):
		if json.Valid([]byte(before)) && !json.Valid([]byte(after)) {
			return "the file is no longer valid JSON"
		}
	case strings.HasSuffix(path, ".py"), strings.HasSuffix(path, ".pyi"):
		// Python has no parser here; pyQuickCheck knows four line rules and never reports a valid file
		// (py_quick.go). A file that already failed them is not judged, as for Go and JSON.
		if _, was := pyQuickCheck(before); was == "" {
			if line, msg := pyQuickCheck(after); msg != "" {
				out := "line " + itoa(line) + ": " + msg
				if msg == pyMsgBackslash {
					out += " (inside the JSON of a tool call a line break is written \\n, with ONE backslash)"
				}
				return out
			}
		}
	}
	return ""
}

// editContext returns up to 3 lines before and after the first replaced region, numbered like a viewer ("12| text"),
// at most 2 KB, so the model sees what the file looks like now.
func editContext(updated string, at int, newText string) string {
	if at < 0 || at > len(updated) {
		return ""
	}
	first := strings.Count(updated[:at], "\n") // 0-based line of the change
	lines := strings.Split(updated, "\n")
	from, to := max(first-3, 0), min(first+strings.Count(newText, "\n")+4, len(lines))
	var b strings.Builder
	for i := from; i < to; i++ {
		b.WriteString(itoa(i+1) + "| " + lines[i] + "\n")
	}
	out, _ := capUTF8(b.String(), 2048)
	return out
}
