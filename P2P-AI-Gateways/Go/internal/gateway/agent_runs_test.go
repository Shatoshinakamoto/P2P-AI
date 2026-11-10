// agent_runs_test.go covers durable agent runs (agent_runs.go, agent_runs_exec.go,
// agent_runs_api.go). The fake node of node_attach_test.go plays the model (onRun) and the
// tool node of node_workspace_tools_test.go answers the tool calls. The hostile and failure
// cases: other keys and project members reading or cancelling a run; malformed, oversized
// and unknown request fields, write tools, client-made tool messages; a model that calls
// tools it was not given, invents names, sends traversal or reserved paths or arguments that
// are not an object, proposes too many calls, never stops, or grows the context; tool
// results that are too large; a key deleted, a member removed or a quota used up mid-run;
// cancellation, deadlines and the gateway stopping; a busy project; replay of the event
// stream, stream caps; restart with a run left active, a partial event line, stray and
// corrupt files; retention and the per-key cap of stored runs.
package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// agentEnv is toolsEnv with agent runs on.
func agentEnv(t *testing.T, mod func(*Config)) *attachEnv {
	t.Helper()
	return toolsEnv(t, func(c *Config) {
		c.AgentRuns = true
		if mod != nil {
			mod(c)
		}
	})
}

// setVar sets a package variable for one test.
func setVar[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// scripted plays the model: call n of the fake node gets the events of steps[n]; after the
// last step it answers "done".
type scripted struct {
	mu     sync.Mutex
	steps  []func(body Map) []Map
	bodies []Map
}

func (m *scripted) run(body Map) []Map {
	m.mu.Lock()
	n := len(m.bodies)
	m.bodies = append(m.bodies, body)
	var fn func(Map) []Map
	if n < len(m.steps) {
		fn = m.steps[n]
	}
	m.mu.Unlock()
	if fn == nil {
		return answer("done")
	}
	return fn(body)
}

func (m *scripted) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.bodies)
}

func (m *scripted) body(i int) Map {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bodies[i]
}

func newScript(f *fakeNode, steps ...func(Map) []Map) *scripted {
	m := &scripted{steps: steps}
	f.mu.Lock()
	f.onRun = m.run
	f.mu.Unlock()
	return m
}

// answer is a model reply without tool calls.
func answer(text string) []Map {
	return []Map{{"type": "token", "token": text}, {"type": "completed", "tokens": 2}}
}

// callTools is a model step that proposes the given calls.
func callTools(calls ...Map) func(Map) []Map {
	return func(Map) []Map {
		list := make([]any, len(calls))
		for i, c := range calls {
			list[i] = c
		}
		return []Map{{"type": "token", "token": "", "tool_calls": list}, {"type": "completed", "tokens": 1}}
	}
}

// held is a model step that waits for release before answering with next.
func held(release <-chan struct{}, next func(Map) []Map) func(Map) []Map {
	return func(b Map) []Map {
		<-release
		return next(b)
	}
}

func toolCallOf(name string, args any) Map {
	return Map{"function": Map{"name": name, "arguments": args}}
}

const secretPrompt = "Summarize a.txt. PROMPT-MARKER-7f3c"

func runBody(pid string, tools ...string) Map {
	b := Map{"project_id": pid, "model": "m", "messages": []Map{{"role": "user", "content": secretPrompt}}}
	if len(tools) > 0 {
		b["tools"] = tools
	}
	return b
}

func startRun(t *testing.T, ae *attachEnv, key string, body Map) string {
	t.Helper()
	r := mustStatus(t, ae.call("POST", "/v1/agents/runs", key, body), 202, "start run")
	return r.json["id"].(string)
}

// waitRun polls a run until it has finished.
func waitRun(t *testing.T, ae *attachEnv, key, id string) Map {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, key, nil), 200, "get run")
		switch r.json["state"] {
		case agentCompleted, agentFailed, agentCancelled:
			return r.json
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s did not finish: %s", id, r.text)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitUntil polls cond for up to 5 s.
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func runErr(run Map) string {
	e, _ := run["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

type sseEvent struct {
	id, typ string
	data    Map
}

// sseStream reads an event stream incrementally.
type sseStream struct {
	resp *http.Response
	sc   *bufio.Scanner
	keep int // keep-alive comments seen
}

func openEvents(t *testing.T, ae *attachEnv, key, id, query string, hdr ...string) *sseStream {
	t.Helper()
	req, _ := http.NewRequest("GET", ae.env.srv.URL+"/v1/agents/runs/"+id+"/events"+query, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	return &sseStream{resp: resp, sc: bufio.NewScanner(resp.Body)}
}

// next returns the next event, or ok=false at the end of the stream.
func (s *sseStream) next(t *testing.T) (sseEvent, bool) {
	t.Helper()
	var ev sseEvent
	for s.sc.Scan() {
		line := s.sc.Text()
		switch {
		case line == "" && ev.typ != "":
			return ev, true
		case strings.HasPrefix(line, ": keep-alive"):
			s.keep++
		case strings.HasPrefix(line, "id: "):
			ev.id = line[4:]
		case strings.HasPrefix(line, "event: "):
			ev.typ = line[7:]
		case strings.HasPrefix(line, "data: "):
			if err := json.Unmarshal([]byte(line[6:]), &ev.data); err != nil {
				t.Fatalf("event data %q: %v", line, err)
			}
		}
	}
	return ev, false
}

func (s *sseStream) all(t *testing.T) []sseEvent {
	var out []sseEvent
	for {
		ev, ok := s.next(t)
		if !ok {
			return out
		}
		out = append(out, ev)
	}
}

func eventTypes(evs []sseEvent) string {
	var b []string
	for _, e := range evs {
		b = append(b, e.typ)
	}
	return strings.Join(b, ",")
}

func TestAgentRunEndToEnd(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	outsider, _ := projectKey(t, ae.env)
	m := newScript(f, callTools(toolCallOf("read_file", Map{"path": "a.txt"}), toolCallOf("list_files", nil)))

	r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "read_file", "list_files")), 202, "start")
	id, _ := r.json["id"].(string)
	if !agentRunIDRe.MatchString(id) || r.json["object"] != "agent.run" || r.json["project_id"] != pid ||
		r.json["max_steps"] != float64(8) || r.json["timeout_s"] != float64(600) || r.json["model"] != "m" {
		t.Fatalf("start: %s", r.text)
	}
	run := waitRun(t, ae, owner, id)
	usage := run["usage"].(map[string]any)
	if run["state"] != agentCompleted || run["result"] != "done" || run["result_truncated"] != false ||
		run["steps"] != float64(2) || run["tool_calls"] != float64(2) || run["error"] != nil ||
		usage["completion_tokens"] != float64(3) || usage["prompt_tokens"].(float64) < 1 ||
		run["started_at"] == nil || run["finished_at"] == nil {
		t.Fatalf("run: %v", run)
	}

	// The node got the two read calls, with the agent read cap applied.
	if tn.count() != 2 {
		t.Fatalf("tool calls on the node: %d", tn.count())
	}
	tn.mu.Lock()
	first, second := tn.calls[0], tn.calls[1]
	tn.mu.Unlock()
	fa, sa := first["arguments"].(map[string]any), second["arguments"].(map[string]any)
	if first["tool"] != "read_file" || fa["path"] != "a.txt" || fa["length"] != float64(32<<10) || first["workspace_id"] != "prj-"+pid ||
		second["tool"] != "list_files" || sa["max_entries"] != float64(200) {
		t.Fatalf("node calls: %v / %v", first, second)
	}

	// What the model saw: the gateway's system note first, the tool definitions, then the
	// results marked untrusted.
	b0 := m.body(0)
	msgs0 := b0["messages"].([]any)
	if msgs0[0].(map[string]any)["role"] != "system" || msgs0[0].(map[string]any)["content"] != agentSystemNote ||
		msgs0[1].(map[string]any)["content"] != secretPrompt {
		t.Fatalf("first messages: %v", msgs0)
	}
	defs := b0["tools"].([]any)
	if len(defs) != 2 {
		t.Fatalf("tool defs: %v", defs)
	}
	for i, name := range []string{"read_file", "list_files"} {
		fn := defs[i].(map[string]any)["function"].(map[string]any)
		if fn["name"] != name || fn["description"] == "" || fn["parameters"].(map[string]any)["type"] != "object" {
			t.Fatalf("tool def %d: %v", i, defs[i])
		}
	}
	msgs1 := m.body(1)["messages"].([]any)
	if len(msgs1) != 5 {
		t.Fatalf("second messages: %v", msgs1)
	}
	asst := msgs1[2].(map[string]any)
	if asst["role"] != "assistant" || len(asst["tool_calls"].([]any)) != 2 {
		t.Fatalf("assistant echo: %v", asst)
	}
	tm := msgs1[3].(map[string]any)
	var content Map
	if err := json.Unmarshal([]byte(tm["content"].(string)), &content); err != nil || tm["role"] != "tool" ||
		tm["tool_name"] != "read_file" || content["untrusted"] != true || content["tool"] != "read_file" || content["is_error"] != false ||
		content["result"].(map[string]any)["echo"].(map[string]any)["path"] != "a.txt" {
		t.Fatalf("tool message: %v", tm)
	}

	// The event log, replayed in order.
	evs := openEvents(t, ae, owner, id, "").all(t)
	want := "run.created,inference.started,inference.completed,tool.proposed,tool.started,tool.completed," +
		"tool.proposed,tool.started,tool.completed,inference.started,inference.completed,run.completed"
	if got := eventTypes(evs); got != want {
		t.Fatalf("events:\n got %s\nwant %s", got, want)
	}
	for i, ev := range evs {
		if ev.id != strconv.Itoa(i+1) || ev.data["sequence"] != float64(i+1) || ev.data["run_id"] != id ||
			ev.data["event_id"] != id+"-"+strconv.Itoa(i+1) || ev.data["model_id"] != "m" {
			t.Fatalf("event %d: %v", i, ev)
		}
	}
	j, _ := evs[2].data["job_id"].(string)
	if !strings.HasPrefix(j, "job-") {
		t.Fatalf("inference.completed without job id: %v", evs[2].data)
	}
	if r := mustStatus(t, ae.call("GET", "/v1/jobs/"+j, owner, nil), 200, "job of the step"); r.json["state"] != "done" || r.json["model"] != "m" {
		t.Fatalf("job: %s", r.text)
	}
	if p := evs[5].data["payload"].(map[string]any); p["tool"] != "read_file" || p["is_error"] != false || p["step"] != float64(1) || p["call"] != float64(1) {
		t.Fatalf("tool.completed: %v", p)
	}

	// SECURITY: nothing on disk holds the prompt; files are owner-only. Windows has no POSIX
	// modes (Go reports 0777 and 0666 there); the data folder's ACL protects the files, as
	// documented for the other gateway files.
	posix := runtime.GOOS != "windows"
	dir := filepath.Join(ae.gw.Cfg.WorkspaceDir, "agent-runs")
	if st, _ := os.Stat(dir); posix && st.Mode().Perm() != 0o700 {
		t.Fatalf("run dir mode %v", st.Mode())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("run files: %v", entries)
	}
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		info, _ := e.Info()
		if strings.Contains(string(b), "PROMPT-MARKER") || (posix && info.Mode().Perm() != 0o600) {
			t.Fatalf("%s: mode %v, holds the prompt: %v", e.Name(), info.Mode(), strings.Contains(string(b), "PROMPT-MARKER"))
		}
	}

	// The list leaves the answer out; the tools view shows the policy and the outcomes.
	l := mustStatus(t, ae.call("GET", "/v1/agents/runs", owner, nil), 200, "list").json["data"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["id"] != id || l[0].(map[string]any)["result"] != nil {
		t.Fatalf("list: %v", l)
	}
	tv := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json
	pol, calls := tv["policy"].([]any), tv["calls"].([]any)
	if len(pol) != 2 || pol[0].(map[string]any)["approval"] != "auto" || pol[0].(map[string]any)["access"] != "read" || len(calls) != 2 ||
		calls[0].(map[string]any)["state"] != "completed" || calls[1].(map[string]any)["tool"] != "list_files" {
		t.Fatalf("tools view: %v", tv)
	}

	// SECURITY: a project member or another key cannot see or cancel the run; an admin can see it.
	for _, k := range []string{viewer, outsider} {
		for _, c := range [][2]string{{"GET", ""}, {"GET", "/events"}, {"GET", "/tools"}, {"POST", "/cancel"}} {
			if r := ae.call(c[0], "/v1/agents/runs/"+id+c[1], k, nil); r.status != 404 || errCode(r) != "not_found" {
				t.Fatalf("%s %s by another key = %d %s", c[0], c[1], r.status, r.text)
			}
		}
		if l := mustStatus(t, ae.call("GET", "/v1/agents/runs", k, nil), 200, "other list").json["data"].([]any); len(l) != 0 {
			t.Fatalf("another key lists %v", l)
		}
	}
	mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, adminKey, nil), 200, "admin get")
	mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, "", nil), 401, "no key")
	if r := ae.call("POST", "/v1/agents/runs/"+id+"/cancel", owner, nil); r.status != 409 || errCode(r) != "run_finished" {
		t.Fatalf("cancel finished: %d %s", r.status, r.text)
	}
	for _, p := range []string{"run_" + strings.Repeat("0", 32), "run_XYZ", "../x", strings.Repeat("a", 65)} {
		mustStatus(t, ae.call("GET", "/v1/agents/runs/"+p, owner, nil), 404, "unknown id "+p)
	}
	mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/other", owner, nil), 404, "unknown sub-path")
	mustStatus(t, ae.call("DELETE", "/v1/agents/runs/"+id, owner, nil), 405, "delete")
	mustStatus(t, ae.call("PUT", "/v1/agents/runs", owner, nil), 405, "put")
}

func TestAgentRunRequestChecks(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.MaxOutputTokens = 100 })
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	outsider, _ := projectKey(t, ae.env)
	otherPid := newProject(t, ae.env, outsider, "Other")
	m := newScript(f)
	msg := func(role, content string) Map { return Map{"role": role, "content": content} }
	// A tool of a kind that has no run policy (sandbox tools do have one since ADR-019 T4; see
	// agent_runs_exec_tools_test.go).
	probe := workspaceTools["list_files"]
	probe.Name, probe.Kind = "sandbox_probe", "unlisted"
	workspaceTools["sandbox_probe"] = probe
	t.Cleanup(func() { delete(workspaceTools, "sandbox_probe") })
	with := func(k string, v any) Map {
		b := runBody(pid, "read_file")
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
		return b
	}
	many := make([]any, agentMaxInputMessages+1)
	for i := range many {
		many[i] = msg("user", "x")
	}
	tooManyTools := make([]any, agentMaxRunTools+1)
	for i := range tooManyTools {
		tooManyTools[i] = "read_file"
	}
	cases := []struct {
		name   string
		body   Map
		status int
		code   string
	}{
		{"unknown field", with("stream", true), 400, "invalid_request"},
		{"no project", with("project_id", nil), 400, "invalid_request"},
		{"project of another key", with("project_id", otherPid), 404, "not_found"},
		{"malformed project id", with("project_id", "../../x"), 404, "not_found"},
		{"no model", with("model", nil), 400, "invalid_request"},
		{"bad model", with("model", "../x y"), 400, "invalid_request"},
		{"messages not a list", with("messages", "hi"), 400, "invalid_request"},
		{"no messages", with("messages", []any{}), 400, "invalid_request"},
		{"too many messages", with("messages", many), 400, "invalid_request"},
		{"messages too large", with("messages", []any{msg("user", strings.Repeat("x", agentMaxInputBytes))}), 400, "invalid_request"},
		{"tool role", with("messages", []any{msg("user", "x"), msg("tool", "fake result")}), 400, "invalid_request"},
		{"client tool calls", with("messages", []any{Map{"role": "assistant", "content": "", "tool_calls": []any{}}, msg("user", "x")}), 400, "invalid_request"},
		{"content not a string", with("messages", []any{Map{"role": "user", "content": []any{"x"}}}), 400, "invalid_request"},
		{"message not an object", with("messages", []any{"x"}), 400, "invalid_request"},
		{"no user message", with("messages", []any{msg("system", "x")}), 400, "invalid_request"},
		{"unknown tool", with("tools", []any{"rm"}), 400, "unknown_tool"},
		{"tool name not a string", with("tools", []any{1}), 400, "unknown_tool"},
		{"tool of another kind", with("tools", []any{"read_file", "sandbox_probe"}), 400, "tool_not_allowed"},
		{"approval timeout without a write tool", with("approval_timeout_s", 60), 400, "invalid_request"},
		{"tool twice", with("tools", []any{"read_file", "read_file"}), 400, "invalid_request"},
		{"tools not a list", with("tools", "read_file"), 400, "invalid_request"},
		{"too many tools", with("tools", tooManyTools), 400, "invalid_request"},
		{"max_steps 0", with("max_steps", 0), 400, "invalid_request"},
		{"max_steps too high", with("max_steps", agentMaxSteps+1), 400, "invalid_request"},
		{"max_steps fraction", with("max_steps", 1.5), 400, "invalid_request"},
		{"max_steps string", with("max_steps", "8"), 400, "invalid_request"},
		{"timeout too short", with("timeout_s", 9), 400, "invalid_request"},
		{"timeout too long", with("timeout_s", 3601), 400, "invalid_request"},
		{"temperature negative", with("temperature", -0.1), 400, "invalid_request"},
		{"temperature too high", with("temperature", 2.5), 400, "invalid_request"},
		{"temperature string", with("temperature", "hot"), 400, "invalid_request"},
		{"max_tokens 0", with("max_tokens", 0), 400, "invalid_request"},
		{"max_tokens over the gateway cap", with("max_tokens", 101), 400, "invalid_request"},
	}
	for _, c := range cases {
		r := ae.call("POST", "/v1/agents/runs", owner, c.body)
		if r.status != c.status || errCode(r) != c.code {
			t.Errorf("%s: %d %s, want %d %s", c.name, r.status, r.text, c.status, c.code)
		}
	}
	mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, "not an object"), 400, "body not an object")
	// SECURITY: write tools need the editor role (AC-3).
	if r := ae.call("POST", "/v1/agents/runs", viewer, with("tools", []any{"read_file", "write_file"})); r.status != 403 || errCode(r) != "forbidden" {
		t.Fatalf("viewer with a write tool: %d %s", r.status, r.text)
	}
	for _, v := range []any{9, 3601, 1.5, "60"} {
		b := with("tools", []any{"write_file"})
		b["approval_timeout_s"] = v
		if r := ae.call("POST", "/v1/agents/runs", owner, b); r.status != 400 || !strings.Contains(r.text, "approval_timeout_s") {
			t.Fatalf("approval_timeout_s %v: %d %s", v, r.status, r.text)
		}
	}
	// The count cap answers before the duplicate check.
	if r := ae.call("POST", "/v1/agents/runs", owner, with("tools", tooManyTools)); !strings.Contains(r.text, "at most 16") {
		t.Fatalf("too many tools: %s", r.text)
	}
	// The size cap answers before the context budget, so a client is told which limit it hit.
	if r := ae.call("POST", "/v1/agents/runs", owner, with("messages", []any{msg("user", strings.Repeat("x", agentMaxInputBytes))})); !strings.Contains(r.text, fmt.Sprintf("at most %d bytes", agentMaxInputBytes)) {
		t.Fatalf("messages too large: %s", r.text)
	}
	// SECURITY: a key limited to other models gets the unknown-model answer (CWE-639).
	r := mustStatus(t, ae.call("POST", "/v1/admin/keys", adminKey, Map{"name": "scoped", "models": []any{"other"}}), 201, "scoped key")
	scoped, scopedID := r.json["key"].(string), r.json["id"].(string)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{scopedID: "viewer"}}), 200, "member")
	if r := ae.call("POST", "/v1/agents/runs", scoped, runBody(pid, "read_file")); r.status != 404 || errCode(r) != "model_not_found" {
		t.Fatalf("scoped key: %d %s", r.status, r.text)
	}
	if l := mustStatus(t, ae.call("GET", "/v1/agents/runs", owner, nil), 200, "list").json["data"].([]any); len(l) != 0 {
		t.Fatalf("refused requests stored runs: %v", l)
	}
	if m.count() != 0 {
		t.Fatalf("refused requests reached the model: %d", m.count())
	}
	mustStatus(t, ae.call("GET", "/v1/agents/runs?limit=0", owner, nil), 400, "limit 0")
	mustStatus(t, ae.call("GET", "/v1/agents/runs?limit=x", owner, nil), 400, "limit x")
	mustStatus(t, ae.call("GET", "/v1/agents/runs?limit=201", owner, nil), 400, "limit 201")

	// Every option in range is taken, and the model gets the temperature and output cap.
	id := startRun(t, ae, owner, Map{"project_id": pid, "model": "m", "messages": []any{msg("system", "Be brief."), msg("user", "hi"), msg("assistant", "hello"), msg("user", "again")},
		"max_steps": 1, "timeout_s": 10, "temperature": 0.5, "max_tokens": 50})
	run := waitRun(t, ae, owner, id)
	opts := m.body(0)["options"].(map[string]any)
	if run["state"] != agentCompleted || run["max_steps"] != float64(1) || run["timeout_s"] != float64(10) ||
		opts["temperature"] != 0.5 || opts["max_tokens"] != float64(50) || m.body(0)["tools"] != nil ||
		len(m.body(0)["messages"].([]any)) != 4 {
		t.Fatalf("options run: %v / %v", run, m.body(0))
	}
	// Without max_tokens the gateway's cap applies.
	id = startRun(t, ae, owner, Map{"project_id": pid, "model": "m", "messages": []any{msg("user", "hi")}})
	waitRun(t, ae, owner, id)
	if got := m.body(1)["options"].(map[string]any)["max_tokens"]; got != float64(100) {
		t.Fatalf("default output cap: %v", got)
	}
}

func TestAgentRunsOffAndContextBudget(t *testing.T) {
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_AGENT_RUNS": "yes"}
	if c, err := ConfigFromEnv(func(s string) string { return env[s] }); err != nil || !c.AgentRuns {
		t.Fatalf("GATEWAY_AGENT_RUNS: %v %v", c.AgentRuns, err)
	}
	if c, _ := ConfigFromEnv(func(s string) string { return map[string]string{"GATEWAY_ADMIN_KEY": adminKey}[s] }); c.AgentRuns {
		t.Fatal("agent runs on by default")
	}
	if got := classifyRoute("/v1/agents/runs/run_" + strings.Repeat("a", 32) + "/events"); got != "agents" {
		t.Fatalf("metrics class %q", got)
	}
	// Off by default.
	e := setup(t, nil)
	if r := e.call("POST", "/v1/agents/runs", adminKey, Map{}); r.status != 503 || errCode(r) != "service_unavailable" {
		t.Fatalf("off: %d %s", r.status, r.text)
	}
	mustStatus(t, e.call("GET", "/v1/agents/runs", adminKey, nil), 503, "off list")
	// On without workspace tools: a run without tools is allowed, tools are refused.
	e = setup(t, func(c *Config) { c.AgentRuns = true; c.ContextBudgetTokens = 64 })
	k, _ := projectKey(t, e)
	pid := newProject(t, e, k, "P")
	b := Map{"project_id": pid, "model": "m", "messages": []any{Map{"role": "user", "content": "hi"}}, "tools": []any{"read_file"}}
	if r := e.call("POST", "/v1/agents/runs", k, b); r.status != 503 || errCode(r) != "service_unavailable" {
		t.Fatalf("tools without workspace tools: %d %s", r.status, r.text)
	}
	delete(b, "tools")
	r := mustStatus(t, e.call("POST", "/v1/agents/runs", k, b), 202, "no tools")
	// No node serves "m": the run fails with no_capacity.
	id := r.json["id"].(string)
	deadline := time.Now().Add(5 * time.Second)
	for {
		run := mustStatus(t, e.call("GET", "/v1/agents/runs/"+id, k, nil), 200, "get").json
		if run["state"] == agentFailed {
			if runErr(run) != "no_capacity" {
				t.Fatalf("no node: %v", run)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run did not fail: %v", run)
		}
		time.Sleep(10 * time.Millisecond)
	}
	// SECURITY: a conversation over GATEWAY_CONTEXT_BUDGET_TOKENS is refused up front.
	b["messages"] = []any{Map{"role": "user", "content": strings.Repeat("word ", 100)}}
	if r := e.call("POST", "/v1/agents/runs", k, b); r.status != 400 || !strings.Contains(r.text, "context budget") {
		t.Fatalf("over budget: %d %s", r.status, r.text)
	}
}

func TestAgentRunToolPolicy(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	m := newScript(f, callTools(
		toolCallOf("write_file", Map{"path": "b.txt", "text": "x"}),  // a write tool the run was not given
		toolCallOf("stat_file", Map{"path": "a.txt"}),                // a read tool the run was not given
		toolCallOf("rm -rf /", Map{}),                                // not a tool name at all
		toolCallOf("read_file", Map{"path": "../../etc/passwd"}),     // traversal
		toolCallOf("read_file", "not json"),                          // arguments that are not an object
		toolCallOf("read_file", Map{"path": ".p2p-tmp-x"}),           // the toolkit's reserved prefix
		toolCallOf("read_file", `{"path":"a.txt","length":1000000}`), // JSON-string arguments: allowed, length capped
	))
	b := runBody(pid, "read_file")
	b["timeout_s"] = 10
	id := startRun(t, ae, owner, b)
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted || run["tool_calls"] != float64(7) {
		t.Fatalf("run: %v", run)
	}
	// SECURITY: only the allowed, valid call reached the node.
	if tn.count() != 1 {
		t.Fatalf("calls on the node: %d", tn.count())
	}
	if a := tn.last()["arguments"].(map[string]any); a["path"] != "a.txt" || a["length"] != float64(32<<10) {
		t.Fatalf("node call: %v", a)
	}
	// A tool call's deadline is at most what is left of the run's.
	if ms := tn.last()["timeout_ms"].(float64); ms > 10000 || ms < 1000 {
		t.Fatalf("tool deadline %v ms in a 10 s run", ms)
	}
	calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json["calls"].([]any)
	want := []struct{ tool, state, code, access string }{
		{"write_file", "failed", "policy_denied", "write"}, {"stat_file", "failed", "policy_denied", "read"},
		{"invalid", "failed", "policy_denied", ""}, {"read_file", "failed", "invalid_arguments", "read"},
		{"read_file", "failed", "invalid_arguments", "read"}, {"read_file", "failed", "invalid_arguments", "read"},
		{"read_file", "completed", "", "read"},
	}
	if len(calls) != len(want) {
		t.Fatalf("calls: %v", calls)
	}
	for i, w := range want {
		c := calls[i].(map[string]any)
		code, _ := c["code"].(string)
		access, _ := c["access"].(string)
		if c["tool"] != w.tool || c["state"] != w.state || code != w.code || access != w.access || c["call"] != float64(i+1) {
			t.Fatalf("call %d: %v, want %+v", i+1, c, w)
		}
	}
	// The model was told each refusal as an untrusted tool error, never the node's data.
	msgs := m.body(1)["messages"].([]any)
	tools := msgs[len(msgs)-7:]
	for i, x := range tools {
		tm := x.(map[string]any)
		var c Map
		if json.Unmarshal([]byte(tm["content"].(string)), &c) != nil || c["untrusted"] != true || tm["role"] != "tool" {
			t.Fatalf("tool message %d: %v", i, tm)
		}
		if i < 6 && (c["is_error"] != true || c["error"] == nil) {
			t.Fatalf("refusal %d: %v", i, c)
		}
	}
	// A tool the run does not allow is refused as not enabled, before any other check.
	for _, i := range []int{1, 2} {
		var c struct{ Error struct{ Message string } }
		if json.Unmarshal([]byte(tools[i].(map[string]any)["content"].(string)), &c) != nil || !strings.Contains(c.Error.Message, "not enabled for this run") {
			t.Fatalf("refusal %d: %v", i, tools[i])
		}
	}
	asst := msgs[len(msgs)-8].(map[string]any)["tool_calls"].([]any)
	if fn := asst[2].(map[string]any)["function"].(map[string]any); fn["name"] != "invalid" {
		t.Fatalf("an invalid name was echoed to the model: %v", fn)
	}
}

func TestAgentRunLimits(t *testing.T) {
	t.Run("max steps", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		// distinct arguments: identical read calls would be answered from the run's cache (T5)
		m := newScript(f, callTools(toolCallOf("list_files", Map{"path": "a"})), callTools(toolCallOf("list_files", Map{"path": "b"})),
			callTools(toolCallOf("list_files", Map{"path": "c"})), callTools(toolCallOf("list_files", Map{"path": "d"})))
		b := runBody(pid, "list_files")
		b["max_steps"] = 2
		run := waitRun(t, ae, owner, startRun(t, ae, owner, b))
		if run["state"] != agentFailed || runErr(run) != "max_steps" || run["steps"] != float64(2) || m.count() != 2 || tn.count() != 2 {
			t.Fatalf("run: %v (model %d, tools %d)", run, m.count(), tn.count())
		}
	})
	t.Run("calls per step", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		calls := make([]Map, agentMaxCallsPerStep+1)
		for i := range calls {
			calls[i] = toolCallOf("list_files", nil)
		}
		newScript(f, callTools(calls...))
		run := waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid, "list_files")))
		if run["state"] != agentFailed || runErr(run) != "tool_call_limit" || tn.count() != 0 {
			t.Fatalf("run: %v (tools %d)", run, tn.count())
		}
	})
	t.Run("calls per run", func(t *testing.T) {
		setVar(t, &agentMaxCallsPerRun, 3)
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		two := callTools(toolCallOf("list_files", Map{"path": "a"}), toolCallOf("list_files", Map{"path": "b"}))
		newScript(f, two, two)
		run := waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid, "list_files")))
		if run["state"] != agentFailed || runErr(run) != "tool_call_limit" || tn.count() != 2 || run["tool_calls"] != float64(2) {
			t.Fatalf("run: %v (tools %d)", run, tn.count())
		}
	})
	t.Run("context", func(t *testing.T) {
		setVar(t, &agentMaxContextBytes, 3000)
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		tn.set(func(body Map) Map {
			return Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false,
				"untrusted": true, "structured": Map{"blob": strings.Repeat("y", 4000)}}
		}, nil)
		m := newScript(f, callTools(toolCallOf("list_files", nil)))
		run := waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid, "list_files")))
		if run["state"] != agentFailed || runErr(run) != "context_limit" || m.count() != 1 {
			t.Fatalf("run: %v", run)
		}
	})
	t.Run("token budget", func(t *testing.T) {
		ae := agentEnv(t, func(c *Config) { c.ContextBudgetTokens = 300 })
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		tn.set(func(body Map) Map {
			return Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false,
				"untrusted": true, "text": strings.Repeat("word ", 400)}
		}, nil)
		m := newScript(f, callTools(toolCallOf("list_files", nil)))
		run := waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid, "list_files")))
		if run["state"] != agentFailed || runErr(run) != "context_limit" || m.count() != 1 {
			t.Fatalf("run: %v", run)
		}
	})
	t.Run("slots", func(t *testing.T) {
		setVar(t, &agentRetryWait, 20*time.Millisecond)
		setVar(t, &agentMaxRetries, 500)
		ae := agentEnv(t, func(c *Config) { c.MaxConcurrentPerKey = 1 })
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		release := make(chan struct{})
		m := newScript(f, held(release, func(Map) []Map { return answer("first") }))
		a := startRun(t, ae, owner, runBody(pid))
		waitUntil(t, "the first model call", func() bool { return m.count() == 1 })
		b := startRun(t, ae, owner, runBody(pid)) // waits for the key's only slot
		time.Sleep(100 * time.Millisecond)
		if m.count() != 1 {
			t.Fatalf("the second run did not wait for the slot: %d model calls", m.count())
		}
		close(release)
		if ra, rb := waitRun(t, ae, owner, a), waitRun(t, ae, owner, b); ra["state"] != agentCompleted || rb["state"] != agentCompleted {
			t.Fatalf("runs: %v / %v", ra, rb)
		}
	})
	t.Run("tool result too large", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		tn.set(func(body Map) Map {
			return Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false,
				"untrusted": true, "text": strings.Repeat("z", agentMaxToolResultBytes)}
		}, nil)
		m := newScript(f, callTools(toolCallOf("read_file", Map{"path": "a.txt"})))
		id := startRun(t, ae, owner, runBody(pid, "read_file"))
		run := waitRun(t, ae, owner, id)
		msgs := m.body(1)["messages"].([]any)
		c := msgs[len(msgs)-1].(map[string]any)["content"].(string)
		if run["state"] != agentCompleted || !strings.Contains(c, "result_too_large") || strings.Contains(c, "zzzz") {
			t.Fatalf("run %v, tool message %.200s", run, c)
		}
		calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json["calls"].([]any)
		if cl := calls[0].(map[string]any); cl["too_large"] != true || cl["is_error"] != true || cl["state"] != "completed" {
			t.Fatalf("call: %v", cl)
		}
	})
	t.Run("answer cut on a character boundary", func(t *testing.T) {
		setVar(t, &agentMaxResultBytes, 5)
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		newScript(f, func(Map) []Map { return answer("abcdé and more") })
		run := waitRun(t, ae, owner, startRun(t, ae, owner, runBody(pid)))
		if run["result"] != "abcd" || run["result_truncated"] != true {
			t.Fatalf("run: %v", run)
		}
	})
	t.Run("active runs", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		other, otherID := projectKey(t, ae.env)
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{otherID: "viewer"}}), 200, "member")
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		wait := held(release, func(Map) []Map { return answer("done") })
		newScript(f, wait, wait, wait, wait)
		a := startRun(t, ae, owner, runBody(pid))
		b := startRun(t, ae, owner, runBody(pid))
		r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid))
		if r.status != 429 || errCode(r) != "agent_run_limit" || r.h.Get("Retry-After") == "" {
			t.Fatalf("third run of a key: %d %s", r.status, r.text)
		}
		setVar(t, &agentMaxActive, 2)
		if r := ae.call("POST", "/v1/agents/runs", other, runBody(pid)); r.status != 503 || errCode(r) != "busy" {
			t.Fatalf("over the gateway cap: %d %s", r.status, r.text)
		}
		mustStatus(t, ae.call("POST", "/v1/agents/runs/"+a+"/cancel", owner, nil), 202, "cancel a")
		mustStatus(t, ae.call("POST", "/v1/agents/runs/"+b+"/cancel", owner, nil), 202, "cancel b")
		waitRun(t, ae, owner, a)
		waitRun(t, ae, owner, b)
		startRun(t, ae, other, runBody(pid)) // room again
	})
}

func TestAgentRunCancelDeadlineAndStop(t *testing.T) {
	t.Run("cancel during inference", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		m := newScript(f, held(release, func(Map) []Map { return answer("late") }))
		id := startRun(t, ae, owner, runBody(pid))
		waitUntil(t, "the model call", func() bool { return m.count() == 1 })
		r := mustStatus(t, ae.call("POST", "/v1/agents/runs/"+id+"/cancel", owner, nil), 202, "cancel")
		if r.json["state"] != agentCancelled || r.json["error"] != nil {
			t.Fatalf("cancel: %s", r.text)
		}
		// The node job is cancelled too.
		waitUntil(t, "cancel_job", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.cancels > 0 })
		evs := openEvents(t, ae, owner, id, "").all(t)
		if evs[len(evs)-1].typ != "run.cancelled" {
			t.Fatalf("events: %s", eventTypes(evs))
		}
		if r := ae.call("POST", "/v1/agents/runs/"+id+"/cancel", owner, nil); r.status != 409 {
			t.Fatalf("second cancel: %d", r.status)
		}
	})
	t.Run("cancel during a tool call", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		hold := make(chan struct{})
		t.Cleanup(func() { close(hold) })
		tn.set(nil, hold)
		newScript(f, callTools(toolCallOf("list_files", nil)))
		id := startRun(t, ae, owner, runBody(pid, "list_files"))
		waitUntil(t, "the tool call", func() bool { return tn.count() == 1 })
		mustStatus(t, ae.call("POST", "/v1/agents/runs/"+id+"/cancel", owner, nil), 202, "cancel")
		if run := waitRun(t, ae, owner, id); run["state"] != agentCancelled {
			t.Fatalf("run: %v", run)
		}
	})
	t.Run("deadline", func(t *testing.T) {
		setVar(t, &agentMinTimeout, time.Second)
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		newScript(f, held(release, func(Map) []Map { return answer("late") }))
		b := runBody(pid)
		b["timeout_s"] = 1
		run := waitRun(t, ae, owner, startRun(t, ae, owner, b))
		if run["state"] != agentFailed || runErr(run) != "deadline_exceeded" {
			t.Fatalf("run: %v", run)
		}
	})
	t.Run("gateway stopping", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		m := newScript(f, held(release, func(Map) []Map { return answer("late") }))
		id := startRun(t, ae, owner, runBody(pid))
		waitUntil(t, "the model call", func() bool { return m.count() == 1 })
		ae.gw.Close() // the gateway's own shutdown stops the runs
		run := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, owner, nil), 200, "get").json
		if run["state"] != agentFailed || runErr(run) != "gateway_stopping" {
			t.Fatalf("run: %v", run)
		}
		if r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid)); r.status != 503 || errCode(r) != "busy" {
			t.Fatalf("start while stopping: %d %s", r.status, r.text)
		}
	})
}

func TestAgentRunAccessChecks(t *testing.T) {
	t.Run("member removed", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		member, memberID := projectKey(t, ae.env)
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{memberID: "viewer"}}), 200, "add member")
		hold := make(chan struct{})
		tn.set(nil, hold)
		m := newScript(f, callTools(toolCallOf("list_files", nil)))
		id := startRun(t, ae, member, runBody(pid, "list_files"))
		waitUntil(t, "the tool call", func() bool { return tn.count() == 1 })
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{memberID: nil}}), 200, "remove member")
		close(hold)
		run := waitRun(t, ae, member, id)
		if run["state"] != agentFailed || runErr(run) != "access_revoked" || m.count() != 1 {
			t.Fatalf("run: %v (model calls %d)", run, m.count())
		}
	})
	t.Run("key deleted", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		member, memberID := projectKey(t, ae.env)
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{memberID: "viewer"}}), 200, "add member")
		release := make(chan struct{})
		m := newScript(f, held(release, callTools(toolCallOf("list_files", nil))))
		id := startRun(t, ae, member, runBody(pid, "list_files"))
		waitUntil(t, "the model call", func() bool { return m.count() == 1 })
		mustStatus(t, ae.call("DELETE", "/v1/admin/keys/"+memberID, adminKey, nil), 200, "delete key")
		close(release)
		var run *agentRun
		waitUntil(t, "the run to end", func() bool {
			r, err := ae.gw.agents.get(&APIKey{ID: "admin-root", Role: "admin"}, id)
			run = r
			return err == nil && r.terminal()
		})
		if run.State != agentFailed || run.Error != "key_revoked" || tn.count() != 0 {
			t.Fatalf("run: %+v (tool calls %d)", run, tn.count())
		}
	})
	t.Run("quota used up", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, _ := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		r := mustStatus(t, ae.call("POST", "/v1/admin/keys", adminKey, Map{"name": "capped", "monthly_token_cap": 5}), 201, "capped key")
		capped, cappedID := r.json["key"].(string), r.json["id"].(string)
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{cappedID: "viewer"}}), 200, "member")
		m := newScript(f, callTools(toolCallOf("list_files", nil)))
		run := waitRun(t, ae, capped, startRun(t, ae, capped, runBody(pid, "list_files")))
		// The first model call charges more than the cap, so the tool call is refused.
		if run["state"] != agentFailed || runErr(run) != "quota_exceeded" || m.count() != 1 {
			t.Fatalf("run: %v (model calls %d)", run, m.count())
		}
	})
	t.Run("rate limit", func(t *testing.T) {
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		r := mustStatus(t, ae.call("POST", "/v1/admin/keys", adminKey, Map{"name": "slow", "rps": 1}), 201, "slow key")
		slow, slowID := r.json["key"].(string), r.json["id"].(string)
		mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{slowID: "viewer"}}), 200, "member")
		newScript(f, callTools(toolCallOf("list_files", nil)))
		start := time.Now()
		id := startRun(t, ae, slow, runBody(pid, "list_files"))
		// The start and the first step use the burst of 2; the tool call and the second step
		// each wait for a refill (one a second), so the run is rate limited like a client.
		run := waitRun(t, ae, slow, id)
		if run["state"] != agentCompleted || tn.count() != 1 || time.Since(start) < 1500*time.Millisecond {
			t.Fatalf("run %v after %v", run, time.Since(start))
		}
		// The bucket is empty right after the last step: starting and cancelling are limited too.
		if r := ae.call("POST", "/v1/agents/runs", slow, runBody(pid)); r.status != 429 || errCode(r) != "rate_limit_exceeded" {
			t.Fatalf("start over the rate limit: %d %s", r.status, r.text)
		}
		if r := ae.call("POST", "/v1/agents/runs/"+id+"/cancel", slow, nil); r.status != 429 {
			t.Fatalf("cancel over the rate limit: %d", r.status)
		}
	})
	t.Run("busy project", func(t *testing.T) {
		setVar(t, &agentRetryWait, 20*time.Millisecond)
		ae := agentEnv(t, nil)
		f, tn := newToolNode(t, ae, toolCaps(false))
		owner, _, pid := copiedProject(t, ae)
		hold := make(chan struct{})
		tn.set(nil, hold)
		direct := make(chan resp, 1)
		go func() { direct <- ae.call("POST", toolPath(pid, "list_files"), owner, Map{}) }()
		waitUntil(t, "the direct call", func() bool { return tn.count() == 1 })
		newScript(f, callTools(toolCallOf("list_files", nil)))
		id := startRun(t, ae, owner, runBody(pid, "list_files"))
		time.Sleep(100 * time.Millisecond) // the run retries while the project is busy
		close(hold)
		if r := <-direct; r.status != 200 {
			t.Fatalf("direct call: %d", r.status)
		}
		if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted || tn.count() != 2 {
			t.Fatalf("run: %v (tool calls %d)", run, tn.count())
		}
		// With no retries left, the busy project is reported to the model as a tool error.
		setVar(t, &agentMaxRetries, 0)
		hold = make(chan struct{})
		t.Cleanup(func() { close(hold) })
		tn.set(nil, hold)
		go func() { direct <- ae.call("POST", toolPath(pid, "list_files"), owner, Map{}) }()
		waitUntil(t, "the second direct call", func() bool { return tn.count() == 3 })
		newScript(f, callTools(toolCallOf("list_files", nil)))
		id = startRun(t, ae, owner, runBody(pid, "list_files"))
		if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted {
			t.Fatalf("run: %v", run)
		}
		calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", owner, nil), 200, "tools").json["calls"].([]any)
		if c := calls[0].(map[string]any); c["state"] != "failed" || c["code"] != "tool_in_progress" {
			t.Fatalf("call: %v", c)
		}
	})
}

func TestAgentRunEventStream(t *testing.T) {
	setVar(t, &agentKeepalive, 20*time.Millisecond)
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	release := make(chan struct{})
	newScript(f, callTools(toolCallOf("list_files", nil)), held(release, func(Map) []Map { return answer("done") }))
	id := startRun(t, ae, owner, runBody(pid, "list_files"))

	// Live: events arrive while the run works, with keep-alives while it waits.
	s := openEvents(t, ae, owner, id, "")
	var seen []sseEvent
	for {
		ev, ok := s.next(t)
		if !ok {
			t.Fatalf("stream ended early: %s", eventTypes(seen))
		}
		seen = append(seen, ev)
		if ev.typ == "inference.started" && ev.data["payload"].(map[string]any)["step"] == float64(2) {
			break
		}
	}
	// SECURITY: streams are capped per key.
	setVar(t, &agentMaxStreamsPerKey, 1)
	if r := ae.call("GET", "/v1/agents/runs/"+id+"/events", owner, nil); r.status != 429 || errCode(r) != "too_many_streams" {
		t.Fatalf("second stream: %d %s", r.status, r.text)
	}
	// The gateway-wide cap holds for other keys too.
	setVar(t, &agentMaxStreams, 1)
	setVar(t, &agentMaxStreamsPerKey, 4)
	if r := ae.call("GET", "/v1/agents/runs/"+id+"/events", adminKey, nil); r.status != 429 {
		t.Fatalf("stream over the gateway cap: %d", r.status)
	}
	time.Sleep(60 * time.Millisecond)
	close(release)
	seen = append(seen, s.all(t)...)
	if s.keep == 0 || seen[len(seen)-1].typ != "run.completed" || len(seen) != 9 {
		t.Fatalf("live stream (%d keep-alives): %s", s.keep, eventTypes(seen))
	}
	waitUntil(t, "the stream slot", func() bool {
		ae.gw.agents.mu.Lock()
		defer ae.gw.agents.mu.Unlock()
		return ae.gw.agents.streamTotal == 0
	})

	// Replay after Last-Event-ID, or ?after= (the header wins).
	evs := openEvents(t, ae, owner, id, "", "Last-Event-ID", "3").all(t)
	if len(evs) != 6 || evs[0].id != "4" {
		t.Fatalf("after 3: %s", eventTypes(evs))
	}
	if evs := openEvents(t, ae, owner, id, "?after=8").all(t); len(evs) != 1 || evs[0].typ != "run.completed" {
		t.Fatalf("after 8: %s", eventTypes(evs))
	}
	if evs := openEvents(t, ae, owner, id, "?after=1", "Last-Event-ID", "8").all(t); len(evs) != 1 {
		t.Fatalf("header over query: %s", eventTypes(evs))
	}
	if evs := openEvents(t, ae, owner, id, "?after=9").all(t); len(evs) != 0 {
		t.Fatalf("after the last: %s", eventTypes(evs))
	}
	for _, bad := range []string{"x", "-1", "99999", "1.5"} {
		if r := ae.call("GET", "/v1/agents/runs/"+id+"/events", owner, nil, "Last-Event-ID", bad); r.status != 400 {
			t.Fatalf("Last-Event-ID %q: %d", bad, r.status)
		}
	}
}

// writeRunFiles writes a run record and an event log straight into a store folder.
func writeRunFiles(t *testing.T, dir string, r agentRun, events string) {
	t.Helper()
	b, _ := json.Marshal(r)
	if err := os.WriteFile(filepath.Join(dir, r.ID+".json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if events != "" {
		if err := os.WriteFile(filepath.Join(dir, r.ID+".events"), []byte(events), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAgentRunStoreRestart(t *testing.T) {
	dir := t.TempDir()
	active := agentRun{ID: "run_" + strings.Repeat("a", 32), KeyID: "k1", ProjectID: strings.Repeat("1", 32), Model: "m", State: agentRunning, CreatedAt: 1}
	done := agentRun{ID: "run_" + strings.Repeat("b", 32), KeyID: "k1", State: agentCompleted, CreatedAt: 2, FinishedAt: time.Now().Unix(), Result: "ok"}
	writeRunFiles(t, dir, active, `{"sequence":1,"type":"run.created"}`+"\n"+`{"sequence":2,"type":"inference.started"}`+"\n"+`{"sequence":3,"ty`)
	writeRunFiles(t, dir, done, `{"sequence":1,"type":"run.created"}`+"\n")
	orphan := filepath.Join(dir, "run_"+strings.Repeat("c", 32)+".events")
	tmp := filepath.Join(dir, ".run_x.json.123.tmp")
	stray := filepath.Join(dir, "notes.txt")
	for _, p := range []string{orphan, tmp, stray} {
		_ = os.WriteFile(p, []byte("x\n"), 0o600)
	}
	s, err := newAgentStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	admin := &APIKey{ID: "admin-root", Role: "admin"}
	r, err := s.get(admin, active.ID)
	if err != nil || r.State != agentFailed || r.Error != "gateway_restarted" || r.Events != 3 || r.FinishedAt == 0 {
		t.Fatalf("active run after restart: %+v %v", r, err)
	}
	b, _ := os.ReadFile(s.eventsPath(active.ID))
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if !strings.HasSuffix(string(b), "\n") || len(lines) != 3 || !strings.Contains(lines[2], `"type":"run.failed"`) || !strings.Contains(lines[2], `"sequence":3`) {
		t.Fatalf("repaired log: %q", b)
	}
	for i, l := range lines {
		var ev Map
		if json.Unmarshal([]byte(l), &ev) != nil {
			t.Fatalf("line %d of the repaired log is not JSON: %q", i+1, l)
		}
	}
	if r, _ := s.get(admin, done.ID); r.State != agentCompleted || r.Events != 1 {
		t.Fatalf("finished run: %+v", r)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatal("an event log without a record was kept")
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("a temporary file was kept")
	}
	if _, err := os.Stat(stray); err != nil {
		t.Fatal("a stray file was removed")
	}
	// Another key does not see the runs; the owner does.
	if _, err := s.get(&APIKey{ID: "k2"}, done.ID); err == nil {
		t.Fatal("another key sees the run")
	}
	if _, err := s.get(&APIKey{ID: "k1"}, done.ID); err != nil {
		t.Fatal(err)
	}

	// Retention: a run finished long ago is removed, with its files.
	old := agentRun{ID: "run_" + strings.Repeat("d", 32), KeyID: "k1", State: agentFailed, CreatedAt: 3, FinishedAt: time.Now().Add(-agentRetention - time.Hour).Unix()}
	writeRunFiles(t, dir, old, `{"sequence":1,"type":"run.created"}`+"\n")
	s, err = newAgentStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n := s.sweep(); n != 1 {
		t.Fatalf("swept %d", n)
	}
	if _, err := os.Stat(s.recordPath(old.ID)); !os.IsNotExist(err) {
		t.Fatal("swept record still on disk")
	}
	if _, err := os.Stat(s.eventsPath(old.ID)); !os.IsNotExist(err) {
		t.Fatal("swept event log still on disk")
	}
	if len(s.list(&APIKey{ID: "k1"}, 10)) != 2 {
		t.Fatal("sweep removed recent runs")
	}

	// SECURITY: fail closed on records that do not read back (CWE-636).
	for name, content := range map[string]string{"not json": "{", "wrong id": `{"id":"run_` + strings.Repeat("e", 32) + `"}`} {
		d := t.TempDir()
		_ = os.WriteFile(filepath.Join(d, "run_"+strings.Repeat("f", 32)+".json"), []byte(content), 0o600)
		if _, err := newAgentStore(d); err == nil {
			t.Fatalf("%s: store opened", name)
		}
	}
	d := t.TempDir()
	big := agentRun{ID: "run_" + strings.Repeat("9", 32), State: agentCompleted}
	writeRunFiles(t, d, big, strings.Repeat(strings.Repeat("x", 100)+"\n", agentMaxEvents*45))
	if _, err := newAgentStore(d); err == nil {
		t.Fatal("an oversized event log was read")
	}
}

func TestAgentRunStoredPerKeyCap(t *testing.T) {
	setVar(t, &agentMaxStoredPerKey, 2)
	s, err := newAgentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	k := &APIKey{ID: "k1"}
	var ids []string
	for i := 0; i < 3; i++ {
		r := &agentRun{ID: "run_" + randHex(16), KeyID: k.ID, State: agentQueued, CreatedAt: int64(i + 1)}
		if err := s.create(r, func(error) {}, nil); err != nil {
			t.Fatal(err)
		}
		s.finish(r.ID, agentCompleted, "", nil)
		s.done()
		ids = append(ids, r.ID)
	}
	list := s.list(k, 10)
	if len(list) != 2 || list[0].ID != ids[2] || list[1].ID != ids[1] {
		t.Fatalf("kept: %v", list)
	}
	if _, err := os.Stat(s.eventsPath(ids[0])); !os.IsNotExist(err) {
		t.Fatal("the oldest run's log was kept")
	}
	// SECURITY: a new run never reuses an existing event log (O_EXCL, CWE-377).
	dup := &agentRun{ID: "run_" + randHex(16), KeyID: "k3", State: agentQueued}
	_ = os.WriteFile(s.eventsPath(dup.ID), []byte("old\n"), 0o600)
	if err := s.create(dup, func(error) {}, nil); err == nil {
		t.Fatal("create reused an existing event log")
	}
	// Events past the cap are counted, not written; the terminal event is always written.
	setVar(t, &agentMaxEvents, 2)
	r := &agentRun{ID: "run_" + randHex(16), KeyID: "k2", State: agentQueued, CreatedAt: 9}
	if err := s.create(r, func(error) {}, nil); err != nil {
		t.Fatal(err)
	}
	s.emit(r.ID, "inference.started", "", nil, nil)
	s.emit(r.ID, "inference.started", "", nil, nil)
	s.emit(r.ID, "no.such.type", "", nil, nil)
	s.finish(r.ID, agentCompleted, "", nil)
	s.done()
	got, _ := s.get(&APIKey{ID: "k2"}, r.ID)
	if got.Events != 3 || got.EventsDropped != 1 || got.view(true)["events_dropped"] != 1 {
		t.Fatalf("event cap: %+v", got)
	}
	// After finish, nothing more is written.
	s.emit(r.ID, "inference.started", "", nil, nil)
	if got, _ := s.get(&APIKey{ID: "k2"}, r.ID); got.Events != 3 {
		t.Fatalf("event after finish: %+v", got)
	}
}

func TestAgentRunCallChecks(t *testing.T) {
	// A model's arguments string is decoded only up to the tool argument cap.
	big := `{"path":"` + strings.Repeat("a", maxToolArgBytes) + `"}`
	if c := parseAgentCall(Map{"function": Map{"name": "read_file", "arguments": big}}); c.args != nil || c.name != "read_file" {
		t.Fatalf("oversized arguments decoded: %v", c.name)
	}
	if c := parseAgentCall(Map{"function": Map{"name": "read_file", "arguments": `[1]`}}); c.args != nil {
		t.Fatal("a JSON list became arguments")
	}
	if c := parseAgentCall("junk"); c.name != "invalid" || c.args == nil {
		t.Fatalf("junk call: %+v", c)
	}
	// SECURITY: a write tool never runs without an approval, and another kind never runs, even
	// if it is in the run's tool set (defense in depth behind createAgentRun). This run is not
	// in the store, so no approval can be asked for: the write call ends without running.
	ae := agentEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	ownerKey := ae.gw.Keys.Authenticate(owner)
	run := &agentRun{ID: "run_" + randHex(16), KeyID: ownerKey.ID, ProjectID: pid, Model: "m"}
	sandbox := workspaceTools["list_files"]
	sandbox.Kind = "unlisted" // a kind without a run policy
	for _, tool := range []workspaceTool{workspaceTools["write_file"], sandbox} {
		c := agentCall{name: tool.Name, args: Map{"path": "x.txt"}}
		content, stop := ae.gw.agentToolCall(context.Background(), run, 1, 1, c, map[string]workspaceTool{tool.Name: tool})
		want := "policy_denied"
		if tool.Write {
			want = ""
		}
		if stop != nil || (want == "") != (content == "") || !strings.Contains(content, want) || tn.count() != 0 {
			t.Fatalf("%s/%s at call time: %s %v (node calls %d)", tool.Name, tool.Kind, content, stop, tn.count())
		}
	}
}

// TestAgentRunStreamWakes checks that a live stream gets new events at once, not only at its
// next keep-alive (15 s here).
func TestAgentRunStreamWakes(t *testing.T) {
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	release := make(chan struct{})
	m := newScript(f, held(release, func(Map) []Map { return answer("done") }))
	id := startRun(t, ae, owner, runBody(pid))
	waitUntil(t, "the model call", func() bool { return m.count() == 1 })
	s := openEvents(t, ae, owner, id, "")
	done := make(chan []sseEvent, 1)
	go func() { done <- s.all(t) }()
	time.Sleep(50 * time.Millisecond)
	close(release)
	select {
	case evs := <-done:
		if evs[len(evs)-1].typ != "run.completed" {
			t.Fatalf("events: %s", eventTypes(evs))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the stream did not wake up for new events")
	}
}
