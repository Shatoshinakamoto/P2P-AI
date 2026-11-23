package gateway

// format_tools.go -- format_check, the second tool of the `quality` sandbox toolkit (0.2.0): which lines of the
// project's files a formatter would change, as file, line and message findings (ADR-019 T4 "lang-tools";
// docs/features/quality-toolkit.md).
//
// Purpose: a model that writes code often leaves it unformatted, and a project's CI then fails on gofmt or rustfmt.
// format_check names the files and lines to fix before that happens. It only checks; it never rewrites a file (the
// sandbox copy is thrown away anyway, and a change must come through the workspace tools so the person sees it).
//
//	go          gofmt -d: one finding per changed block, at its first changed line
//	rust        rustfmt --check: one finding per changed block
//	c, cpp      clang-format --dry-run with the project's own .clang-format (none: one note, nothing checked);
//	            one finding per changed line
//	whitespace  any text file: trailing spaces, tabs and spaces mixed in an indent, mixed CRLF and LF line endings,
//	            a missing newline at the end (no program needed; binary files are skipped)
//
// Python and JavaScript formatters (black, prettier) are not in the sandbox images, so they are not offered; adding
// them is an image change (TODO in docs/features/quality-toolkit.md, section 6).
//
// Inputs: {checker, cwd?, path?}, untrusted, the same shape and rules as diagnostics (quality_tools.go). The gateway
// builds ONE fixed command: python3 -I -c <the fixed program of that checker> <checker> <path>. Output: the
// diagnostics line format and SUMMARY line, read by parseDiagnostics into `format` in the tool result.
//
// SECURITY:
//   - Fixed program (ExecFixed, read class, no approval; exec policy and role still apply): the caller picks only a
//     checker from an allow-list and a workspace path inside cwd, passed as separate arguments, never through a shell
//     (CWE-78, CWE-88, CWE-22). The program text is constant, chosen by name (CWE-94).
//   - No formatter runs project code: gofmt, rustfmt and clang-format only parse. rustfmt and clang-format read the
//     project's own style file (rustfmt.toml, .clang-format), which is data, not code. Nothing is written: gofmt -d,
//     rustfmt --check and clang-format --dry-run print and leave the files alone.
//   - Bounded (CWE-400): the shared head's limits (2000 files, 1 MiB each, 200 findings, 20 s per program call),
//     plus at most 20 whitespace findings per file; symbolic links are not followed; vendored and build folders are
//     skipped. Each program fits the runner's 4096-byte argument limit (TestFormatProgramsFitTheRunner).
//   - Findings are untrusted project text: one line of at most 300 bytes, marked untrusted with the result
//     (OWASP LLM01).
//
// Dependencies: none new. python3 is in every sandbox image; gofmt, rustfmt and clang-format are used when present
// (the result names a missing one in `checker_missing` instead of reporting "no findings").

import (
	"sort"
	"strings"
)

// formatCheckers is the allow-list of format_check checker names (sorted, for the binary search).
var formatCheckers = []string{"c", "cpp", "go", "rust", "whitespace"}

// fmtDiff reads unified-diff output (gofmt -d) into one finding per changed block: the old file's line number of
// the first "-" or "+" line of each hunk.
const fmtDiff = `
def hunks(text, msg):
    cur, ln, hit = None, 0, False
    for x in text.splitlines():
        if x.startswith("+++ "):
            cur = x[4:].split("\t")[0]
        elif x.startswith("@@ "):
            m = re.match(r"@@ -(\d+)", x)
            ln, hit = (int(m.group(1)) if m else 0), False
        elif cur and not hit and x[:1] in ("-", "+") and not x.startswith("---"):
            out(cur, ln, 0, "warning", msg)
            hit = True
        elif x[:1] == " ":
            ln += 1
`

// fmtCC is the c and cpp body: only projects with a style file are checked, so a project without one is not
// flooded with findings for a style it never chose.
const fmtCC = `
exts = (".c", ".h") if kind == "c" else (".cc", ".cpp", ".cxx", ".hpp", ".hh")
d = os.path.abspath(root if os.path.isdir(root) else (os.path.dirname(root) or "."))
cfg = False
while True:
    cfg = cfg or any(os.path.isfile(os.path.join(d, n)) for n in (".clang-format", "_clang-format"))
    if cfg or os.path.dirname(d) == d:
        break
    d = os.path.dirname(d)
if not cfg:
    out(root, 0, 0, "warning", "no .clang-format file: the project has no C/C++ style to check against")
elif tool("clang-format"):
    for p in files(exts):
        checked += 1
        rc, text = run(["clang-format", "--dry-run", "--style=file", "--fallback-style=none", "--ferror-limit=20", p])
        seen = set()
        for x in text.splitlines():
            m = re.match(r"^(.+?):(\d+):(\d+): (?:warning|error): ", x)
            if m and m.group(2) not in seen:
                seen.add(m.group(2))
                out(m.group(1), m.group(2), m.group(3), "warning", "not formatted with clang-format")
`

// formatParts maps a format_check checker to the helpers it needs and its body. Every name in formatCheckers has
// an entry (TestFormatProgramsFitTheRunner).
var formatParts = map[string][2]string{
	"go": {diagExt + fmtDiff, `
if tool("gofmt"):
    gofiles = files((".go",))
    checked = len(gofiles)
    for i in range(0, len(gofiles), 200):
        rc, text = run(["gofmt", "-d"] + gofiles[i:i + 200])
        hunks(text, "not formatted with gofmt: gofmt would change this block")
        for x in text.splitlines():
            m = re.match(r"^(.+?\.go):(\d+):(\d+): (.*)$", x)
            if m:
                out(m.group(1), m.group(2), m.group(3), "error", m.group(4))
`},
	"rust": {diagExt, `
if tool("rustfmt"):
    seen = set()
    for p in files((".rs",)):
        checked += 1
        rc, text = run(["rustfmt", "--check", "--edition", "2021", "--color", "never", p])
        for x in text.splitlines():
            m = re.match(r"^Diff in (.+?)(?: at line |:)(\d+):?\s*$", x) or re.match(r"^\s*--> (.+?):(\d+):\d+$", x)
            if not m:
                continue
            f = m.group(1)
            # rustfmt on Windows names files as resolved extended paths (\\?\C:\...), which relpath cannot compare
            # with the working folder's C:\... (ValueError, found by the PC local-ci run): drop the prefix and compare
            # resolved paths on both sides; a path on another drive stays as given.
            if f.startswith("\\\\?\\"):
                f = f[4:]
            try:
                f = os.path.relpath(os.path.realpath(f), os.path.realpath(".")) if os.path.isabs(f) else os.path.normpath(f)
            except ValueError:
                f = os.path.normpath(f)
            if (f, m.group(2)) not in seen:
                seen.add((f, m.group(2)))
                bad = x.lstrip().startswith("-->")
                out(f, m.group(2), 0, "error" if bad else "warning", "rustfmt could not parse this file" if bad else "not formatted with rustfmt: rustfmt would change this block")
`},
	"c":   {diagExt, fmtCC},
	"cpp": {diagExt, fmtCC},
	"whitespace": {diagRead, `
for p in files(("",)):
    src = read(p)
    if src is None or b"\0" in src[:8192]:
        continue
    checked += 1
    n, md = 0, p.endswith((".md", ".diff", ".patch"))
    lines = src.split(b"\n")
    crlf = sum(1 for x in lines[:-1] if x.endswith(b"\r"))
    if 0 < crlf < len(lines) - 1:
        out(p, 0, 0, "warning", "mixed line endings: %d of %d lines end with CRLF" % (crlf, len(lines) - 1))
    for i, x in enumerate(lines, 1):
        x = x.rstrip(b"\r")
        ind = x[:len(x) - len(x.lstrip(b" \t"))]
        why = "trailing whitespace" if x != x.rstrip(b" \t") and not md else ("tabs and spaces mixed in the indent" if b" \t" in ind else "")
        if why:
            n += 1
            if n <= 20:
                out(p, i, 0, "warning", why)
    if n > 20:
        out(p, 0, 0, "warning", "%d more lines with whitespace findings" % (n - 20))
    if src and not src.endswith(b"\n"):
        out(p, len(lines), 0, "warning", "no newline at the end of the file")
`},
}

// formatProgram returns the program for one allow-listed format_check checker, or "" for any other name.
//
// SECURITY: the name selects constant parts; nothing from the caller is put into the program text (CWE-94).
func formatProgram(kind string) string {
	parts, known := formatParts[kind]
	if !known {
		return ""
	}
	return diagHead + parts[0] + parts[1] + diagTail
}

func init() {
	spec := sandboxToolSpec{
		tool: workspaceTool{Name: "format_check", Toolkit: "quality", PathArgs: []string{"cwd", "path"}, RootOK: map[string]bool{"cwd": true},
			Desc: "Check which lines a code formatter would change, without changing any file, and list them as file, line and message " +
				"(read only): go (gofmt), rust (rustfmt), c and cpp (clang-format with the project's .clang-format), and whitespace " +
				"(trailing spaces, mixed indents and line endings, a missing final newline, for any text file).",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"checker"}, "properties": Map{
				"checker": Map{"type": "string", "enum": formatCheckers, "description": "Which formatter to check with."},
				"cwd":     Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root."},
				"path":    Map{"type": "string", "maxLength": 4096, "description": "Only this file or folder, relative to the workspace root and inside cwd (default: everything in cwd)."},
			}}},
		args:  map[string]bool{"checker": true, "cwd": true, "path": true},
		build: buildFormatCheck,
	}
	// SECURITY: one fixed, read-only program chosen by the gateway: no approval, no caller-chosen program.
	spec.tool.Kind, spec.tool.Exec, spec.tool.ExecFixed = toolKindSandbox, true, true
	sandboxTools[spec.tool.Name] = spec
	workspaceTools[spec.tool.Name] = spec.tool
}

// buildFormatCheck: format_check {checker, cwd?, path?}.
//
// SECURITY: the checker must be on the allow-list; the path must be a clean workspace path inside cwd and is passed
// as its own argument after the program (never put into it).
func buildFormatCheck(args Map) (sandboxStep, *apiErr) {
	name, _ := args["checker"].(string)
	if i := sort.SearchStrings(formatCheckers, name); i >= len(formatCheckers) || formatCheckers[i] != name {
		return sandboxStep{}, badToolArg("checker must be one of " + strings.Join(formatCheckers, ", "))
	}
	rel, _, e := gitPathInCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	cwd, e := toolCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	if rel == "" {
		rel = "."
	}
	// -I: isolated mode, so no PYTHON* variables and no project folder on the import path of the program itself.
	return sandboxStep{argv: []string{"python3", "-I", "-c", formatProgram(name), name, rel}, cwd: cwd,
		env: Map{"PYTHONDONTWRITEBYTECODE": "1"}}, nil
}
