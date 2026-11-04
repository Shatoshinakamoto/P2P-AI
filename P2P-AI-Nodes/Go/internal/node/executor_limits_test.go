package node

import (
	"strings"
	"testing"
)

func TestPreparePromptCapsMessagesAndFilesTogether(t *testing.T) {
	messages := []any{map[string]any{"role": "user", "content": strings.Repeat("m", 400)}}
	if _, err := PreparePrompt(map[string]any{"messages": messages}, 1<<20, 256); err == nil {
		t.Fatal("oversized messages bypassed max_prompt_bytes")
	}

	if _, err := PreparePrompt(map[string]any{"prompt": "hi", "tools": []any{map[string]any{"function": map[string]any{"description": strings.Repeat("t", 300)}}}}, 1<<20, 128); err == nil {
		t.Fatal("oversized tool definitions bypassed max_prompt_bytes")
	}
	file := map[string]any{"name": "payload.txt", "gzip_b64": CompressB64([]byte(strings.Repeat("f", 450)))}
	body := map[string]any{
		"prompt":   strings.Repeat("p", 100),
		"messages": []any{map[string]any{"role": "user", "content": "short"}},
		"files":    []any{file},
	}
	if _, err := PreparePrompt(body, 1<<20, 500); err == nil {
		t.Fatal("combined prompt, messages and files exceeded max_prompt_bytes without rejection")
	}
}

func TestPreparePromptRejectsMalformedMessages(t *testing.T) {
	if _, err := PreparePrompt(map[string]any{"prompt": "hello", "messages": "not-an-array"}, 1024, 1024); err == nil {
		t.Fatal("malformed messages accepted")
	}
}
