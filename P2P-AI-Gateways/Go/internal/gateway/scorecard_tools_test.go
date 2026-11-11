package gateway

// scorecard_tools_test.go -- keeps deploy/toolcall-tasks.json (scripts/toolcall_scorecard.py) honest: the tools it
// offers a model must be exact copies of this gateway's tool table, so the score measures the real tools.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScorecardToolsMatchGateway(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "deploy", "toolcall-tasks.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skip("deploy/toolcall-tasks.json is not in this checkout")
	}
	// Maintainers: UPDATE_SCORECARD_TOOLS=1 go test -run TestScorecardToolsMatchGateway rewrites the file's "tools"
	// from the gateway's table (names stay as listed in the file), then checks it as usual.
	if os.Getenv("UPDATE_SCORECARD_TOOLS") == "1" {
		var whole map[string]any
		if err := json.Unmarshal(raw, &whole); err != nil {
			t.Fatal(err)
		}
		list, _ := whole["tools"].([]any)
		for i, e := range list {
			m, _ := e.(map[string]any)
			name, _ := m["name"].(string)
			if tool, known := workspaceTools[name]; known {
				entry := map[string]any{"name": name, "description": tool.Desc, "parameters": tool.Params}
				if ex, has := agentToolExamples[name]; has {
					entry["example"] = ex // the example shown to small models (agent_examples.go)
				}
				list[i] = entry
			}
		}
		if raw, err = json.MarshalIndent(whole, "", "  "); err != nil {
			t.Fatal(err)
		}
		raw = append(raw, '\n')
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var doc struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			Parameters  map[string]any `json:"parameters"`
			Example     map[string]any `json:"example"`
		} `json:"tools"`
		Tasks []struct {
			ID     string `json:"id"`
			Expect struct {
				Tool *string        `json:"tool"`
				Args map[string]any `json:"args"`
			} `json:"expect"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Tools) == 0 || len(doc.Tasks) == 0 {
		t.Fatal("empty task file")
	}
	for _, d := range doc.Tools {
		tool, known := workspaceTools[d.Name]
		if !known {
			t.Errorf("%s is not a gateway tool", d.Name)
			continue
		}
		// Compare through JSON so Go literal types ([]string, int) do not matter.
		b, _ := json.Marshal(tool.Params)
		var want map[string]any
		_ = json.Unmarshal(b, &want)
		if d.Description != tool.Desc || !reflect.DeepEqual(d.Parameters, want) {
			t.Errorf("%s differs from the gateway's tool table; regenerate deploy/toolcall-tasks.json", d.Name)
		}
		// The example must be the gateway's own (or absent on both sides).
		var wantEx map[string]any
		if ex, has := agentToolExamples[d.Name]; has {
			eb, _ := json.Marshal(ex)
			_ = json.Unmarshal(eb, &wantEx)
		}
		if !reflect.DeepEqual(d.Example, wantEx) {
			t.Errorf("%s: example differs from agent_examples.go; regenerate deploy/toolcall-tasks.json", d.Name)
		}
	}
	// Every field a task checks is an argument of the expected tool.
	for _, task := range doc.Tasks {
		if task.Expect.Tool == nil {
			continue
		}
		props := schemaProps(workspaceTools[*task.Expect.Tool].Params)
		for field := range task.Expect.Args {
			if _, has := props[field]; !has {
				t.Errorf("task %s checks %s, which %s does not have", task.ID, field, *task.Expect.Tool)
			}
		}
	}
}
