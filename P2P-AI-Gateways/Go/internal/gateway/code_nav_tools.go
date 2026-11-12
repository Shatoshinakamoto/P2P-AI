// code_nav_tools.go -- the "code-nav" gateway toolkit (0.1.0): `find_definition`, which answers "which file and line
// defines this name?" in one call (guide: docs/features/code-nav.md).
//
// Purpose: small models often edit the wrong file because they never find where a function or class is defined
// (Autopilot eval rounds 4 and 5: the `two_files` task never opened util.py). context_symbols answers the same
// question from the context-pool index, but that index needs GATEWAY_CONTEXT_POOL and a build, and it can be older
// than the node copy. find_definition needs neither: it searches the node copy itself, so it is always as fresh as
// the files the model is editing, and its name says what it does.
//
// How it works: one search_text call on the node copy for the name (literal text, case-sensitive, at most
// codeNavMaxHits lines), then each matching line is tested against the definition patterns of its file type (the
// context pool's line patterns, contextpool.FindDefs, plus a few for variables, constants, methods and shell or
// PowerShell functions). Lines that define the name are returned as definitions; the rest only count as mentions.
// When nothing matches with the exact letter case, a second search without case finds definitions spelled
// differently and says so.
//
// Inputs / trust boundary: `name` (an identifier, optionally qualified with "." or "::"; only the last part is
// searched) and `path` (a folder, checked like every path argument) come from a client or a model. The node's
// answer (paths, line numbers, line previews) is node data and the file text is project content: both untrusted.
// Output: definitions as path, line, kind (function, method, class, type, variable, module, impl) and the line's text,
// marked untrusted like every tool result.
//
// SECURITY controls:
//   - Read class: no write, no execution (NIST AC-3, AC-6). Offered where search_text is; it runs only search_text.
//   - Arguments are allow-listed again here: the name must match codeNavNameRe (no spaces, no pattern syntax), so it
//     can neither widen the search nor inject into the patterns, which are fixed RE2 expressions (linear time, no
//     ReDoS, CWE-1333) run on one line of at most 200 characters (CWE-20, CWE-400).
//   - Every field of the node's answer is checked for type and size; a path must be a canonical workspace path,
//     a line a positive number; line text is cleaned of control characters and capped (CWE-20, CWE-117, CWE-150).
//   - Bounded work and output: at most two node calls, codeNavMaxHits lines read, codeNavMaxResults definitions,
//     5 mention samples (CWE-400, CWE-770).
//   - Failures the model can act on are tool errors with fixed codes and the gateway's own messages (CWE-209).
//
// Dependencies: internal/contextpool (the definition patterns), standard library.
package gateway

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/contextpool"
)

const (
	codeNavToolkitVersion = "0.1.0"
	// codeNavMaxHits is how many matching lines one search_text call may return (its own maximum).
	codeNavMaxHits = 200
	// codeNavMaxResults bounds the definitions returned; codeNavDefaultResults is used when the caller names none.
	codeNavMaxResults     = 50
	codeNavDefaultResults = 20
	// codeNavMaxText bounds the line text returned per definition (search_text previews are at most 200 characters).
	codeNavMaxText = 200
	// codeNavMaxSamples bounds the mention samples returned when no definition was found.
	codeNavMaxSamples = 5
)

var (
	// codeNavNameRe is an identifier, optionally qualified (pkg.Name, Class::method), at most 128 bytes. "$" for
	// JavaScript, "-" inside a name for shell and PowerShell functions, "?" and "!" at the end for Ruby.
	codeNavNameRe = regexp.MustCompile(`^[A-Za-z_$][\w$-]{0,63}[?!]?(?:(?:\.|::)[A-Za-z_$][\w$-]{0,63}[?!]?){0,3}$`)
	// codeNavExtra are definition forms the context pool's outline leaves out. Group 1 is the name; the kind is one
	// of the words of codeNavKinds' values plus "variable", "method" and "function".
	codeNavExtra = map[string][]codeNavPattern{
		".go": {{regexp.MustCompile(`^(?:var|const)\s+([A-Za-z_]\w*)`), "variable"},
			{regexp.MustCompile(`^type\s+([A-Za-z_]\w*)\b`), "type"}},
		".py": {{regexp.MustCompile(`^([A-Za-z_]\w*)\s*(?::[^=]{1,80})?=(?:[^=]|$)`), "variable"}},
		".js": codeNavJS, ".jsx": codeNavJS, ".mjs": codeNavJS, ".cjs": codeNavJS, ".ts": codeNavJS, ".tsx": codeNavJS,
		".rs": {{regexp.MustCompile(`^\s{0,4}(?:pub(?:\([^)]*\))?\s+)?(?:const|static)\s+([A-Za-z_]\w*)`), "variable"},
			{regexp.MustCompile(`^\s{0,4}(?:pub(?:\([^)]*\))?\s+)?type\s+([A-Za-z_]\w*)`), "type"}},
		".java": codeNavOO, ".cs": codeNavOO, ".kt": codeNavOO, ".scala": codeNavOO,
		".rb": {{regexp.MustCompile(`^\s{0,4}def\s+(?:self\.)?([A-Za-z_]\w*[?!]?)`), "function"},
			{regexp.MustCompile(`^\s{0,4}(?:class|module)\s+([A-Za-z_]\w*)`), "class"}},
		".sh": codeNavShell, ".bash": codeNavShell,
		".ps1":  {{regexp.MustCompile(`(?i)^\s{0,4}function\s+([A-Za-z_][\w-]*)`), "function"}},
		".psm1": {{regexp.MustCompile(`(?i)^\s{0,4}function\s+([A-Za-z_][\w-]*)`), "function"}},
	}
	codeNavJS = []codeNavPattern{{regexp.MustCompile(`^\s{0,2}(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)`), "variable"},
		{regexp.MustCompile(`^\s{2,4}(?:static\s+)?(?:async\s+)?([A-Za-z_$][\w$]*)\s*\([^)]{0,120}\)\s*\{`), "method"}}
	codeNavOO = []codeNavPattern{{regexp.MustCompile(
		`^\s{0,8}(?:(?:public|private|protected|internal|static|final|abstract|override|virtual|synchronized|suspend|fun|def)\s+){1,4}(?:[\w<>\[\],.?]+\s+)?([A-Za-z_]\w*)\s*[(<]`), "method"}}
	codeNavShell = []codeNavPattern{{regexp.MustCompile(`^\s{0,4}(?:function\s+)?([A-Za-z_][\w-]*)\s*\(\)\s*\{?`), "function"},
		{regexp.MustCompile(`^\s{0,4}function\s+([A-Za-z_][\w-]*)\s*\{?\s*$`), "function"}}
	// codeNavJSKeywords are words the JavaScript method pattern can match that are not methods.
	codeNavJSKeywords = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true}
	// codeNavSkipKinds are entries of FindDefs that are not definitions of a name.
	codeNavSkipKinds = map[string]bool{"import": true, "todo": true, "dep": true, "heading": true}
	// codeNavKinds maps the language words of FindDefs to the few kinds find_definition reports, so a small model
	// sees the same word for a Python def, a Go func and a Rust fn. Words not listed are reported as they are.
	codeNavKinds = map[string]string{"def": "function", "func": "function", "fn": "function", "function": "function",
		"struct": "type", "interface": "type", "enum": "type", "trait": "type", "record": "type", "object": "type",
		"type": "type", "class": "class", "mod": "module", "namespace": "module", "impl": "impl"}
)

// codeNavPattern is one extra definition form: re's group 1 is the name, kind is reported for it.
type codeNavPattern struct {
	re   *regexp.Regexp
	kind string
}

func init() {
	tools := []workspaceTool{{Name: "find_definition", PathArgs: []string{"path"}, RootOK: map[string]bool{"path": true},
		Desc: "Find where a function, class, method, type, variable or constant is defined: returns the file, line and kind " +
			"of each definition of the name in the workspace. Use it to find the code to fix or change, then read_file " +
			"at that path. Works on the current files (no index needed).",
		Params: Map{"type": "object", "additionalProperties": false, "required": []string{"name"}, "properties": Map{
			"name": Map{"type": "string", "minLength": 1, "maxLength": 128,
				"description": "The name, for example parse_args, Calculator or utils.slugify (the part after the last dot is searched)."},
			"path":        Map{"type": "string", "maxLength": 1024, "description": "Only this folder, relative to the workspace root; empty for the whole workspace."},
			"max_results": Map{"type": "integer", "minimum": 1, "maximum": codeNavMaxResults, "description": "Most definitions to return (default 20)."},
		}}}}
	gatewayToolNeeds["find_definition"] = []string{"search_text"}
	registerGatewayToolkit("code-nav", codeNavToolkitVersion, tools, map[string]gatewayToolHandler{"find_definition": findDefinition})
	// Offered wherever the node's search_text is: it only runs search_text.
	toolkitGates["code-nav"] = func(g *Gateway) bool { return g.toolOffered(workspaceTools["search_text"]) }
}

// codeNavDef is one definition found.
type codeNavDef struct {
	Path, Kind, Text string
	Line             int
	Test             bool // the file looks like a test file: listed after the others
}

// findDefinition runs find_definition {name, path?, max_results?}. See the file header for the contract and controls.
func findDefinition(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	// SECURITY: allow-list of argument names and shapes again here (defence in depth after the schema, CWE-20).
	for k := range c.args {
		if k != "name" && k != "path" && k != "max_results" {
			return editErr("invalid_argument", "unknown argument "+safeField(k)+"; use name, path and max_results")
		}
	}
	name, _ := c.args["name"].(string)
	name = strings.TrimSpace(name)
	if !codeNavNameRe.MatchString(name) {
		return editErr("invalid_argument", "name must be one identifier such as parse_args or Calculator (optionally pkg.Name), without spaces or brackets")
	}
	path, isText := c.args["path"].(string)
	if v, present := c.args["path"]; present && v != nil && !isText {
		return editErr("invalid_argument", "path must be a folder name, relative to the workspace root")
	}
	limit := codeNavDefaultResults
	if v, present := c.args["max_results"]; present && v != nil {
		f, isNum := v.(float64)
		if !isNum || f != float64(int(f)) || f < 1 || f > codeNavMaxResults {
			return editErr("invalid_argument", "max_results must be a whole number from 1 to 50")
		}
		limit = int(f)
	}
	// The last part of a qualified name is what a definition line holds (utils.slugify -> slugify).
	short := name
	if i := strings.LastIndexAny(short, ".:"); i >= 0 {
		short = short[i+1:]
	}
	sub := editSub(g, c, "find_definition")
	search := func(caseSensitive bool) (hits []any, scanned int, truncated bool, e *apiErr) {
		args := Map{"query": short, "case_sensitive": caseSensitive, "max_results": float64(codeNavMaxHits)}
		if path != "" {
			// SECURITY: the folder is checked by the search_text call like any path argument (CWE-22).
			args["path"] = path
		}
		st, e := sub("search_text", args)
		if e != nil {
			return nil, 0, false, e
		}
		hits, _ = st["hits"].([]any)
		truncated, _ = st["truncated"].(bool)
		return hits, int(clampNum(st["files_scanned"], 1e9)), truncated || len(hits) >= codeNavMaxHits, nil
	}
	hits, scanned, truncated, e := search(true)
	if e != nil {
		if e.code == "tool_error" {
			return editErr("search_failed", "could not search the workspace; check the folder with list_files")
		}
		return nil, false, e
	}
	defs, mentions := codeNavDefs(hits, short, false)
	caseDiffers := false
	if len(defs) == 0 {
		// A second search without letter case: a model may write Parse_Args for parse_args.
		if more, _, _, e := search(false); e == nil {
			if d, _ := codeNavDefs(more, short, true); len(d) > 0 {
				defs, caseDiffers = d, true
			}
		}
	}
	sort.SliceStable(defs, func(i, j int) bool {
		if defs[i].Test != defs[j].Test {
			return !defs[i].Test
		}
		if defs[i].Path != defs[j].Path {
			return defs[i].Path < defs[j].Path
		}
		return defs[i].Line < defs[j].Line
	})
	out := Map{"name": name, "searched_for": short, "count": len(defs), "mentions": len(mentions), "files_scanned": scanned}
	if len(defs) > limit {
		defs, truncated = defs[:limit], true
	}
	list := make([]any, 0, len(defs))
	for _, d := range defs {
		list = append(list, Map{"path": d.Path, "line": d.Line, "kind": d.Kind, "text": d.Text})
	}
	out["definitions"], out["truncated"] = list, truncated
	switch {
	case caseDiffers:
		out["case_differs"] = true
		out["hint"] = "no definition with this exact letter case; these differ only in case: use the name as written here"
	case len(list) == 0 && len(mentions) == 0:
		out["hint"] = "the name does not appear in the workspace's text files: check the spelling, or it comes from a library"
	case len(list) == 0:
		out["hint"] = "the name is used but no definition was found: it may come from a library or be defined in a form " +
			"these patterns miss; read the files that use it"
		samples := make([]any, 0, codeNavMaxSamples)
		for _, m := range mentions[:min(len(mentions), codeNavMaxSamples)] {
			samples = append(samples, Map{"path": m.Path, "line": m.Line})
		}
		out["used_in"] = samples
	case truncated:
		out["hint"] = "more lines matched than one search reads: narrow the search with path"
	}
	return out, false, nil
}

// codeNavDefs sorts the node's search hits into definitions of name and other mentions. With fold, names are
// compared without letter case.
//
// SECURITY: hits are node data. A hit is used only with a canonical workspace path, a positive line number and a
// preview string of at most 4096 bytes; the preview is matched by fixed RE2 patterns and cleaned before it is
// returned (CWE-20, CWE-117).
func codeNavDefs(hits []any, name string, fold bool) (defs, mentions []codeNavDef) {
	same := func(a string) bool {
		if fold {
			return strings.EqualFold(a, name)
		}
		return a == name
	}
	seen := map[string]bool{}
	for _, h := range hits {
		m, _ := h.(Map)
		p, _ := m["path"].(string)
		line := int(clampNum(m["line"], 1e9))
		preview, _ := m["preview"].(string)
		if !validToolPath(p, false) || line < 1 || len(preview) > 4096 {
			continue
		}
		hit := codeNavDef{Path: p, Line: line, Test: codeNavTestFile(p)}
		kind := ""
		if !contextpool.IsManifest(p) {
			for _, d := range contextpool.FindDefs(p, []byte(preview)) {
				if !codeNavSkipKinds[d.Kind] && same(d.Name) {
					if kind = codeNavKinds[d.Kind]; kind == "" {
						kind = d.Kind
					}
					break
				}
			}
		}
		if kind == "" {
			for _, pat := range codeNavExtra[contextpool.Ext(p)] {
				if sm := pat.re.FindStringSubmatch(preview); sm != nil && same(sm[1]) && !(pat.kind == "method" && codeNavJSKeywords[sm[1]]) {
					kind = pat.kind
					break
				}
			}
		}
		if kind == "" {
			mentions = append(mentions, hit)
			continue
		}
		if key := p + "\x00" + strconv.Itoa(line); !seen[key] {
			seen[key] = true
			hit.Kind, hit.Text = kind, cleanText(strings.TrimSpace(preview), codeNavMaxText)
			defs = append(defs, hit)
		}
	}
	return defs, mentions
}

// codeNavTestFile reports whether a path looks like a test file (test_x.py, x_test.go, x.test.ts, x.spec.js, or a
// file below a tests or __tests__ folder), so definitions in the code under test come first.
func codeNavTestFile(p string) bool {
	base := strings.ToLower(p[strings.LastIndexByte(p, '/')+1:])
	dir := "/" + strings.ToLower(p)
	return strings.HasPrefix(base, "test_") || strings.Contains(base, "_test.") || strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") || strings.Contains(dir, "/tests/") || strings.Contains(dir, "/__tests__/") ||
		strings.Contains(dir, "/test/")
}
