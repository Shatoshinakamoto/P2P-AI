package gateway

// py_quick_test.go: the Python line check (py_quick.go).
//
// Two kinds of test: fixed cases for each of the four messages and for valid code that looks suspicious, and a
// comparison with a real Python (skipped when python3 is not installed): every file of Python's standard library
// that Python itself compiles must pass pyQuickCheck. That is the check's promise: it never reports a valid file.

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestPyQuickCheckCases(t *testing.T) {
	cases := []struct {
		name string
		src  string
		line int
		msg  string
	}{
		// Valid code.
		{"empty", "", 0, ""},
		{"simple", "import os\n\n\ndef f(x):\n    return x + 1\n", 0, ""},
		{"no final newline", "def f():\n    return 1", 0, ""},
		{"one line body", "def f(): return 1\nif True: pass\n", 0, ""},
		{"nested", "class A:\n    def f(self):\n        if self:\n            return 1\n        return 2\n\nx = 1\n", 0, ""},
		{"escape in string", "print(\"a\\nb\")\nx = 'c\\td'\n", 0, ""},
		{"backslash in raw string", "p = r'C:\\dir\\name'\nq = r\"\\d+\\n\"\n", 0, ""},
		{"backslash in comment", "# split on \\n here\nx = 1  # and \\t there\n", 0, ""},
		{"line continuation", "x = 1 + \\\n    2\ny = 3\n", 0, ""},
		{"continuation before colon", "if a and \\\n   b:\n    pass\n", 0, ""},
		{"brackets over lines", "x = [\n        1,\n    2,\n]\nd = {\n    'a':\n        1,\n}\ny = f(a,\n      b)\n", 0, ""},
		{"docstring", "def f():\n    \"\"\"Doc.\n\n  odd indent inside: fine\n    \"\"\"\n    return 1\n", 0, ""},
		{"triple with quotes", "s = '''it's \"quoted\" \\n text\n  def not_code():\nreturn'''\nx = 1\n", 0, ""},
		{"colon in slice and dict", "a = b[1:]\nc = {'k': 1}\nd = lambda: 0\n", 0, ""},
		{"comment after colon", "def f():  # why\n    return 1\n", 0, ""},
		{"comment lines at any depth", "def f():\n# left\n        # deep\n    return 1\n", 0, ""},
		{"blank lines in block", "def f():\n\n    x = 1\n\n    return x\n", 0, ""},
		{"else and dedent", "if a:\n    x = 1\nelse:\n    x = 2\ntry:\n    pass\nexcept E:\n    pass\nfinally:\n    pass\n", 0, ""},
		{"crlf", "def f():\r\n    return 1\r\n", 0, ""},
		{"hash in string", "x = '#'\ny = \"a # b\"\nif x:\n    pass\n", 0, ""},
		{"quote in other quote", "x = \"it's\"\ny = 'say \"hi\"'\nif x:\n    pass\n", 0, ""},
		{"match statement", "match x:\n    case 1:\n        pass\n    case _:\n        pass\n", 0, ""},
		{"walrus and annotations", "if (n := f()):\n    pass\nx: int = 1\n", 0, ""},
		{"f-string with nested same quotes", "s = f'{f' {d}\\n' if d else ''} def {name}:\\n{body}'\nif s:\n    pass\n", 0, ""},
		{"f-string bracket in nested string", "x = foo(f'{f')'}',\n        2)\ny = 1\n", 0, ""},
		{"f-string format spec with quote", "a = f\"{x:'>10}\"\nb = f'{y!r:>{w}}'\nif a:\n    pass\n", 0, ""},
		{"f-string dict and braces", "a = f'{ {1: 2}[1] } {{literal}}'\nif a:\n    pass\n", 0, ""},
		{"keyword before a string", "y = 1 if'a'else 2\nif y:\n    pass\n", 0, ""},
		{"raw f-string", "p = rf'\\d{n}\\n'\nif p:\n    pass\n", 0, ""},
		// Left to the real checker on purpose.
		{"tabs", "def f():\n\treturn 1\n  x = 2\n", 0, ""},
		{"form feed", "def f():\n\f    return 1\n", 0, ""},

		// The failures of the 2026-11-11 Autopilot evals.
		{"eval two_files", "from util import clamp\ndef volume(side_length):\\n    return side_length ** 3\n", 2, pyMsgBackslash},
		{"eval slugify", "def slugify(title):\n    \"\"\"Lower-case words.\"\"\"\n    def slugify(text):\n    return '-'.join(text.lower().split())\n", 4, pyMsgBlock},
		// Backslash outside a string.
		{"whole file escaped", "import os\\ndef f():\\n    return 1\\n", 1, pyMsgBackslash},
		{"escaped quotes", "print(\\\"hi\\\")\n", 1, pyMsgBackslash},
		{"backslash t", "def f():\n    x = 1\\ty = 2\n", 2, pyMsgBackslash},
		{"continuation then space", "x = 1 + \\ \n    2\n", 1, pyMsgBackslash},
		// Indentation.
		{"body not indented", "def f():\nreturn 1\n", 2, pyMsgBlock},
		{"body not indented in class", "class A:\n    def f(self):\n    pass\n", 3, pyMsgBlock},
		{"colon then end of file", "def f():\n", 2, pyMsgBlock},
		{"colon without newline at end", "if x:", 1, pyMsgBlock},
		{"colon then only comment", "if x:\n    # nothing\n", 3, pyMsgBlock},
		{"unexpected indent", "x = 1\n    y = 2\n", 2, pyMsgIndent},
		{"unexpected indent first line", "  x = 1\n", 1, pyMsgIndent},
		{"unexpected indent in block", "def f():\n    x = 1\n        y = 2\n", 3, pyMsgIndent},
		{"bad unindent", "def f():\n        x = 1\n    y = 2\n", 3, pyMsgUnindent},
		{"line number after triple string", "s = '''a\nb\nc'''\nif s:\nx = 1\n", 5, pyMsgBlock},
		{"line number after continuation", "x = 1 + \\\n  2\n  y = 3\n", 3, pyMsgIndent},
	}
	for _, c := range cases {
		line, msg := pyQuickCheck(c.src)
		if line != c.line || msg != c.msg {
			t.Errorf("%s: got line %d %q, want line %d %q", c.name, line, msg, c.line, c.msg)
		}
	}
}

// pyCompileScript compares with a real Python. It prints JSON: "good", the files Python itself compiles (its
// standard library, at most 1500 files; with P2P_PYQUICK_FULL=1 every file in every folder on sys.path), and "mutants", copies of some of those files
// broken in the two ways seen in the evals, each with Python's own verdict. It only reads files of the Python
// installation and writes nothing (dont_inherit, no byte code).
const pyCompileScript = `
import json, os, sys, sysconfig, warnings
warnings.simplefilter("ignore")
roots = {sysconfig.get_paths()["stdlib"]}
limit = 1500
if os.environ.get("P2P_PYQUICK_FULL") == "1":
    roots |= {p for p in sys.path if os.path.isdir(p)}
    limit = 10**9

def verdict(text, name):
    try:
        compile(text, name, "exec", dont_inherit=True)
        return "ok"
    except SyntaxError as e:
        msg = str(e.msg)
        if "line continuation character" in msg:
            return "backslash"
        if "expected an indented block" in msg:
            return "block"
        return "other"
    except Exception:
        return "other"

good, mutants, seen = [], [], set()
for root in sorted(roots):
    for base, dirs, files in os.walk(root):
        dirs[:] = [d for d in dirs if d != "__pycache__"]
        if base in seen:
            dirs[:] = []
            continue
        seen.add(base)
        for name in sorted(files):
            if not name.endswith(".py") or len(good) >= limit:
                continue
            p = os.path.join(base, name)
            try:
                with open(p, "rb") as f:
                    data = f.read()
                if len(data) > 400000:
                    continue
                text = data.decode("utf-8")
            except Exception:
                continue
            if verdict(text, p) != "ok":
                continue
            good.append(p)
            if len(mutants) >= 800 or len(text) > 30000 or "\t" in text or "\f" in text or "\r" in text:
                continue
            lines = text.split("\n")
            for i in range(len(lines) - 1):
                a, b = lines[i], lines[i + 1]
                ia, ib = len(a) - len(a.lstrip(" ")), len(b) - len(b.lstrip(" "))
                if a.rstrip().endswith(":") and b.strip() and not b.lstrip().startswith("#") and ib > ia:
                    m1 = "\n".join(lines[:i] + [a + "\\n" + b] + lines[i + 2:])
                    m2 = "\n".join(lines[:i + 1] + [a[:ia] + b.lstrip(" ")] + lines[i + 2:])
                    mutants.append([m1, verdict(m1, p)])
                    mutants.append([m2, verdict(m2, p)])
                    break
json.dump({"good": good, "mutants": mutants}, sys.stdout)
`

// TestPyQuickCheckAgainstPython: no file that Python compiles may be reported, and the two breakages of the evals
// must be reported wherever Python reports them. Skipped without python3.
func TestPyQuickCheckAgainstPython(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	// SECURITY: a fixed program text and a fixed interpreter name; -I ignores the environment's Python settings and
	// the current directory, so no file of this repository is imported (CWE-427).
	out, err := exec.Command(py, "-I", "-c", pyCompileScript).Output()
	if err != nil {
		t.Skipf("python3 could not list its standard library: %v", err)
	}
	var got struct {
		Good    []string   `json:"good"`
		Mutants [][]string `json:"mutants"`
	}
	if err := json.Unmarshal(out, &got); err != nil || len(got.Good) < 100 {
		t.Skipf("unexpected listing (%d files, %v)", len(got.Good), err)
	}
	wrong := 0
	for _, p := range got.Good {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if line, msg := pyQuickCheck(string(b)); msg != "" {
			wrong++
			if wrong <= 10 {
				t.Errorf("valid file reported: %s line %d: %s", p[strings.LastIndex(p, "/lib/")+1:], line, msg)
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d of %d files that Python compiles were reported", wrong, len(got.Good))
	}
	// Mutants: Python's verdict decides what this check must say.
	counts := map[string]int{}
	missed, falseAlarm := 0, 0
	for _, m := range got.Mutants {
		if len(m) != 2 {
			continue
		}
		_, msg := pyQuickCheck(m[0])
		counts[m[1]]++
		switch m[1] {
		case "ok": // the change landed inside a string: still valid, must not be reported
			if msg != "" {
				falseAlarm++
			}
		case "backslash":
			if msg != pyMsgBackslash {
				missed++
			}
		case "block":
			if msg != pyMsgBlock {
				missed++
			}
		}
	}
	if missed > 0 || falseAlarm > 0 {
		t.Errorf("broken copies: %d not reported as Python reports them, %d valid ones reported", missed, falseAlarm)
	}
	t.Logf("%d files compiled by Python, %d reported; %d broken copies (Python: %d backslash, %d block, %d still valid, %d other), %d missed, %d false alarms",
		len(got.Good), wrong, len(got.Mutants), counts["backslash"], counts["block"], counts["ok"], counts["other"], missed, falseAlarm)
}
