package gateway

// tool_registry_test.go -- tests for the toolkit registry (tool_registry.go, ADR-019 slice T1):
// the manifests in deploy/toolkits/ say the same as the gateway's tool table; GET /v1/toolkits;
// a gateway-kind tool reaches the tool route, agent runs and the MCP endpoint without touching
// a node, while sandbox-kind tools stay refused; registration refuses write tools, duplicates
// and tools without a handler.
//
// SECURITY: these tests guard the deny-by-default rules of ADR-019: only kinds in
// modelToolKinds reach a model (NIST AC-6, OWASP LLM06), gateway tools are read-only, results
// stay marked untrusted (OWASP LLM01), the caller's trust level and deadline reach the handler.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// registryManifest is deploy/toolkits/<name>.json (docs/files/mcp-toolkits.md); unknown keys
// are errors, so the page and the files cannot drift apart.
type registryManifest struct {
	RegistryVersion int    `json:"registry_version"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Kind            string `json:"kind"`
	Status          string `json:"status"`
	Description     string `json:"description"`
	Server          *struct {
		Name           string `json:"name"`
		Entry          string `json:"entry"`
		Runtime        string `json:"runtime"`
		ManifestSHA256 string `json:"manifest_sha256"`
	} `json:"server"`
	Tools []struct {
		Name   string `json:"name"`
		Access string `json:"access"`
	} `json:"tools"`
	Images      []string `json:"images"`
	OS          []string `json:"os"`
	Docs        string   `json:"docs"`
	Owner       string   `json:"owner"`
	Added       string   `json:"added"`
	RequestedBy string   `json:"requested_by"`
}

var registryDateRe = regexp.MustCompile(`^20[0-9]{2}-[0-9]{2}-[0-9]{2}$`)

// loadRegistry reads and checks every manifest; it skips when the folder is not in the checkout.
func loadRegistry(t *testing.T) map[string]registryManifest {
	t.Helper()
	dir, _ := filepath.Abs(filepath.Join("..", "..", "..", "..", "deploy", "toolkits"))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("deploy/toolkits is not in this checkout")
	}
	kinds := map[string]bool{toolKindHost: true, toolKindSandbox: true, toolKindGateway: true, toolKindNet: true, toolKindCompose: true}
	out := map[string]registryManifest{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > 1<<20 {
			t.Fatalf("%s: over 1 MiB", e.Name())
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		var m registryManifest
		if err := dec.Decode(&m); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		bad := func(msg string) { t.Fatalf("%s: %s", e.Name(), msg) }
		switch {
		case m.RegistryVersion != 1:
			bad("registry_version must be 1")
		case m.Name != strings.TrimSuffix(e.Name(), ".json") || !platWordRe.MatchString(m.Name):
			bad("name must equal the file name and match " + platWordRe.String())
		case !platVersionRe.MatchString(m.Version):
			bad("version must be a dotted number")
		case !kinds[m.Kind]:
			bad("kind must be host, sandbox, gateway, net or compose")
		case m.Status != "available" && m.Status != "planned":
			bad("status must be available or planned")
		case m.Description == "" || m.Owner == "" || m.RequestedBy == "" || m.Docs == "":
			bad("description, docs, owner and requested_by are required")
		case !registryDateRe.MatchString(m.Added):
			bad("added must be a date YYYY-MM-DD")
		case len(m.Tools) == 0 || len(m.Tools) > maxNodeTools:
			bad("tools must list 1 to 64 tools")
		case m.Kind == toolKindHost && (m.Server == nil || !platDigestRe.MatchString("sha256:"+m.Server.ManifestSHA256)):
			bad("a host toolkit needs server.manifest_sha256 (64 hex)")
		case m.Images == nil:
			bad("images must be a list (empty for gateway toolkits)")
		case len(m.OS) > 8:
			bad("os lists at most 8 environments")
		}
		for _, o := range m.OS {
			if !registryOSValues[o] {
				bad("os value " + safeField(o) + " is not one of linux, windows, darwin, freebsd, debian, ubuntu, rhel, alpine")
			}
		}
		seen := map[string]bool{}
		for _, tool := range m.Tools {
			switch {
			case !toolNameRe.MatchString(tool.Name):
				bad("tool name " + safeField(tool.Name) + " is invalid")
			case seen[tool.Name]:
				bad("tool " + tool.Name + " is listed twice")
			case tool.Access != "read" && tool.Access != "write" && tool.Access != "exec" && tool.Access != "net":
				bad("tool " + tool.Name + ": access must be read, write, exec or net")
			case tool.Access == "exec" && m.Kind != toolKindSandbox && m.Kind != toolKindCompose:
				// SECURITY: code runs only through a runner that confines it: the sandbox runner, or a node's
				// compose broker (network none, fixed hardening; compose_test_tools.go).
				bad("tool " + tool.Name + ": only sandbox and compose toolkits have exec tools")
			case m.Kind == toolKindCompose && tool.Access != "exec":
				bad("tool " + tool.Name + ": a compose toolkit holds exec tools only")
			case (tool.Access == "net") != (m.Kind == toolKindNet):
				// SECURITY: internet access is a class of its own with its own switch and approval rule; it
				// cannot hide in a toolkit of another kind, and a net toolkit holds nothing else.
				bad("tool " + tool.Name + ": net tools and net toolkits belong together")
			case tool.Access == "write" && m.Kind == toolKindGateway && !gatewayWriteToolkits[m.Name]:
				// SECURITY: gateway write tools are an exception granted per toolkit (T8); each
				// needs the editor role and an approval in runs.
				bad("tool " + tool.Name + ": gateway toolkits are read-only")
			}
			seen[tool.Name] = true
		}
		out[m.Name] = m
	}
	return out
}

// registryOSValues are the values the optional "os" field of a manifest may list: the toolkit is
// meant for sandbox environments of these operating systems (absent = any).
var registryOSValues = map[string]bool{"linux": true, "windows": true, "darwin": true, "freebsd": true,
	"debian": true, "ubuntu": true, "rhel": true, "alpine": true}

// TestToolkitRegistryMatchesTable: every toolkit in the gateway's table has a manifest with the
// same kind, version and tool access classes; every manifest marked available is in the table;
// the host toolkit's pinned digest is the one the Go node pins.
func TestToolkitRegistryMatchesTable(t *testing.T) {
	reg := loadRegistry(t)
	table := map[string]map[string]string{}
	kinds := map[string]string{}
	for _, tool := range workspaceTools {
		if table[tool.Toolkit] == nil {
			table[tool.Toolkit] = map[string]string{}
		}
		table[tool.Toolkit][tool.Name] = toolAccessClass(tool)
		if k, has := kinds[tool.Toolkit]; has && k != tool.Kind {
			t.Fatalf("toolkit %s has tools of two kinds", tool.Toolkit)
		}
		kinds[tool.Toolkit] = tool.Kind
	}
	for kit, tools := range table {
		m, has := reg[kit]
		if !has {
			t.Fatalf("toolkit %s is in the gateway's table but has no manifest in deploy/toolkits/", kit)
		}
		if m.Status != "available" || m.Kind != kinds[kit] || m.Version != toolkitVersions[kit] {
			t.Fatalf("toolkit %s: manifest says %s %s %s, the gateway has kind %s version %s", kit, m.Status, m.Kind, m.Version, kinds[kit], toolkitVersions[kit])
		}
		want := map[string]string{}
		for _, tool := range m.Tools {
			want[tool.Name] = tool.Access
		}
		if !reflect.DeepEqual(tools, want) {
			t.Fatalf("toolkit %s: table %v, manifest %v", kit, tools, want)
		}
	}
	for name, m := range reg {
		if m.Status == "available" && table[name] == nil {
			t.Fatalf("manifest %s is available but the gateway's table has no such toolkit", name)
		}
	}
	// The host toolkit's manifest digest is the one the Go node pins (toolkits.go).
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "P2P-AI-Nodes", "Go", "internal", "node", "toolkits.go"))
	if fs, has := reg["fs-workspace"]; has && err == nil && !strings.Contains(string(src), fs.Server.ManifestSHA256) {
		t.Fatalf("fs-workspace.json pins manifest %s, which toolkits.go does not", fs.Server.ManifestSHA256)
	}
}

// echoKit registers a one-tool gateway toolkit for a test and removes it afterwards. It must be
// called before the test's server starts: the tool maps are read by request handlers.
type echoKit struct {
	mu    sync.Mutex
	calls []toolCall
}

func (k *echoKit) handle(g *Gateway, c *toolCall) (Map, bool, *apiErr) {
	k.mu.Lock()
	k.calls = append(k.calls, *c)
	k.mu.Unlock()
	switch {
	case c.args["fail"] == true:
		return Map{"error": Map{"code": "not_found", "message": "no such thing"}}, true, nil
	case c.args["refuse"] == true:
		return nil, false, newErr(422, "refused by the handler", "resource_exhausted")
	}
	_, hasDeadline := c.ctx.Deadline()
	return Map{"echo": c.args, "trust": c.need.String(), "deadline": hasDeadline, "key": c.keyID}, false, nil
}

func registerEchoKit(t *testing.T) *echoKit {
	t.Helper()
	k := &echoKit{}
	tool := workspaceTool{Name: "test_echo", Desc: "Echo the arguments.",
		Params: Map{"type": "object", "additionalProperties": false, "properties": Map{
			"q": Map{"type": "string"}, "fail": Map{"type": "boolean"}, "refuse": Map{"type": "boolean"}}}}
	registerGatewayToolkit("test-kit", "0.0.1", []workspaceTool{tool}, map[string]gatewayToolHandler{"test_echo": k.handle})
	t.Cleanup(func() {
		delete(workspaceTools, "test_echo")
		delete(gatewayToolHandlers, "test_echo")
		delete(toolkitVersions, "test-kit")
	})
	return k
}

func mustPanic(t *testing.T, what string, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s: no panic", what)
		}
	}()
	fn()
}

func toolkitEntry(t *testing.T, r resp, name string) map[string]any {
	t.Helper()
	for _, x := range r.json["data"].([]any) {
		if m := x.(map[string]any); m["name"] == name {
			return m
		}
	}
	t.Fatalf("toolkit %s not listed: %s", name, r.text)
	return nil
}

func TestToolkitsRoute(t *testing.T) {
	ae := toolsEnv(t, nil)
	key, _ := projectKey(t, ae.env)
	// SECURITY: a key is needed; the listing is static gateway data, so any role may read it.
	if r := ae.call("GET", "/v1/toolkits", "", nil); r.status != 401 {
		t.Fatalf("no key: %d %s", r.status, r.text)
	}
	r := mustStatus(t, ae.call("GET", "/v1/toolkits", key, nil), 200, "toolkits")
	eq(t, r.json["object"], "list", "object")
	eq(t, r.json["enabled"], true, "enabled")
	fs := toolkitEntry(t, r, "fs-workspace")
	eq(t, fs["kind"], toolKindHost, "kind")
	eq(t, fs["version"], "1.4.0", "version")
	eq(t, fs["runner"], true, "runner")
	tools := fs["tools"].([]any)
	eq(t, len(tools), 16, "fs-workspace tools")
	byName := map[string]map[string]any{}
	var order []string
	for _, x := range tools {
		m := x.(map[string]any)
		byName[m["name"].(string)] = m
		order = append(order, m["name"].(string))
	}
	eq(t, strings.Join(order, ","), "delete_path,extract_text,file_info,find_files,list_files,make_directory,move_path,read_file,search_text,stat_file,workspace_diff,workspace_restore,workspace_snapshot,workspace_snapshot_drop,workspace_snapshots,write_file", "sorted")
	w := byName["write_file"]
	if w["access"] != "write" || w["approval"] != "required" || w["agent_runs"] != true || w["parameters"] == nil || w["description"] == "" {
		t.Fatalf("write_file: %v", w)
	}
	rd := byName["read_file"]
	if rd["access"] != "read" || rd["approval"] != "auto" || rd["agent_runs"] != true {
		t.Fatalf("read_file: %v", rd)
	}
	// A tool of a kind without a runner (as the sandbox runner's) shows runner false and no
	// agent runs; the route still describes it.
	probe := workspaceTools["list_files"]
	const kindWithoutRunner = "kind-without-runner"
	probe.Name, probe.Kind, probe.Toolkit = "probe_tool", kindWithoutRunner, "probe-kit"
	workspaceTools["probe_tool"] = probe
	t.Cleanup(func() { delete(workspaceTools, "probe_tool") })
	all := mustStatus(t, ae.call("GET", "/v1/toolkits", key, nil), 200, "toolkits")
	pk := toolkitEntry(t, all, "probe-kit")
	if pk["runner"] != false || pk["kind"] != kindWithoutRunner || pk["tools"].([]any)[0].(map[string]any)["agent_runs"] != false {
		t.Fatalf("probe-kit: %v", pk)
	}
	// The sandbox toolkits have a runner (the node's sandbox runner) but models cannot call them
	// yet: exec tools are class exec with an approval, git tools are read tools, and none is
	// offered to agent runs until the sandbox kind joins modelToolKinds.
	ex := toolkitEntry(t, all, "exec-sandbox")
	if ex["kind"] != toolKindSandbox || ex["runner"] != true || ex["version"] != "0.3.0" {
		t.Fatalf("exec-sandbox: %v", ex)
	}
	for _, x := range ex["tools"].([]any) {
		m := x.(map[string]any)
		if m["access"] != "exec" || m["approval"] != "required" || m["agent_runs"] != false {
			t.Fatalf("exec-sandbox tool: %v", m)
		}
	}
	for _, x := range toolkitEntry(t, all, "git")["tools"].([]any) {
		m := x.(map[string]any)
		if m["access"] != "read" || m["agent_runs"] != false {
			t.Fatalf("git tool: %v", m)
		}
	}
	// With workspace tools off the listing still works and says so.
	off := syncEnv(t, nil)
	k2, _ := projectKey(t, off.env)
	eq(t, mustStatus(t, off.call("GET", "/v1/toolkits", k2, nil), 200, "toolkits off").json["enabled"], false, "enabled off")
}

func TestGatewayKindTools(t *testing.T) {
	kit := registerEchoKit(t)
	ae := agentEnv(t, func(c *Config) { c.MCPEndpoint = true })
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	route := "/v1/projects/" + pid + "/workspace/tools/test_echo"

	// 1. The tool route: a viewer runs the read tool on the gateway; the node sees nothing.
	r := mustStatus(t, ae.call("POST", route, viewer, Map{"arguments": Map{"q": "hi"}}), 200, "gateway tool")
	if r.json["object"] != "workspace.tool_result" || r.json["toolkit"] != "test-kit" || r.json["tool"] != "test_echo" ||
		r.json["untrusted"] != true || r.json["is_error"] != false || r.json["project_id"] != pid {
		t.Fatalf("result: %s", r.text)
	}
	st := r.json["structured"].(map[string]any)
	if st["echo"].(map[string]any)["q"] != "hi" || st["deadline"] != true || st["trust"] == "" {
		t.Fatalf("structured: %v", st)
	}
	eq(t, tn.count(), 0, "node calls")
	// A tool that ran but failed: is_error with its code; a refusal: the gateway error.
	r = mustStatus(t, ae.call("POST", route, viewer, Map{"arguments": Map{"fail": true}}), 200, "tool error")
	eq(t, r.json["is_error"], true, "is_error")
	eq(t, r.json["structured"].(map[string]any)["error"].(map[string]any)["code"], "not_found", "error code")
	r = ae.call("POST", route, viewer, Map{"arguments": Map{"refuse": true}})
	if r.status != 422 || r.json["error"].(map[string]any)["code"] != "resource_exhausted" {
		t.Fatalf("refusal: %d %s", r.status, r.text)
	}
	// SECURITY: the usual argument checks apply before the handler (CWE-20).
	r = ae.call("POST", route, viewer, Map{"arguments": "not an object"})
	eq(t, r.status, 400, "bad arguments")
	// SECURITY: an outsider gets the same 404 as for any project (CWE-639).
	outsider, _ := projectKey(t, ae.env)
	eq(t, ae.call("POST", route, outsider, Map{}).status, 404, "outsider")
	eq(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", outsider, nil).status, 404, "outsider list")
	// The registry route lists the toolkit with a runner.
	tk := toolkitEntry(t, mustStatus(t, ae.call("GET", "/v1/toolkits", viewer, nil), 200, "toolkits"), "test-kit")
	if tk["kind"] != toolKindGateway || tk["runner"] != true || tk["version"] != "0.0.1" {
		t.Fatalf("test-kit: %v", tk)
	}

	// 2. An agent run: the model calls the gateway tool and gets its result as untrusted data.
	m := newScript(f, callTools(toolCallOf("test_echo", Map{"q": "from model"})))
	id := startRun(t, ae, viewer, runBody(pid, "test_echo", "read_file"))
	run := waitRun(t, ae, viewer, id)
	if run["state"] != agentCompleted || run["tool_calls"] != float64(1) {
		t.Fatalf("run: %v", run)
	}
	msgs := m.body(1)["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	var content Map
	if last["role"] != "tool" || json.Unmarshal([]byte(last["content"].(string)), &content) != nil {
		t.Fatalf("tool message: %v", last)
	}
	if content["untrusted"] != true || content["is_error"] != false || content["tool"] != "test_echo" ||
		content["result"].(map[string]any)["echo"].(map[string]any)["q"] != "from model" {
		t.Fatalf("tool content: %v", content)
	}
	eq(t, tn.count(), 0, "node calls after the run")
	// The model saw the tool's definition.
	defs := m.body(0)["tools"].([]any)
	names := []string{}
	for _, d := range defs {
		names = append(names, d.(map[string]any)["function"].(map[string]any)["name"].(string))
	}
	eq(t, strings.Join(names, ","), "test_echo,read_file", "tool definitions")
	// SECURITY: the run's trust level and the caller's key reached the handler (NIST AC-4).
	kit.mu.Lock()
	lastCall := kit.calls[len(kit.calls)-1]
	kit.mu.Unlock()
	if lastCall.need.String() != run["trust"] || lastCall.keyID != keyIDOf(t, ae, viewer) {
		t.Fatalf("handler saw trust %s key %s; run %v", lastCall.need, lastCall.keyID, run)
	}
	calls := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/tools", viewer, nil), 200, "tools").json["calls"].([]any)
	if c := calls[0].(map[string]any); c["tool"] != "test_echo" || c["state"] != "completed" || c["access"] != "read" {
		t.Fatalf("call record: %v", c)
	}

	// 3. An MCP read session lists and calls it; the result is the tool-result JSON.
	cl := newMCP(t, ae, viewer, pid, "")
	cl.initialize("2025-06-18")
	if !strings.Contains(","+strings.Join(toolNames(t, cl.request("tools/list", nil)), ",")+",", ",test_echo,") {
		t.Fatal("test_echo not listed in the MCP session")
	}
	isErr, body, res := toolResult(t, cl.request("tools/call", Map{"name": "test_echo", "arguments": Map{"q": "mcp"}}), "mcp call")
	if isErr || body["untrusted"] != true || body["structured"].(map[string]any)["echo"].(map[string]any)["q"] != "mcp" || res["structuredContent"] == nil {
		t.Fatalf("mcp result: %v %v", isErr, body)
	}
	isErr, body, _ = toolResult(t, cl.request("tools/call", Map{"name": "test_echo", "arguments": Map{"fail": true}}), "mcp tool error")
	if !isErr || body["is_error"] != true {
		t.Fatalf("mcp tool error: %v %v", isErr, body)
	}
	eq(t, tn.count(), 0, "node calls after MCP")
	_ = owner
}

// TestRegisterGatewayToolkitRefuses: registration fails closed on anything that would leave the
// table inconsistent.
func TestRegisterGatewayToolkitRefuses(t *testing.T) {
	h := func(*Gateway, *toolCall) (Map, bool, *apiErr) { return Map{}, false, nil }
	one := func(name string, write bool) []workspaceTool { return []workspaceTool{{Name: name, Write: write}} }
	mustPanic(t, "write tool", func() {
		registerGatewayToolkit("bad-kit", "1", one("gw_write", true), map[string]gatewayToolHandler{"gw_write": h})
	})
	mustPanic(t, "duplicate of a host tool", func() {
		registerGatewayToolkit("bad-kit", "1", one("read_file", false), map[string]gatewayToolHandler{"read_file": h})
	})
	mustPanic(t, "no handler", func() {
		registerGatewayToolkit("bad-kit", "1", one("gw_x", false), map[string]gatewayToolHandler{"other": h})
	})
	mustPanic(t, "bad tool name", func() {
		registerGatewayToolkit("bad-kit", "1", one("Not A Name", false), map[string]gatewayToolHandler{"Not A Name": h})
	})
	mustPanic(t, "bad toolkit name", func() {
		registerGatewayToolkit("Bad Kit", "1", one("gw_x", false), map[string]gatewayToolHandler{"gw_x": h})
	})
	mustPanic(t, "no tools", func() { registerGatewayToolkit("bad-kit", "1", nil, nil) })
	for _, n := range []string{"gw_write", "gw_x", "Not A Name"} {
		if _, has := workspaceTools[n]; has {
			t.Fatalf("%s was registered despite the panic", n)
		}
	}
	// A gateway tool whose handler is gone is refused, never run by a default.
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	orphan := workspaceTools["list_files"]
	orphan.Name, orphan.Kind, orphan.Toolkit = "gw_orphan", toolKindGateway, "orphan-kit"
	workspaceTools["gw_orphan"] = orphan
	t.Cleanup(func() { delete(workspaceTools, "gw_orphan") })
	r := ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/gw_orphan", viewer, Map{})
	if r.status != 501 || r.json["error"].(map[string]any)["code"] != "not_implemented" {
		t.Fatalf("orphan: %d %s", r.status, r.text)
	}
	eq(t, tn.count(), 0, "node calls")
}

// TestToolkitGate: a toolkit with a gate that says no is invisible and refuses everywhere, even
// though its tools are in the process-wide table (CM-7, AC-3). A gate that says yes changes nothing.
func TestToolkitGate(t *testing.T) {
	registerEchoKit(t)
	on := false
	toolkitGates["test-kit"] = func(*Gateway) bool { return on }
	t.Cleanup(func() { delete(toolkitGates, "test-kit") })
	ae := agentEnv(t, func(c *Config) { c.MCPEndpoint = true })
	newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	route := "/v1/projects/" + pid + "/workspace/tools/test_echo"
	check := func(offered bool) {
		t.Helper()
		kits := mustStatus(t, ae.call("GET", "/v1/toolkits", viewer, nil), 200, "toolkits")
		listed := false
		for _, x := range kits.json["data"].([]any) {
			listed = listed || x.(map[string]any)["name"] == "test-kit"
		}
		eq(t, listed, offered, "listed in /v1/toolkits")
		if offered {
			mustStatus(t, ae.call("POST", route, viewer, Map{"arguments": Map{"q": "x"}}), 200, "tool route")
		} else if r := ae.call("POST", route, viewer, Map{"arguments": Map{"q": "x"}}); r.status != 503 || errCode(r) != "service_unavailable" {
			t.Fatalf("tool route while off: %d %s", r.status, r.text)
		}
		r := ae.call("POST", "/v1/agents/runs", viewer, runBody(pid, "test_echo"))
		if offered {
			eq(t, r.status, 202, "run creation")
		} else if r.status != 400 || errCode(r) != "unknown_tool" {
			t.Fatalf("run while off: %d %s", r.status, r.text)
		}
		cl := newMCP(t, ae, viewer, pid, "")
		cl.initialize("2025-06-18")
		in := strings.Contains(","+strings.Join(toolNames(t, cl.request("tools/list", nil)), ",")+",", ",test_echo,")
		eq(t, in, offered, "listed in MCP")
	}
	check(false)
	on = true
	check(true)
}
