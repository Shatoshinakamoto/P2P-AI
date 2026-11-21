package node

// activity_vectors_test.go - the shared NODE-SPEC 9.1 cases in spec/vectors.json "activity", which every node
// language runs: string cleaning and cutting (CWE-117, CWE-400), outcome sorting, the metadata kept per command type
// (never prompts, contents or other arguments; CWE-200) and the limit rule of GET /activity.

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
)

type activityVectors struct {
	Text []struct {
		In  string `json:"in"`
		N   int    `json:"n"`
		Out string `json:"out"`
	} `json:"text"`
	Outcome []struct {
		Ok      bool   `json:"ok"`
		Code    string `json:"code"`
		Outcome string `json:"outcome"`
		CodeOut string `json:"code_out"`
	} `json:"outcome"`
	Begin []struct {
		Type  string            `json:"type"`
		Body  map[string]any    `json:"body"`
		Entry map[string]string `json:"entry"`
	} `json:"begin"`
	Limit []struct {
		Q     *string `json:"q"`
		Count int     `json:"count"`
	} `json:"limit"`
}

func loadActivityVectors(t *testing.T) activityVectors {
	t.Helper()
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		A activityVectors `json:"activity"`
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.A.Text) == 0 || len(v.A.Begin) == 0 {
		t.Fatalf("vectors: %v", err)
	}
	return v.A
}

func TestActivityVectors(t *testing.T) {
	v := loadActivityVectors(t)
	for i, c := range v.Text {
		if got := activityText(c.In, c.N); got != c.Out {
			t.Errorf("text %d: activityText(%q, %d) = %q, want %q", i, c.In, c.N, got, c.Out)
		}
	}
	for i, c := range v.Outcome {
		o, code := outcomeOf(c.Ok, c.Code)
		if o != c.Outcome || code != c.CodeOut {
			t.Errorf("outcome %d: (%v, %q) -> (%q, %q), want (%q, %q)", i, c.Ok, c.Code, o, code, c.Outcome, c.CodeOut)
		}
	}
	for i, c := range v.Begin {
		a := NewActivity()
		a.Begin("c", c.Type, c.Body)
		a.End("c", true, "")
		got, _ := a.List(1)
		e := got[0]
		m := map[string]string{"command": e.Command}
		for k, s := range map[string]string{"tool": e.Tool, "path": e.Path, "workspace": e.Workspace, "model": e.Model} {
			if s != "" {
				m[k] = s
			}
		}
		if !reflect.DeepEqual(m, c.Entry) {
			t.Errorf("begin %d (%s): kept %v, want %v", i, c.Type, m, c.Entry)
		}
	}
	for i, c := range v.Limit {
		a := NewActivity()
		for j := 0; j < 600; j++ {
			a.Begin(fmt.Sprint(j), "health_check", nil)
			a.End(fmt.Sprint(j), true, "")
		}
		// The same parse as the /activity handler: a non-number means the default.
		limit := 100
		if c.Q != nil {
			if n, err := strconv.Atoi(*c.Q); err == nil {
				limit = n
			}
		}
		if got, total := a.List(limit); len(got) != c.Count || total != 600 {
			t.Errorf("limit %d (%v): %d entries, total %d; want %d", i, c.Q, len(got), total, c.Count)
		}
	}
}
