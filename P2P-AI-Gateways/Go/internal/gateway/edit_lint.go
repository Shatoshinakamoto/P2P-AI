// edit_lint.go -- the lint gate of the "edit" toolkit: after replace_in_file or apply_patch wrote a file, the
// read-only checker for that file type (`diagnostics`, quality_tools.go) runs on it and its findings come back in the
// edit's own result (plan docs/features/tool-capability-plan.md, section 6, item 2; after SWE-agent's lint-checked
// edit, arXiv 2405.15793).
//
// Purpose: a small model that breaks a Python file with an edit learns it, without the gate, several steps later
// from a long test log. With the gate the edit's answer says "calc.py line 12: expected ':'", and the next call
// fixes it. Go and JSON edits that break the syntax are already refused before the write (syntaxBroken); the gate
// adds what needs a real checker (Python, JavaScript, shell, C and C++, go vet).
//
// How it works: for each written file with a known type, one `diagnostics {checker, path}` call runs in the sandbox
// runner next to the node, on a snapshot of the copy (so it sees the file as written), and the findings for that
// file are kept: errors first, at most editLintMaxFindings. The gate reports; it does not undo the edit: the file
// may have had the finding before, and an edit in two steps must stay possible.
//
// Inputs / trust boundary: the paths were checked by the edit; the findings are project text (untrusted, bounded by
// parseDiagnostics and marked untrusted with the rest of the result, OWASP LLM01).
//
// SECURITY controls:
//   - The gate only does what the caller could do with a direct `diagnostics` call: it runs when the operator's
//     GATEWAY_EXEC allows the caller's key (execAllowed) and the quality toolkit is offered; the edit itself needed
//     the editor role (NIST AC-3, AC-6). `diagnostics` is a fixed, read-only program that runs no project code.
//   - Switch: GATEWAY_EDIT_LINT=false turns the gate off (NIST CM-7).
//   - Bounded: at most editLintMaxFiles checker runs per edit, each with a deadline (CWE-400).
//   - Fail open for the gate only: when the checker cannot run (no sandbox runner, busy, missing program) the edit's
//     answer simply has no `diagnostics` field. The edit was already written and checked by its own rules; no
//     permission depends on the gate.
//
// Dependencies: standard library only.
package gateway

import (
	"path"
	"strings"
	"time"
)

const (
	editLintMaxFiles    = 3                // checker runs per edit
	editLintMaxFindings = 10               // findings shown per edit
	editLintTimeout     = 60 * time.Second // per checker run
)

// editLintCheckers maps a file extension to the `diagnostics` checker for it. JSON is not here: a JSON edit that
// breaks the file is refused before the write.
var editLintCheckers = map[string]string{".py": "python", ".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".sh": "shell", ".c": "c", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".go": "go"}

// editLint checks the files an edit just wrote and returns the `diagnostics` field of the edit's result, or nil when
// the gate is off, not allowed for this key, or no file has a checker that could run.
//
// Parameters: c is the edit's call (key, project, trust level, deadline); via names the edit for the log; paths are
// the written files (workspace paths, already checked).
// Returns: {"checked": [paths], "errors": n, "warnings": n, "findings": [{file, line, column, severity, message}],
// "note"?: text, "not_checked"?: n}.
//
// SECURITY: see the file header (same policy as a direct diagnostics call; bounded; findings are untrusted data).
func (g *Gateway) editLint(c *toolCall, via string, paths []string) Map {
	t, known := workspaceTools["diagnostics"]
	if !g.Cfg.EditLint || !known || toolRunners[t.Kind] == nil || !g.toolOffered(t) || !g.execAllowed(c.key) {
		return nil
	}
	var checked []string
	var errs, warns []Map
	errors, warnings, skipped := 0, 0, 0
	for _, p := range paths {
		checker := editLintCheckers[strings.ToLower(path.Ext(p))]
		if checker == "" {
			continue
		}
		if len(checked) >= editLintMaxFiles {
			skipped++
			continue
		}
		call := *c
		call.tool, call.args, call.timeout = t, Map{"checker": checker, "path": p}, min(c.timeout, editLintTimeout)
		res, e := g.execWorkspaceTool(&call, via+" lint")
		if e != nil {
			return nil // no sandbox runner, busy, or stopped: the gate is skipped, not the edit
		}
		st, _ := res["structured"].(Map)
		d, _ := st["diagnostics"].(Map)
		if d == nil || d["checker_missing"] != nil {
			continue // the script did not finish, or the image has no such checker
		}
		checked = append(checked, p)
		for _, f := range diagFindings(d["findings"]) {
			// Only findings of the edited file: go vet looks at the whole package.
			if file, _ := f["file"].(string); path.Clean(file) != p {
				continue
			}
			if f["severity"] == "error" {
				errors++
				errs = append(errs, f)
			} else {
				warnings++
				warns = append(warns, f)
			}
		}
	}
	if len(checked) == 0 {
		return nil
	}
	findings := append(errs, warns...) // errors first
	if len(findings) > editLintMaxFindings {
		findings = findings[:editLintMaxFindings]
	}
	if findings == nil {
		findings = []Map{}
	}
	out := Map{"checked": checked, "errors": errors, "warnings": warnings, "findings": findings}
	if skipped > 0 {
		out["not_checked"] = skipped
	}
	if errors > 0 {
		out["note"] = "The change was written, but the checker reports errors in the file as it is now. Fix them before you go on."
	}
	return out
}

// diagFindings returns the findings of a diagnostics answer, whether it was built in process ([]Map, the sandbox
// runner's own result) or decoded from JSON ([]any).
func diagFindings(v any) []Map {
	if list, isMaps := v.([]Map); isMaps {
		return list
	}
	return toMaps(v)
}
