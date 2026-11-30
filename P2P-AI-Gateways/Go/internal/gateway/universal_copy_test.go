package gateway

// universal_copy_test.go -- the universal sandbox copy (ADR-035 U2): a runner that reports
// sandbox.copy_kind "universal" (p2psandbox with P2P_SANDBOX_COPY_KIND=universal) holds a
// project's universal copy, requested with {"os": "universal"}; no other copy goes there and the
// universal copy goes nowhere else; the gateway and owner copy kinds can refuse it; its tools are
// named universal.<toolkit>.<tool>; the record must be a Linux container runner.

import (
	"strings"
	"testing"
	"time"
)

func universalRecord() Map {
	m := workspaceRecord()
	m["copy_kind"] = "universal"
	return m
}

func TestUniversalRecordParse(t *testing.T) {
	if s, err := parseSandboxCaps(universalRecord()); err != nil || s.CopyKind != "universal" {
		t.Fatalf("universal record: %v %+v", err, s)
	}
	// SECURITY: allow-list and a Linux container runner only (CWE-20).
	for name, mod := range map[string]func(Map){
		"other kind": func(m Map) { m["copy_kind"] = "linux" },
		"case":       func(m Map) { m["copy_kind"] = "Universal" },
		"type":       func(m Map) { m["copy_kind"] = true },
		"host-os":    func(m Map) { m["isolation"] = "host-os" },
		"windows": func(m Map) {
			m["platform"] = windowsRecord()
		},
	} {
		m := universalRecord()
		mod(m)
		if _, err := parseSandboxCaps(m); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// universalNode attaches a node whose runner is the universal container and that answers tools.
func universalNode(t *testing.T, ae *attachEnv) (*fakeNode, *sandboxToolNode) {
	t.Helper()
	f := newFakeNode(t, ae)
	sn := &sandboxToolNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	caps := toolCaps(false)
	caps["sandbox"] = universalRecord()
	f.extraCaps, f.onCmd = caps, sn.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	return f, sn
}

func waitCopy(t *testing.T, ae *attachEnv, key, pid, osName string) Map {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		st := mustStatus(t, ae.call("GET", syncPath(pid)+"?os="+osName, key, nil), 200, "copy state").json
		if st["state"] != "pending" || time.Now().After(end) {
			return st
		}
	}
}

func TestUniversalCopy(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	owner, _, pid := winProject(t, ae)
	// Only a universal node: a plain copy never goes there.
	uf, usn := universalNode(t, ae)
	if r := ae.call("POST", syncPath(pid), owner, nil); r.status != 503 || errCode(r) != "no_capacity" {
		t.Fatalf("plain copy with only a universal node: %d %s", r.status, r.text)
	}
	lf, ltn := newToolNode(t, ae, toolCaps(false))

	r := mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "universal"}), 202, "universal copy")
	if r.json["peer_id"] != uf.peer || r.json["os"] != "universal" {
		t.Fatalf("universal copy: %v", r.json)
	}
	if st := waitCopy(t, ae, owner, pid, "universal"); st["state"] != "ready" {
		t.Fatalf("universal copy: %v", st)
	}
	r = mustStatus(t, ae.call("POST", syncPath(pid), owner, nil), 202, "linux copy")
	if r.json["peer_id"] != lf.peer {
		t.Fatalf("linux copy went to %v", r.json["peer_id"])
	}
	waitSync(t, ae, owner, pid)
	copies := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/copies", owner, nil), 200, "copies").json["data"].([]any)
	if len(copies) != 2 || copies[1].(map[string]any)["kind"] != "universal" || copies[1].(map[string]any)["peer_id"] != uf.peer {
		t.Fatalf("copies: %v", copies)
	}

	// Tools: universal. names go to the universal node only; plain names must pick a copy.
	readArgs := Map{"arguments": Map{"path": "a.txt"}}
	ub, lb := usn.tn.count(), ltn.count()
	mustStatus(t, ae.call("POST", toolPath(pid, "universal.filesystem.read_file"), owner, readArgs), 200, "universal read")
	eq(t, usn.tn.count(), ub+1, "universal read on the universal node")
	eq(t, ltn.count(), lb, "SECURITY: not on the Linux node")
	if r := ae.call("POST", toolPath(pid, "read_file"), owner, readArgs); r.status != 409 || errCode(r) != "os_prefix_required" ||
		!strings.Contains(r.text, "universal.filesystem.read_file") {
		t.Fatalf("plain read with two copies: %d %s", r.status, r.text)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "read_file"), owner, Map{"os": "universal", "arguments": Map{"path": "a.txt"}}), 200, "os universal")
	eq(t, usn.tn.count(), ub+2, "os universal on the universal node")
	l := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools?names=os", owner, nil), 200, "names").json
	found := false
	for _, x := range l["data"].([]any) {
		if e := x.(map[string]any); e["name"] == "universal.exec.run_command" && e["os"] == "universal" {
			found = true
		}
	}
	if !found {
		t.Fatal("universal.exec.run_command not listed")
	}

	// SECURITY: the owner (or the gateway) can leave the universal sandbox out (narrow only).
	mustStatus(t, ae.call("PUT", "/v1/projects/"+pid+"/flow/settings", owner, Map{"copy_kinds": []any{"linux"}}), 200, "owner kinds")
	if r := ae.call("POST", syncPath(pid), owner, Map{"os": "universal"}); r.status != 403 || errCode(r) != "copy_kind_not_allowed" {
		t.Fatalf("universal refused by owner: %d %s", r.status, r.text)
	}
}

func TestUniversalCopyGatewayCeiling(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.FlowCopyKinds = []string{"linux"} })
	owner, _, pid := winProject(t, ae)
	universalNode(t, ae)
	if r := ae.call("POST", syncPath(pid), owner, Map{"os": "universal"}); r.status != 403 || errCode(r) != "copy_kind_not_allowed" {
		t.Fatalf("universal refused by the gateway: %d %s", r.status, r.text)
	}
	eq(t, ae.call("POST", syncPath(pid), owner, Map{"os": "macos"}).status, 400, "unknown os")
}
