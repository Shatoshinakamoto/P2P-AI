package node

// engine_lanes.go — NX-1 (P2P-AI docs/brainstorm/04 section 2): the `engines` list in this node's capabilities.
//
// Purpose: tell the gateway which engine lanes this volunteer offers, so it can show NEXUS capacity separately from
// plain Ollama ("bruteforce") capacity, route heavy work to NEXUS and light work to Ollama, and place the node in
// the right automatic-cluster pool (gateway engine_lanes.go, engine_routing.go, autocluster.go).
// Inputs: the engine inference goes to now (Ollama.Engine) and the NEXUS handshake record (NexusInfo), both local.
// Outputs: a bounded JSON list for the capabilities message. Today it holds "ollama" and, while the NEXUS proxy is
// in use, "nexus-proxy". "nexus-native" and "nexus-swarm" are not sent until ADR-038 E4 gives this node a native
// backend: the node never advertises a lane it cannot serve (CWE-345, honest adverts).
// Security controls: only fixed lane words; handshake feature words are re-filtered against the gateway's
// allow-list pattern and capped, so nothing odd reaches the gateway's logs or admin UI (CWE-20, CWE-117). The list
// grants nothing: the gateway uses it only to order or narrow nodes that passed its own filters (NIST AC-6).
// Dependencies: standard library only.

import "regexp"

// laneFeatureRe mirrors the gateway's allow-list for lane feature words.
var laneFeatureRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

const maxLaneFeatures = 16

// enginesWire builds the `engines` capabilities list for engine ("ollama" or "nexus-proxy") and the NEXUS
// handshake (nil when NEXUS is not in use).
func enginesWire(engine string, info *NexusInfo) []map[string]any {
	lanes := []map[string]any{{"kind": ModelEngineOllama}}
	if engine != ModelEngineNexusProxy {
		return lanes
	}
	// SECURITY: feature words come from the local proxy's handshake; keep only allow-listed words (CWE-20).
	features := []string{}
	if info != nil {
		for _, f := range info.Features {
			if laneFeatureRe.MatchString(f) && len(features) < maxLaneFeatures {
				features = append(features, f)
			}
		}
	}
	return append(lanes, map[string]any{"kind": ModelEngineNexusProxy, "front_of": ModelEngineOllama, "features": features})
}
