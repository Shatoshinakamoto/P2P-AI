// Package uploads implements resumable, quota-bounded upload sessions for the Go gateway
// (docs/GO_FILE_AGENT_HERMES_API.md section 4, docs/features/upload-sessions.md).
//
// This file holds the file-type policy: an allow-list of file extensions, each bound to
// the content types that byte sniffing must agree with.
//
// Inputs: a client-supplied (already sanitized) display filename and the first bytes of
// the assembled file. Output: the canonical media type to store, or ErrType.
//
// SECURITY:
//   - Allow-list, not deny-list (CLAUDE.md section 3, OWASP ASVS V12.1, CWE-434). An
//     extension the table does not know can never be enabled by configuration.
//   - The extension alone is never trusted: net/http's content sniffer (WHATWG MIME
//     sniffing) must agree, so a PE/ELF binary renamed to .txt or an HTML page renamed to
//     .png is refused (CWE-434, CWE-646).
//   - HTML, SVG, XML and script-bearing office formats are deliberately absent. Files are
//     always served as attachments with nosniff, but leaving active content out removes the
//     stored-XSS path entirely if a future client ever renders a file inline (CWE-79).
//
// Dependencies: Go standard library only (net/http for DetectContentType).
package uploads

import (
	"fmt"
	"net/http"
	"path"
	"sort"
	"strings"
)

// typeRule binds one extension to the sniffed type it must match and the media type stored.
type typeRule struct {
	// sniff is the media type (without parameters) http.DetectContentType must return.
	sniff string
	// canonical is the media type recorded for the file and sent on download.
	canonical string
}

// knownTypes is the complete set of extensions this gateway can ever accept. Text and
// source files sniff as text/plain (the sniffer has no JSON/CSV/Markdown signature), which
// still proves the bytes are text and not a binary in disguise.
var knownTypes = map[string]typeRule{
	".txt":   {"text/plain", "text/plain; charset=utf-8"},
	".md":    {"text/plain", "text/markdown; charset=utf-8"},
	".csv":   {"text/plain", "text/csv; charset=utf-8"},
	".tsv":   {"text/plain", "text/tab-separated-values; charset=utf-8"},
	".json":  {"text/plain", "application/json"},
	".jsonl": {"text/plain", "application/jsonl"},
	".yaml":  {"text/plain", "application/yaml"},
	".yml":   {"text/plain", "application/yaml"},
	".toml":  {"text/plain", "application/toml"},
	".ini":   {"text/plain", "text/plain; charset=utf-8"},
	".log":   {"text/plain", "text/plain; charset=utf-8"},
	".py":    {"text/plain", "text/x-python; charset=utf-8"},
	".go":    {"text/plain", "text/x-go; charset=utf-8"},
	".rs":    {"text/plain", "text/x-rust; charset=utf-8"},
	".js":    {"text/plain", "text/plain; charset=utf-8"}, // never served as JavaScript
	".ts":    {"text/plain", "text/plain; charset=utf-8"},
	".c":     {"text/plain", "text/x-c; charset=utf-8"},
	".h":     {"text/plain", "text/x-c; charset=utf-8"},
	".cpp":   {"text/plain", "text/x-c++; charset=utf-8"},
	".hpp":   {"text/plain", "text/x-c++; charset=utf-8"},
	".java":  {"text/plain", "text/x-java; charset=utf-8"},
	".pdf":   {"application/pdf", "application/pdf"},
	".png":   {"image/png", "image/png"},
	".jpg":   {"image/jpeg", "image/jpeg"},
	".jpeg":  {"image/jpeg", "image/jpeg"},
	".gif":   {"image/gif", "image/gif"},
	".webp":  {"image/webp", "image/webp"},
	".zip":   {"application/zip", "application/zip"},
}

// KnownExtensions lists every extension the policy table supports, sorted.
func KnownExtensions() []string {
	out := make([]string, 0, len(knownTypes))
	for ext := range knownTypes {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

// Policy is an immutable extension allow-list. The zero value refuses everything.
type Policy struct {
	allowed map[string]typeRule
}

// NewPolicy builds a policy from extensions such as ".txt" or "pdf".
//
// Parameters: exts — extensions to enable; empty enables every known extension.
// Returns an error naming the first extension the built-in table does not know.
//
// SECURITY: configuration can only narrow the built-in table, never widen it, so a typo or
// a malicious environment variable cannot enable an unvetted type (deny by default).
func NewPolicy(exts []string) (*Policy, error) {
	p := &Policy{allowed: map[string]typeRule{}}
	if len(exts) == 0 {
		for ext, rule := range knownTypes {
			p.allowed[ext] = rule
		}
		return p, nil
	}
	for _, raw := range exts {
		ext := strings.ToLower(strings.TrimSpace(raw))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		rule, ok := knownTypes[ext]
		if !ok {
			return nil, fmt.Errorf("unsupported upload extension %q (supported: %s)", ext, strings.Join(KnownExtensions(), ","))
		}
		p.allowed[ext] = rule
	}
	if len(p.allowed) == 0 {
		return nil, fmt.Errorf("upload extension allow-list is empty")
	}
	return p, nil
}

// Extensions returns the enabled extensions, sorted (for documentation and /v1/capabilities).
func (p *Policy) Extensions() []string {
	out := make([]string, 0, len(p.allowed))
	for ext := range p.allowed {
		out = append(out, ext)
	}
	sort.Strings(out)
	return out
}

// AllowsName reports whether filename's extension is enabled. Used to refuse an upload
// session at creation time, before any bytes are transferred.
func (p *Policy) AllowsName(filename string) bool {
	_, ok := p.allowed[strings.ToLower(path.Ext(filename))]
	return ok
}

// Check validates a file's type from its name and leading bytes.
//
// Parameters: filename — sanitized display name; head — the first bytes of the content
// (http.DetectContentType reads at most 512).
// Returns the canonical media type, or an error wrapping ErrType.
//
// SECURITY: both the extension and the sniffed content must match the same allow-list
// rule (CWE-434). An empty head sniffs as text/plain and is accepted only for text types.
func (p *Policy) Check(filename string, head []byte) (string, error) {
	ext := strings.ToLower(path.Ext(filename))
	rule, ok := p.allowed[ext]
	if !ok {
		return "", fmt.Errorf("%w: extension %q is not allowed", ErrType, ext)
	}
	sniffed := http.DetectContentType(head)
	base, _, _ := strings.Cut(sniffed, ";")
	if strings.TrimSpace(base) != rule.sniff {
		// SECURITY: do not echo the sniffed type back verbatim beyond its base name; it is
		// a fixed string from the standard library, so it is safe to include.
		return "", fmt.Errorf("%w: content looks like %s, not %s", ErrType, strings.TrimSpace(base), ext)
	}
	return rule.canonical, nil
}
