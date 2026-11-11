package gateway

import (
	"strings"
	"testing"
)

// TestComposeCheckRoute drives compose_check through the tool route against a fake node: a viewer may call it (read
// class), nothing is written, and the answer carries verdict, findings and the safe document.
func TestComposeCheckRoute(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	n := &patchNode{files: map[string]string{
		"docker-compose.yml": "services:\n  app:\n    image: busybox:1.37\n    volumes:\n      - /:/host\n      - data:/data\n    ports: ['8080:80']\n",
		"ok.yml":             "services:\n  app:\n    image: busybox@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n",
		"notes.txt":          "this is not a compose file: [\n",
		"empty.yml":          "services: {}\n",
	}}
	tn.reply = n.reply
	call := func(key, path string) resp {
		return ae.call("POST", toolPath(pid, "compose_check"), key, Map{"arguments": Map{"path": path}})
	}
	r := mustStatus(t, call(viewer, "docker-compose.yml"), 200, "viewer check")
	st := r.json["structured"].(map[string]any)
	if r.json["is_error"] != false || r.json["untrusted"] != true || st["verdict"] != "changed" || len(st["findings"].([]any)) < 3 {
		t.Fatalf("check: %s", r.text)
	}
	app := st["sanitized"].(map[string]any)["services"].(map[string]any)["app"].(map[string]any)
	if strings.Contains(r.text, "/host") || app["ports"] != nil || len(app["volumes"].([]any)) != 1 || st["services"].([]any)[0] != "app" {
		t.Fatalf("sanitized: %s", r.text)
	}
	if st = mustStatus(t, call(owner, "ok.yml"), 200, "safe file").json["structured"].(map[string]any); st["verdict"] != "safe" {
		t.Fatalf("safe file: %v", st)
	}
	st = mustStatus(t, call(owner, "empty.yml"), 200, "empty").json["structured"].(map[string]any)
	if st["verdict"] != "refused" || st["sanitized"] != nil {
		t.Fatalf("refused file: %v", st)
	}
	for path, code := range map[string]string{"notes.txt": "invalid_compose", "missing.yml": "read_failed"} {
		if r := mustStatus(t, call(owner, path), 200, path); r.json["is_error"] != true || patchErrCode(r) != code {
			t.Fatalf("%s: want %s, got %s", path, code, r.text)
		}
	}
	// SECURITY: a read tool: the node saw reads only, and a path outside the workspace is refused before any call.
	if len(n.writes) != 0 {
		t.Fatalf("compose_check wrote: %v", n.writes)
	}
	if r := call(owner, "../etc/compose.yml"); r.status != 400 {
		t.Fatalf("traversal: %d %s", r.status, r.text)
	}
	if tool := workspaceTools["compose_check"]; toolNeedsApproval(tool) || toolAccessClass(tool) != "read" || tool.Kind != toolKindGateway {
		t.Fatalf("compose_check must be a read tool of the gateway kind: %+v", tool)
	}
}
