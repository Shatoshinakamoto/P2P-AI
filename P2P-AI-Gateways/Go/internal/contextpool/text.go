// Package contextpool is the storage, chunking and lexical search of the gateway's context
// pool (docs/DECISIONS.md ADR-020, docs/features/context-pool.md).
//
// Purpose: a project's files are split into line-aligned chunks of about 1,200 tokens, each
// chunk gets term counts (a BM25 index) and each file a list of definitions (the outline).
// Everything is keyed by the file's SHA-256, so a new project version processes only the
// files that changed. The package holds no model calls and no HTTP; the gateway's glue
// (context_pool_api.go) adds roles, trust levels and routes.
//
// Inputs and trust boundaries: file bytes come from the project's stored files (untrusted
// content: any member, or a model with write tools, may have written them); queries come from
// API clients and models. The data on disk is derived from the files and has their
// sensitivity.
//
// SECURITY controls (standards are cited at the code that applies them):
//   - Bounded work: file size, line count, chunk count, terms per chunk and total bytes are
//     capped (CWE-400, CWE-770, NIST SC-5).
//   - Only valid UTF-8 text without NUL bytes is indexed, and only after its SHA-256 matched the
//     manifest's digest, so an index entry always describes the bytes its name says (CWE-345).
//   - Project folder names are 32 lower-case hex characters and file names are 64, checked
//     before any path is built (CWE-22).
//   - Files are written owner-only (0700 folders, 0600 files) and atomically (CWE-732, CWE-362).
//   - No file content goes into errors or logs (CWE-532, NIST AU-3).
//
// Dependencies: Go standard library only.
package contextpool

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of the chunker and tokenizer.
const (
	// TargetChunkBytes is about 1,200 tokens at 4 bytes a token (ADR-020).
	TargetChunkBytes = 4800
	// MaxChunkBytes is the hard cap of one chunk (a longer line is cut into segments first).
	MaxChunkBytes = 8192
	// MaxLineSegment is the longest piece of one line kept whole.
	MaxLineSegment = 2048
	// OverlapSegments is how many segments the next chunk repeats from the previous one.
	OverlapSegments = 3
	// MaxChunksPerFile and maxSegments bound the work for one file (CWE-400).
	MaxChunksPerFile = 1000
	maxSegments      = 200000
	// MaxTermsPerChunk bounds the distinct terms kept for one chunk.
	MaxTermsPerChunk = 4000
	maxTermLen       = 64
	maxWordRunes     = 128
	maxTokens        = 40000
	// MaxDefsPerFile bounds the definitions listed for one file.
	MaxDefsPerFile = 200
	// MaxImportsPerFile bounds the imports listed for one file (kind "import", slice T6).
	MaxImportsPerFile = 100
	// MaxTodosPerFile bounds the task markers (TODO, FIXME, HACK, XXX) listed for one file (kind "todo").
	MaxTodosPerFile = 50
	maxDefLine      = 300
)

// Errors of chunking.
var (
	ErrTooManyLines  = errors.New("contextpool: too many lines")
	ErrTooManyChunks = errors.New("contextpool: too many chunks")
)

// Chunk is one piece of a file: the byte range [Off, Off+Len) of the file, the lines it covers
// (1-based, inclusive) and its term counts.
type Chunk struct {
	N, Start, End, Off, Len int
	Terms                   int // total term count, the BM25 length
	TF                      map[string]int
}

// Def is a definition found by a simple pattern: Line is 1-based.
type Def struct {
	Line int    `json:"l"`
	Kind string `json:"k"`
	Name string `json:"n"`
}

type seg struct {
	line, off, n int
	blank        bool
}

// segments cuts data into line segments: one per line, or several for a line longer than
// MaxLineSegment (cut on character boundaries). A trailing CR is not part of a segment.
func segments(data []byte) ([]seg, error) {
	var out []seg
	line := 1
	for i := 0; i < len(data); {
		end, next := len(data), len(data)
		if j := bytes.IndexByte(data[i:], '\n'); j >= 0 {
			end, next = i+j, i+j+1
		}
		le := end
		if le > i && data[le-1] == '\r' {
			le--
		}
		if le == i {
			out = append(out, seg{line: line, off: i, blank: true})
		}
		for k := i; k < le; {
			e := min(k+MaxLineSegment, le)
			for e < le && !utf8.RuneStart(data[e]) {
				e-- // never cut inside a character (the text is valid UTF-8, so e > k)
			}
			out = append(out, seg{line: line, off: k, n: e - k, blank: len(bytes.TrimSpace(data[k:e])) == 0})
			k = e
		}
		if len(out) > maxSegments {
			// SECURITY: a file of millions of tiny lines is refused, not chunked (CWE-400).
			return nil, ErrTooManyLines
		}
		i = next
		line++
	}
	return out, nil
}

// SplitChunks splits valid UTF-8 text into line-aligned chunks of about TargetChunkBytes.
// A chunk ends after a blank line when one lies in its second half; the next chunk repeats the
// last OverlapSegments segments so a hit near a boundary keeps its context. Chunks that hold
// only whitespace are dropped. The second result is the number of lines of the file.
func SplitChunks(data []byte) ([]Chunk, int, error) {
	segs, err := segments(data)
	if err != nil {
		return nil, 0, err
	}
	lines := 0
	if len(segs) > 0 {
		lines = segs[len(segs)-1].line
	}
	var chunks []Chunk
	for start := 0; start < len(segs); {
		size, end, lastBlank := 0, start, -1
		for end < len(segs) {
			s := segs[end]
			if size > 0 && size+s.n+1 > MaxChunkBytes {
				break
			}
			size += s.n + 1
			end++
			if s.blank && size >= TargetChunkBytes/2 {
				lastBlank = end - 1
			}
			if size >= TargetChunkBytes {
				break
			}
		}
		cut := end
		if end < len(segs) && lastBlank >= start {
			cut = lastBlank + 1
		}
		first, last := segs[start], segs[cut-1]
		off, n := first.off, last.off+last.n-first.off
		if len(bytes.TrimSpace(data[off:off+n])) > 0 {
			if len(chunks) >= MaxChunksPerFile {
				return nil, 0, ErrTooManyChunks
			}
			tf, terms := termCounts(data[off : off+n])
			chunks = append(chunks, Chunk{N: len(chunks), Start: first.line, End: last.line, Off: off, Len: n, Terms: terms, TF: tf})
		}
		if cut >= len(segs) {
			break
		}
		if next := cut - OverlapSegments; next > start {
			start = next
		} else {
			start = cut
		}
	}
	return chunks, lines, nil
}

// termCounts tokenizes a chunk and counts the terms, keeping the MaxTermsPerChunk most useful
// ones (the first met; later new terms are counted in the length only).
func termCounts(b []byte) (map[string]int, int) {
	tf := map[string]int{}
	total := 0
	for _, t := range Tokens(string(b)) {
		total++
		if _, seen := tf[t]; seen || len(tf) < MaxTermsPerChunk {
			tf[t]++
		}
	}
	return tf, total
}

var stopwords = map[string]bool{"the": true, "an": true, "of": true, "to": true, "in": true, "is": true, "it": true,
	"and": true, "or": true, "on": true, "at": true, "by": true, "be": true, "as": true, "this": true, "that": true,
	"are": true, "was": true}

// Tokens splits text into lower-case terms. Identifiers are kept whole and also split at
// underscores, camelCase and letter/digit changes ("getUserID2" gives getuserid2, get, user,
// id; terms shorter than two characters are dropped). At most maxTokens terms are
// returned.
//
// SECURITY: the scan is linear, words and terms are length-capped, and the count is capped, so
// no input makes it slow or large (CWE-400, CWE-1333).
func Tokens(s string) []string {
	var out []string
	var word []rune
	emit := func() {
		if len(word) == 0 || len(out) >= maxTokens {
			word = word[:0]
			return
		}
		whole := strings.ToLower(string(word))
		parts := splitParts(word)
		add := func(t string) {
			if utf8.RuneCountInString(t) >= 2 && len(t) <= maxTermLen && !stopwords[t] && len(out) < maxTokens {
				out = append(out, t)
			}
		}
		add(whole)
		if len(parts) > 1 {
			for _, p := range parts {
				if p != whole {
					add(p)
				}
			}
		}
		word = word[:0]
	}
	for _, r := range s {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			if len(word) < maxWordRunes {
				word = append(word, r)
			}
			continue
		}
		emit()
	}
	emit()
	return out
}

// splitParts cuts one word at underscores, lower-to-upper changes, an upper-case run before a
// capitalized word, and letter/digit changes.
func splitParts(w []rune) []string {
	var parts []string
	start := 0
	flush := func(end int) {
		if end > start {
			p := strings.ToLower(strings.Trim(string(w[start:end]), "_"))
			if p != "" {
				parts = append(parts, p)
			}
		}
		start = end
	}
	for i := 1; i < len(w); i++ {
		p, c := w[i-1], w[i]
		switch {
		case c == '_' || p == '_':
			flush(i)
		case unicode.IsLower(p) && unicode.IsUpper(c):
			flush(i)
		case unicode.IsUpper(p) && unicode.IsUpper(c) && i+1 < len(w) && unicode.IsLower(w[i+1]):
			flush(i)
		case unicode.IsDigit(p) != unicode.IsDigit(c):
			flush(i)
		}
	}
	flush(len(w))
	return parts
}

// ---- definitions (the outline's tier 0)

type defPattern struct {
	re         *regexp.Regexp
	kind, name int // capture group numbers; kind 0 means the fixed kind in fixed
	fixed      string
}

var (
	goDefs = []defPattern{
		{regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)`), 0, 1, "func"},
		{regexp.MustCompile(`^type\s+([A-Za-z_]\w*)\s+(struct|interface)\b`), 2, 1, ""},
	}
	pyDefs = []defPattern{{regexp.MustCompile(`^\s{0,4}(?:async\s+)?(def|class)\s+([A-Za-z_]\w*)`), 1, 2, ""}}
	jsDefs = []defPattern{{regexp.MustCompile(`^\s{0,2}(?:export\s+)?(?:default\s+)?(?:async\s+)?(function|class|interface|enum|type)\s+([A-Za-z_$][\w$]*)`), 1, 2, ""}}
	rsDefs = []defPattern{{regexp.MustCompile(`^\s{0,4}(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(fn|struct|enum|trait|mod|impl)\s+([A-Za-z_]\w*)`), 1, 2, ""}}
	ooDefs = []defPattern{{regexp.MustCompile(`^\s{0,8}(?:[a-z]+\s+){0,4}(class|interface|enum|struct|record|trait|object)\s+([A-Za-z_]\w*)`), 1, 2, ""}}
	cDefs  = []defPattern{{regexp.MustCompile(`^(class|struct|enum|namespace)\s+([A-Za-z_]\w*)`), 1, 2, ""}}
	mdDefs = []defPattern{{regexp.MustCompile(`^#{1,3}\s+(.{1,80}?)\s*#*\s*$`), 0, 1, "heading"}}

	defsByExt = map[string][]defPattern{
		".go": goDefs, ".py": pyDefs, ".js": jsDefs, ".jsx": jsDefs, ".mjs": jsDefs, ".cjs": jsDefs, ".ts": jsDefs, ".tsx": jsDefs,
		".rs": rsDefs, ".java": ooDefs, ".cs": ooDefs, ".kt": ooDefs, ".scala": ooDefs, ".swift": ooDefs, ".php": ooDefs,
		".c": cDefs, ".h": cDefs, ".cc": cDefs, ".cpp": cDefs, ".hpp": cDefs, ".md": mdDefs,
	}
)

// importPats find the module a line imports (kind "import"); group 1 is the module. They are
// line patterns, so they miss multi-line forms.
var (
	importJS     = []*regexp.Regexp{regexp.MustCompile(`^\s{0,2}import\b.*?\bfrom\s+['"]([^'"]{1,200})['"]`), regexp.MustCompile(`^\s{0,2}import\s+['"]([^'"]{1,200})['"]`), regexp.MustCompile(`\brequire\(\s*['"]([^'"]{1,200})['"]\s*\)`)}
	importPy     = []*regexp.Regexp{regexp.MustCompile(`^\s{0,4}from\s+([\w.]{1,200})\s+import\b`), regexp.MustCompile(`^\s{0,4}import\s+([\w.]{1,200})`)}
	importRs     = []*regexp.Regexp{regexp.MustCompile(`^\s{0,4}(?:pub(?:\([^)]*\))?\s+)?use\s+([\w:]{1,200})`)}
	importJava   = []*regexp.Regexp{regexp.MustCompile(`^import\s+(?:static\s+)?([\w.]{1,200})`), regexp.MustCompile(`^using\s+(?:static\s+)?([\w.]{1,200})\s*;`)}
	importC      = []*regexp.Regexp{regexp.MustCompile(`^\s*#\s*include\s+[<"]([^>"]{1,200})[>"]`)}
	todoRe       = regexp.MustCompile(`(?:^|\s)(?://|#|--|/\*|\*|<!--)\s*(TODO|FIXME|HACK|XXX)\b[:\s]*(.{0,120})`)
	importGo1    = regexp.MustCompile(`^import\s+(?:[\w.]+\s+)?"([^"]{1,200})"`)
	importGoIn   = regexp.MustCompile(`^\s+(?:[\w.]+\s+)?"([^"]{1,200})"`)
	importsByExt = map[string][]*regexp.Regexp{
		".js": importJS, ".jsx": importJS, ".mjs": importJS, ".cjs": importJS, ".ts": importJS, ".tsx": importJS,
		".py": importPy, ".rs": importRs, ".java": importJava, ".kt": importJava, ".scala": importJava, ".cs": importJava,
		".c": importC, ".h": importC, ".cc": importC, ".cpp": importC, ".hpp": importC,
	}
)

// Ext returns the lower-case extension of the last path segment, with its dot ("" if none).
func Ext(path string) string {
	base := path[strings.LastIndexByte(path, '/')+1:]
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		return strings.ToLower(base[i:])
	}
	return ""
}

// FindDefs lists definitions (functions, types, classes, headings) found by simple line
// patterns for the file's language, at most MaxDefsPerFile. Patterns are RE2 (linear time) and
// lines over maxDefLine bytes are skipped. It is an outline aid, not a parser.
func FindDefs(path string, data []byte) []Def {
	// Package manifests list their dependencies (kind "dep", slice T10) instead of definitions.
	if IsManifest(path) {
		return findDeps(path, data)
	}
	ext := Ext(path)
	pats, imps := defsByExt[ext], importsByExt[ext]
	isGo := ext == ".go"
	if pats == nil {
		return nil
	}
	var defs []Def
	line, nDefs, nImps, nTodos, inGoBlock := 0, 0, 0, 0, false
	for i := 0; i < len(data) && (nDefs < MaxDefsPerFile || nImps < MaxImportsPerFile || nTodos < MaxTodosPerFile); {
		end := len(data)
		if j := bytes.IndexByte(data[i:], '\n'); j >= 0 {
			end = i + j
		}
		line++
		if l := bytes.TrimRight(data[i:end], "\r"); len(l) <= maxDefLine {
			// Imports (slice T6): kept apart from the definitions' limit.
			if nImps < MaxImportsPerFile {
				var mod []byte
				switch {
				case isGo && inGoBlock:
					if bytes.HasPrefix(l, []byte(")")) {
						inGoBlock = false
					} else if m := importGoIn.FindSubmatch(l); m != nil {
						mod = m[1]
					}
				case isGo:
					if bytes.HasPrefix(l, []byte("import (")) || bytes.Equal(bytes.TrimSpace(l), []byte("import(")) {
						inGoBlock = true
					} else if m := importGo1.FindSubmatch(l); m != nil {
						mod = m[1]
					}
				default:
					for _, re := range imps {
						if m := re.FindSubmatch(l); m != nil {
							mod = m[1]
							break
						}
					}
				}
				if mod != nil {
					defs = append(defs, Def{Line: line, Kind: "import", Name: string(mod)})
					nImps++
				}
			}
			// Task markers in comments (slice T7), also bounded on their own.
			if nTodos < MaxTodosPerFile {
				if m := todoRe.FindSubmatch(l); m != nil {
					text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(m[2])), "*/"))
					defs = append(defs, Def{Line: line, Kind: "todo", Name: strings.TrimSpace(string(m[1]) + ": " + text)})
					nTodos++
				}
			}
			for _, p := range pats {
				if nDefs >= MaxDefsPerFile {
					break
				}
				if m := p.re.FindSubmatch(l); m != nil {
					kind := p.fixed
					if p.kind > 0 {
						kind = string(m[p.kind])
					}
					defs = append(defs, Def{Line: line, Kind: kind, Name: string(m[p.name])})
					nDefs++
					break
				}
			}
		}
		i = end + 1
	}
	return defs
}
