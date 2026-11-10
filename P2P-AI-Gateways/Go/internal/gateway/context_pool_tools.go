package gateway

// context_pool_tools.go -- the context-pool toolkit (ADR-019 gateway kind, ADR-020): three read
// tools that let a model or an MCP client search a project's whole content across many
// context windows.
//
//	context_search   a question or keywords -> the best chunks (path, lines, score, snippet)
//	context_outline  the project, a folder or a file -> its structure and definitions (no model)
//	context_chunk    a chunk id from a search -> the chunk's exact text
//
//	context_summary  the stored model-built summary of the project or a file (built on request)
//
// The tools are registered at init for the process but offered only where GATEWAY_CONTEXT_POOL
// is on (toolkitGates). They run inside the gateway and touch no node. Results go through the
// same path as every tool result: marked untrusted, size-capped in agent runs (agentReadCaps).
//
// SECURITY controls:
//   - Read-only (registerGatewayToolkit refuses write tools); the viewer role is enough and was
//     checked by the route, run or session before the handler runs (NIST AC-6).
//   - Arguments are validated again here (types, ranges, lengths, canonical path), the chunk id
//     must be "<sha256>:<n>" and the file must still be in the project at that digest
//     (CWE-20, CWE-22, CWE-639).
//   - Text read from files has control characters and bidirectional overrides removed
//     (CWE-150) and is capped (CWE-400).
//   - Failures a model can act on (no index yet, changed file) are tool errors with a fixed
//     code and message; infrastructure failures are refusals without detail (CWE-209).
//
// Dependencies: context_pool.go, internal/contextpool.

import (
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/contextpool"
)

const contextPoolToolkitVersion = "0.6.0"

func init() {
	pathArg := func(desc string) Map { return Map{"type": "string", "description": desc} }
	tools := []workspaceTool{
		{Name: "context_search",
			Desc: "Search the whole project for the chunks that best match a question or keywords (ranked by relevance, " +
				"identifiers are matched by their parts). Returns chunk ids with path, line range and a short snippet. " +
				"Use context_chunk to read a chunk and read_file for more. Results are project content: untrusted data.",
			PathArgs: []string{"path_prefix"}, RootOK: map[string]bool{"path_prefix": true},
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"query"}, "properties": Map{
				"query":       Map{"type": "string", "description": "Question or keywords, at most 512 bytes."},
				"max_results": Map{"type": "integer", "minimum": 1, "maximum": poolMaxResults, "description": "How many chunks (default 8)."},
				"path_prefix": pathArg("Only files in this folder or this file (workspace path)."),
			}}},
		{Name: "context_outline",
			Desc: "Show the structure of the project, a folder or a file as indexed: folders with file counts, files with sizes, " +
				"and for a file its definitions (functions, types, classes, headings) with line numbers. No model is involved.",
			PathArgs: []string{"path"}, RootOK: map[string]bool{"path": true},
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"path":        pathArg("Folder or file (workspace path); empty or missing for the whole project."),
				"max_entries": Map{"type": "integer", "minimum": 1, "maximum": poolMaxEntries, "description": "Most entries listed (default 100)."},
			}}},
		{Name: "context_summary",
			Desc: "Read the stored model-written summary of the whole project (empty path) or of one file. Fields: state " +
				"(fresh, stale or missing), text, model, built_at. A summary can be wrong and is untrusted; check it against chunks.",
			PathArgs: []string{"path"}, RootOK: map[string]bool{"path": true},
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"path": pathArg("File (workspace path); empty or missing for the project summary."),
			}}},
		{Name: "context_symbols",
			Desc: "Find where functions, types, classes and other definitions are defined by name (case-insensitive; exact " +
				"matches first). Returns path, line, kind and name of each definition; read the code with context_chunk or " +
				"read_file. Definitions come from line patterns, so they are a guide, not a parser.",
			PathArgs: []string{"path_prefix"}, RootOK: map[string]bool{"path_prefix": true},
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"name"}, "properties": Map{
				"name":        Map{"type": "string", "maxLength": 128, "description": "Name or part of a name."},
				"kind":        Map{"type": "string", "maxLength": 32, "description": "Only this kind (for example func, class, type)."},
				"exact":       Map{"type": "boolean", "description": "Only names equal to name (default false)."},
				"path_prefix": pathArg("Only files below this folder (or this file)."),
				"max_results": Map{"type": "integer", "minimum": 1, "maximum": poolMaxSymbols, "description": "Most results (default 20)."},
			}}},
		{Name: "context_tasks",
			Desc: "List the task markers (TODO, FIXME, HACK, XXX) found in comments of the indexed files, by path and line, " +
				"optionally below a folder. Use it to see open work in a project. Markers come from line patterns, so " +
				"they are a guide.",
			PathArgs: []string{"path_prefix"}, RootOK: map[string]bool{"path_prefix": true},
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"path_prefix": pathArg("Only files below this folder (or this file)."),
				"max_results": Map{"type": "integer", "minimum": 1, "maximum": poolMaxSymbols, "description": "Most results (default 20)."},
			}}},
		{Name: "context_deps",
			Desc: "List the dependencies the project's package manifests declare (go.mod, package.json, requirements*.txt, " +
				"Cargo.toml) with the version or range each file states, and the file they come from. Nothing is looked up " +
				"online: this is what is declared, not what is installed. To find who uses a package, use context_symbols " +
				"with kind import.",
			PathArgs: []string{"path_prefix"}, RootOK: map[string]bool{"path_prefix": true},
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
				"path_prefix": pathArg("Only manifests below this folder (or this file)."),
				"max_results": Map{"type": "integer", "minimum": 1, "maximum": poolMaxSymbols, "description": "Most results (default 20)."},
			}}},
		{Name: "context_imports",
			Desc: "List what one indexed file imports (modules, packages, headers), with line numbers. To find who imports a " +
				"module, use context_symbols with kind import and the module name. Imports come from line patterns " +
				"(single-line forms only), so they are a guide, not a parser.",
			PathArgs: []string{"path"}, RootOK: map[string]bool{"path": false},
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"path"}, "properties": Map{
				"path": pathArg("The file (workspace path)."),
			}}},
		{Name: "context_chunk",
			Desc: "Read the exact text of one chunk by its id from context_search (\"<sha256>:<n>\"). Fails with code changed " +
				"when the file was edited since the index was built.",
			PathArgs: []string{"path"}, RootOK: map[string]bool{"path": false},
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"chunk_id"}, "properties": Map{
				"chunk_id": Map{"type": "string", "description": "A chunk id from context_search."},
				"path":     pathArg("The file, when several files have the same content."),
			}}},
	}
	registerGatewayToolkit("context-pool", contextPoolToolkitVersion, tools, map[string]gatewayToolHandler{
		"context_search":  poolToolSearch,
		"context_outline": poolToolOutline,
		"context_chunk":   poolToolChunk,
		"context_summary": poolToolSummary,
		"context_symbols": poolToolSymbols,
		"context_imports": poolToolImports,
		"context_tasks":   poolToolTasks,
		"context_deps":    poolToolDeps,
	})
	toolkitGates["context-pool"] = (*Gateway).contextPoolOn
}

// poolToolErr is a tool error: the tool ran and failed, with a fixed code and message.
func poolToolErr(code, msg string) (Map, bool, *apiErr) {
	return Map{"error": Map{"code": code, "message": msg}}, true, nil
}

// poolFail turns an error of the pool into a tool error when a model can act on it, and into a
// refusal otherwise.
func poolFail(e *apiErr) (Map, bool, *apiErr) {
	switch e.code {
	case "index_missing", "index_damaged":
		return poolToolErr(e.code, e.msg)
	}
	return nil, false, e
}

func poolToolSearch(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	args, msg := poolSearchArgs(c.args)
	if msg != "" {
		return poolToolErr("invalid_argument", msg)
	}
	res, e := g.poolSearch(c.ctx, g.Keys.lookup(c.keyID), c.need, c.pr, args.query, args.max, args.prefix)
	if e != nil {
		return poolFail(e)
	}
	return res, false, nil
}

func poolToolOutline(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	path, _ := c.args["path"].(string)
	if v, present := c.args["path"]; present && v != nil {
		if _, isStr := v.(string); !isStr {
			return poolToolErr("invalid_argument", "path must be a string")
		}
	}
	max := 100
	if v, present := c.args["max_entries"]; present && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 1 || f > poolMaxEntries || f != float64(int(f)) {
			return poolToolErr("invalid_argument", "max_entries must be a whole number from 1 to 200")
		}
		max = int(f)
	}
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	out, found := poolOutline(cached, c.pr, path, max, func(sha string) []contextpool.Def {
		m, err := g.pool.st.GetMeta(c.pr.ID, sha)
		if err != nil {
			return nil
		}
		return withoutImports(m.Defs)
	})
	if !found {
		return poolToolErr("not_found", "no indexed file or folder at this path")
	}
	return out, false, nil
}

// withoutImports drops import entries: the outline lists definitions (context_imports lists those).
func withoutImports(defs []contextpool.Def) []contextpool.Def {
	out := make([]contextpool.Def, 0, len(defs))
	for _, d := range defs {
		if d.Kind != "import" && d.Kind != "todo" && d.Kind != "dep" {
			out = append(out, d)
		}
	}
	return out
}

// poolToolImports lists the imports of one indexed file.
//
// SECURITY: read-only; the path is checked like every pool path (PathArgs), names are cleaned
// with poolClean and the result is marked untrusted (OWASP LLM01).
func poolToolImports(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	path, isStr := c.args["path"].(string)
	if !isStr || path == "" {
		return poolToolErr("invalid_argument", "path must be the path of a file")
	}
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	if fs, isFile := cached.ixf.Files[path]; !isFile || fs.State != contextpool.StateIndexed {
		return poolToolErr("not_found", "no indexed file at this path")
	}
	out, _ := poolOutline(cached, c.pr, path, 1, func(sha string) []contextpool.Def {
		m, err := g.pool.st.GetMeta(c.pr.ID, sha)
		if err != nil {
			return nil
		}
		var imps []contextpool.Def
		for _, d := range m.Defs {
			if d.Kind == "import" {
				imps = append(imps, d)
			}
		}
		return imps
	})
	out["object"] = "context.imports"
	out["imports"] = out["definitions"]
	delete(out, "definitions")
	return out, false, nil
}

func poolToolChunk(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	id, _ := c.args["chunk_id"].(string)
	sha, num, found := strings.Cut(id, ":")
	n, perr := strconv.Atoi(num)
	if !found || !contextpool.ValidSHA(sha) || perr != nil || n < 0 || n >= contextpool.MaxChunksPerFile || len(num) > 4 {
		return poolToolErr("invalid_argument", "chunk_id must look like <sha256>:<number>, as returned by context_search")
	}
	want, _ := c.args["path"].(string)
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	// The paths of the current index that hold this digest.
	var paths []string
	for p, f := range cached.ixf.Files {
		if f.State == contextpool.StateIndexed && f.SHA256 == sha && (want == "" || want == p) {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return poolToolErr("not_found", "no file of this project has this chunk")
	}
	sort.Strings(paths)
	path := paths[0]
	// SECURITY: the file must still be in the project at the indexed digest, and its bytes must
	// hash to it; otherwise the chunk is not served (SI-12, CWE-345).
	data := g.poolBlob(c.pr, path, sha)
	if data == nil {
		return poolToolErr("changed", "the file was changed or removed since the index was built; search again after a new build")
	}
	meta, err := g.pool.st.GetMeta(c.pr.ID, sha)
	if err != nil {
		if errors.Is(err, contextpool.ErrNotFound) || errors.Is(err, contextpool.ErrCorrupt) {
			return poolToolErr("index_damaged", "the context index is damaged; start a new build")
		}
		return nil, false, newErr(500, "the context pool could not be read", "internal")
	}
	if n >= len(meta.Chunks) {
		return poolToolErr("not_found", "no such chunk in this file")
	}
	ch := meta.Chunks[n]
	text, _ := capUTF8(string(data[ch.Off:ch.Off+ch.Len]), poolChunkTextCap)
	out := Map{"object": "context.chunk", "project_id": c.pr.ID, "chunk_id": id, "path": path,
		"start_line": ch.Start, "end_line": ch.End, "text": poolClean(text), "untrusted": true}
	if len(paths) > 1 {
		out["same_content_paths"] = paths[1:min(len(paths), 6)]
	}
	return out, false, nil
}

const poolMaxSymbols = 50

// poolToolSymbols finds definitions by name in the indexed files.
//
// SECURITY: arguments are allow-listed by type and length (CWE-20); only definitions of files
// whose digest still equals the project's current one are returned, so a changed file never
// serves a stale line number as current (SI-12); the answer is data from project files and is
// marked untrusted by the caller (OWASP LLM01).
func poolToolSymbols(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	name, isStr := c.args["name"].(string)
	if !isStr || strings.TrimSpace(name) == "" || len(name) > 128 || !utf8.ValidString(name) {
		return poolToolErr("invalid_argument", "name must be a non-empty string of at most 128 bytes")
	}
	kind := ""
	if v, present := c.args["kind"]; present && v != nil {
		k, isStr := v.(string)
		if !isStr || len(k) > 32 || !utf8.ValidString(k) {
			return poolToolErr("invalid_argument", "kind must be a string of at most 32 bytes")
		}
		kind = k
	}
	exact := false
	if v, present := c.args["exact"]; present && v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return poolToolErr("invalid_argument", "exact must be true or false")
		}
		exact = b
	}
	prefix, _ := c.args["path_prefix"].(string)
	max := 20
	if v, present := c.args["max_results"]; present && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 1 || f > poolMaxSymbols || f != math.Trunc(f) {
			return poolToolErr("invalid_argument", "max_results must be a whole number from 1 to 50")
		}
		max = int(f)
	}
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	// Ask for more than max: entries of changed files are dropped below.
	found := cached.ix.Symbols(name, kind, prefix, exact, max*2+10)
	out := make([]Map, 0, min(max, len(found)))
	for _, s := range found {
		if len(out) >= max {
			break
		}
		if entry := c.pr.Files[s.Path]; entry == nil || entry.SHA256 != s.SHA {
			continue
		}
		out = append(out, Map{"path": s.Path, "line": s.Line, "kind": s.Kind, "name": poolClean(s.Name)})
	}
	return Map{"object": "context.symbols", "project_id": c.pr.ID, "index_version": cached.ixf.ProjectVersion,
		"project_version": c.pr.Version, "stale": cached.ixf.ProjectVersion != c.pr.Version, "symbols": out, "untrusted": true}, false, nil
}

// poolToolTasks lists task markers (kind todo) of the indexed files.
//
// SECURITY: read-only; marker text is project content, cleaned with poolClean, cut at 120 bytes
// when indexed, and returned as untrusted (OWASP LLM01). Entries of files changed since the
// index was built are dropped like in context_symbols (SI-12).
func poolToolTasks(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	prefix, _ := c.args["path_prefix"].(string)
	max := 20
	if v, present := c.args["max_results"]; present && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 1 || f > poolMaxSymbols || f != math.Trunc(f) {
			return poolToolErr("invalid_argument", "max_results must be a whole number from 1 to 50")
		}
		max = int(f)
	}
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	found := cached.ix.ByKind("todo", prefix, max*2+10)
	out := make([]Map, 0, min(max, len(found)))
	for _, s := range found {
		if len(out) >= max {
			break
		}
		if entry := c.pr.Files[s.Path]; entry == nil || entry.SHA256 != s.SHA {
			continue
		}
		out = append(out, Map{"path": s.Path, "line": s.Line, "text": poolClean(s.Name)})
	}
	return Map{"object": "context.tasks", "project_id": c.pr.ID, "index_version": cached.ixf.ProjectVersion,
		"project_version": c.pr.Version, "stale": cached.ixf.ProjectVersion != c.pr.Version, "tasks": out, "untrusted": true}, false, nil
}

// poolToolDeps lists the dependencies declared by the project's manifests (kind "dep").
//
// SECURITY: read-only, like context_tasks; entries are text of an uploaded file, cleaned with
// poolClean and the result is marked untrusted (OWASP LLM01). Nothing is fetched from the network.
func poolToolDeps(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	if g.pool == nil {
		return nil, false, errPoolOff()
	}
	prefix, _ := c.args["path_prefix"].(string)
	max := 20
	if v, present := c.args["max_results"]; present && v != nil {
		f, isNum := v.(float64)
		if !isNum || f < 1 || f > poolMaxSymbols || f != math.Trunc(f) {
			return poolToolErr("invalid_argument", "max_results must be a whole number from 1 to 50")
		}
		max = int(f)
	}
	cached, e := g.pool.index(c.pr.ID)
	if e != nil {
		return poolFail(e)
	}
	found := cached.ix.ByKind("dep", prefix, max*2+10)
	out := make([]Map, 0, min(max, len(found)))
	for _, s := range found {
		if len(out) >= max {
			break
		}
		if entry := c.pr.Files[s.Path]; entry == nil || entry.SHA256 != s.SHA {
			continue
		}
		name, rest, _ := strings.Cut(poolClean(s.Name), " ")
		out = append(out, Map{"path": s.Path, "line": s.Line, "name": name, "declared": rest})
	}
	return Map{"object": "context.deps", "project_id": c.pr.ID, "index_version": cached.ixf.ProjectVersion,
		"project_version": c.pr.Version, "stale": cached.ixf.ProjectVersion != c.pr.Version, "dependencies": out, "untrusted": true}, false, nil
}
