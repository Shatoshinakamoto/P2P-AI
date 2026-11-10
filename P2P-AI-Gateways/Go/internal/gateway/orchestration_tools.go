package gateway

// orchestration_tools.go -- the `orchestration` gateway toolkit (ADR-019 follow-up): tools that
// help a model plan its tool use. Version 0.1.0 has one read tool, `environments`.
//
// `environments` tells the model which operating-system environments the network can run its
// work in right now, and which toolkits and languages each one bundles. A dev image can carry
// several OS environments (for example Debian, Ubuntu and UBI sandboxes, later Windows), and a
// model that does not know that cannot choose well. The list is built from the capability
// records the nodes report (platform_caps.go), grouped by identical environment, filtered to
// nodes the run may use.
//
// SECURITY controls:
//   - No node name, peer id, endpoint or address is shown: only the environment (OS, image
//     name and tag, toolchains, toolkits) and how many nodes have it (CWE-200). Image digests
//     are not shown either.
//   - Only nodes in service whose trust level meets the run's required level are counted, so a
//     model is not told about environments the run could not use (NIST AC-4, SC-24).
//   - The data is self-reported by nodes (verification: self_reported) and is marked untrusted
//     in the answer; it guides choices and never widens what a tool may do (OWASP LLM01).
//   - Bounded: at most 32 environments, 16 toolkits and 32 languages each (CWE-770).
//
// Dependencies: standard library only.

import (
	"fmt"
	"sort"
	"strings"
)

const orchestrationToolkitVersion = "0.1.0"

const (
	maxEnvironments = 32
	maxEnvToolkits  = 16
	maxEnvLanguages = 32
)

func init() {
	tools := []workspaceTool{
		{Name: "environments",
			Desc: "List the operating-system environments available to run work in right now (OS, distribution, version, " +
				"architecture, image), the toolkits and programming languages each bundles, and how many nodes have each. " +
				"Use it to choose where a tool should run when more than one OS environment exists. The data is reported " +
				"by the nodes themselves.",
			Params: Map{"type": "object", "additionalProperties": false, "properties": Map{}}},
	}
	registerGatewayToolkit("orchestration", orchestrationToolkitVersion, tools, map[string]gatewayToolHandler{
		"environments": orchestrationEnvironments,
	})
	// Experimental: off unless GATEWAY_ORCHESTRATION_TOOLS (NIST CM-7, least functionality).
	toolkitGates["orchestration"] = func(g *Gateway) bool { return g.Cfg.OrchestrationTools }
}

func orchestrationEnvironments(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	type env struct {
		os, image, kit string
		langs          []string
		kits           []string
		nodes          int
	}
	byKey := map[string]*env{}
	g.Reg.mu.Lock()
	now := g.Reg.clock()
	for _, n := range g.Reg.Nodes {
		if n.Platform == nil || !g.Reg.inServiceLocked(n, now) || !n.Trust().Meets(c.need) {
			continue
		}
		p := n.Platform
		os := strings.Join(nonEmpty(p.OS.Family, p.OS.Distro, p.OS.Version, p.OS.Arch), " ")
		image := ""
		if p.Image != nil {
			image = strings.TrimSuffix(p.Image.Name+":"+p.Image.Tag, ":")
		}
		var langs, kits []string
		for _, t := range p.Toolchains {
			langs = append(langs, strings.TrimSpace(t.Language+" "+t.Version))
		}
		for _, k := range p.MCPToolkits {
			kits = append(kits, strings.TrimSpace(k.Name+" "+k.Tag))
		}
		sort.Strings(langs)
		sort.Strings(kits)
		key := os + "|" + image + "|" + strings.Join(langs, ",") + "|" + strings.Join(kits, ",")
		e := byKey[key]
		if e == nil {
			e = &env{os: os, image: image, langs: langs, kits: kits}
			byKey[key] = e
		}
		e.nodes++
	}
	g.Reg.mu.Unlock()
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > maxEnvironments {
		keys = keys[:maxEnvironments]
	}
	out := make([]Map, 0, len(keys))
	for i, k := range keys {
		e := byKey[k]
		out = append(out, Map{"id": fmt.Sprintf("env-%d", i+1), "os": e.os, "image": e.image,
			"languages": capStrings(e.langs, maxEnvLanguages), "toolkits": capStrings(e.kits, maxEnvToolkits), "nodes": e.nodes})
	}
	return Map{"object": "orchestration.environments", "environments": out, "verification": "self_reported", "untrusted": true}, false, nil
}

func nonEmpty(v ...string) []string {
	out := make([]string, 0, len(v))
	for _, s := range v {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func capStrings(s []string, max int) []string {
	if s == nil {
		return []string{}
	}
	if len(s) > max {
		return s[:max]
	}
	return s
}
