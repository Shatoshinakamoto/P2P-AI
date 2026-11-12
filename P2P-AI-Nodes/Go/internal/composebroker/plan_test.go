package composebroker

// plan_test.go -- unit tests of the broker's plan (no engine): image names and registries, the second allow-list
// check, budgets, start order, argument splitting and the literal "$". SECURITY: these are the refusals that keep a
// hostile document from reaching the volunteer's engine.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func docOf(t *testing.T, js string) Map {
	t.Helper()
	var m Map
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseImageRef(t *testing.T) {
	good := map[string]string{
		"busybox":                   "docker.io/library/busybox:latest",
		"busybox:1.37":              "docker.io/library/busybox:1.37",
		"library/busybox:1.37":      "docker.io/library/busybox:1.37",
		"index.docker.io/foo/bar:1": "docker.io/foo/bar:1",
		"ghcr.io/org/app:2.0":       "ghcr.io/org/app:2.0",
		"quay.io/a/b/c@sha256:" + strings.Repeat("ab", 32): "quay.io/a/b/c@sha256:" + strings.Repeat("ab", 32),
		"postgres:17@sha256:" + strings.Repeat("0f", 32):   "docker.io/library/postgres@sha256:" + strings.Repeat("0f", 32),
		"registry.access.redhat.com/ubi9/ubi-minimal:9.5":  "registry.access.redhat.com/ubi9/ubi-minimal:9.5",
	}
	for in, want := range good {
		r, ok := ParseImageRef(in)
		if !ok || r.String() != want {
			t.Errorf("%q: got %q ok=%v, want %q", in, r.String(), ok, want)
		}
	}
	// SECURITY: none of these may reach the engine: a LAN or host registry, a port, localhost, upper case, a
	// variable, a path trick or a bad digest (CWE-918, CWE-20).
	for _, in := range []string{"", "localhost/x:1", "localhost:5000/x:1", "10.0.0.5/x:1", "192.168.1.20:5000/app:1",
		"registry.lan:5000/app:1", "[::1]:5000/x", "Busybox:1", "ghcr.io/Org/app:1", "a/../b:1", "x:${TAG}",
		"busybox@sha256:abc", "busybox:", "ghcr.io//app:1", "-x:1", "x:1 2"} {
		if r, ok := ParseImageRef(in); ok {
			t.Errorf("%q accepted as %q", in, r.String())
		}
	}
}

func TestBuildPlanRefusals(t *testing.T) {
	lim := DefaultLimits()
	cases := map[string]struct {
		doc, reason string
	}{
		"registry not allowed": {`{"services":{"a":{"image":"gcr.io/x/y:1"}}}`, "registry"},
		"lan registry":         {`{"services":{"a":{"image":"192.168.1.20/x:1"}}}`, "image_name"},
		"nothing runnable":     {`{"services":{"a":{"build":"."}}}`, "policy"},
		"memory budget":        {`{"services":{"a":{"image":"busybox","mem_limit":"2g"},"b":{"image":"busybox","mem_limit":"2g"},"c":{"image":"busybox","mem_limit":"2g"}}}`, "memory"},
		"cpu budget":           {`{"services":{"a":{"image":"busybox","cpus":2},"b":{"image":"busybox","cpus":2},"c":{"image":"busybox","cpus":1}}}`, "cpu"},
		"too many services":    {`{"services":{"a":{"image":"busybox"},"b":{"image":"busybox"},"c":{"image":"busybox"},"d":{"image":"busybox"},"e":{"image":"busybox"},"f":{"image":"busybox"}}}`, "services"},
		"cycle":                {`{"services":{"a":{"image":"busybox","depends_on":["b"]},"b":{"image":"busybox","depends_on":["a"]}}}`, "depends_on"},
		"quote":                {`{"services":{"a":{"image":"busybox","command":"sh -c 'echo"}}}`, "command"},
		"all profiles":         {`{"services":{"a":{"image":"busybox","profiles":["x"]}}}`, "profiles"},
		"dep on profile":       {`{"services":{"a":{"image":"busybox","depends_on":["b"]},"b":{"image":"busybox","profiles":["x"]}}}`, "profiles"},
		"bad health":           {`{"services":{"a":{"image":"busybox","healthcheck":{"test":["curl","x"]}}}}`, "healthcheck"},
	}
	for name, c := range cases {
		p, err := BuildPlan(docOf(t, c.doc), lim)
		if err == nil || err.Code != "refused" || err.Reason != c.reason {
			t.Errorf("%s: plan %v err %v, want refused/%s", name, p, err, c.reason)
		}
	}
}

// TestBuildPlanHostile: the broker applies the allow-list itself; a document that did not come through the
// gateway's check loses every way out before the plan is made.
func TestBuildPlanHostile(t *testing.T) {
	p, err := BuildPlan(docOf(t, `{"services":{"web":{"image":"busybox:1.37","privileged":true,"cap_add":["SYS_ADMIN"],
		"volumes":["/:/host","/var/run/docker.sock:/var/run/docker.sock","data:/data","/cache"],"ports":["80:80"],
		"network_mode":"host","pid":"host","devices":["/dev/sda"],"environment":["HOME","A=$PATH","B=$$x"],
		"labels":{"io.p2p-ai.compose-test":"x"},"security_opt":["seccomp=unconfined"]}}}`), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	s := p.Services[0]
	if s.NetworkMode != "" || !reflect.DeepEqual(s.Networks, []string{"default"}) {
		t.Fatalf("network: %q %v", s.NetworkMode, s.Networks)
	}
	if len(s.Mounts) != 2 || s.Mounts[0].Source != "data" || s.Mounts[1].Source != "anon-web-1" || s.Mounts[1].Type != "volume" {
		t.Fatalf("mounts: %+v", s.Mounts)
	}
	// "$PATH" stays literal text (no variable of the node is filled in); "$$x" means a literal "$x".
	if !reflect.DeepEqual(s.Env, []string{"A=$PATH", "B=$x"}) {
		t.Fatalf("env: %v", s.Env)
	}
	if s.Memory != 512<<20 || s.NanoCPUs != 1e9 || s.Pids != 256 {
		t.Fatalf("limits: %d %d %d", s.Memory, s.NanoCPUs, s.Pids)
	}
	if !reflect.DeepEqual(p.Volumes, []string{"anon-web-1", "data"}) || !reflect.DeepEqual(p.Networks, []string{"default"}) {
		t.Fatalf("objects: %v %v", p.Volumes, p.Networks)
	}
	if len(p.Findings) < 5 {
		t.Fatalf("findings: %v", p.Findings)
	}
}

func TestBuildPlanOrderAndFields(t *testing.T) {
	p, err := BuildPlan(docOf(t, `{"services":{
		"client":{"image":"busybox:1.37","command":"sh -c 'wget -qO- http://web:8080/ && echo \"done here\"'",
			"depends_on":{"web":{"condition":"service_healthy"}},"networks":["front","back"],"tty":true},
		"web":{"image":"busybox:1.37","entrypoint":["httpd"],"command":["-f","-p","8080"],"user":"1000:1000",
			"healthcheck":{"test":"wget -qO- http://localhost:8080/","interval":"1s","retries":5},
			"networks":["back"],"read_only":true,"tmpfs":["/tmp"],"stop_grace_period":"1m"},
		"side":{"image":"busybox:1.37","network_mode":"service:web"},
		"later":{"image":"busybox:1.37","profiles":["debug"]}},
		"networks":{"front":{},"back":{}}}`), DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range p.Services {
		names = append(names, s.Name)
	}
	if !reflect.DeepEqual(names, []string{"web", "client", "side"}) || !reflect.DeepEqual(p.Skipped, []string{"later"}) {
		t.Fatalf("order %v skipped %v", names, p.Skipped)
	}
	web, client, side := p.Services[0], p.Services[1], p.Services[2]
	if !reflect.DeepEqual(client.Cmd, []string{"sh", "-c", `wget -qO- http://web:8080/ && echo "done here"`}) || !client.Tty {
		t.Fatalf("client cmd: %q", client.Cmd)
	}
	if !reflect.DeepEqual(client.Networks, []string{"front", "back"}) || client.DependsOn[0].Condition != "service_healthy" {
		t.Fatalf("client: %+v", client)
	}
	if !reflect.DeepEqual(web.Health.Test, []string{"CMD-SHELL", "wget -qO- http://localhost:8080/"}) ||
		web.Health.Interval.Seconds() != 1 || web.Health.Retries != 5 || web.StopTimeout != 10 || !web.ReadOnly ||
		web.User != "1000:1000" || !reflect.DeepEqual(web.Entrypoint, []string{"httpd"}) || !reflect.DeepEqual(web.Tmpfs, []string{"/tmp"}) {
		t.Fatalf("web: %+v %+v", web, web.Health)
	}
	if side.NetworkMode != "service:web" || side.DependsOn[0].Service != "web" {
		t.Fatalf("side: %+v", side)
	}
	if !reflect.DeepEqual(p.Networks, []string{"back", "front"}) {
		t.Fatalf("networks: %v", p.Networks)
	}
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string][]string{
		`a b  c`:             {"a", "b", "c"},
		`sh -c 'echo $HOME'`: {"sh", "-c", "echo $HOME"},
		`echo "a \"b\" c"`:   {"echo", `a "b" c`},
		`a\ b`:               {"a b"},
		`''`:                 {""},
		"x\ty\nz":            {"x", "y", "z"},
	} {
		got, ok := SplitArgs(in)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{`"open`, `'open`} {
		if _, ok := SplitArgs(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestParseRequest(t *testing.T) {
	lim := DefaultLimits()
	ok := map[string]any{"request_id": "ct_" + strings.Repeat("a1", 8), "compose": map[string]any{"services": map[string]any{}},
		"check": map[string]any{"service": "app", "command": "sh -c 'exit 0'"}, "timeout_s": float64(120)}
	r, err := ParseRequest(ok, lim)
	if err != nil || r.ID != strings.Repeat("a1", 8) || r.Timeout.Seconds() != 120 || !reflect.DeepEqual(r.Check.Command, []string{"sh", "-c", "exit 0"}) {
		t.Fatalf("%+v %v", r, err)
	}
	for name, mut := range map[string]func(m map[string]any){
		"id":          func(m map[string]any) { m["request_id"] = "ct_XYZ" },
		"no compose":  func(m map[string]any) { delete(m, "compose") },
		"short":       func(m map[string]any) { m["timeout_s"] = float64(5) },
		"long":        func(m map[string]any) { m["timeout_s"] = float64(601) },
		"fraction":    func(m map[string]any) { m["timeout_s"] = 60.5 },
		"service":     func(m map[string]any) { m["check"] = map[string]any{"service": "../x"} },
		"cmd type":    func(m map[string]any) { m["check"] = map[string]any{"service": "a", "command": 3.0} },
		"cmd entries": func(m map[string]any) { m["check"] = map[string]any{"service": "a", "command": []any{"a", 1.0}} },
	} {
		m := map[string]any{}
		for k, v := range ok {
			m[k] = v
		}
		mut(m)
		if _, err := ParseRequest(m, lim); err == nil || err.Code != "invalid_argument" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRepoDigestMatches(t *testing.T) {
	d := "sha256:" + strings.Repeat("ab", 32)
	ref, _ := ParseImageRef("busybox:1.37")
	if !repoDigestMatches([]string{"busybox@" + d}, ref) || !repoDigestMatches([]string{"docker.io/library/busybox@" + d}, ref) {
		t.Fatal("familiar and full names of the repository must match")
	}
	// SECURITY: a local image that only carries another repository's digest, or none, is not run (CWE-494).
	if repoDigestMatches(nil, ref) || repoDigestMatches([]string{"evil/busybox@" + d}, ref) {
		t.Fatal("another repository matched")
	}
	pinned, _ := ParseImageRef("busybox@" + d)
	if repoDigestMatches([]string{"busybox@sha256:" + strings.Repeat("cd", 32)}, pinned) {
		t.Fatal("a pinned digest must match exactly")
	}
}
