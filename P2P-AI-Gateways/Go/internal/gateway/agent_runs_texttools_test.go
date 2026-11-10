package gateway

import "testing"

func TestTextToolCalls(t *testing.T) {
	allowed := map[string]workspaceTool{"read_file": {Name: "read_file"}, "write_file": {Name: "write_file"}}
	cases := []struct {
		text string
		want int
	}{
		{"```json\n{\"name\": \"read_file\", \"arguments\": {\"path\": \"calc.py\"}}\n```", 1},
		{"<tool_call>{\"name\":\"write_file\",\"arguments\":\"{\\\"path\\\":\\\"a.py\\\",\\\"text\\\":\\\"x\\\"}\"}</tool_call>", 1},
		{`{"function": {"name": "read_file", "parameters": {"path": "x"}}}`, 1},
		{`{"name": "rm_rf", "arguments": {}}`, 0},    // not an allowed tool
		{`{"name": "read_file", "arguments": 5}`, 0}, // bad arguments
		{"no call here, just { braces", 0},
		{`{"name":"read_file","arguments":{"path":"a"}} then {"name":"read_file","arguments":{"path":"b"}}`, 2},
	}
	for _, c := range cases {
		if got := textToolCalls(c.text, allowed); len(got) != c.want {
			t.Errorf("%q: %d calls, want %d (%v)", c.text, len(got), c.want, got)
		}
	}
	if textToolCalls(`{"name":"read_file","arguments":{}}`, nil) != nil {
		t.Error("a run without tools reads no calls from text")
	}
	got := textToolCalls(`{"name":"read_file","arguments":{"path":"calc.py"}}`, allowed)
	c := parseAgentCall(got[0])
	if c.name != "read_file" || c.args["path"] != "calc.py" {
		t.Fatalf("parsed call: %+v", c)
	}
}
