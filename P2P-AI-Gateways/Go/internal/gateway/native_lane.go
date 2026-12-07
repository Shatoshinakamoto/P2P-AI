package gateway

// native_lane.go — NR-8 (docs/restructure/NEXUS-NODES-RESTRUCTURE.md, ADR-038 E4): native NEXUS models on the gateway.
//
// Purpose: a Go node with the native NEXUS lane (node native_lane.go) serves the runtime's NEXUS containers under the
// `nexus/` model namespace and advertises the lane as `{"kind": "nexus-native"}` plus a `nexus_native` handshake
// record. This file decides which of those models the gateway routes, and names each catalog model's engine for
// GET /v1/models (`p2p.engine`, `p2p.engines`).
//
// Inputs: node capabilities (untrusted, from an authenticated node session): `engines`, `nexus_native`, `loaded`;
// the gateway's own parity pass list (GATEWAY_NEXUS_PARITY_LIST_FILE, operator-reviewed).
// Outputs: the native models a node may be routed (attachedPeer.native), used by setLoaded.
//
// Security controls:
//   - the gateway's pass list is the authority (ADR-038 X1, NIST AC-6, CWE-807): a `nexus/` model counts only when
//     the node offers the nexus-native lane, reports a valid runtime engine_version, and the gateway's own list pins
//     the same runtime container name, container digest and engine version (not expired). With no list, no native
//     model is routed;
//   - a `nexus/` name from a node without that proof is dropped, so an Ollama model renamed into the namespace can
//     never be routed as a native one (CWE-436);
//   - strict types and the same allow-list patterns as the node; at most maxNativeClaims entries read (CWE-20,
//     CWE-400).
//
// Dependencies: standard library only.

import (
	"sort"
	"strings"
	"time"
)

// nativePrefix is the network namespace of native NEXUS models.
const nativePrefix = "nexus/"

// maxNativeClaims caps the native models read from one node (the node sends at most 64).
const maxNativeClaims = 64

// isNativeModel reports whether model is in the native namespace.
func isNativeModel(model string) bool { return strings.HasPrefix(model, nativePrefix) }

// nativeVersionOf is the node's runtime engine_version from `nexus_native`, or "" when the record is missing or bad.
func nativeVersionOf(caps Map) string {
	rec, _ := caps["nexus_native"].(Map)
	if pv, ok := rec["profile_version"].(float64); !ok || pv != 1 {
		return ""
	}
	if ver, _ := rec["engine_version"].(string); nexusVersionRe.MatchString(ver) {
		return ver
	}
	return ""
}

// nativeModelsOf returns the native models (name -> digest) the gateway may route to the node with capabilities
// caps: claimed in `loaded`, on a node that offers the nexus-native lane, and confirmed by l for the node's runtime
// version (see the file header). An empty map when nothing qualifies.
func nativeModelsOf(caps Map, l *parityList, now time.Time) map[string]string {
	out := map[string]string{}
	ver := nativeVersionOf(caps)
	if ver == "" || l == nil {
		return out
	}
	lanes := engineLanesOf(caps, "")
	native := false
	for _, ln := range lanes {
		native = native || ln.Kind == laneNexusNative
	}
	if !native {
		return out
	}
	list, _ := caps["loaded"].([]any)
	for i, x := range list {
		if i >= maxNativeClaims {
			break
		}
		e, _ := x.(Map)
		name, _ := e["name"].(string)
		digest, _ := e["digest"].(string)
		digest = strings.ToLower(digest)
		if !isNativeModel(name) || !modelNameRe.MatchString(name) || !parityDigestRe.MatchString(digest) {
			continue
		}
		rm := strings.TrimPrefix(name, nativePrefix)
		if !parityRuntimeRe.MatchString(rm) {
			continue // SECURITY: one namespace level, allow-listed characters (CWE-20)
		}
		if l.matchNative(rm, digest, ver, now) { // SECURITY: the gateway's own reviewed list decides (AC-6, X1)
			out[name] = digest
		}
	}
	return out
}

// catalogEngine is a catalog model's engine for GET /v1/models: "nexus-native" for the native namespace, else
// "ollama" (an Ollama model, which a NEXUS proxy may front).
func catalogEngine(model string) string {
	if isNativeModel(model) {
		return laneNexusNative
	}
	return laneOllama
}

// modelLaneKinds is the lane kinds of n that can run model: only nexus-native for a native model; for an Ollama
// model the node's Ollama lane and its NEXUS proxy (which fronts Ollama), never native or swarm lanes.
func modelLaneKinds(n *Node, model string) []string {
	if isNativeModel(model) {
		return []string{laneNexusNative}
	}
	out := []string{}
	for _, l := range n.lanesOrLegacy() {
		if l.Kind == laneOllama || l.Kind == laneNexusProxy {
			out = append(out, l.Kind)
		}
	}
	if len(out) == 0 {
		out = append(out, laneOllama)
	}
	return out
}

// sortedSet returns the keys of m, sorted.
func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
