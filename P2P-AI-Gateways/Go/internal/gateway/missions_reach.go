// missions_reach.go -- "which files do the failing tests reach?" hint for the Autopilot planner (EXPERIMENTAL, ADR-022).
//
// Purpose: in the eval task two_files the bug is in util.py but the failing test only imports app.py, and a 7B model
// kept rewriting app.py. The plan prompt now also lists, for the test files named in the failing output, the project
// files they import directly and through those files ("test_app.py -> app.py -> util.py"), so the planner can see that
// the code under test calls into a second file. No model call, no parser beyond the context pool's import lines.
// Shares the switch GATEWAY_AUTOPILOT_REPO_MAP with the repository map.
//
// Inputs / trust boundary: the project's saved files (untrusted text). Only module names found by the context pool's
// import patterns (RE2, linear time) are looked up, and only as project paths that exist in the project's own file
// list; nothing is executed or fetched.
// Security controls: depth 3, at most reachFiles files, each read through poolBlob (size cap, digest check, CWE-345);
// module names are turned into relative project paths by an allow-list of characters, never joined to a real path
// (CWE-22); output is cleaned and bounded by a byte budget (CWE-400, CWE-150, CWE-117) and stays DATA (OWASP LLM01).
// Dependencies: internal/contextpool, standard library.
package gateway

import (
	"path"
	"regexp"
	"strings"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/contextpool"
)

const (
	reachFiles = 8 // most project files one hint lists
	reachDepth = 3 // test file -> code under test -> what that calls
)

// reachModule allows plain module names only: letters, digits, underscore, dot, dash, slash.
var reachModule = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,120}$`)

// reachCandidates turns an import (module name found in file from) into the project paths it may mean.
func reachCandidates(from, module string) []string {
	if !reachModule.MatchString(module) {
		return nil
	}
	dir := path.Dir(from)
	rel := strings.HasPrefix(module, "./") || strings.HasPrefix(module, "../")
	var base string
	switch path.Ext(from) {
	case ".py":
		// A Python module name has no slash; "a/../b" style text is not an import (CWE-22).
		if strings.Contains(module, "/") {
			return nil
		}
		base = strings.ReplaceAll(strings.Trim(module, "."), ".", "/")
		if base == "" {
			return nil
		}
		out := []string{path.Join(dir, base+".py"), path.Join(dir, base, "__init__.py")}
		if dir != "." {
			out = append(out, base+".py", path.Join(base, "__init__.py"))
		}
		return out
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx":
		if !rel {
			return nil // a package name, not a project file
		}
		base = path.Join(dir, module)
		if strings.HasPrefix(base, "../") || base == ".." {
			return nil // leaves the project
		}
		var out []string
		for _, e := range []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", "/index.ts", "/index.js"} {
			out = append(out, base+e)
		}
		return out
	}
	return nil
}

// importReach returns "- a -> b -> c" lines for the test files among start: each line is a chain of project files,
// following the first import of every file that resolves to a project file, at most reachDepth files long.
// "" when nothing resolves. pr is a private copy of the project; the caller must not hold the mission store lock.
func (g *Gateway) importReach(pr *Project, start []string, maxBytes int) string {
	var b strings.Builder
	seen := map[string]bool{}
	lines := 0
	for _, t := range start {
		low := strings.ToLower(path.Base(t))
		if !strings.Contains(low, "test") || pr.Files[t] == nil {
			continue
		}
		// Breadth: every direct import of the test file starts a chain, then each chain follows its first new import.
		for _, first := range g.importsOf(pr, t) {
			chain := []string{t, first}
			cur := first
			for len(chain) < reachDepth {
				next := ""
				for _, n := range g.importsOf(pr, cur) {
					if !seen[n] && n != t && n != first {
						next = n
						break
					}
				}
				if next == "" {
					break
				}
				chain = append(chain, next)
				cur = next
			}
			if len(chain) < 3 || seen[chain[len(chain)-1]] {
				continue // a direct import alone adds nothing the file list does not already say
			}
			for _, c := range chain[1:] {
				seen[c] = true
			}
			clean := make([]string, len(chain))
			for i, c := range chain {
				clean[i] = cleanText(c, 120)
			}
			line := "- " + strings.Join(clean, " -> ") + "\n"
			if b.Len()+len(line) > maxBytes || lines >= reachFiles {
				return b.String()
			}
			b.WriteString(line)
			lines++
		}
	}
	return b.String()
}

// importsOf lists the project files that file p imports directly (in order of appearance, without repeats).
func (g *Gateway) importsOf(pr *Project, p string) []string {
	e := pr.Files[p]
	if e == nil {
		return nil
	}
	// SECURITY: poolBlob returns only bytes that match the stored digest and are within the size cap.
	data := g.poolBlob(pr, p, e.SHA256)
	if data == nil {
		return nil
	}
	var out []string
	have := map[string]bool{}
	for _, d := range contextpool.FindDefs(p, data) {
		if d.Kind != "import" {
			continue
		}
		for _, c := range reachCandidates(p, d.Name) {
			if pr.Files[c] != nil && !have[c] {
				have[c] = true
				out = append(out, c)
				break
			}
		}
	}
	return out
}
