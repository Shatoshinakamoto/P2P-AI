// agent_runs_artifacts_test.go tests the files agent runs keep as artifacts (slice E3,
// agent_runs_artifacts.go): kept files with their provenance, a rewrite replacing the
// artifact, the listing routes and who may use them, the events, the option to turn it off,
// and every reason a file is not kept.
//
// SECURITY: the hostile cases are a node answer that does not match the bytes sent (path,
// length or digest), a file type the upload policy refuses, the owner's quota, the per-run
// cap, and other keys (a project viewer, an outsider, an admin) reading a run's files.
package gateway

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeReply answers workspace_tool commands like the toolkit's write_file (path, bytes and
// SHA-256 of what it was asked to write); mod may change the answer. Other tools get an echo.
func writeReply(mod func(res Map)) func(body Map) Map {
	return func(body Map) Map {
		res := Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false, "untrusted": true}
		args, _ := body["arguments"].(Map)
		if body["tool"] != "write_file" {
			res["structured"] = Map{"echo": args}
			return res
		}
		var data []byte
		if s, isText := args["text"].(string); isText {
			data = []byte(s)
		} else {
			data, _ = base64.StdEncoding.DecodeString(args["base64"].(string))
		}
		sum := sha256.Sum256(data)
		res["structured"] = Map{"path": args["path"], "bytes": len(data), "sha256": hex.EncodeToString(sum[:]), "created": true}
		if mod != nil {
			mod(res)
		}
		return res
	}
}

// approveAll approves the run's write calls one after another until n were approved.
func approveAll(t *testing.T, ae *attachEnv, key, id string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		a := pendingOf(t, ae, key, id)
		mustStatus(t, decide(ae, key, id, Map{"approval_id": a["id"], "decision": "approve",
			"arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	}
}

// completedCalls returns the payloads of the run's tool.completed events, in order.
func completedCalls(t *testing.T, ae *attachEnv, key, id string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, e := range openEvents(t, ae, key, id, "").all(t) {
		if e.typ == "tool.completed" {
			out = append(out, e.data["payload"].(map[string]any))
		}
	}
	return out
}

func sha256Of(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestAgentRunArtifactsKept(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	tn.set(writeReply(nil), nil)
	owner, viewer, pid := copiedProject(t, ae)
	outsider, _ := projectKey(t, ae.env)
	v1, v2, md := "first-ARTIFACT-TEXT-11", "second-ARTIFACT-TEXT-22", "# notes-ARTIFACT-33\n"
	newScript(f,
		callTools(toolCallOf("write_file", Map{"path": "out/a.txt", "text": v1, "create_parents": true})),
		callTools(toolCallOf("write_file", Map{"path": "blob.bin", "text": "not kept"})),
		callTools(toolCallOf("write_file", Map{"path": "notes.md", "base64": base64.StdEncoding.EncodeToString([]byte(md))})),
		callTools(toolCallOf("read_file", Map{"path": "a.txt"})),
		callTools(toolCallOf("write_file", Map{"path": "out/a.txt", "text": v2})),
		func(Map) []Map { return answer("written") })
	id := startRun(t, ae, owner, runBody(pid, "read_file", "write_file"))
	approveAll(t, ae, owner, id, 4)
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted || run["keep_artifacts"] != true || run["artifacts"] != float64(2) {
		t.Fatalf("run: %v", run)
	}

	// The listing: the last content of each kept path, in the order kept, with provenance.
	r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/artifacts", owner, nil), 200, "artifacts")
	data, _ := r.json["data"].([]any)
	if r.json["object"] != "list" || r.json["run_id"] != id || len(data) != 2 {
		t.Fatalf("artifacts: %s", r.text)
	}
	want := []struct {
		path, name, content string
		step                float64
	}{{"notes.md", "notes.md", md, 3}, {"out/a.txt", "a.txt", v2, 5}}
	ids := make([]string, len(want))
	for i, w := range want {
		a := data[i].(map[string]any)
		ids[i], _ = a["id"].(string)
		if a["object"] != "artifact" || a["path"] != w.path || a["filename"] != w.name || a["step"] != w.step ||
			a["call"] != float64(1) || a["run_id"] != id || a["job_id"] != id || a["peer_id"] != f.peer ||
			a["model_id"] != "m" || a["sha256"] != sha256Of(w.content) || a["bytes"] != float64(len(w.content)) ||
			a["download_url"] != "/v1/artifacts/"+ids[i]+"/download" {
			t.Fatalf("artifact %d: %v", i, a)
		}
		got := mustStatus(t, ae.call("GET", "/v1/artifacts/"+ids[i]+"/download", owner, nil), 200, "download")
		if got.text != w.content {
			t.Fatalf("artifact %d content: %q", i, got.text)
		}
	}
	// The job route lists the same files (the run id is their job id).
	jf := mustStatus(t, ae.call("GET", "/v1/jobs/"+id+"/files", owner, nil), 200, "job files")
	if d, _ := jf.json["data"].([]any); len(d) != 2 {
		t.Fatalf("job files: %s", jf.text)
	}

	// Events: the first write kept, the .bin refused by the upload policy, the rewrite
	// replacing the first artifact; artifact.created follows its call's tool.completed.
	done := completedCalls(t, ae, owner, id)
	if len(done) != 5 || done[0]["artifact_id"] == nil || done[1]["artifact_skipped"] != "type_not_allowed" ||
		done[2]["artifact_id"] != ids[0] || done[3]["artifact_id"] != nil || done[3]["artifact_skipped"] != nil ||
		done[4]["artifact_id"] != ids[1] {
		t.Fatalf("tool.completed payloads: %v", done)
	}
	first, _ := done[0]["artifact_id"].(string)
	var created []map[string]any
	evs := openEvents(t, ae, owner, id, "").all(t)
	for i, e := range evs {
		if e.typ == "artifact.created" {
			created = append(created, e.data["payload"].(map[string]any))
			if evs[i-1].typ != "tool.completed" {
				t.Fatalf("artifact.created after %s", evs[i-1].typ)
			}
		}
	}
	if len(created) != 3 || created[0]["artifact_id"] != first || created[0]["replaced"] != false ||
		created[2]["artifact_id"] != ids[1] || created[2]["replaced"] != true || created[2]["sha256"] != sha256Of(v2) ||
		created[2]["step"] != float64(5) || created[2]["path"] != nil {
		t.Fatalf("artifact.created payloads: %v", created)
	}
	// SECURITY: the replaced artifact is gone, so rewrites do not use up the quota (CWE-770).
	if r := ae.call("GET", "/v1/artifacts/"+first, owner, nil); r.status != 404 {
		t.Fatalf("replaced artifact: %d %s", r.status, r.text)
	}
	// The tools route shows each call's artifact outcome.
	tr := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools")
	calls, _ := tr.json["calls"].([]any)
	if len(calls) != 5 || calls[1].(map[string]any)["artifact_skipped"] != "type_not_allowed" ||
		calls[4].(map[string]any)["artifact_id"] != ids[1] {
		t.Fatalf("tools: %s", tr.text)
	}

	// SECURITY: only the run's key lists its files; others get the run's 404, an admin a 403,
	// and nobody else can download them (CWE-639).
	for _, c := range []struct {
		name, key string
		status    int
	}{{"viewer", viewer, 404}, {"outsider", outsider, 404}, {"admin", adminKey, 403}} {
		if r := ae.call("GET", "/v1/agents/runs/"+id+"/artifacts", c.key, nil); r.status != c.status {
			t.Fatalf("%s listed: %d %s", c.name, r.status, r.text)
		}
		if r := ae.call("GET", "/v1/artifacts/"+ids[1]+"/download", c.key, nil); r.status != 404 {
			t.Fatalf("%s downloaded: %d", c.name, r.status)
		}
	}
	if r := ae.call("POST", "/v1/agents/runs/"+id+"/artifacts", owner, nil); r.status != 405 {
		t.Fatalf("POST artifacts: %d", r.status)
	}
	// The admin sees the count on the run, not the files.
	if adm := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, adminKey, nil), 200, "admin run"); adm.json["artifacts"] != float64(2) {
		t.Fatalf("admin view: %v", adm.json)
	}

	// SECURITY: the record keeps ids and paths, never the content (CWE-532).
	rec, err := os.ReadFile(filepath.Join(ae.gw.Cfg.WorkspaceDir, "agent-runs", id+".json"))
	if err != nil || !strings.Contains(string(rec), `"path":"out/a.txt"`) || strings.Contains(string(rec), "ARTIFACT-TEXT") ||
		strings.Contains(string(rec), "notes-ARTIFACT") {
		t.Fatalf("record: %v %s", err, rec)
	}
	// A deleted artifact leaves the run's listing.
	mustStatus(t, ae.call("DELETE", "/v1/artifacts/"+ids[0], owner, nil), 200, "delete")
	r = mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/artifacts", owner, nil), 200, "artifacts")
	if d, _ := r.json["data"].([]any); len(d) != 1 || d[0].(map[string]any)["id"] != ids[1] {
		t.Fatalf("after delete: %s", r.text)
	}
}

func TestAgentRunArtifactOption(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	tn.set(writeReply(nil), nil)
	owner, _, pid := copiedProject(t, ae)
	for _, c := range []struct {
		name  string
		tools []string
		v     any
	}{{"not a bool", []string{"write_file"}, "yes"}, {"no write_file", []string{"read_file", "delete_path"}, true}} {
		b := runBody(pid, c.tools...)
		b["keep_artifacts"] = c.v
		if r := ae.call("POST", "/v1/agents/runs", owner, b); r.status != 400 || errCode(r) != "invalid_request" {
			t.Fatalf("%s: %d %s", c.name, r.status, r.text)
		}
	}
	// Runs without write_file keep nothing and do not show the fields.
	newScript(f, func(Map) []Map { return answer("ok") })
	id := startRun(t, ae, owner, runBody(pid, "read_file"))
	if run := waitRun(t, ae, owner, id); run["keep_artifacts"] != nil || run["artifacts"] != nil {
		t.Fatalf("read-only run: %v", run)
	}
	// keep_artifacts false: the write runs, nothing is kept.
	newScript(f, callTools(toolCallOf("write_file", Map{"path": "x.txt", "text": "x"})), func(Map) []Map { return answer("ok") })
	b := runBody(pid, "write_file")
	b["keep_artifacts"] = false
	id = startRun(t, ae, owner, b)
	approveAll(t, ae, owner, id, 1)
	run := waitRun(t, ae, owner, id)
	done := completedCalls(t, ae, owner, id)
	if run["state"] != agentCompleted || run["keep_artifacts"] != nil || len(done) != 1 || done[0]["artifact_id"] != nil ||
		done[0]["artifact_skipped"] != nil || tn.count() == 0 {
		t.Fatalf("run without artifacts: %v %v", run, done)
	}
	if r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/artifacts", owner, nil), 200, "artifacts"); len(r.json["data"].([]any)) != 0 {
		t.Fatalf("artifacts: %s", r.text)
	}
}

func TestAgentRunArtifactSkipped(t *testing.T) {
	setVar(t, &agentMaxArtifacts, 2)
	ae := agentEnv(t, func(c *Config) { c.UploadOwnerQuotaBytes, c.UploadMaxFileBytes = 64, 64 })
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)

	// SECURITY: the node's answer must match the bytes sent, field by field (NIST SI-7).
	answers := []func(res Map){
		func(res Map) { res["structured"].(Map)["sha256"] = sha256Of("other") },
		func(res Map) { res["structured"].(Map)["bytes"] = 1 },
		func(res Map) { res["structured"].(Map)["bytes"] = "5" },
		func(res Map) { res["structured"].(Map)["path"] = "other.txt" },
		func(res Map) { delete(res, "structured"); res["text"] = "written" },
		nil, // kept
		func(res Map) { delete(res, "structured"); res["is_error"], res["text"] = true, "refused" }, // a tool error: nothing to keep
	}
	n := 0
	tn.set(func(body Map) Map {
		i := n
		n++
		return writeReply(answers[i])(body)
	}, nil)
	steps := []func(Map) []Map{}
	for range answers {
		steps = append(steps, callTools(toolCallOf("write_file", Map{"path": "m.txt", "text": "12345"})))
	}
	newScript(f, append(steps, func(Map) []Map { return answer("ok") })...)
	id := startRun(t, ae, owner, runBody(pid, "write_file"))
	approveAll(t, ae, owner, id, len(answers))
	waitRun(t, ae, owner, id)
	done := completedCalls(t, ae, owner, id)
	if len(done) != len(answers) {
		t.Fatalf("calls: %v", done)
	}
	for i := 0; i < 5; i++ {
		if done[i]["artifact_skipped"] != "content_mismatch" || done[i]["artifact_id"] != nil {
			t.Fatalf("answer %d: %v", i, done[i])
		}
	}
	if done[5]["artifact_id"] == nil || done[6]["artifact_id"] != nil || done[6]["artifact_skipped"] != nil || done[6]["is_error"] != true {
		t.Fatalf("kept and tool error: %v %v", done[5], done[6])
	}

	// The quota (64 bytes, of which a.txt and m.txt use 11) and the cap of 2 paths per run.
	tn.set(writeReply(nil), nil)
	big := strings.Repeat("q", 60)
	newScript(f,
		callTools(toolCallOf("write_file", Map{"path": "big.txt", "text": big})),
		callTools(toolCallOf("write_file", Map{"path": "one.txt", "text": "1"})),
		callTools(toolCallOf("write_file", Map{"path": "two.txt", "text": "2"})),
		callTools(toolCallOf("write_file", Map{"path": "three.txt", "text": big})), // the cap is checked before the quota
		callTools(toolCallOf("write_file", Map{"path": "one.txt", "text": "11"})),
		func(Map) []Map { return answer("ok") })
	id = startRun(t, ae, owner, runBody(pid, "write_file"))
	approveAll(t, ae, owner, id, 5)
	run := waitRun(t, ae, owner, id)
	done = completedCalls(t, ae, owner, id)
	if run["state"] != agentCompleted || run["artifacts"] != float64(2) || len(done) != 5 ||
		done[0]["artifact_skipped"] != "quota_exceeded" || done[1]["artifact_id"] == nil || done[2]["artifact_id"] == nil ||
		done[3]["artifact_skipped"] != "artifact_limit" || done[4]["artifact_id"] == nil {
		t.Fatalf("quota and cap: %v %v", run, done)
	}
	// The rewrite of one.txt replaced its artifact even at the cap.
	r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/artifacts", owner, nil), 200, "artifacts")
	d := r.json["data"].([]any)
	if len(d) != 2 || d[0].(map[string]any)["path"] != "two.txt" || d[1].(map[string]any)["path"] != "one.txt" ||
		d[1].(map[string]any)["bytes"] != float64(2) {
		t.Fatalf("artifacts at the cap: %s", r.text)
	}
}

func TestWrittenContent(t *testing.T) {
	for _, c := range []struct {
		name string
		args Map
		want string
		ok   bool
	}{
		{"text", Map{"text": "héllo"}, "héllo", true},
		{"empty text", Map{"text": ""}, "", true},
		{"base64", Map{"base64": "aGk="}, "hi", true},
		{"bad base64", Map{"base64": "a*=="}, "", false},
		{"neither", Map{"path": "x"}, "", false},
		{"text not a string", Map{"text": 5}, "", false},
	} {
		got, ok := writtenContent(c.args)
		if ok != c.ok || (ok && string(got) != c.want) {
			t.Fatalf("%s: %q %t", c.name, got, ok)
		}
	}
}

func TestAgentRunArtifactsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	kept := []agentArtifact{{ID: strings.Repeat("d", 32), Path: "out/a.txt", Step: 2, Call: 1, Bytes: 3, SHA256: sha256Of("abc"), CreatedAt: 5}}
	r := agentRun{ID: "run_" + strings.Repeat("e", 32), KeyID: "k1", State: agentRunning, CreatedAt: 1, KeepArtifacts: true, Artifacts: kept}
	writeRunFiles(t, dir, r, `{"sequence":1,"type":"run.created"}`+"\n")
	s, err := newAgentStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.get(&APIKey{ID: "k1"}, r.ID)
	if err != nil || got.State != agentFailed || !got.KeepArtifacts || len(got.Artifacts) != 1 || got.Artifacts[0] != kept[0] {
		t.Fatalf("after restart: %+v %v", got, err)
	}
	if v := got.view(false); v["keep_artifacts"] != true || v["artifacts"] != 1 {
		t.Fatalf("view: %v", v)
	}
	// A finished run keeps its list; addArtifact on it still records (no event: not live).
	if replaced, ok := s.addArtifact(r.ID, agentArtifact{ID: strings.Repeat("f", 32), Path: "out/a.txt"}); !ok || replaced != kept[0].ID {
		t.Fatalf("addArtifact: %q %t", replaced, ok)
	}
	// The record on disk has the new entry at once, so a crash does not lose it.
	if b, err := os.ReadFile(filepath.Join(dir, r.ID+".json")); err != nil || !strings.Contains(string(b), strings.Repeat("f", 32)) ||
		strings.Contains(string(b), strings.Repeat("d", 32)) {
		t.Fatalf("record after addArtifact: %v %s", err, b)
	}
	// SECURITY: the cap holds in addArtifact too, under the lock, not only in the check before storing (CWE-362).
	setVar(t, &agentMaxArtifacts, 1)
	if _, ok := s.addArtifact(r.ID, agentArtifact{ID: strings.Repeat("1", 32), Path: "new.txt"}); ok {
		t.Fatal("addArtifact past the cap")
	}
	if exists, full := s.artifactSlot(r.ID, "new.txt"); exists || !full {
		t.Fatalf("slot past the cap: %t %t", exists, full)
	}
	if exists, full := s.artifactSlot(r.ID, "out/a.txt"); !exists || full {
		t.Fatalf("slot of a kept path at the cap: %t %t", exists, full)
	}
	if _, ok := s.addArtifact("run_"+strings.Repeat("0", 32), agentArtifact{ID: "x", Path: "p"}); ok {
		t.Fatal("addArtifact on an unknown run")
	}
	if exists, full := s.artifactSlot("run_"+strings.Repeat("0", 32), "p"); exists || !full {
		t.Fatalf("slot of an unknown run: %t %t", exists, full)
	}
}

// TestAgentRunArtifactNotRecorded covers a run that reached the cap after its file was
// stored: the stored file must be deleted, so nothing is kept that the run does not list.
func TestAgentRunArtifactNotRecorded(t *testing.T) {
	setVar(t, &agentMaxArtifacts, 1)
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	tn.set(writeReply(nil), nil)
	owner, _, pid := copiedProject(t, ae)
	setVar(t, &agentArtifactStored, func(runID string) {
		ae.gw.agents.addArtifact(runID, agentArtifact{ID: strings.Repeat("9", 32), Path: "other.txt"})
	})
	newScript(f, callTools(toolCallOf("write_file", Map{"path": "a.md", "text": "kept?"})), func(Map) []Map { return answer("ok") })
	id := startRun(t, ae, owner, runBody(pid, "write_file"))
	approveAll(t, ae, owner, id, 1)
	waitRun(t, ae, owner, id)
	if done := completedCalls(t, ae, owner, id); len(done) != 1 || done[0]["artifact_skipped"] != "artifact_limit" {
		t.Fatalf("calls: %v", done)
	}
	// SECURITY: no stored file is left behind that the run does not reference (CWE-459).
	if r := mustStatus(t, ae.call("GET", "/v1/jobs/"+id+"/files", owner, nil), 200, "job files"); len(r.json["data"].([]any)) != 0 {
		t.Fatalf("job files: %s", r.text)
	}
}
