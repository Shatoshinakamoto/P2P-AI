// missions_environment.go -- environment awareness for Autopilot missions.
//
// Purpose: a mission's acceptance checks run in ONE place: the sandbox runner next to the node that holds the project
// copy. A model that does not know this claims "works everywhere" after a pass on one Linux image. This file tells the
// mission which environment its checks run on and which other environments the network has but this mission does not
// use, so that (1) the agent run is told where its change is tested, (2) the completion dossier says what was verified
// and what was not, and (3) the owner sees it in the mission view.
//
// Inputs / trust boundary: the environment text comes from the capability records nodes send (self-reported, validated by
// platform_caps.go). It is cleaned and bounded again here before it reaches a prompt, the dossier or the API, and in
// prompts it is placed in the DATA part (OWASP LLM01). It grants nothing and selects nothing: it is information only.
// Security controls: bounded sizes (CWE-400), trust filter on the other environments (a caller never learns of nodes
// below its trust level, NIST AC-3), no secrets. Dependencies: standard library only.
package gateway

import (
	"sort"
	"strings"
)

const (
	maxMissionEnvText = 160 // one environment description
	maxOtherEnvs      = 6   // other environments listed
)

// envText describes a capability record in one line: OS family, distro, version, arch and the image name.
func envText(p *PlatformCaps) string {
	if p == nil {
		return ""
	}
	s := strings.Join(nonEmpty(p.OS.Family, p.OS.Distro, p.OS.Version, p.OS.Arch), " ")
	if p.Image != nil && p.Image.Name != "" {
		s += " (image " + strings.TrimSuffix(p.Image.Name+":"+p.Image.Tag, ":") + ")"
	}
	return cleanText(s, maxMissionEnvText)
}

// peerEnv is where work sent to a peer actually runs: the sandbox runner's record when it has one (acceptance checks
// run there), otherwise the node's own. Caller holds nodeAttach.mu.
func peerEnv(p *attachedPeer) string {
	if p == nil {
		return ""
	}
	if p.sandbox != nil && p.sandbox.Platform != nil {
		return envText(p.sandbox.Platform)
	}
	return envText(p.platform)
}

// missionEnvironment returns the environment the project's copy lives on (here; "" when unknown, for example before the
// first copy) and the distinct other environments attached nodes of at least the needed trust offer (sorted, bounded).
// It takes the workspace state lock and the attach lock one after the other, never nested, and must not be called with
// the mission store lock held.
func (g *Gateway) missionEnvironment(projectID string, need Trust) (here string, others []string) {
	a := g.attach
	if a == nil {
		return "", nil
	}
	peerID := ""
	a.wsync.mu.Lock()
	if st := a.wsync.projects[a.wsync.resolveLocked(projectID, "")]; st != nil && st.State == "ready" {
		peerID = st.PeerID
	}
	a.wsync.mu.Unlock()
	seen := map[string]bool{}
	a.mu.Lock()
	here = peerEnv(a.peers[peerID])
	for id, p := range a.peers {
		// SECURITY: only peers the caller's trust level may use are described (NIST AC-3).
		if id == peerID || p == nil || p.node == nil || !p.node.Trust().Meets(need) {
			continue
		}
		if e := peerEnv(p); e != "" && e != here && !seen[e] {
			seen[e] = true
			others = append(others, e)
		}
	}
	a.mu.Unlock()
	sort.Strings(others)
	if len(others) > maxOtherEnvs {
		others = others[:maxOtherEnvs]
	}
	return here, others
}

// environmentNote is the DATA line an agent run gets about where its change is tested. Fixed wording around cleaned
// node-reported text; "" when the environment is unknown.
func environmentNote(here string, others []string) string {
	if here == "" {
		return ""
	}
	s := "ENVIRONMENT (reported by the node, data): your change is tested on " + here + " and nowhere else."
	if len(others) > 0 {
		s += " Other environments exist on this network but this mission does not test on them: " + strings.Join(others, "; ") + "."
	} else {
		s += " No other operating-system environment is available."
	}
	return s + " Write portable code where a portable way exists (paths, line endings, no shell-specific commands), and in your summary do not claim the change works on systems it was not tested on.\n\n"
}
