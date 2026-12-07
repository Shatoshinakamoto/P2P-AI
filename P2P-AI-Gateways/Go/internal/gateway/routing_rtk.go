package gateway

// routing_rtk.go — ADR-039 M9 (plan section 5b.2): RTK-style tool-output compression and duplicate-block removal for
// combos with "rtk": true (routing_setup.go). The idea is 9Router's RTK (MIT, credited; no code copied): agent loops
// resend long tool outputs (diffs, grep hits, directory listings, test logs) on every turn, and most of those bytes are
// colour codes, repeated lines and the same skill/system block sent again. Removing them before the prompt leaves the
// owner's computer saves node time and context without changing what the model is asked.
//
// What it changes (and only this):
//   - messages with role "tool": ANSI escape sequences removed, trailing spaces trimmed, runs of 3 or more identical
//     lines collapsed to one line plus a marker, and outputs still longer than the combo's rtk_max_tool_chars cut in
//     the middle (head 60 %, tail 40 %) with a marker that says how much was left out;
//   - messages with role "system" or "tool" whose whole text equals an EARLIER such message: the text is replaced by a
//     short marker (skill-block dedup). The first copy always stays.
//
// User and assistant messages are never touched, nor non-text content (pictures, parts lists).
//
// Inputs: the request's messages (untrusted client data). Output: a new slice (the input is not modified) and the
// number of characters saved.
// Security controls: linear-time work only (one regexp without backtracking, Go's RE2 engine, so no ReDoS, CWE-1333);
// markers are fixed texts plus numbers, never message text (no injection of new instructions, OWASP LLM01); hashing
// for dedup uses SHA-256 (no collisions to steer which block is dropped, CWE-328).
// Dependencies: Go standard library only.

import (
	"crypto/sha256"
	"regexp"
	"strconv"
	"strings"
)

// ansiRe matches CSI and OSC escape sequences (colours, cursor moves, titles). RE2: linear time (CWE-1333).
var ansiRe = regexp.MustCompile(`\x1b(?:\[[0-9;?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)

// rtkCompress returns msgs with tool outputs compressed and repeated system/tool blocks replaced, and the number of
// characters saved. maxTool is the cap for one tool output after compression.
func rtkCompress(msgs []Map, maxTool int) ([]Map, int) {
	out := make([]Map, len(msgs))
	seen := map[[32]byte]int{}
	saved := 0
	for i, m := range msgs {
		role, _ := m["role"].(string)
		text, isText := m["content"].(string)
		if !isText || (role != "tool" && role != "system") {
			out[i] = m
			continue
		}
		nt := text
		if role == "tool" {
			nt = compressToolText(text, maxTool)
		}
		h := sha256.Sum256([]byte(nt))
		if j, dup := seen[h]; dup && len(nt) > 64 {
			nt = "[same text as earlier message " + strconv.Itoa(j+1) + "; left out by the gateway's RTK]"
		} else {
			seen[h] = i
		}
		if nt == text {
			out[i] = m
			continue
		}
		saved += len(text) - len(nt)
		cp := make(Map, len(m))
		for k, v := range m {
			cp[k] = v
		}
		cp["content"] = nt
		out[i] = cp
	}
	return out, saved
}

// compressToolText applies the tool-output steps to one text.
func compressToolText(s string, maxChars int) string {
	s = ansiRe.ReplaceAllString(s, "")
	lines := strings.Split(s, "\n")
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(lines); {
		l := strings.TrimRight(lines[i], " \t\r")
		j := i + 1
		for j < len(lines) && strings.TrimRight(lines[j], " \t\r") == l {
			j++
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l)
		if n := j - i; n >= 3 {
			b.WriteString("\n[previous line repeated " + strconv.Itoa(n-1) + " more times]")
		} else if n == 2 {
			b.WriteByte('\n')
			b.WriteString(l)
		}
		i = j
	}
	out := b.String()
	if maxChars <= 0 || len(out) <= maxChars {
		return out
	}
	head := maxChars * 6 / 10
	tail := maxChars - head
	// Cut on UTF-8 boundaries so the result stays valid text.
	for head > 0 && !utf8Start(out[head]) {
		head--
	}
	ts := len(out) - tail
	for ts < len(out) && !utf8Start(out[ts]) {
		ts++
	}
	omitted := ts - head
	return out[:head] + "\n[... " + strconv.Itoa(omitted) + " characters of tool output left out by the gateway's RTK ...]\n" + out[ts:]
}

// utf8Start reports whether b starts a UTF-8 sequence (is not a continuation byte).
func utf8Start(b byte) bool { return b&0xC0 != 0x80 }
