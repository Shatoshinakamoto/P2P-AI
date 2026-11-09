package gateway

// mcp_endpoint_toolerror_test.go: a tool that runs on the node but fails there (the toolkit
// answers is_error, for example not_found) must reach the MCP client as isError: true, so a
// model never takes a failed call for a success. Found by the slice H2 Docker check.

import (
	"strings"
	"testing"
)

func TestMCPEndpointNodeToolError(t *testing.T) {
	ae := mcpEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	c := newMCP(t, ae, viewer, pid, "")
	c.initialize("2025-06-18")

	// The toolkit's answer for a missing file: the call ran, the tool failed.
	tn.set(func(b Map) Map {
		return Map{"ok": true, "workspace_id": b["workspace_id"], "tool": b["tool"], "is_error": true, "untrusted": true,
			"structured": Map{"error": Map{"code": "not_found", "message": "no such file"}}}
	}, nil)
	isErr, body, raw := toolResult(t, c.request("tools/call", Map{"name": "read_file", "arguments": Map{"path": "missing.txt"}}), "missing file")
	structured, _ := body["structured"].(map[string]any)
	e, _ := structured["error"].(map[string]any)
	if !isErr || body["is_error"] != true || e["code"] != "not_found" || raw["structuredContent"] == nil || tn.count() != 1 {
		t.Fatalf("node tool error: isError %v, %v", isErr, raw)
	}

	// A call that succeeds stays isError: false.
	tn.set(nil, nil)
	isErr, body, _ = toolResult(t, c.request("tools/call", Map{"name": "read_file", "arguments": Map{"path": "a.txt"}}), "read")
	if isErr || body["is_error"] != false || !strings.Contains(body["object"].(string), "tool_result") {
		t.Fatalf("success: isError %v, %v", isErr, body)
	}
}
