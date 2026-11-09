package gateway

// node_workspace_tools_table_test.go checks that the gateway's tool table
// (builtinWorkspaceTools in node_workspace_tools.go) says the same as the Go node's
// fs-workspace toolkit (P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/tools.mjs): the
// same tool names, write flags, descriptions and argument schemas. Models in agent runs and
// MCP clients read the gateway's copy, so a copy that drifts from the toolkit misleads them
// (the toolkit still checks every call against its own schema).
//
// The test loads tools.mjs with Node.js. It skips when Node.js or the repository's node
// folder is not there (for example in a checkout of the gateway module alone).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestWorkspaceToolTableMatchesToolkit(t *testing.T) {
	src, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "P2P-AI-Nodes", "Go", "internal", "node", "toolkits", "fs-workspace", "tools.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); err != nil {
		t.Skip("the node toolkit is not in this checkout")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	// The script imports the module by file URL and prints its TOOLS array; the path is an
	// argument, never part of the script text.
	script := `import { pathToFileURL } from "node:url";
const m = await import(pathToFileURL(process.argv[1]).href);
process.stdout.write(JSON.stringify(m.TOOLS));`
	out, err := exec.Command(node, "--input-type=module", "-e", script, src).Output()
	if err != nil {
		t.Skipf("Node.js could not load the toolkit: %v", err)
	}
	var kit []struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		InputSchema map[string]any `json:"inputSchema"`
		Annotations struct {
			ReadOnly bool `json:"readOnlyHint"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(out, &kit); err != nil {
		t.Fatal(err)
	}
	var kitNames, gwNames []string
	for _, k := range kit {
		kitNames = append(kitNames, k.Name)
	}
	for n := range builtinWorkspaceTools() {
		gwNames = append(gwNames, n)
	}
	sort.Strings(kitNames)
	sort.Strings(gwNames)
	if !reflect.DeepEqual(kitNames, gwNames) {
		t.Fatalf("toolkit tools %v, gateway table %v", kitNames, gwNames)
	}
	table := builtinWorkspaceTools()
	for _, k := range kit {
		g := table[k.Name]
		if g.Write == k.Annotations.ReadOnly {
			t.Errorf("%s: gateway write=%v, toolkit readOnlyHint=%v", k.Name, g.Write, k.Annotations.ReadOnly)
		}
		if g.Desc != k.Description {
			t.Errorf("%s: description\n gateway %q\n toolkit %q", k.Name, g.Desc, k.Description)
		}
		// Compare the schemas as JSON values (numbers become float64 on both sides).
		raw, err := json.Marshal(g.Params)
		if err != nil {
			t.Fatal(err)
		}
		var params map[string]any
		if err := json.Unmarshal(raw, &params); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(params, k.InputSchema) {
			gs, _ := json.Marshal(params)
			ks, _ := json.Marshal(k.InputSchema)
			t.Errorf("%s: input schema\n gateway %s\n toolkit %s", k.Name, gs, ks)
		}
	}
}
