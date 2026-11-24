// Package flow reads, checks and converts a project's flow file (ADR-035,
// docs/features/universal-sandbox-and-flows-design.md section 6).
//
// A flow file tells the gateway how an agent run moves between a project's copies (universal,
// linux, windows, macos): which copies must pass, which stages run where, how copies sync, how
// conflicts end, which models and approvals apply, and the limits. It is accepted in four forms
// that all map to one schema (maintainer's answer S1, 2026-11-23):
//
//	A. P2P-AI.md with a YAML header between "---" lines (default; Markdown body = notes for the model)
//	B. P2P-AI.md with a TOML header between "+++" lines
//	C. .p2p-ai/flow.yaml (pure YAML; notes in the file named by "instructions")
//	D. .p2p-ai/flow.json (JSON; same "instructions" key)
//
// Inputs: the bytes of one flow file, read by the caller from the project's MAIN version only
// (never from a copy or a draft, design section 6.4). Outputs: a checked *Flow, or an *Error with
// a stable code and, where known, the key path and line.
//
// Trust boundary: the file is project content that a model may have written. Everything in it
// is untrusted input. SECURITY controls in this package:
//   - Size, depth, key-count and list-length limits before and after decoding (CWE-400, CWE-770).
//   - YAML: a node walk that refuses anchors, aliases, tags, merge keys and multiple documents,
//     so alias bombs cannot expand (CWE-776) and no custom type is ever built (CWE-502).
//   - TOML: date-time values are refused; duplicate keys are errors by the TOML specification.
//   - JSON: duplicate keys are found by a token walk and refused (no last-one-wins tricks).
//   - Allow-list schema: unknown keys, wrong types and out-of-range values are errors with the
//     key path (CWE-20); free text never reaches a shell (stage commands are argument lists,
//     CWE-78, CWE-88).
//   - Values that look like secrets are refused (CWE-798, CWE-312).
//   - Globs use a linear-time matcher, never regular expressions built from input (CWE-1333).
//   - The body / instructions are returned as plain text for the model and never change policy;
//     Effective (policy.go) only lets a file narrow the owner's and the gateway's settings
//     (CWE-15, CWE-269, NIST AC-6).
//
// Dependencies: go.yaml.in/yaml/v3 v3.0.6 (already used by the gateway; maintained fork of
// gopkg.in/yaml.v3) and github.com/pelletier/go-toml/v2 v2.4.3 (widely used, maintained TOML 1.0
// parser; OSV lookup 2026-11-24: no advisories). JSON uses the standard library.
package flow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	toml "github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// Format names one of the four accepted forms.
type Format string

const (
	FormatMarkdownYAML Format = "md-yaml" // A: P2P-AI.md, "---" header (default)
	FormatMarkdownTOML Format = "md-toml" // B: P2P-AI.md, "+++" header
	FormatYAML         Format = "yaml"    // C: .p2p-ai/flow.yaml
	FormatJSON         Format = "json"    // D: .p2p-ai/flow.json
)

// Limits on the input. They are deliberately small: a flow file is a few hundred bytes.
const (
	MaxFileBytes      = 256 << 10 // whole file including the Markdown body
	MaxSettingsBytes  = 32 << 10  // header (A, B) or whole settings file (C, D)
	MaxBodyBytes      = 128 << 10 // Markdown body / instructions text
	MaxDepth          = 8
	MaxKeys           = 256
	MaxListLen        = 64
	MaxStringBytes    = 4096
	MaxStages         = 16
	MaxRunArgs        = 32
	MaxRunBytes       = 4096
	MaxGlobLen        = 256
	MaxNameLen        = 128
	SupportedVersion  = 1
	defaultMarkdownNL = "\n"
)

// File names the gateway looks for at the project root (design 6.1). Named flows live in
// .p2p-ai/flows/<name>.{md,yaml,json}.
const (
	FileMarkdown = "P2P-AI.md"
	FileYAML     = ".p2p-ai/flow.yaml"
	FileJSON     = ".p2p-ai/flow.json"
)

// Error is a flow problem with a stable code for clients and models (design section 15).
type Error struct {
	Code    string   `json:"code"`            // flow_invalid, flow_too_large, flow_ambiguous, ...
	Path    string   `json:"path,omitempty"`  // key path such as "stages[1].run.linux"
	Line    int      `json:"line,omitempty"`  // 1-based line in the file when known
	Message string   `json:"message"`         // plain English, never echoes secret-like values
	Files   []string `json:"files,omitempty"` // for flow_ambiguous
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString(e.Code)
	if e.Path != "" {
		b.WriteString(" at ")
		b.WriteString(e.Path)
	}
	if e.Line > 0 {
		fmt.Fprintf(&b, " (line %d)", e.Line)
	}
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	return b.String()
}

func invalid(path string, line int, format string, args ...any) *Error {
	return &Error{Code: "flow_invalid", Path: path, Line: line, Message: fmt.Sprintf(format, args...)}
}

// AsError returns err as *Error when it is one.
func AsError(err error) (*Error, bool) {
	var fe *Error
	ok := errors.As(err, &fe)
	return fe, ok
}

// FormatForPath picks the format from a file name and, for Markdown, from the header fence.
//
// Security: only the three fixed names and .p2p-ai/flows/<name>.{md,yaml,json} are accepted; the
// caller has already validated the workspace path grammar (projects.go).
func FormatForPath(path string, data []byte) (Format, *Error) {
	switch {
	case strings.HasSuffix(path, ".md"):
		if bytes.HasPrefix(trimBOM(data), []byte("+++")) {
			return FormatMarkdownTOML, nil
		}
		return FormatMarkdownYAML, nil
	case strings.HasSuffix(path, ".yaml"):
		return FormatYAML, nil
	case strings.HasSuffix(path, ".json"):
		return FormatJSON, nil
	}
	return "", &Error{Code: "flow_invalid", Message: "unknown flow file type (use .md, .yaml or .json)"}
}

// Source picks the project's flow file from the paths present at the root (design 6.1: one source
// per project). It returns "" when none exists (the caller then uses the default preset) and
// flow_ambiguous when more than one exists, naming them.
//
// Security: fail closed. There is no precedence order a model could exploit by adding a second
// file that would silently win.
func Source(exists func(path string) bool) (string, *Error) {
	var found []string
	for _, p := range []string{FileMarkdown, FileYAML, FileJSON} {
		if exists(p) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", &Error{Code: "flow_ambiguous", Files: found,
		Message: "more than one flow file; keep one (the validate route can convert between formats)"}
}

// Parsed is a checked flow file plus its notes for the model.
type Parsed struct {
	Format Format `json:"format"`
	Flow   *Flow  `json:"flow"`
	// Body is the Markdown body (A, B). For C and D it is empty and Flow.Instructions names the
	// file the caller reads (as untrusted text) from the same main version.
	Body string `json:"body,omitempty"`
}

// Parse checks one flow file in the given format.
//
// Errors: *Error with code flow_too_large, flow_invalid or flow_version_unsupported.
func Parse(format Format, data []byte) (*Parsed, error) {
	if len(data) > MaxFileBytes {
		return nil, &Error{Code: "flow_too_large", Message: fmt.Sprintf("file is over %d bytes", MaxFileBytes)}
	}
	// SECURITY: settings are text; refuse invalid UTF-8 and NUL so later checks and logs see what
	// the user sees (CWE-20, CWE-116).
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, invalid("", 0, "file must be UTF-8 text without NUL bytes")
	}
	data = trimBOM(data)
	var (
		tree any
		body string
		err  error
		off  int // line offset of the header inside the file (Markdown forms)
		// lines maps key paths to 1-based file lines (YAML forms), so schema errors can say where.
		lines = map[string]int{}
	)
	switch format {
	case FormatMarkdownYAML, FormatMarkdownTOML:
		fence := "---"
		if format == FormatMarkdownTOML {
			fence = "+++"
		}
		var header string
		header, body, off, err = splitFrontMatter(string(data), fence)
		if err != nil {
			return nil, err
		}
		if format == FormatMarkdownYAML {
			tree, err = decodeYAML([]byte(header), off, lines)
		} else {
			tree, err = decodeTOML([]byte(header), off)
		}
	case FormatYAML:
		if len(data) > MaxSettingsBytes {
			return nil, &Error{Code: "flow_too_large", Message: fmt.Sprintf("settings are over %d bytes", MaxSettingsBytes)}
		}
		tree, err = decodeYAML(data, 0, lines)
	case FormatJSON:
		if len(data) > MaxSettingsBytes {
			return nil, &Error{Code: "flow_too_large", Message: fmt.Sprintf("settings are over %d bytes", MaxSettingsBytes)}
		}
		tree, err = decodeJSON(data)
	default:
		return nil, &Error{Code: "flow_invalid", Message: "unknown format"}
	}
	if err != nil {
		return nil, err
	}
	if len(body) > MaxBodyBytes {
		return nil, &Error{Code: "flow_too_large", Message: fmt.Sprintf("Markdown body is over %d bytes", MaxBodyBytes)}
	}
	if err := checkShape(tree, "", 0, new(int)); err != nil {
		return nil, err
	}
	f, err := fromTree(tree)
	if err != nil {
		return nil, withLine(err, lines)
	}
	if (format == FormatMarkdownYAML || format == FormatMarkdownTOML) && f.Instructions != "" {
		// The body already is the instructions; a second source would be ambiguous.
		return nil, invalid("instructions", 0, "not allowed in P2P-AI.md; write the notes in the Markdown body")
	}
	return &Parsed{Format: format, Flow: f, Body: strings.TrimLeft(body, "\r\n")}, nil
}

func trimBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) }

// splitFrontMatter returns the header between the first two fence lines, the body after it and
// the number of lines before the header's first line.
func splitFrontMatter(text, fence string) (header, body string, offset int, err error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, fence+"\n") {
		return "", "", 0, invalid("", 1, "P2P-AI.md must start with a %q header line", fence)
	}
	rest := text[len(fence)+1:]
	// The closing fence is a line that is exactly the fence.
	end := -1
	if strings.HasPrefix(rest, fence+"\n") || rest == fence {
		end = 0
	} else if i := strings.Index(rest, "\n"+fence+"\n"); i >= 0 {
		end = i + 1
	} else if strings.HasSuffix(rest, "\n"+fence) {
		end = len(rest) - len(fence)
	}
	if end < 0 {
		return "", "", 0, invalid("", 1, "the %q header is not closed", fence)
	}
	header = rest[:end]
	if len(header) > MaxSettingsBytes {
		return "", "", 0, &Error{Code: "flow_too_large", Message: fmt.Sprintf("header is over %d bytes", MaxSettingsBytes)}
	}
	after := end + len(fence)
	if after < len(rest) {
		body = rest[after+1:]
	}
	return header, body, 1, nil
}

// decodeYAML decodes one YAML document into a plain tree (map[string]any, []any, string, int64,
// bool, float64, nil) after refusing every YAML feature the schema does not need.
func decodeYAML(data []byte, lineOff int, lines map[string]int) (any, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return map[string]any{}, nil
		}
		return nil, invalid("", 0, "YAML: %s", sanitizeParserMessage(err.Error()))
	}
	// SECURITY: exactly one document; a second one could hide settings from reviewers.
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, invalid("", extra.Line+lineOff, "only one YAML document is allowed")
	} else if !errors.Is(err, io.EOF) {
		return nil, invalid("", 0, "YAML: %s", sanitizeParserMessage(err.Error()))
	}
	tree, err := yamlNode(&doc, "", lineOff)
	if err == nil && lines != nil {
		yamlLines(&doc, "", lineOff, lines)
	}
	return tree, err
}

// yamlLines records the line of every key and list item of an already checked document.
func yamlLines(n *yaml.Node, path string, lineOff int, out map[string]int) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) > 0 {
			yamlLines(n.Content[0], path, lineOff, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			child := joinPath(path, n.Content[i].Value)
			out[child] = n.Content[i].Line + lineOff
			yamlLines(n.Content[i+1], child, lineOff, out)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			child := fmt.Sprintf("%s[%d]", path, i)
			out[child] = c.Line + lineOff
			yamlLines(c, child, lineOff, out)
		}
	}
}

// withLine fills in the line of a schema error from the key path, using the nearest parent key
// that has a known line (for example "stages[1].on" when the error is about a value inside it).
func withLine(err error, lines map[string]int) error {
	fe, isFlow := AsError(err)
	if !isFlow || fe.Line > 0 || fe.Path == "" || len(lines) == 0 {
		return err
	}
	for p := fe.Path; p != ""; {
		if l, has := lines[p]; has {
			fe.Line = l
			return fe
		}
		cut := strings.LastIndexAny(p, ".[")
		if cut < 0 {
			break
		}
		p = p[:cut]
	}
	return fe
}

func yamlNode(n *yaml.Node, path string, lineOff int) (any, error) {
	line := n.Line + lineOff
	// SECURITY: no anchors, aliases or explicit tags (CWE-776 alias expansion, CWE-502 types).
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return nil, invalid(path, line, "YAML anchors and aliases are not allowed")
	}
	if n.Tag != "" && n.Style&yaml.TaggedStyle != 0 {
		return nil, invalid(path, line, "YAML tags are not allowed")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return map[string]any{}, nil
		}
		return yamlNode(n.Content[0], path, lineOff)
	case yaml.MappingNode:
		m := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind != yaml.ScalarNode || k.Tag == "!!merge" || k.Value == "<<" {
				return nil, invalid(path, k.Line+lineOff, "keys must be plain names (no merge keys)")
			}
			if k.Anchor != "" || (k.Tag != "" && k.Style&yaml.TaggedStyle != 0) {
				return nil, invalid(path, k.Line+lineOff, "YAML anchors and tags are not allowed")
			}
			child := joinPath(path, k.Value)
			if _, dup := m[k.Value]; dup {
				return nil, invalid(child, k.Line+lineOff, "duplicate key")
			}
			val, err := yamlNode(v, child, lineOff)
			if err != nil {
				return nil, err
			}
			m[k.Value] = val
		}
		return m, nil
	case yaml.SequenceNode:
		l := make([]any, 0, len(n.Content))
		for i, c := range n.Content {
			val, err := yamlNode(c, fmt.Sprintf("%s[%d]", path, i), lineOff)
			if err != nil {
				return nil, err
			}
			l = append(l, val)
		}
		return l, nil
	case yaml.ScalarNode:
		// Only the core schema's plain types; timestamps and binary are refused.
		switch n.Tag {
		case "!!str":
			return n.Value, nil
		case "!!null":
			return nil, nil
		case "!!bool", "!!int", "!!float":
			var v any
			if err := n.Decode(&v); err != nil {
				return nil, invalid(path, line, "bad value")
			}
			if i, ok := v.(int); ok {
				return int64(i), nil
			}
			return v, nil
		}
		return nil, invalid(path, line, "values of type %s are not allowed", strings.TrimPrefix(n.Tag, "!!"))
	}
	return nil, invalid(path, line, "unsupported YAML node")
}

// decodeTOML decodes a TOML document into a plain tree and refuses date-time values.
func decodeTOML(data []byte, lineOff int) (any, error) {
	var m map[string]any
	dec := toml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&m); err != nil {
		var de *toml.DecodeError
		if errors.As(err, &de) {
			row, _ := de.Position()
			return nil, invalid("", row+lineOff, "TOML: %s", sanitizeParserMessage(de.Error()))
		}
		return nil, invalid("", 0, "TOML: %s", sanitizeParserMessage(err.Error()))
	}
	if m == nil {
		m = map[string]any{}
	}
	return normalizeTOML(m, "")
}

func normalizeTOML(v any, path string) (any, error) {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, c := range t {
			n, err := normalizeTOML(c, joinPath(path, k))
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case []any:
		out := make([]any, 0, len(t))
		for i, c := range t {
			n, err := normalizeTOML(c, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		return out, nil
	case []map[string]any:
		out := make([]any, 0, len(t))
		for i, c := range t {
			n, err := normalizeTOML(c, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		return out, nil
	case string, bool, int64, float64, nil:
		return t, nil
	case time.Time, toml.LocalDate, toml.LocalDateTime, toml.LocalTime:
		return nil, invalid(path, 0, "date and time values are not allowed")
	}
	return nil, invalid(path, 0, "unsupported TOML value")
}

// decodeJSON decodes JSON into a plain tree, refusing duplicate keys and trailing data.
func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := jsonValue(dec, "", 0)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, invalid("", 0, "JSON: extra data after the object")
	}
	return v, nil
}

func jsonValue(dec *json.Decoder, path string, depth int) (any, error) {
	if depth > MaxDepth+1 {
		return nil, invalid(path, 0, "nested too deeply (at most %d levels)", MaxDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, invalid(path, 0, "JSON: %s", sanitizeParserMessage(err.Error()))
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			m := map[string]any{}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, invalid(path, 0, "JSON: %s", sanitizeParserMessage(err.Error()))
				}
				k, _ := kt.(string)
				child := joinPath(path, k)
				if _, dup := m[k]; dup {
					return nil, invalid(child, 0, "duplicate key")
				}
				v, err := jsonValue(dec, child, depth+1)
				if err != nil {
					return nil, err
				}
				m[k] = v
			}
			if _, err := dec.Token(); err != nil {
				return nil, invalid(path, 0, "JSON: %s", sanitizeParserMessage(err.Error()))
			}
			return m, nil
		case '[':
			var l []any
			for dec.More() {
				v, err := jsonValue(dec, fmt.Sprintf("%s[%d]", path, len(l)), depth+1)
				if err != nil {
					return nil, err
				}
				l = append(l, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, invalid(path, 0, "JSON: %s", sanitizeParserMessage(err.Error()))
			}
			if l == nil {
				l = []any{}
			}
			return l, nil
		}
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i, nil
		}
		f, err := t.Float64()
		if err != nil {
			return nil, invalid(path, 0, "bad number")
		}
		return f, nil
	case string, bool, nil:
		return t, nil
	}
	return nil, invalid(path, 0, "unexpected JSON token")
}

// checkShape enforces depth, key count, list length and string size on the decoded tree.
func checkShape(v any, path string, depth int, keys *int) error {
	if depth > MaxDepth {
		return invalid(path, 0, "nested too deeply (at most %d levels)", MaxDepth)
	}
	switch t := v.(type) {
	case map[string]any:
		*keys += len(t)
		if *keys > MaxKeys {
			return invalid(path, 0, "too many keys (at most %d)", MaxKeys)
		}
		for k, c := range t {
			if len(k) > MaxNameLen {
				return invalid(path, 0, "key name too long")
			}
			if err := checkShape(c, joinPath(path, k), depth+1, keys); err != nil {
				return err
			}
		}
	case []any:
		if len(t) > MaxListLen {
			return invalid(path, 0, "list too long (at most %d entries)", MaxListLen)
		}
		for i, c := range t {
			if err := checkShape(c, fmt.Sprintf("%s[%d]", path, i), depth+1, keys); err != nil {
				return err
			}
		}
	case string:
		if len(t) > MaxStringBytes {
			return invalid(path, 0, "value too long (at most %d bytes)", MaxStringBytes)
		}
	}
	return nil
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// sanitizeParserMessage keeps parser errors short and on one line, so a crafted file cannot
// inject log lines or echo long content (CWE-117, CWE-209).
func sanitizeParserMessage(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}
