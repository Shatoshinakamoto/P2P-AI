package node

// activity_test.go - tests of the activity list (activity.go, NODE-SPEC 9.1): the ring keeps metadata only, cleans
// hostile strings (CWE-117), stays bounded (CWE-400), and the loopback /activity route serves it newest first.

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestActivityRingOrderCapAndOutcomes(t *testing.T) {
	a := NewActivity()
	now := time.Unix(1000, 0)
	a.now = func() time.Time { return now }
	a.Begin("c1", "health_check", nil)
	now = now.Add(25 * time.Millisecond)
	a.End("c1", true, "")
	a.Begin("c2", "run_inference", nil)
	a.End("c2", false, "resource_exhausted")
	a.Begin("c3", "run_inference", nil)
	a.End("c3", false, "internal")
	a.Begin("c4", "run_job", nil)
	a.Settle("c4")
	a.End("nobody-began-this", true, "") // ignored
	got, total := a.List(10)
	if total != 4 || len(got) != 4 {
		t.Fatalf("total=%d len=%d", total, len(got))
	}
	want := []string{"forwarded", "failed", "refused", "ok"}
	for i, w := range want {
		if got[i].Outcome != w {
			t.Fatalf("entry %d = %+v, want %s", i, got[i], w)
		}
	}
	if got[3].Ms != 25 || got[3].Time != 1000 || got[2].Code != "resource_exhausted" {
		t.Fatalf("%+v", got)
	}
	// SECURITY: the ring never grows past its cap (CWE-400).
	for i := 0; i < activityCap+50; i++ {
		a.Refused("unverified", "unauthenticated")
	}
	got, total = a.List(1000) // out of range: falls back to 100
	if len(got) != 100 || total != uint64(4+activityCap+50) {
		t.Fatalf("len=%d total=%d", len(got), total)
	}
	got, _ = a.List(activityCap)
	if len(got) != activityCap {
		t.Fatal(len(got))
	}
}

func TestActivityWaitingIsBoundedAndOldestBecomesForwarded(t *testing.T) {
	a := NewActivity()
	for i := 0; i < activityWait+3; i++ {
		a.Begin(fmt.Sprintf("c%d", i), "load_model", map[string]any{"model": map[string]any{"name": "m"}})
	}
	if len(a.pending) != activityWait {
		t.Fatal(len(a.pending))
	}
	got, total := a.List(10)
	if total != 3 || got[0].Outcome != "forwarded" || got[2].Model != "m" {
		t.Fatalf("%d %+v", total, got)
	}
	// The three oldest went first: c0, c1, c2 are no longer waiting.
	if a.pending["c0"] != nil || a.pending["c2"] != nil || a.pending["c3"] == nil {
		t.Fatal("wrong eviction order")
	}
}

func TestActivityKeepsMetadataOnlyAndCleansStrings(t *testing.T) {
	a := NewActivity()
	body := map[string]any{"workspace_id": "ws\x1b[31m-1", "tool": "write_file\u202e", "arguments": map[string]any{
		"path": "src/\nmain.go", "content": "SECRET-CONTENT", "token": "tok-123"}}
	a.Begin("c1", "workspace_tool", body)
	a.End("c1", true, "")
	a.Begin("c2", "load_model", map[string]any{"model": map[string]any{"name": "llama3.2:1b", "digest": "d"}, "prompt": "hidden"})
	a.End("c2", false, "not_found")
	a.Begin("c3", "workspace_tool", map[string]any{"arguments": map[string]any{"path": strings.Repeat("p", 5000)}})
	a.End("c3", true, "")
	got, _ := a.List(10)
	raw, _ := json.Marshal(got)
	for _, bad := range []string{"SECRET-CONTENT", "tok-123", "hidden", "\x1b", "\u202e", "\n"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("activity kept %q: %s", bad, raw)
		}
	}
	w := got[2]
	if w.Tool != "write_file" || w.Path != "src/main.go" || w.Workspace != "ws[31m-1" || w.Command != "workspace_tool" {
		t.Fatalf("%+v", w)
	}
	if got[1].Model != "llama3.2:1b" || got[1].Outcome != "refused" || got[1].Code != "not_found" {
		t.Fatalf("%+v", got[1])
	}
	if len([]rune(got[0].Path)) != activityField {
		t.Fatal(len(got[0].Path))
	}
	var nilA *Activity // a node without a list must not panic
	nilA.Begin("x", "y", nil)
	nilA.End("x", true, "")
	nilA.Settle("x")
	nilA.Refused("x", "y")
}

func TestActivityThroughEnvelopesAndStatusRoute(t *testing.T) {
	gw, _, n := setup(t)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	n.Cfg.StatusListen = addr
	if err := n.startStatus(); err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	if err := n.Register(); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Workspaces.Acquire("ws-a"); err != nil {
		t.Fatal(err)
	}
	if err := n.Workspaces.Write("ws-a", "demo.txt", []byte("PRIVATE-BYTES"), false, 0); err != nil {
		t.Fatal(err)
	}
	env := gw.Envelope(cmd("a1", "workspace_read", map[string]any{"workspace_id": "ws-a", "path": "demo.txt", "max_bytes": 1024}), EnvOpts{})
	n.HandleEnvelope(&env)
	env = gw.Envelope(cmd("a2", "health_check", map[string]any{}), EnvOpts{})
	n.HandleEnvelope(&env)
	// An envelope signed with another key: refused before any handler, payload not trusted.
	_, other, _ := ed25519.GenerateKey(nil)
	env = gw.Envelope(cmd("a3", "workspace_read", map[string]any{"workspace_id": "ws-a", "path": "evil"}), EnvOpts{Key: other})
	n.HandleEnvelope(&env)

	resp, err := http.Get("http://" + addr + "/activity?limit=5")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Object string          `json:"object"`
		Data   []ActivityEntry `json:"data"`
		Total  uint64          `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Object != "list" || out.Total != 3 || len(out.Data) != 3 {
		t.Fatalf("%+v", out)
	}
	if d := out.Data[0]; d.Command != "unverified" || d.Outcome != "refused" || d.Code != "unauthenticated" || d.Path != "" {
		t.Fatalf("%+v", d)
	}
	if d := out.Data[1]; d.Command != "health_check" || d.Outcome != "ok" {
		t.Fatalf("%+v", d)
	}
	if d := out.Data[2]; d.Command != "workspace_read" || d.Workspace != "ws-a" || d.Outcome != "ok" {
		t.Fatalf("%+v", d)
	}
	// Writing is not allowed on the route.
	if r, err := http.Post("http://"+addr+"/activity", "application/json", strings.NewReader("{}")); err != nil || r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatal(err, r)
	}
}
