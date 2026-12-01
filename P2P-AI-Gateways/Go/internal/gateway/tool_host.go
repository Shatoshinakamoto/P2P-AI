// tool_host.go decides which attached nodes may host tools: project copies, sandbox runs, web fetches,
// compose tests and process sessions (ADR-037 P3, docs/features/desktop-config-gateway-sandbox.md section 2.4).
//
// How it works: a node says which work it takes with the capabilities field "role" (NODE-SPEC section 3):
// "models" (inference only), "tools" (a sandbox and project copies, no models) or "both" (the default, also
// when the field is missing, as every node before ADR-037 P3). The gateway's GATEWAY_TOOL_HOST picks where
// tools may run:
//
//	any         every node that offers tools (the default; the behaviour before P3)
//	gateway     only the gateway's own tools nodes, named by peer id in GATEWAY_LOCAL_TOOL_PEERS
//	            (the volunteer setup's --gateway-sandbox tools-node starts one next to the gateway,
//	            and GATEWAY_SANDBOX=local runs one inside the gateway, gateway_sandbox.go)
//	tools-node  only nodes with role "tools" (the gateway's own included)
//
// The decision is applied once, where a node's capabilities arrive (node_attach.go): a node that may not host
// tools is recorded with no sandbox, web runner or compose broker and without its workspace record, so no
// code path (copies, runs, probes, tools, sessions, web, compose) can send it tool work, the same way an
// unaccepted host runner is treated (runs.go runnerAccepted). A "tools" node's model list is ignored, so it
// gets no inference.
//
// Inputs / trust boundaries: the role is node-claimed (untrusted) and can only take work away from a node,
// never add rights: "models" drops its tool records, "tools" drops its models, and any other value counts as
// "both". GATEWAY_LOCAL_TOOL_PEERS is operator configuration; a peer id is bound to the node's Ed25519 key by
// the attach handshake (NODE-SPEC section 4), so a node cannot claim to be a local tools node by its name.
//
// SECURITY controls:
//   - Deny by default under "gateway" and "tools-node": a node that is not named or not a tools node gets no
//     tool records at all (NIST AC-4, AC-6, CM-7).
//   - The gateway's own tools nodes are its operator's computer, so they are routed at trust "private"
//     (unless open enrollment admitted them, which stays public, ADR-021); every call still needs the run's
//     trust level (trust.go): the host choice narrows where work may go, it never lowers the level
//     (NIST AC-4, CWE-269).
//   - Strict parsing: the role is one of three fixed words; GATEWAY_TOOL_HOST and the peer ids are
//     allow-listed in Config.Validate (CWE-20).
//
// Dependencies: Go standard library only.
package gateway

// Node roles (capabilities field "role").
const (
	roleBoth   = "both"
	roleModels = "models"
	roleTools  = "tools"
)

// GATEWAY_TOOL_HOST values.
const (
	toolHostAny       = "any"
	toolHostGateway   = "gateway"
	toolHostToolsNode = "tools-node"
)

// nodeRole is the role a node reports: "models" or "tools" when it says exactly that, otherwise "both".
// SECURITY: strict type and value; anything else keeps the pre-P3 meaning (CWE-20).
func nodeRole(caps Map) string {
	switch r, _ := caps["role"].(string); r {
	case roleModels, roleTools:
		return r
	}
	return roleBoth
}

// localToolPeer reports whether peerID is one of the gateway's own tools nodes (GATEWAY_LOCAL_TOOL_PEERS).
func localToolPeer(c *Config, peerID string) bool {
	for _, p := range c.LocalToolPeers {
		if p == peerID {
			return true
		}
	}
	return false
}

// toolHostAllowed reports whether a node with this peer id and role may host tools under GATEWAY_TOOL_HOST.
// A "models" node never does.
func toolHostAllowed(c *Config, peerID, role string) bool {
	if role == roleModels {
		return false
	}
	switch c.ToolHost {
	case toolHostGateway:
		return localToolPeer(c, peerID)
	case toolHostToolsNode:
		return role == roleTools || localToolPeer(c, peerID)
	}
	return true // "any" (and the empty value of a Config built in code)
}

// withoutWorkspace returns caps without its "workspace" record, so no project copy and no host tool is placed on
// the node (workspaceLimits and hasWorkspaceFeature then find nothing). The node's own map is not changed.
func withoutWorkspace(caps Map) Map {
	if _, ok := caps["workspace"]; !ok {
		return caps
	}
	out := make(Map, len(caps))
	for k, v := range caps {
		if k != "workspace" {
			out[k] = v
		}
	}
	return out
}
