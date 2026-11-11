// py_quick.go -- a small check of Python source that needs no interpreter and no sandbox.
//
// Purpose (docs/features/edit-toolkit.md, "The write guard"): in the Autopilot evals of 2026-11-11 a 7B model broke
// Python files in two ways and never recovered: a line break written as the two characters backslash and n outside
// a string ("unexpected character after line continuation character"), and a body that was not indented
// ("expected an indented block"). Both are properties of the lines of a file, so the gateway can see them itself
// and answer the model before the file is written, also where no sandbox runs.
//
// What it checks, and nothing else:
//   - a backslash outside a string or comment that is not followed by a line break;
//   - a line indented deeper than the line before it, when that line did not end with ":" ("unexpected indent");
//   - a line that ended with ":" and is not followed by a deeper line ("expected an indented block");
//   - a line indented less than the line before, to a depth no enclosing block has ("unindent does not match").
//
// It is NOT a Python parser. A file that passes can still be invalid; the lint gate (edit_lint.go) finds the rest.
//
// Design rule: never report a file Python accepts. Where the rules of Python need knowledge this scanner does not
// have (tabs in indentation, form feeds), it reports nothing. Tested against Python's own standard library
// (py_quick_test.go: every file `compile()` accepts must pass here).
//
// Inputs / trust boundary: text written by a model (untrusted). Output: a line number and one of four fixed
// messages; no text of the file is echoed (OWASP LLM01). One pass, no recursion, no regular expressions (CWE-400,
// CWE-1333).
//
// Dependencies: standard library only.
package gateway

import "strings"

const (
	pyMsgBackslash = "unexpected character after a backslash outside a string"
	pyMsgIndent    = "unexpected indent"
	pyMsgBlock     = "expected an indented block after the line that ends with ':'"
	pyMsgUnindent  = "unindent does not match any outer indentation level"
)

// pyQuickCheck returns (0, "") when src shows none of the four problems, else the 1-based line and the message.
//
// How it reads the text: like Python's tokenizer it tracks strings (single, double, triple quoted; a backslash
// inside a string hides the next character), comments, open brackets and backslash line continuations, so it knows
// where a logical line starts and what its last token is. Only the first line of a logical line counts for
// indentation.
func pyQuickCheck(src string) (int, string) {
	// Form feed and vertical tab reset or confuse Python's column count; leave such files to the real checker.
	if strings.ContainsAny(src, "\f\v") {
		return 0, ""
	}
	n := len(src)
	indents := []int{0} // open indentation levels, as in Python's tokenizer
	depth := 0          // open ( [ {
	line := 1           // current physical line
	atStart := true     // at the start of a logical line
	prevColon := false  // the logical line before ended with ':'
	lastSig := byte(0)  // last significant byte of the current logical line
	i := 0
	for i < n {
		if atStart {
			j, col := i, 0
			for j < n && (src[j] == ' ' || src[j] == '\t') {
				if src[j] == '\t' {
					// Python compares tabs and spaces by its own rules (TabError); not judged here.
					return 0, ""
				}
				col++
				j++
			}
			if j >= n {
				break
			}
			switch src[j] {
			case '\n': // blank line: no effect on blocks
				i, line = j+1, line+1
				continue
			case '\r':
				i = j + 1
				continue
			case '#': // comment-only line: no effect on blocks
				k := strings.IndexByte(src[j:], '\n')
				if k < 0 {
					i = n
				} else {
					i, line = j+k+1, line+1
				}
				continue
			}
			top := indents[len(indents)-1]
			switch {
			case col > top:
				if !prevColon {
					return line, pyMsgIndent
				}
				indents = append(indents, col)
			case prevColon:
				return line, pyMsgBlock
			case col < top:
				for len(indents) > 1 && indents[len(indents)-1] > col {
					indents = indents[:len(indents)-1]
				}
				if indents[len(indents)-1] != col {
					return line, pyMsgUnindent
				}
			}
			atStart, prevColon, lastSig, i = false, false, 0, j
			continue
		}
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
			if depth == 0 { // the logical line ends here
				prevColon, atStart = lastSig == ':', true
			}
		case c == '\\':
			switch {
			case i+1 < n && src[i+1] == '\n': // line continuation: the logical line goes on
				i, line = i+2, line+1
			case i+2 < n && src[i+1] == '\r' && src[i+2] == '\n':
				i, line = i+3, line+1
			case i+1 >= n: // a backslash as the last byte: left to the real checker
				i++
			default:
				return line, pyMsgBackslash
			}
		case c == '#': // comment: up to, not including, the line break
			k := strings.IndexByte(src[i:], '\n')
			if k < 0 {
				i = n
			} else {
				i += k
			}
		case c == '"' || c == '\'':
			end, added, ok := pySkipString(src, i, 0)
			if !ok {
				return 0, "" // nested deeper than this check follows: judge nothing
			}
			i, line, lastSig = end, line+added, '"'
		case c == '(' || c == '[' || c == '{':
			depth++
			lastSig = c
			i++
		case c == ')' || c == ']' || c == '}':
			if depth > 0 {
				depth--
			}
			lastSig = c
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		default:
			lastSig = c
			i++
		}
	}
	// The file ends right after a line that opened a block.
	if depth == 0 && ((atStart && prevColon) || (!atStart && lastSig == ':')) {
		return line, pyMsgBlock
	}
	return 0, ""
}

// pyMaxNesting bounds how deep strings may sit inside the replacement fields of other strings; deeper text is not
// judged (CWE-674: no unbounded recursion on untrusted input).
const pyMaxNesting = 6

// pyStringIsF reports whether the string whose opening quote is at src[i] has an f or t prefix (f"", rf”, T"").
// Since Python 3.12 the replacement fields of such strings may hold other strings with the same quote character,
// so they need their own scanner. Letters that end a name or keyword (`x if'a'else y`) are not a prefix.
func pyStringIsF(src string, i int) bool {
	k, isF := i, false
	for k > 0 && i-k < 3 && strings.IndexByte("rRbBuUfFtT", src[k-1]) >= 0 {
		k--
		isF = isF || strings.IndexByte("fFtT", src[k]) >= 0
	}
	if k > 0 {
		if c := src[k-1]; c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 {
			return false
		}
	}
	return isF
}

// pySkipString returns the index after the string literal that starts at src[i] (a quote), how many line breaks it
// holds, and false when the text nests deeper than pyMaxNesting (the caller then judges nothing). A string that is
// not closed on its line ends at the line break (single and double quoted) or at the end of the text (triple
// quoted); that is an error in Python, but one this check leaves to the real checker.
func pySkipString(src string, i, level int) (int, int, bool) {
	if level > pyMaxNesting {
		return len(src), 0, false
	}
	n, q, lines := len(src), src[i], 0
	isF := pyStringIsF(src, i)
	triple := i+2 < n && src[i+1] == q && src[i+2] == q
	j := i + 1
	if triple {
		j = i + 3
	}
	for j < n {
		switch {
		case src[j] == '\\': // hides the next character, also in raw strings
			if j+1 < n && src[j+1] == '\n' {
				lines++
			}
			j += 2
		case src[j] == '\n':
			if !triple {
				return j, lines, true // not closed on its line: resume at the line break
			}
			lines++
			j++
		case src[j] == q:
			if !triple {
				return j + 1, lines, true
			}
			if j+2 < n && src[j+1] == q && src[j+2] == q {
				return j + 3, lines, true
			}
			j++
		case isF && src[j] == '{':
			if j+1 < n && src[j+1] == '{' { // "{{" is a literal brace
				j += 2
				continue
			}
			end, added, ok := pySkipField(src, j+1, level)
			if !ok {
				return n, lines, false
			}
			j, lines = end, lines+added
		default:
			j++
		}
	}
	return n, lines, true
}

// pySkipField returns the index after the "}" that closes the replacement field whose expression starts at src[i],
// and the line breaks inside it. In the expression, quotes open nested strings and brackets nest; after a ":"
// outside brackets comes the format spec, where quotes are plain characters and "{" opens a nested field.
func pySkipField(src string, i, level int) (int, int, bool) {
	n, lines, brackets, spec := len(src), 0, 0, false
	j := i
	for j < n {
		c := src[j]
		switch {
		case c == '\n':
			lines++
			j++
		case spec && c == '{':
			end, added, ok := pySkipField(src, j+1, level+1)
			if !ok {
				return n, lines, false
			}
			j, lines = end, lines+added
		case c == '}':
			if spec || brackets == 0 {
				return j + 1, lines, true
			}
			brackets--
			j++
		case spec:
			j++
		case c == '"' || c == '\'':
			end, added, ok := pySkipString(src, j, level+1)
			if !ok {
				return n, lines, false
			}
			j, lines = end, lines+added
		case c == '(' || c == '[' || c == '{':
			brackets++
			j++
		case c == ')' || c == ']':
			if brackets > 0 {
				brackets--
			}
			j++
		case c == ':' && brackets == 0:
			spec = true
			j++
		case c == '\\':
			j += 2
		default:
			j++
		}
	}
	return n, lines, true
}
