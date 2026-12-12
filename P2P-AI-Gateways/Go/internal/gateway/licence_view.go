// licence_view.go — read-only view of a project's effective licence acceptance: GET /v1/projects/{id}/licence.
//
// Purpose: clients (the P2P-AI-IDE licence display, roadmap I8b / HX-9) show which licences and uses a project
// accepts before a request is refused with licence_denied / licence_conflict / licence_unknown. The view is the
// same effective set model routing applies (resolveProjectLicence: main-version flow file merged with the owner's
// ceiling through flow.Resolve), so what the person sees is what routing enforces.
//
// Trust boundaries: the caller is an API key; the project's flow file is project content. Nothing here writes.
//
// Security controls:
//   - authorization on every request: only a key with access to the project (any role) can read it, through
//     projects.Get, which answers 404 for a project the key cannot see (NIST AC-3, OWASP API1 BOLA, CWE-639);
//   - read-only GET; other methods answer 405 (NIST CM-7);
//   - an unreadable or invalid flow answers a fixed 503 code, never the parse error (CWE-209), as routing fails
//     closed in the same case;
//   - ids, flags and words only: no prompt text, model names or node names (CWE-200).
//
// Dependencies: standard library, internal/licence (registry lookups only; owned by the licence thread, not changed
// here).
package gateway

import (
	"log"
	"net/http"
	"sort"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// getProjectLicence serves GET /v1/projects/{id}/licence.
func (g *Gateway) getProjectLicence(w http.ResponseWriter, r *http.Request, k *APIKey, id string) *apiErr {
	if r.Method != http.MethodGet {
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	pr, _, err := g.projects.Get(k.ID, id)
	if err != nil {
		return projectErr(err)
	}
	req, acc, has, err := g.resolveProjectLicence(pr)
	if err != nil {
		log.Printf("licence view: project licence could not be resolved") // no path or parse text (CWE-532)
		return newErr(503, "the project's licence policy could not be resolved", "licence_unresolved")
	}
	return ok(w, projectLicenceView(pr.ID, req, acc, has))
}

// projectLicenceView builds the answer. active=false means no licence filter applies to this project's routing
// (no licence block in its flow), which is not the same as "everything accepted": the gateway's built-in rules
// (unknown licences refused, no-host on shared networks) still apply.
func projectLicenceView(projectID string, req *licence.Requirement, acc licence.Accepted, has bool) Map {
	m := Map{"object": "project.licence", "project_id": projectID, "active": has,
		"required_flags": []string{}, "required_licences": []string{}, "accepted_licences": []string{},
		"uses": []string{}, "allow_unknown": false, "redistribute": false}
	if has && req != nil {
		m["required_flags"] = sortedCopy(req.Required)
		m["required_licences"] = sortedCopy(req.RequiredLicences)
		m["allow_unknown"] = req.AllowUnknown || acc.AllowUnknown
		m["redistribute"] = req.Redistribute
	}
	if has {
		m["accepted_licences"] = sortedCopy(acc.Licences)
		m["uses"] = sortedCopy(acc.Uses)
	}
	// Display names for every id the view mentions: SPDX id and flags from the registry (unknown ids get none).
	ids := map[string]Map{}
	for _, list := range [][]string{m["required_licences"].([]string), m["accepted_licences"].([]string)} {
		for _, id := range list {
			if flags, known := licence.FlagsOf(id); known {
				ids[id] = Map{"spdx": licence.SPDXOf(id), "flags": sortedCopy(flags)}
			}
		}
	}
	m["registry"] = ids
	return m
}

func sortedCopy(s []string) []string {
	out := append([]string{}, s...)
	sort.Strings(out)
	return out
}
