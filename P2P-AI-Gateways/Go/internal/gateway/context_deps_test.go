package gateway

import (
	"strings"
	"testing"
)

// context_deps lists what package manifests declare; the outline of a manifest does not show them.
func TestContextDeps(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c) })
	newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	gomod := "module x\n\nrequire (\n\tgithub.com/a/b v1.2.3\n\tgolang.org/x/y v0.1.0 // indirect\n)\n"
	pkg := `{"dependencies":{"left-pad":"^1.3.0"},"devDependencies":{"vitest":"~1.0.0"}}`
	mustStatus(t, commitTo(ae.env, owner, pid, 1,
		Map{"path": "svc/go.mod", "file_id": simpleUpload(t, ae.env, owner, "go.mod", []byte(gomod))},
		Map{"path": "web/package.json", "file_id": simpleUpload(t, ae.env, owner, "package.json", []byte(pkg))}), 200, "commit")
	buildPool(t, ae.env, owner, pid)
	call := func(tool string, args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/"+tool, viewer, Map{"arguments": args})
	}
	r := mustStatus(t, call("context_deps", Map{}), 200, "deps")
	for _, want := range []string{"github.com/a/b", "v1.2.3", "left-pad", "^1.3.0", "vitest", "(dev)", "(indirect)", `"untrusted":true`} {
		if !strings.Contains(r.text, want) {
			t.Errorf("missing %q: %s", want, r.text)
		}
	}
	if r := mustStatus(t, call("context_deps", Map{"path_prefix": "web"}), 200, "prefix"); strings.Contains(r.text, "github.com/a/b") || !strings.Contains(r.text, "left-pad") {
		t.Errorf("prefix: %s", r.text)
	}
	if r := mustStatus(t, call("context_outline", Map{"path": "svc/go.mod"}), 200, "outline"); strings.Contains(r.text, "v1.2.3") {
		t.Errorf("outline shows dependencies: %s", r.text)
	}
	if r := call("context_deps", Map{"max_results": 99.0}); !strings.Contains(r.text, "invalid_argument") && r.status < 400 {
		t.Errorf("bad max accepted: %s", r.text)
	}
}
