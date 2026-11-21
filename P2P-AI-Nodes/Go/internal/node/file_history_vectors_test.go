package node

// file_history_vectors_test.go - the shared NODE-SPEC 9.2 cases in spec/vectors.json "file_history", which every
// node with a file history checks (Go here, Python in tests/test_file_history.py): multiset line counts, and what
// each write tool records from its paths' states before and after the call. SECURITY: the cases include a path
// with control and format characters, which must be cleaned before it is written (CWE-117), and the entries hold
// metadata only (CWE-200).

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type histVecState struct {
	Exists  bool    `json:"exists"`
	Dir     bool    `json:"dir"`
	Regular bool    `json:"regular"`
	Size    int64   `json:"size"`
	Text    *string `json:"text"`
}

func (s histVecState) state() fileState {
	f := fileState{exists: s.Exists, dir: s.Dir, regular: s.Regular, size: s.Size}
	if s.Text != nil {
		f.text, f.textOK = []byte(*s.Text), true
	}
	return f
}

func TestFileHistoryVectors(t *testing.T) {
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		H struct {
			LineCounts  [][4]any `json:"line_counts"`
			ToolChanges []struct {
				Tool       string                  `json:"tool"`
				Arguments  map[string]any          `json:"arguments"`
				Before     map[string]histVecState `json:"before"`
				After      map[string]histVecState `json:"after"`
				Structured any                     `json:"structured"`
				Changes    []map[string]any        `json:"changes"`
			} `json:"tool_changes"`
		} `json:"file_history"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.H.LineCounts) == 0 || len(v.H.ToolChanges) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	for _, c := range v.H.LineCounts {
		a, r := lineCounts([]byte(c[0].(string)), []byte(c[1].(string)))
		if a != int(c[2].(float64)) || r != int(c[3].(float64)) {
			t.Errorf("line_counts %q -> %q: +%d -%d", c[0], c[1], a, r)
		}
	}
	for i, c := range v.H.ToolChanges {
		before, after := map[string]fileState{}, map[string]fileState{}
		for k, s := range c.Before {
			before[k] = s.state()
		}
		for k, s := range c.After {
			after[k] = s.state()
		}
		got := []map[string]any{}
		for _, fc := range toolChanges(c.Tool, c.Arguments, before, after, c.Structured) {
			// The cleaning recordChanges applies before writing.
			fc.Path, fc.From, fc.Tool = activityText(fc.Path, histPathChars), activityText(fc.From, histPathChars), activityText(fc.Tool, 64)
			raw, _ := json.Marshal(fc)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			delete(m, "time")
			got = append(got, m)
		}
		want := c.Changes
		if want == nil {
			want = []map[string]any{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("case %d (%s): got %v, want %v", i, c.Tool, got, want)
		}
	}
}
