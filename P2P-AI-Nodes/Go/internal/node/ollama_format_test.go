package node

// ollama_format_test.go -- the optional "format" schema of run_inference (chatFormat in ollama.go).
// SECURITY test: only a bounded JSON object reaches Ollama; anything else is dropped.

import (
	"strings"
	"testing"
)

func TestChatFormat(t *testing.T) {
	ok := map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string", "enum": []any{"read_file"}}}}
	if f, good := chatFormat(ok); !good || f["type"] != "object" {
		t.Fatalf("a small schema was dropped: %v", f)
	}
	deep := map[string]any{}
	cur := deep
	for i := 0; i < maxFormatDepth+2; i++ {
		next := map[string]any{}
		cur["properties"] = next
		cur = next
	}
	for name, bad := range map[string]any{
		"absent":    nil,
		"string":    "json",
		"list":      []any{ok},
		"empty":     map[string]any{},
		"too deep":  deep,
		"too large": map[string]any{"description": strings.Repeat("a", maxFormatBytes)},
	} {
		if _, good := chatFormat(bad); good {
			t.Errorf("%s format was forwarded", name)
		}
	}
}
