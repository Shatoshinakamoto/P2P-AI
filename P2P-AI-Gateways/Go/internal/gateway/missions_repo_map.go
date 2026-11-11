// missions_repo_map.go -- a small "repository map" for the Autopilot planner (EXPERIMENTAL, part of ADR-022).
//
// Purpose: the planner used to see file names only, so a small model had to guess where a function lives and spent
// agent-run steps searching. With GATEWAY_AUTOPILOT_REPO_MAP (default true) the plan prompt also lists, for the files
// the failing output or the goal names, what each file defines (kind, name, line). This is the repository-map idea of
// coding agents such as Aider, reduced to what fits a small prompt: no ranking model, no parser, a few lines.
//
// Inputs / trust boundary: the project's saved files (the version in the gateway's store, not edits waiting on the
// node copy). Their content is untrusted; only definition names found by the context pool's line patterns
// (contextpool.FindDefs, RE2, linear time) leave this file, cleaned and bounded, under the prompt's DATA header.
// Security controls:
//   - bounded work and output: at most repoMapFiles files, each read through poolBlob (size cap 1 MiB, digest
//     checked, CWE-345), at most repoMapDefsPerFile names of 60 characters per file, and a byte budget for the whole
//     map (CWE-400, CWE-770);
//   - names are cleaned of control characters, escape sequences and direction overrides before they reach a prompt
//     or a log (CWE-150, CWE-117) and stay marked as data the model must not follow (OWASP LLM01);
//   - no file content is added: with a cloud assist model, the map sends definition names in addition to the file
//     names and failing output that mission already sends (documented in the feature page).
//
// Dependencies: internal/contextpool (definition patterns), standard library.
package gateway

import (
	"strings"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/contextpool"
)

const (
	// repoMapFiles is the most files one map describes; repoMapDefsPerFile the most names per file.
	repoMapFiles       = 8
	repoMapDefsPerFile = 12
)

// repoMap returns one line per file ("- path: kind name (line N), ...") for the first files of the list that exist
// in the project and have definitions, within maxBytes; "" when there is nothing to say. Imports, dependencies and
// TODO notes are left out.
//
// pr is a private copy of the project (ProjectStore.Get); the caller must not hold the mission store lock, because
// files are read from disk here.
func (g *Gateway) repoMap(pr *Project, files []string, maxBytes int) string {
	var b strings.Builder
	described := 0
	for _, p := range files {
		if described >= repoMapFiles {
			break
		}
		e := pr.Files[p]
		if e == nil {
			continue
		}
		// SECURITY: poolBlob returns only bytes that match the stored digest and are within the size cap.
		data := g.poolBlob(pr, p, e.SHA256)
		if data == nil {
			continue
		}
		var names []string
		for _, d := range withoutImports(contextpool.FindDefs(p, data)) {
			if len(names) >= repoMapDefsPerFile {
				break
			}
			// SECURITY: project text; cleaned and cut before it goes into a prompt (CWE-150).
			name := cleanText(poolClean(d.Name), 60)
			if name == "" {
				continue
			}
			names = append(names, cleanText(d.Kind, 12)+" "+name+" (line "+itoa(d.Line)+")")
		}
		if len(names) == 0 {
			continue
		}
		line := "- " + cleanText(p, 120) + ": " + strings.Join(names, ", ") + "\n"
		if b.Len()+len(line) > maxBytes {
			break
		}
		b.WriteString(line)
		described++
	}
	return b.String()
}
