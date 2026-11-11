// patch_tools.go -- `apply_patch` of the "edit" gateway toolkit: a unified diff over several files, applied whole or
// not at all, with a dry run (docs/features/edit-toolkit.md; plan docs/features/tool-capability-plan.md, section 6,
// item 3; asked for by the Autopilot thread).
//
// Purpose: one change often touches several files (a function and its test, a caller and a callee). With
// replace_in_file that is several calls and several approvals, and a failure in the middle leaves the project half
// changed. apply_patch takes the whole change as one unified diff (the format `git diff` and `diff -u` print), checks
// every hunk against the files first, and writes only when all of them fit.
//
// How it works:
//  1. parsePatch reads the diff into files and hunks. It is strict about structure and tolerant about the numbers:
//     small models get the line numbers and counts of `@@ -a,b +c,d @@` wrong, so a hunk is placed by its content
//     (the lines marked with a space or `-` must appear in the file, in order, as one block); the numbers only choose
//     between several places where the block fits.
//  2. Every file is read from the node copy (read_file) and the hunks are applied in memory. A hunk that does not
//     fit, a Go or JSON file whose syntax the patch would break, a file that would grow past the limit: the call
//     answers with the file, the hunk and what the file has there, and nothing is written.
//  3. Unless dry_run is true, the files are written one after the other, each pinned to the SHA-256 that was read
//     (write_file expected_sha256, must_not_exist for a new file). If a write is refused, the files written before
//     it are put back, and the answer says whether that worked.
//
// Inputs / trust boundary: the patch comes from a model or a client (untrusted). The paths inside it are checked
// here with the same rule the tool route applies to path arguments (validToolPath), and again by the node
// (checkRel). The inner read_file, write_file and delete_path calls run as the same key, trust level and deadline.
//
// SECURITY controls:
//   - Write tool: editor role; in agent runs the run's owner approves the exact patch (OWASP LLM06, NIST AC-3,
//     AC-6). A dry run reads only: it needs no approval (patchDryRun, the same test in the handler and in the run).
//   - Paths: allow-list check of every path in the patch, no absolute path, no "..", no reserved prefix (CWE-22).
//   - Bounded (CWE-400, CWE-770): patch of at most 64 KB, 10 files, 100 hunks, files of at most 256 KB.
//   - Preconditions (CWE-367): every write is pinned to the content the hunks were checked against.
//   - No shell and no `patch` program: the diff is parsed and applied in process (CWE-78).
//   - Text shown back (a line of the file where a hunk does not fit) is cut to 120 bytes and is part of a result the
//     caller is allowed to read anyway (the caller has the editor role); it is marked untrusted like every result.
//
// Limits (documented): text files only, no renames, no mode changes, no binary patches. "Whole or not at all" is
// done by checking first and putting back on a failed write; the node has no transaction over several files, so a
// node that stops between two writes can leave some files written. The answer names them.
//
// Dependencies: Go standard library only.
package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	patchMaxFiles = 10  // files in one patch
	patchMaxHunks = 100 // hunks in one patch
	patchEchoMax  = 120 // bytes of a file or patch line shown in an error
)

// patchLine is one line of a hunk: kind ' ' (context), '-' (removed) or '+' (added). bare marks an empty line of the
// patch that was read as an empty context line (the model dropped the space).
type patchLine struct {
	kind byte
	text string
	bare bool
}

// patchHunk is one hunk. oldStart is the old line number of the header (0 when the header gave none); oldCount is -1
// when the header gave no count. noEOLNew / noEOLOld record a "\ No newline at end of file" marker after an added or
// a removed line.
type patchHunk struct {
	oldStart, oldCount int
	lines              []patchLine
	noEOLOld, noEOLNew bool
}

// patchFile is the change to one file: path "" on one side means /dev/null (the file is created or deleted).
type patchFile struct {
	oldPath, newPath string
	hunks            []patchHunk
}

// path is the workspace path the change is about.
func (f *patchFile) path() string {
	if f.newPath != "" {
		return f.newPath
	}
	return f.oldPath
}

// action is "create", "delete" or "modify".
func (f *patchFile) action() string {
	switch {
	case f.oldPath == "":
		return "create"
	case f.newPath == "":
		return "delete"
	}
	return "modify"
}

// patchHunkRe reads the old line number and count of a hunk header. A header whose numbers it cannot read (a bare
// "@@", "@@ ... @@") still starts a hunk: the hunk is then placed by its content alone.
var patchHunkRe = regexp.MustCompile(`^@@ -(\d{1,9})(?:,(\d{1,9}))? \+\d{1,9}(?:,\d{1,9})? @@`)

// patchHeaderPath reads the path of a `--- ` or `+++ ` line: the text up to a tab (diff adds a time there), without
// surrounding spaces. "/dev/null" is returned as "".
func patchHeaderPath(rest string) string {
	if i := strings.IndexByte(rest, '\t'); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimSpace(rest)
	if rest == "/dev/null" {
		return ""
	}
	return rest
}

// parsePatch reads a unified diff. It returns the files in the order of the patch, or a short message a model can
// act on.
//
// Accepted: `--- old` / `+++ new` file headers (with or without the `a/` and `b/` prefixes of git), `/dev/null` for a
// new or a deleted file, `@@ -a,b +c,d @@` hunk headers (a bare `@@` is accepted too, and so is a file section
// without any header), and the lines `diff --git`, `index`, `new file mode`, `deleted file mode` and Markdown code
// fences, which are skipped. An empty line inside a hunk counts as an empty context line (models drop the space).
//
// SECURITY: structure is checked strictly (unknown line kinds, renames, binary patches, repeated files and too many
// files or hunks are refused); every path must pass validToolPath (CWE-20, CWE-22, CWE-770).
func parsePatch(patch string) ([]patchFile, string) {
	lines := strings.Split(strings.ReplaceAll(patch, "\r\n", "\n"), "\n")
	var files []patchFile
	var cur *patchFile
	var hunk *patchHunk
	hunks := 0
	seen := map[string]bool{}
	closeHunk := func() {
		if hunk != nil && cur != nil {
			// Empty lines at the end of a hunk are the space between two files or the end of the text, not context.
			for n := len(hunk.lines); n > 0 && hunk.lines[n-1].bare; n = len(hunk.lines) {
				hunk.lines = hunk.lines[:n-1]
			}
			cur.hunks = append(cur.hunks, *hunk)
		}
		hunk = nil
	}
	closeFile := func() {
		closeHunk()
		if cur != nil {
			files = append(files, *cur)
		}
		cur = nil
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		// A file header is "--- x" directly followed by "+++ y" (a removed line "-- x" alone is not one).
		if strings.HasPrefix(line, "--- ") && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "+++ ") {
			closeFile()
			oldP, newP := patchHeaderPath(line[4:]), patchHeaderPath(lines[i+1][4:])
			i++
			// git writes a/ and b/ before the two names: dropped only when both sides carry them.
			oldA, newB := strings.HasPrefix(oldP, "a/"), strings.HasPrefix(newP, "b/")
			if (oldA || oldP == "") && (newB || newP == "") {
				oldP, newP = strings.TrimPrefix(oldP, "a/"), strings.TrimPrefix(newP, "b/")
			}
			switch {
			case oldP == "" && newP == "":
				return nil, "a file header names /dev/null on both sides"
			case oldP != "" && newP != "" && oldP != newP:
				return nil, "the patch renames " + patchEcho(oldP) + "; renames are not supported, use move_path and then patch the file"
			}
			f := patchFile{oldPath: oldP, newPath: newP}
			// SECURITY: the same path rule as for a path argument of a tool (CWE-22).
			if !validToolPath(f.path(), false) {
				return nil, "the path " + patchEcho(f.path()) + " is not a valid workspace path (relative to the workspace root, no leading / and no ..)"
			}
			if seen[f.path()] {
				return nil, "the file " + patchEcho(f.path()) + " appears twice; put all its hunks under one header"
			}
			seen[f.path()] = true
			if len(files) >= patchMaxFiles {
				return nil, "the patch changes more than " + itoa(patchMaxFiles) + " files; split it"
			}
			cur = &f
			continue
		}
		if cur == nil {
			if strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch") {
				return nil, "binary patches are not supported"
			}
			continue // text before the first file header (a commit message, "diff --git", a code fence)
		}
		if strings.HasPrefix(line, "@@") {
			m := patchHunkRe.FindStringSubmatch(line)
			closeHunk()
			if hunks++; hunks > patchMaxHunks {
				return nil, "the patch has more than " + itoa(patchMaxHunks) + " hunks; split it"
			}
			h := patchHunk{oldCount: -1}
			if m != nil {
				h.oldStart, _ = strconv.Atoi(m[1])
				if m[2] != "" {
					h.oldCount, _ = strconv.Atoi(m[2])
				} else {
					h.oldCount = 1 // "-5" means one line, as diff writes it
				}
			}
			hunk = &h
			continue
		}
		kind := byte(0)
		if line != "" {
			kind = line[0]
		}
		switch {
		case kind == ' ' || kind == '+' || kind == '-' || (line == "" && hunk != nil && i+1 < len(lines)):
			if hunk == nil {
				// A file section without "@@": the lines start a hunk that is placed by its content.
				if hunks++; hunks > patchMaxHunks {
					return nil, "the patch has more than " + itoa(patchMaxHunks) + " hunks; split it"
				}
				hunk = &patchHunk{oldCount: -1}
			}
			if line == "" {
				hunk.lines = append(hunk.lines, patchLine{kind: ' ', bare: true})
			} else {
				hunk.lines = append(hunk.lines, patchLine{kind: kind, text: line[1:]})
			}
		case kind == '\\':
			// "\ No newline at end of file" belongs to the line before it.
			if hunk != nil && len(hunk.lines) > 0 {
				switch hunk.lines[len(hunk.lines)-1].kind {
				case '+':
					hunk.noEOLNew = true
				case '-':
					hunk.noEOLOld = true
				default:
					hunk.noEOLOld, hunk.noEOLNew = true, true
				}
			}
		case line == "" || strings.HasPrefix(line, "```") || strings.HasPrefix(line, "diff ") || strings.HasPrefix(line, "index ") ||
			strings.HasPrefix(line, "new file mode") || strings.HasPrefix(line, "deleted file mode"):
			closeHunk() // between files or at the end: not part of a hunk
		case strings.HasPrefix(line, "Binary files ") || strings.HasPrefix(line, "GIT binary patch"):
			return nil, "binary patches are not supported"
		case strings.HasPrefix(line, "rename ") || strings.HasPrefix(line, "similarity index") || strings.HasPrefix(line, "old mode") || strings.HasPrefix(line, "new mode"):
			return nil, "renames and mode changes are not supported"
		default:
			return nil, "line " + itoa(i+1) + " of the patch is not a diff line: inside a hunk every line starts with a space (unchanged), - (removed) or + (added)"
		}
	}
	closeFile()
	if len(files) == 0 {
		return nil, "no file header found: a patch starts with the two lines `--- a/path` and `+++ b/path`, then `@@` hunks"
	}
	return files, ""
}

// patchEcho returns project or patch text for an error message: one line, at most patchEchoMax bytes, quoted.
func patchEcho(s string) string {
	s, _ = capUTF8(strings.Join(strings.Fields(s), " "), patchEchoMax)
	return strconv.Quote(s)
}

// patchLinesEqual compares a hunk line with a file line; loose ignores trailing spaces, tabs and a carriage return.
func patchLinesEqual(a, b string, loose bool) bool {
	if a == b {
		return true
	}
	return loose && strings.TrimRight(a, " \t\r") == strings.TrimRight(b, " \t\r")
}

// locateHunk returns the 0-based line of file lines where hunk h applies, at or after from, or a message.
//
// The block of context and removed lines must appear in the file. Exact text is tried first, then text that differs
// only in trailing white space. With several places, the one nearest to the header's line number is taken; without a
// number the hunk is refused as ambiguous, never guessed.
func locateHunk(lines []string, from int, h *patchHunk) (int, string) {
	var before []string
	for _, l := range h.lines {
		if l.kind != '+' {
			before = append(before, l.text)
		}
	}
	if len(before) == 0 {
		// Only added lines: the header says where ("-N,0": after line N; otherwise: at line N).
		switch {
		case h.oldStart == 0 && h.oldCount == -1 && len(lines) > 0:
			return 0, "it only adds lines, so it needs unchanged lines around them (lines starting with a space) or line numbers in its @@ header"
		case h.oldCount == 0 || h.oldStart == 0:
			return min(max(h.oldStart, from), len(lines)), ""
		}
		return min(max(h.oldStart-1, from), len(lines)), ""
	}
	for _, loose := range []bool{false, true} {
		var at []int
		for i := from; i+len(before) <= len(lines); i++ {
			fits := true
			for j, want := range before {
				if !patchLinesEqual(want, lines[i+j], loose) {
					fits = false
					break
				}
			}
			if fits {
				at = append(at, i)
			}
		}
		switch {
		case len(at) == 1:
			return at[0], ""
		case len(at) > 1 && h.oldStart > 0:
			best := at[0]
			for _, i := range at {
				if abs(i-(h.oldStart-1)) < abs(best-(h.oldStart-1)) {
					best = i
				}
			}
			return best, ""
		case len(at) > 1:
			return 0, "its lines fit in " + itoa(len(at)) + " places; add more unchanged lines around the change so that only one place fits"
		}
	}
	// Not found: say how far the best place fits, so the model can correct the one line that differs.
	bestAt, bestLen := -1, 0
	for i := from; i < len(lines); i++ {
		n := 0
		for n < len(before) && i+n < len(lines) && patchLinesEqual(before[n], lines[i+n], true) {
			n++
		}
		if n > bestLen {
			bestAt, bestLen = i, n
		}
	}
	msg := "it does not match the file. "
	if bestLen == 0 {
		msg += "Its first line " + patchEcho(before[0]) + " is not in the file"
		if from > 0 {
			msg += " after the hunk before it (hunks must be in the order of the file)"
		}
	} else {
		msg += "Its first " + itoa(bestLen) + " lines fit at line " + itoa(bestAt+1) + ", but then the hunk has " + patchEcho(before[bestLen])
		if bestAt+bestLen < len(lines) {
			msg += " where the file has " + patchEcho(lines[bestAt+bestLen])
		} else {
			msg += " where the file ends"
		}
	}
	return 0, msg + ". Copy the lines marked with a space or - exactly from read_file"
}

// abs is |n|.
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// applyPatchFile applies the hunks of f to content (the file's text, "" for a new file) and returns the new text
// and the numbers of added and removed lines, or a message naming the hunk at fault.
//
// Unchanged lines keep the file's own text (a context line that matched only loosely does not rewrite the file),
// CRLF files stay CRLF, and the file keeps its last-line ending unless the patch says otherwise.
func applyPatchFile(f *patchFile, content string) (string, int, int, string) {
	crlf := strings.Contains(content, "\r\n") && strings.Count(content, "\r\n") == strings.Count(content, "\n")
	if crlf {
		content = strings.ReplaceAll(content, "\r\n", "\n")
	}
	endsNL := content == "" || strings.HasSuffix(content, "\n")
	var lines []string
	if content != "" {
		lines = strings.Split(strings.TrimSuffix(content, "\n"), "\n")
	}
	out := make([]string, 0, len(lines)+16)
	cursor, added, removed := 0, 0, 0
	for hi := range f.hunks {
		h := &f.hunks[hi]
		at, msg := locateHunk(lines, cursor, h)
		if msg != "" {
			return "", 0, 0, "hunk " + itoa(hi+1) + " of " + f.path() + ": " + msg
		}
		out = append(out, lines[cursor:at]...)
		j := at
		for _, l := range h.lines {
			switch l.kind {
			case ' ':
				out = append(out, lines[j]) // the file's own text
				j++
			case '-':
				j++
				removed++
			case '+':
				out = append(out, l.text)
				added++
			}
		}
		cursor = j
		// The ending of the last line changes only when the hunk reaches the end of the file and says so.
		if cursor == len(lines) {
			switch {
			case h.noEOLNew:
				endsNL = false
			case h.noEOLOld:
				endsNL = true
			}
		}
	}
	out = append(out, lines[cursor:]...)
	text := strings.Join(out, "\n")
	if len(out) > 0 && endsNL {
		text += "\n"
	}
	if crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text, added, removed, ""
}

// patchDryRun reports whether an apply_patch call only checks the patch. SECURITY: the one test used by the handler
// (which then writes nothing) and by agent runs (which then ask for no approval): only the JSON value true counts.
func patchDryRun(t workspaceTool, args Map) bool {
	dry, isBool := args["dry_run"].(bool)
	return t.Name == "apply_patch" && isBool && dry
}

// patchPlan is one file of a checked patch: what was read and what would be written.
type patchPlan struct {
	file           *patchFile
	before, after  string
	added, removed int
}

// editApplyPatch runs apply_patch {patch, dry_run?}. See the file header for the contract and controls.
func editApplyPatch(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	patch, _ := c.args["patch"].(string)
	// SECURITY: the argument shape again (the schema check ran already; defence in depth, CWE-20).
	if strings.TrimSpace(patch) == "" || len(patch) > editMaxTextBytes || !utf8.ValidString(patch) || strings.IndexByte(patch, 0) >= 0 {
		return editErr("invalid_argument", "patch must be a unified diff as UTF-8 text of at most 64 KB")
	}
	files, msg := parsePatch(patch)
	if msg != "" {
		return editErr("invalid_patch", msg)
	}
	sub := editSub(g, c, "apply_patch")
	// Step 1: read every file and apply the hunks in memory. Nothing is written in this loop.
	plans := make([]patchPlan, 0, len(files))
	changed := false
	for i := range files {
		f := &files[i]
		p := patchPlan{file: f}
		got, e := sub("read_file", Map{"path": f.path(), "length": editMaxFileBytes})
		switch {
		case e != nil && e.code != "tool_error":
			return nil, false, e
		case e != nil && f.action() == "create" && nodeErrCode(got) == "not_found":
			// as expected: the file does not exist yet
		case e != nil:
			return editErr("read_failed", "could not read "+f.path()+" (it may not exist or not be UTF-8 text); check the path with list_files")
		case f.action() == "create":
			return editErr("file_exists", "the patch creates "+f.path()+" (its old side is /dev/null), but the file exists; write the patch against the existing file")
		default:
			p.before, _ = got["text"].(string)
			if eof, _ := got["eof"].(bool); !eof {
				return editErr("file_too_large", f.path()+" is larger than 256 KB; apply_patch cannot edit it")
			}
		}
		if f.action() == "create" {
			for _, h := range f.hunks {
				for _, l := range h.lines {
					if l.kind != '+' {
						return editErr("invalid_patch", "the patch creates "+f.path()+", so every line of it must start with +")
					}
				}
			}
		}
		var problem string
		if p.after, p.added, p.removed, problem = applyPatchFile(f, p.before); problem != "" {
			return editErr("hunk_failed", problem+". Nothing was written")
		}
		switch {
		case f.action() == "delete" && p.after != "":
			return editErr("invalid_patch", "the patch deletes "+f.path()+" (its new side is /dev/null) but does not remove every line; use delete_path to delete a file")
		case len(p.after) > editMaxFileBytes:
			return editErr("file_too_large", f.path()+" would be larger than 256 KB after the patch")
		}
		if broke := syntaxBroken(f.path(), p.before, p.after); broke != "" && f.action() == "modify" {
			return editErr("edit_breaks_syntax", "the patch was NOT applied because it breaks the syntax of "+f.path()+": "+broke+"; fix the patch and try again")
		}
		changed = changed || p.after != p.before || f.action() != "modify"
		plans = append(plans, p)
	}
	if !changed {
		return editErr("no_changes", "the patch changes nothing: every hunk leaves its file as it is")
	}
	report := func() []Map {
		out := make([]Map, 0, len(plans))
		for _, p := range plans {
			out = append(out, Map{"path": p.file.path(), "action": p.file.action(), "hunks": len(p.file.hunks), "added": p.added, "removed": p.removed})
		}
		return out
	}
	if patchDryRun(c.tool, c.args) {
		// SECURITY: a dry run stops here, before the first write.
		return Map{"dry_run": true, "would_apply": true, "files": report(),
			"note": "The patch fits. Nothing was written: call apply_patch again without dry_run to apply it."}, false, nil
	}
	// Step 2: write. Each write is pinned to what step 1 read (CWE-367); a refused write puts the earlier ones back.
	sha := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])
	}
	write := func(p *patchPlan) *apiErr {
		var e *apiErr
		switch p.file.action() {
		case "create":
			_, e = sub("write_file", Map{"path": p.file.path(), "text": p.after, "must_not_exist": true, "create_parents": true})
		case "delete":
			_, e = sub("delete_path", Map{"path": p.file.path()})
		default:
			_, e = sub("write_file", Map{"path": p.file.path(), "text": p.after, "expected_sha256": sha(p.before)})
		}
		return e
	}
	undo := func(p *patchPlan) *apiErr {
		var e *apiErr
		switch p.file.action() {
		case "create":
			_, e = sub("delete_path", Map{"path": p.file.path()})
		case "delete":
			_, e = sub("write_file", Map{"path": p.file.path(), "text": p.before, "must_not_exist": true})
		default:
			_, e = sub("write_file", Map{"path": p.file.path(), "text": p.before, "expected_sha256": sha(p.after)})
		}
		return e
	}
	for i := range plans {
		e := write(&plans[i])
		if e == nil {
			continue
		}
		var left []string
		for j := i - 1; j >= 0; j-- {
			if undo(&plans[j]) != nil {
				left = append(left, plans[j].file.path())
			}
		}
		if e.code != "tool_error" && len(left) == 0 {
			return nil, false, e // the gateway or node refused the call (busy, no node): nothing is changed
		}
		msg := plans[i].file.path() + " changed while patching or could not be written. "
		if len(left) == 0 {
			return editErr("write_failed", msg+"No file was changed; read the files again and retry")
		}
		out, _, _ := editErr("write_failed", msg+"These files keep the patch's changes because they could not be put back: "+strings.Join(left, ", "))
		out["partly_applied"] = left
		return out, true, nil
	}
	paths := make([]string, 0, len(plans))
	added, removed := 0, 0
	for _, p := range plans {
		added, removed = added+p.added, removed+p.removed
		if p.file.action() != "delete" {
			paths = append(paths, p.file.path())
		}
	}
	res := Map{"applied": true, "files": report(), "added": added, "removed": removed}
	if d := g.editLint(c, "apply_patch", paths); d != nil {
		res["diagnostics"] = d
	}
	return res, false, nil
}

// nodeErrCode returns the error code of a node tool's structured error answer ({"error": {"code", "message"}}), or "".
func nodeErrCode(st Map) string {
	e, _ := st["error"].(Map)
	code, _ := e["code"].(string)
	return code
}
