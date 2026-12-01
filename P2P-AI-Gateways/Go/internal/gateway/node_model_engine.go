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
// Dependencies: standard library only.

import "regexp"

// nexusVersionRe matches the node's own allow-list for engine_version (nexus_backend.go).
var nexusVersionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$`)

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
