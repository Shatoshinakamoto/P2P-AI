// agent_write_guard.go -- the write guard: what the gateway does for a write_file call that a model makes in an
// agent run, before the owner is asked and right after the file was written
// (docs/features/edit-toolkit.md, "The write guard"; asked for by the Autopilot evals of 2026-11-11).
//
// Purpose: in those evals a 7B model wrote Python files that could not parse, in two ways, and repeated the same
// write until the run ended, because the only answer it got was a test log several steps later:
//   - line breaks arrived as the two characters backslash and n (the model escaped them twice in the JSON of the
//     call), so `def f():\n    return 1` was one line of text;
//   - a body was not indented.
//
// The guard answers in the same step:
//  1. Fix (before approval): where a file's line breaks arrived as backslash-n and the file type proves that this
//     cannot be meant (a backslash outside a string), they are written as real line breaks. The approval prompt
//     shows the fixed text, and the result tells the model what was changed.
//  2. Refuse (before approval): a Python or Go file whose new text cannot parse is not written; the answer names
//     the line and the problem. The owner is never asked to approve a file that is broken for certain.
//  3. Report (after the write): JSON that is not valid, and the findings of the lint gate (edit_lint.go) for the
//     file types that need a real checker.
//
// Scope: write_file calls of agent runs only. A client that calls the tool route or the MCP endpoint itself gets the
// node's write_file unchanged: it is a program that means what it sends.
//
// Inputs / trust boundary: the path (already checked by parseToolRequest) and the text, both written by a model
// (untrusted). Outputs: the arguments that will run, a refusal built from fixed sentences and a line number, and
// extra fields in the tool's result.
//
// SECURITY:
//   - The guard never widens anything: every call still passes the role, exec and approval checks, the Auto-approve
//     guard and the node's own validation, all on the arguments the guard returns (NIST AC-3, OWASP LLM06).
//   - What is approved is what is written: the fix happens before the approval prompt is built, never after
//     (approval integrity; the same rule as agent_args.go).
//   - The fix is applied only when the result is verified: Python by pyQuickCheck, Go by go/parser, JSON by
//     encoding/json; C, C++ and Java only for a whole file on one line with no backslash left outside a string.
//     JavaScript is never fixed (a regular expression literal may hold a backslash outside a string). Otherwise the
//     text stays as the model wrote it.
//   - Refusals and notes are fixed sentences plus numbers; no text of the file is echoed (OWASP LLM01). A Go parser
//     message is cut and cleaned (cleanText).
//   - Bounded: one pass over at most 1 MiB of text per check, no recursion beyond pyMaxNesting (CWE-400, CWE-674).
//   - Switch: GATEWAY_AGENT_WRITE_GUARD=false turns the guard off (NIST CM-7).
//
// Dependencies: standard library only (go/parser, encoding/json).
package gateway

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"path"
	"strings"
)

// srcFamily is how a file type writes strings and comments, as far as the guard needs to know.
type srcFamily int

const (
	famNone   srcFamily = iota
	famPython           // ' " ''' """ strings, # comments
	famGo               // " ' ` strings, // and /* */ comments; verified by go/parser
	famJSON             // " strings; verified by encoding/json
	famC                // C, C++, Java: " ' strings, // and /* */ comments; no parser here
	famShell            // ' " strings, # comments; only with a "#!" first line
)

// writeFamily maps a path to its family. JavaScript and TypeScript are deliberately absent (see the file header).
func writeFamily(p string) srcFamily {
	switch strings.ToLower(path.Ext(p)) {
	case ".py", ".pyi":
		return famPython
	case ".go":
		return famGo
	case ".json":
		return famJSON
	case ".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".java":
		return famC
	case ".sh", ".bash":
		return famShell
	}
	return famNone
}

// writeGuardExempt reports whether p is a place where broken files are kept on purpose (test data of parsers and
// linters). The guard neither fixes nor refuses there.
func writeGuardExempt(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg == "testdata" || seg == "fixtures" {
			return true
		}
	}
	return false
}

// litEdit replaces n bytes at pos with repl.
type litEdit struct {
	pos, n int
	repl   string
}

// literalEscapes finds, in s, the backslash sequences that stand outside every string (and, for a text with real
// line breaks, outside every comment) and returns the edits that turn `\n`, `\r\n` and `\t` into what they name,
// the number of line breaks among them, and how many other backslashes stand outside a string. A backslash right
// before a real line break is a line continuation and counts as nothing. ok is false when the text nests deeper
// than the scanner follows.
//
// oneLine says that s has no real line break: then a comment cannot end at one, so it ends at the next `\n`.
func literalEscapes(fam srcFamily, s string, oneLine bool) (edits []litEdit, breaks, others int, ok bool) {
	n := len(s)
	tab := "\t"
	if fam == famPython {
		tab = "    " // a real tab in Python indentation would need Python's own tab rules
	}
	skipComment := func(i int) int {
		if oneLine {
			if k := strings.Index(s[i:], `\n`); k >= 0 {
				return i + k // the main loop sees the `\n` as outside
			}
			return n
		}
		if k := strings.IndexByte(s[i:], '\n'); k >= 0 {
			return i + k
		}
		return n
	}
	i := 0
	for i < n {
		c := s[i]
		switch {
		case c == '\\':
			switch {
			case strings.HasPrefix(s[i:], `\r\n`):
				edits, breaks, i = append(edits, litEdit{i, 4, "\n"}), breaks+1, i+4
			case i+1 < n && s[i+1] == 'n':
				edits, breaks, i = append(edits, litEdit{i, 2, "\n"}), breaks+1, i+2
			case i+1 < n && s[i+1] == 't':
				edits, i = append(edits, litEdit{i, 2, tab}), i+2
			case i+1 < n && (s[i+1] == '\n' || s[i+1] == '\r'):
				i += 2 // line continuation
			default:
				others++
				i += 2
			}
		case c == '#' && (fam == famPython || fam == famShell):
			i = skipComment(i)
		case c == '/' && (fam == famGo || fam == famC) && i+1 < n && s[i+1] == '/':
			i = skipComment(i)
		case c == '/' && (fam == famGo || fam == famC) && i+1 < n && s[i+1] == '*':
			if k := strings.Index(s[i+2:], "*/"); k >= 0 {
				i += k + 4
			} else {
				i = n
			}
		case fam == famPython && (c == '"' || c == '\''):
			end, _, fine := pySkipString(s, i, 0)
			if !fine {
				return nil, 0, 0, false
			}
			i = max(end, i+1)
		case c == '"' || c == '\'' || (c == '`' && fam == famGo):
			j := i + 1
			for j < n && s[j] != c {
				if s[j] == '\\' && c != '`' { // a Go raw string has no escapes
					j++
				} else if s[j] == '\n' && c != '`' {
					break // not closed on its line
				}
				j++
			}
			i = min(j+1, n)
		default:
			i++
		}
	}
	return edits, breaks, others, true
}

// applyLitEdits returns s with the edits applied (they are in ascending order and do not overlap).
func applyLitEdits(s string, edits []litEdit) string {
	var b strings.Builder
	b.Grow(len(s))
	at := 0
	for _, e := range edits {
		b.WriteString(s[at:e.pos])
		b.WriteString(e.repl)
		at = e.pos + e.n
	}
	b.WriteString(s[at:])
	return b.String()
}

// goParses reports whether src is a Go file the standard parser accepts, and the parser's first message when not.
func goParses(src string) (bool, string) {
	if _, err := parser.ParseFile(token.NewFileSet(), "file.go", src, parser.SkipObjectResolution); err != nil {
		return false, cleanText(err.Error(), 300)
	}
	return true, ""
}

// writeTextFix returns the text with its backslash-n sequences written as real line breaks and the number of line
// breaks that added, or ("", 0) when the text is left alone.
//
// It acts only when the text as sent is broken for certain and the fixed text is verified (see the file header):
//
//	Python   the quick check reports a backslash outside a string, or the whole file is one comment line with
//	         code after a `\n`; the fixed text passes the quick check
//	Go       the text does not parse; the fixed text parses
//	JSON     the text is not valid JSON; the fixed text is
//	C family the whole file is one line with at least two `\n` outside strings; none is left after the fix
//	shell    the same, and the file starts with "#!"
//
// Two candidates are tried: only the sequences outside strings become line breaks (the model escaped the line
// breaks of the file once too often, and those inside strings are the program's own); or, for a one-line text, the
// whole text is read as the body of a JSON string (the model escaped everything once too often).
func writeTextFix(p, text string) (string, int) {
	if !strings.Contains(text, `\n`) || len(text) > 1<<20 || writeGuardExempt(p) {
		return "", 0
	}
	fam := writeFamily(p)
	oneLine := !strings.Contains(strings.TrimRight(text, "\r\n"), "\n")
	minBreaks, needCode := 1, false
	switch fam {
	case famPython:
		if _, msg := pyQuickCheck(text); msg != pyMsgBackslash {
			// One more certain case: the whole file is one line that starts as a comment ("# ..." or "#!..."), so
			// Python sees a comment and nothing else. With code after a `\n` it was a file, not a comment.
			if msg != "" || !oneLine || !strings.HasPrefix(strings.TrimLeft(text, " "), "#") {
				return "", 0
			}
			minBreaks, needCode = 2, true
		}
	case famGo:
		if fine, _ := goParses(text); fine {
			return "", 0
		}
	case famJSON:
		if json.Valid([]byte(text)) {
			return "", 0
		}
	case famC:
		if !oneLine {
			return "", 0
		}
		minBreaks = 2 // nothing here can parse C or Java: ask for a clear pattern
	case famShell:
		if !oneLine || !strings.HasPrefix(text, "#!") {
			return "", 0
		}
		minBreaks = 2
	default:
		return "", 0
	}
	edits, breaks, _, ok := literalEscapes(fam, text, oneLine)
	if !ok || breaks < minBreaks {
		return "", 0
	}
	candidates := []string{applyLitEdits(text, edits)}
	if oneLine {
		// The whole text as the body of a JSON string: also undoes \" and \\.
		var decoded string
		if json.Unmarshal([]byte(`"`+text+`"`), &decoded) == nil {
			candidates = append(candidates, decoded)
		}
	}
	for _, cand := range candidates {
		if cand != text && writeFixVerified(fam, cand) && (!needCode || hasCodeLine(cand)) {
			return cand, strings.Count(cand, "\n") - strings.Count(text, "\n")
		}
	}
	return "", 0
}

// hasCodeLine reports whether text has a line that is neither blank nor a "#" comment.
func hasCodeLine(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			return true
		}
	}
	return false
}

// writeFixVerified reports whether a fixed text can be trusted: it is checked with the best means the gateway has
// for its family. SECURITY: an unverified guess is never written (see the file header).
func writeFixVerified(fam srcFamily, cand string) bool {
	switch fam {
	case famPython:
		if strings.ContainsAny(cand, "\t\f\v") {
			return false // the quick check does not judge such files, so it cannot verify them
		}
		_, msg := pyQuickCheck(cand)
		return msg == ""
	case famGo:
		fine, _ := goParses(cand)
		return fine
	case famJSON:
		return json.Valid([]byte(cand))
	case famC:
		_, breaks, others, ok := literalEscapes(fam, cand, false)
		return ok && breaks == 0 && others == 0
	case famShell:
		// A backslash outside quotes is ordinary shell (\$HOME), so only the line breaks are checked.
		_, breaks, _, ok := literalEscapes(fam, cand, false)
		first, _, _ := strings.Cut(cand, "\n")
		return ok && breaks == 0 && strings.HasPrefix(first, "#!") && !strings.Contains(first, `\n`)
	}
	return false
}

// writeSyntaxProblem returns a sentence for the model when the new text of a Python or Go file cannot parse, else
// "". Python is judged by pyQuickCheck (four line rules, never a valid file), Go by go/parser. JSON is not refused:
// files such as tsconfig.json hold comments on purpose; it is reported after the write instead.
func writeSyntaxProblem(p, text string) string {
	if writeGuardExempt(p) || len(text) > 1<<20 {
		return ""
	}
	const hint = " If you meant a line break: inside the JSON of the tool call a line break is written \\n, with ONE backslash."
	switch writeFamily(p) {
	case famPython:
		if line, msg := pyQuickCheck(text); msg != "" {
			out := "line " + itoa(line) + ": " + msg + "."
			if msg == pyMsgBackslash {
				out += hint
			}
			return out
		}
	case famGo:
		if fine, msg := goParses(text); !fine {
			out := msg + "."
			if _, breaks, _, ok := literalEscapes(famGo, text, !strings.Contains(text, "\n")); ok && breaks > 0 {
				out += hint
			}
			return out
		}
	}
	return ""
}

// agentWriteGuard is the guard's step before approval for one write_file call. It returns the arguments that will
// run (a copy when the text was fixed), how many line breaks the fix wrote, and a refusal sentence ("" = go on).
// Calls with base64 content, or with no text, pass unchanged.
func agentWriteGuard(args Map) (Map, int, string) {
	p, _ := args["path"].(string)
	text, isText := args["text"].(string)
	if p == "" || !isText || text == "" {
		return args, 0, ""
	}
	fixed, breaks := writeTextFix(p, text)
	if breaks > 0 {
		out := make(Map, len(args))
		for k, v := range args {
			out[k] = v
		}
		out["text"] = fixed
		args, text = out, fixed
	}
	if problem := writeSyntaxProblem(p, text); problem != "" {
		return args, 0, "the file was NOT written because its new text cannot parse: " + problem +
			" Fix the text and call write_file again with the whole file."
	}
	return args, breaks, ""
}

// agentWriteAfter adds the guard's findings to the result of a write_file call that succeeded: what the fix
// changed, JSON that is not valid, and the lint gate's diagnostics. It returns res itself when there is nothing
// to add; otherwise a copy (the node's answer is not modified in place).
//
// Parameters: c is the call as it ran (key, project, trust level, deadline, arguments); breaks is the number of
// line breaks the fix wrote (0 = none).
// SECURITY: the lint gate applies its own policy (GATEWAY_EDIT_LINT, GATEWAY_EXEC for this key); the notes are
// fixed sentences and numbers.
func (g *Gateway) agentWriteAfter(c *toolCall, res Map, breaks int) Map {
	p, _ := c.args["path"].(string)
	text, isText := c.args["text"].(string)
	st, _ := res["structured"].(Map)
	if p == "" || !isText || st == nil {
		return res
	}
	add := Map{}
	if breaks > 0 {
		add["text_fixed"] = itoa(breaks) + " line breaks arrived as the two characters backslash and n and were written as real line breaks. " +
			"Inside the JSON of a tool call a line break is written \\n, with ONE backslash."
	}
	if writeFamily(p) == famJSON && !writeGuardExempt(p) && !json.Valid([]byte(text)) {
		add["syntax_error"] = "The file was written, but it is not valid JSON. Write it again with the fix, unless it is meant to hold comments."
	}
	if d := g.editLint(c, "write_file", []string{p}); d != nil {
		add["diagnostics"] = d
	}
	if len(add) == 0 {
		return res
	}
	out, st2 := make(Map, len(res)), make(Map, len(st)+len(add))
	for k, v := range res {
		out[k] = v
	}
	for k, v := range st {
		st2[k] = v
	}
	for k, v := range add {
		st2[k] = v
	}
	out["structured"] = st2
	return out
}
