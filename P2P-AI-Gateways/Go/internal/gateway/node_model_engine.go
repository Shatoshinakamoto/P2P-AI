package gateway

// node_model_engine.go — ADR-038 phase E1: read which model engine an attached node uses.
//
// Purpose: a Go node next to a NEXUS Engine proxy sends its inference there instead of straight to Ollama, and says
// so in its capabilities (`model_engine`, and a `nexus` record with the handshake it got from the proxy). The gateway
// shows this to operators in the admin status (server.go Status). Routing does not depend on it yet; later ADR-038
// phases (E5 gateway engine choice) will.
//
// Inputs: the node's capabilities message (untrusted, from an authenticated node session).
// Outputs: the engine name and the NEXUS Engine version, or empty strings.
// Security controls: strict types and allow-lists only (CWE-20); anything else reads as "not reported", so a node
// cannot place arbitrary text in the admin status or logs (CWE-117, CWE-79 in the admin UI). Nothing here widens what
// a node may do (NIST AC-6).
//
// Pass 8 (ADR-052 C3): the `nexus.features` list is read too (same allow-list and cap as the node). One feature
// narrows routing: a request with tools goes to a nexus-proxy node only when its proxy declared `tool-calls-out`
// (tool calls come back to the gateway, which runs them under its own approvals; the backend never runs them).
// A node that does not say so is skipped for tool-bearing requests and still serves plain chat (fail closed for the
// riskier case, NIST AC-4, OWASP LLM06).
// Dependencies: standard library only.

import "regexp"

// nexusVersionRe matches the node's own allow-list for engine_version (nexus_backend.go).
var nexusVersionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$`)

// nexusFeatureRe and maxNexusFeatures match the node's allow-list for handshake features (nexus_backend.go).
var nexusFeatureRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)

const maxNexusFeatures = 32

// nexusToolCallsOut is the profile feature that says tool calls are returned, never executed by the backend
// (nexus-engine PROXY_FEATURES and P2P_FEATURES, contract C3).
const nexusToolCallsOut = "tool-calls-out"

// nexusFeaturesOf returns the features of a nexus-proxy node's valid `nexus` record (profile_version 1), in the
// node's order without duplicates, or nil. The whole list is dropped when it is not a list, longer than 32, or holds
// a value outside the allow-list, so a node cannot smuggle text in by mixing good and bad entries (CWE-20, CWE-117).
func nexusFeaturesOf(caps Map) []string {
	if v, _ := caps["model_engine"].(string); v != "nexus-proxy" {
		return nil
	}
	rec, _ := caps["nexus"].(Map)
	if pv, ok := rec["profile_version"].(float64); !ok || pv != 1 {
		return nil
	}
	list, ok := rec["features"].([]any)
	if !ok || len(list) > maxNexusFeatures {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, x := range list {
		f, isStr := x.(string)
		if !isStr || !nexusFeatureRe.MatchString(f) {
			return nil
		}
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// toolSafeNode reports whether n may take a request with tools: every node that is not a nexus-proxy node, and a
// nexus-proxy node whose proxy declared tool-calls-out.
func toolSafeNode(n *Node) bool {
	if n.ModelEngine != "nexus-proxy" {
		return true
	}
	for _, f := range n.NexusFeatures {
		if f == nexusToolCallsOut {
			return true
		}
	}
	return false
}

// toolSafeNodes keeps the nodes of ns that may take a request with tools (toolSafeNode). It only narrows the set.
func toolSafeNodes(ns []*Node) []*Node {
	out := ns[:0:0]
	for _, n := range ns {
		if toolSafeNode(n) {
			out = append(out, n)
		}
	}
	return out
}

// modelEngineOf returns the capabilities' model_engine ("ollama" or "nexus-proxy") and, for nexus-proxy, the
// engine_version of a valid `nexus` record (profile_version 1). Unknown or malformed values give "".
func modelEngineOf(caps Map) (engine, nexusVersion string) {
	switch v, _ := caps["model_engine"].(string); v {
	case "ollama":
		return v, ""
	case "nexus-proxy":
		engine = v
	default:
		return "", ""
	}
	rec, _ := caps["nexus"].(Map)
	if pv, ok := rec["profile_version"].(float64); !ok || pv != 1 {
		return engine, ""
	}
	if ver, _ := rec["engine_version"].(string); nexusVersionRe.MatchString(ver) {
		nexusVersion = ver
	}
	return engine, nexusVersion
}
