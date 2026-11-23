package gateway

// quality_tools.go -- the `quality` sandbox toolkit (0.2.0): `diagnostics` (this file) and `format_check`
// (format_tools.go). diagnostics checks the project's
// source files with the checkers already in the sandbox images and returns a list of findings a model can act on.
//
// Purpose (docs/features/tool-capability-plan.md, section 2; asked for by the Autopilot thread as "diagnostics"):
// a small model fixes "src/calc.py line 12: expected ':'" far more reliably than it reads 200 lines of test
// output. The checkers are the ones the dev images carry today, so no image changes and no new dependency:
//
//	python      compile every .py file (syntax errors and syntax warnings); nothing is imported or run
//	json        parse every .json file
//	javascript  node --check on .js, .mjs, .cjs (syntax only)
//	shell       sh -n on .sh (syntax only)
//	c, cpp      gcc / g++ -fsyntax-only -Wall -Wextra on .c / .cc, .cpp, .cxx
//	go          gofmt -l (formatting) and go vet ./... when the image has Go
//
// Inputs: {checker, cwd?, path?} from a caller or a model (untrusted). The gateway turns them into ONE fixed
// command: python3 running the fixed program of that checker (diagProgram) with the checker name and a path. The
// program is at most 4096 bytes, the longest argument a sandbox runner accepts. Output: the script prints one
// line per finding, `path:line:col: severity: message`, and a summary line; parseDiagnostics turns them into
// `findings` in the tool result.
//
// SECURITY:
//   - Fixed program (ExecFixed, read class, no approval; exec policy and role still apply): the caller chooses
//     only a checker from an allow-list and a workspace path inside cwd, passed as separate arguments, never
//     through a shell (CWE-78, CWE-88, CWE-22).
//   - No checker runs project code. They parse or type-check only. That is why Rust is not here: `cargo check`
//     runs the project's build scripts; use run_command (with approval) for that. Go runs with GOPROXY=off,
//     GOTOOLCHAIN=local and GOFLAGS=-mod=mod cleared, so nothing is downloaded (the sandbox has no network anyway).
//   - Bounded work (CWE-400): at most 2000 files of at most 1 MiB each, 200 findings, 20 s per external checker
//     call; symbolic links are not followed; vendored and build folders are skipped.
//   - Findings are untrusted text from the project (a file name or a compiler message can hold anything). They are
//     cut to one line of 300 bytes, marked untrusted with the rest of the result, and never used as instructions
//     (OWASP LLM01).
//
// Dependencies: none new. python3 is in every sandbox image; node, gcc and go are used when present.

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	qualityToolkitVersion = "0.2.0" // 0.2.0 adds format_check (format_tools.go)
	diagMaxFindings       = 200
	diagMaxMessage        = 300
)

// diagCheckers is the allow-list of checker names.
var diagCheckers = []string{"c", "cpp", "go", "javascript", "json", "python", "shell"}

// The checker program (Python 3.9+, standard library only). argv: checker, path.
//
// It is sent to the sandbox runner as ONE argv entry (python3 -I -c <program>), and a runner refuses an entry
// longer than 4096 bytes (runMaxArgBytes; sandbox.Limits.MaxArgBytes in the node module). So the program is built
// per checker from the parts below (diagProgram): the shared head, the helpers that checker needs, its own body and
// the summary line. TestDiagnosticsProgramsFitTheRunner fails when any of them grows over the limit. Until
// 2026-11-11 one program held every checker (6019 bytes) and every real runner refused it with invalid_argument.
//
// SECURITY: see the file header. No part imports, executes or writes project files; every part is a constant of
// the gateway, chosen by an allow-listed name, never built from caller input (CWE-94, CWE-78).

// diagHead: arguments, limits, the finding printer and the file walk. Paths are printed with "/" on every
// operating system, so findings look the same on a Windows runner as on Linux.
// SECURITY: a file name that starts with "-" (a project can hold "-w.go") is passed on as "./-w.go", so no checker
// program (gcc, gofmt, rustfmt, clang-format) can read it as an option (CWE-88).
const diagHead = `
import json, os, re, shutil, subprocess, sys, warnings
kind, root = sys.argv[1], (sys.argv[2] if len(sys.argv) > 2 and sys.argv[2] else ".")
MAX_FILES, MAX_BYTES, MAX_FINDINGS, STEP_S = 2000, 1 << 20, 200, 20
SKIP = {".git", "node_modules", "__pycache__", ".venv", "venv", "target", "dist", "build", "vendor", ".tox", ".mypy_cache"}
found, checked, truncated, missing = 0, 0, False, ""

def out(path, line, col, sev, msg):
    global found, truncated
    if found >= MAX_FINDINGS:
        truncated = True
        return
    found += 1
    if os.sep != "/":
        path = str(path).replace(os.sep, "/")
    msg = " ".join(str(msg).split())[:300]
    print("%s:%d:%d: %s: %s" % (path, int(line or 0), int(col or 0), sev, msg))

def files(exts):
    global truncated
    if os.path.isfile(root):
        return [("./" + root) if root.startswith("-") else root] if root.endswith(exts) and not os.path.islink(root) else []
    got = []
    for d, dirs, names in os.walk(root, followlinks=False):
        dirs[:] = sorted(x for x in dirs if x not in SKIP and not os.path.islink(os.path.join(d, x)))
        for n in sorted(names):
            p = os.path.normpath(os.path.join(d, n))
            if p.startswith("-"):
                p = "./" + p
            if n.endswith(exts) and not os.path.islink(p):
                if len(got) >= MAX_FILES:
                    truncated = True
                    return got
                got.append(p)
    return got
`

// diagRead: read(), for the checkers that parse files inside the program (python, json).
const diagRead = `
def read(p):
    try:
        if os.path.getsize(p) > MAX_BYTES:
            out(p, 0, 0, "warning", "file is larger than 1 MiB and was not checked")
            return None
        with open(p, "rb") as f:
            return f.read()
    except OSError:
        out(p, 0, 0, "warning", "file could not be read")
        return None
`

// diagExt: tool() and run(), for the checkers that call a program of the image (node, sh, gcc, g++, gofmt, go).
// run() passes an argument list, never a shell line, and bounds each call to STEP_S seconds.
const diagExt = `
def tool(name):
    global missing
    if shutil.which(name):
        return True
    missing = name
    return False

def run(argv, cwd=None, env=None):
    e = dict(os.environ)
    e.update(env or {})
    try:
        r = subprocess.run(argv, cwd=cwd, env=e, stdin=subprocess.DEVNULL, capture_output=True, timeout=STEP_S)
        return r.returncode, (r.stdout + b"\n" + r.stderr).decode("utf-8", "replace")
    except subprocess.TimeoutExpired:
        return -1, ""
    except OSError:
        return -2, ""
`

// diagCC is the body of the c and cpp checkers (the compiler and the extensions depend on the checker name).
const diagCC = `
cc, exts = ("gcc", (".c",)) if kind == "c" else ("g++", (".cc", ".cpp", ".cxx"))
if tool(cc):
    for p in files(exts):
        checked += 1
        rc, text = run([cc, "-fsyntax-only", "-Wall", "-Wextra", "-fno-diagnostics-color", p])
        for line in text.splitlines():
            m = re.match(r"^(.+?):(\d+):(\d+): (fatal error|error|warning): (.*)$", line)
            if m:
                out(m.group(1), m.group(2), m.group(3), "warning" if m.group(4) == "warning" else "error", m.group(5))
`

// diagParts maps a checker to the helpers it needs and its body. Every name in diagCheckers has an entry
// (TestDiagnosticsProgramsFitTheRunner).
var diagParts = map[string][2]string{
	"python": {diagRead, `
for p in files((".py",)):
    src = read(p)
    if src is None:
        continue
    checked += 1
    try:
        with warnings.catch_warnings(record=True) as ws:
            warnings.simplefilter("always")
            compile(src, p, "exec", dont_inherit=True)
        for w in ws:
            out(p, w.lineno, 0, "warning", w.message)
    except SyntaxError as e:
        out(p, e.lineno, e.offset, "error", e.msg)
    except (ValueError, RecursionError, MemoryError) as e:
        out(p, 0, 0, "error", type(e).__name__)
`},
	"json": {diagRead, `
for p in files((".json",)):
    src = read(p)
    if src is None:
        continue
    checked += 1
    try:
        json.loads(src.decode("utf-8-sig"))
    except json.JSONDecodeError as e:
        out(p, e.lineno, e.colno, "error", e.msg)
    except (UnicodeDecodeError, RecursionError) as e:
        out(p, 0, 0, "error", type(e).__name__)
`},
	"javascript": {diagExt, `
if tool("node"):
    for p in files((".js", ".mjs", ".cjs")):
        checked += 1
        rc, text = run(["node", "--check", p])
        if rc == 0:
            continue
        lines = [x for x in text.splitlines() if x.strip()]
        m = re.match(r"^(.*):(\d+)$", lines[0]) if lines else None
        msg = next((x for x in lines if re.match(r"^\w*Error:", x)), "syntax check failed" if rc > 0 else "syntax check timed out")
        out(p, m.group(2) if m else 0, 0, "error", msg)
`},
	"shell": {diagExt, `
for p in files((".sh",)):
    checked += 1
    rc, text = run(["sh", "-n", p])
    if rc == 0:
        continue
    m = re.search(r": (?:line )?(\d+): (.*)", text)
    out(p, m.group(1) if m else 0, 0, "error", m.group(2) if m else "syntax check failed")
`},
	"c":   {diagExt, diagCC},
	"cpp": {diagExt, diagCC},
	"go": {diagExt, `
if tool("go"):
    base = root if os.path.isdir(root) else (os.path.dirname(root) or ".")
    env = {"GOPROXY": "off", "GOTOOLCHAIN": "local", "GOTELEMETRY": "off", "GOFLAGS": "", "CGO_ENABLED": "0"}
    gofiles = files((".go",))
    checked = len(gofiles)
    if gofiles and shutil.which("gofmt"):
        for i in range(0, len(gofiles), 200):
            rc, text = run(["gofmt", "-l"] + gofiles[i:i + 200])
            for line in text.splitlines():
                if line.strip().endswith(".go") and ":" not in line:
                    out(line.strip(), 0, 0, "warning", "not formatted with gofmt")
                else:
                    m = re.match(r"^(.+?\.go):(\d+):(\d+): (.*)$", line)
                    if m:
                        out(m.group(1), m.group(2), m.group(3), "error", m.group(4))
    if gofiles:
        rc, text = run(["go", "vet", "./..."], cwd=base, env=env)
        for line in text.splitlines():
            m = re.match(r"^(?:vet: )?(.+?\.go):(\d+):(\d+): (.*)$", line)
            if m:
                out(os.path.normpath(os.path.join(base, m.group(1))), m.group(2), m.group(3), "error", m.group(4))
`},
}

// diagTail prints the summary line; without it parseDiagnostics reports no result (never "clean").
const diagTail = `
print("SUMMARY checker=%s files=%d findings=%d truncated=%s missing=%s" % (kind, checked, found, "true" if truncated else "false", missing or "-"))
`

// diagProgram returns the checker program for one allow-listed checker name, or "" for any other name.
//
// SECURITY: the name selects constant parts; nothing from the caller is put into the program text (CWE-94).
func diagProgram(kind string) string {
	parts, known := diagParts[kind]
	if !known {
		return ""
	}
	return diagHead + parts[0] + parts[1] + diagTail
}

func init() {
	toolkitVersions["quality"] = qualityToolkitVersion
	spec := sandboxToolSpec{
		tool: workspaceTool{Name: "diagnostics", Toolkit: "quality", PathArgs: []string{"cwd", "path"}, RootOK: map[string]bool{"cwd": true},
			Desc: "Check source files for errors without running them and list the findings as file, line, column and message (read only). " +
				"Use it after you change code and before you run the tests: python and json (parse every file), javascript and shell " +
				"(syntax), c and cpp (compiler warnings and errors), go (gofmt and go vet).",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"checker"}, "properties": Map{
				"checker": Map{"type": "string", "enum": diagCheckers, "description": "Which kind of files to check."},
				"cwd":     Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root."},
				"path":    Map{"type": "string", "maxLength": 4096, "description": "Only this file or folder, relative to the workspace root and inside cwd (default: everything in cwd)."},
			}}},
		args:  map[string]bool{"checker": true, "cwd": true, "path": true},
		build: buildDiagnostics,
	}
	// SECURITY: one fixed, read-only program chosen by the gateway: no approval, no caller-chosen program.
	spec.tool.Kind, spec.tool.Exec, spec.tool.ExecFixed = toolKindSandbox, true, true
	sandboxTools[spec.tool.Name] = spec
	workspaceTools[spec.tool.Name] = spec.tool
}

// buildDiagnostics: diagnostics {checker, cwd?, path?}.
//
// SECURITY: the checker must be on the allow-list; the path must be a clean workspace path inside cwd and is
// passed as its own argument after the script (never interpolated into it).
func buildDiagnostics(args Map) (sandboxStep, *apiErr) {
	name, _ := args["checker"].(string)
	if i := sort.SearchStrings(diagCheckers, name); i >= len(diagCheckers) || diagCheckers[i] != name {
		return sandboxStep{}, badToolArg("checker must be one of " + strings.Join(diagCheckers, ", "))
	}
	rel, _, e := gitPathInCwd(args) // the same rule as the git tools: a workspace path inside cwd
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
	// The program for this checker only: the runner takes at most 4096 bytes per argument (see diagProgram).
	// -I: isolated mode, so no PYTHON* variables and no project folder on the import path of the checker itself.
	return sandboxStep{argv: []string{"python3", "-I", "-c", diagProgram(name), name, rel}, cwd: cwd,
		env: Map{"PYTHONDONTWRITEBYTECODE": "1"}}, nil
}

var (
	diagLineRe    = regexp.MustCompile(`^(.{1,1000}?):(\d{1,7}):(\d{1,7}): (error|warning): (.*)$`)
	diagSummaryRe = regexp.MustCompile(`^SUMMARY checker=(\w+) files=(\d{1,7}) findings=(\d{1,7}) truncated=(true|false) missing=([\w+-]{1,16})$`)
)

// parseDiagnostics reads the fixed script's output into the tool result: findings (at most diagMaxFindings),
// counts, and the name of a checker program the image lacks. It returns nil when the output has no summary line
// (the script did not finish), so a half result is never shown as a clean one.
//
// SECURITY: path and message are untrusted project text: bounded here, and the result is marked untrusted.
func parseDiagnostics(stdout string) Map {
	findings := []Map{}
	var summary []string
	errors := 0
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := diagSummaryRe.FindStringSubmatch(line); m != nil {
			summary = m
			continue
		}
		m := diagLineRe.FindStringSubmatch(line)
		if m == nil || len(findings) >= diagMaxFindings {
			continue
		}
		ln, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		msg, _ := capUTF8(m[5], diagMaxMessage)
		if m[4] == "error" {
			errors++
		}
		findings = append(findings, Map{"file": m[1], "line": ln, "column": col, "severity": m[4], "message": msg})
	}
	if summary == nil {
		return nil
	}
	files, _ := strconv.Atoi(summary[2])
	out := Map{"checker": summary[1], "files_checked": files, "findings": findings, "errors": errors,
		"warnings": len(findings) - errors, "truncated": summary[4] == "true"}
	if summary[5] != "-" {
		// The image has no such program: say so instead of reporting "no findings".
		out["checker_missing"] = summary[5]
	}
	return out
}
