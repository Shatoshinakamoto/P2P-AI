// workspace_snapshot_tools_test.go tests the gateway half of the snapshot tools of
// fs-workspace 1.3.0 and of workspace_diff (1.4.0) (guide docs/features/workspace-snapshots.md): their access class, the role
// and argument checks before a call reaches the node, and that a node with an older toolkit is
// never asked.
//
// SECURITY: saving, restoring and dropping a snapshot are write tools: the editor role, and an
// approval in agent runs (NIST AC-3, AC-6; OWASP LLM06). Listing is a read tool.
package gateway

import "testing"

func TestSnapshotToolsAccess(t *testing.T) {
	for name, write := range map[string]bool{"workspace_snapshot": true, "workspace_restore": true, "workspace_snapshot_drop": true, "workspace_snapshots": false} {
		tool, ok := workspaceTools[name]
		if !ok || tool.Kind != toolKindHost || tool.Toolkit != "fs-workspace" || tool.Write != write || len(tool.PathArgs) != 0 {
			t.Fatalf("%s: %+v", name, tool)
		}
		if toolNeedsApproval(tool) != write || (toolAccessClass(tool) == "write") != write {
			t.Fatalf("%s: approval %v, access %s", name, toolNeedsApproval(tool), toolAccessClass(tool))
		}
	}
	// Only a restore changes files of the workspace: Autopilot's count of a run's changes
	// leaves saving and dropping a snapshot out.
	for name, changes := range map[string]bool{"workspace_restore": true, "write_file": true, "workspace_snapshot": false,
		"workspace_snapshot_drop": false, "workspace_snapshots": false, "read_file": false} {
		if got := toolChangesFiles(workspaceTools[name]); got != changes {
			t.Errorf("toolChangesFiles(%s) = %v", name, got)
		}
	}
}

func TestSnapshotToolsRoute(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)

	// SECURITY: a viewer may list snapshots, nothing else (CWE-862).
	mustStatus(t, ae.call("POST", toolPath(pid, "workspace_snapshots"), viewer, Map{"arguments": Map{}}), 200, "viewer lists")
	for name, args := range map[string]Map{"workspace_snapshot": {}, "workspace_restore": {"snapshot_id": "0123456789abcdef"}, "workspace_snapshot_drop": {"all": true}} {
		if r := mustStatus(t, ae.call("POST", toolPath(pid, name), viewer, Map{"arguments": args}), 403, name+" as viewer"); errCode(r) != "forbidden" && errCode(r) != "permission_denied" {
			t.Fatalf("%s as viewer: %s", name, r.text)
		}
	}
	sent := tn.count()

	// The owner's calls reach the node with their arguments unchanged.
	r := mustStatus(t, ae.call("POST", toolPath(pid, "workspace_snapshot"), owner, Map{"arguments": Map{"label": "before-refactor"}}), 200, "snapshot")
	if last := tn.last(); last["tool"] != "workspace_snapshot" || last["arguments"].(Map)["label"] != "before-refactor" || r.json["untrusted"] != true {
		t.Fatalf("snapshot call: %v / %s", last, r.text)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "workspace_restore"), owner, Map{"arguments": Map{"snapshot_id": "0123456789abcdef"}}), 200, "restore")
	if tn.count() != sent+2 {
		t.Fatalf("calls: %d", tn.count()-sent)
	}

	// The direct route forwards arguments as given; the toolkit on the node checks them against
	// its schema (snapshot ids are a fixed pattern there; toolkits/fs-workspace/test/snapshots.test.mjs).

	// A node with fs-workspace 1.1.0 does not offer the tools: 409, and it is not asked.
	old := toolsEnv(t, nil)
	_, on := newToolNode(t, old, toolCapsOf("1.1.0", append(append([]string{}, fsWorkspace10Tools...), fsWorkspace11Added...), false))
	owner, _, pid = copiedProject(t, old)
	for _, name := range fsWorkspace13Added {
		args := Map{}
		if name == "workspace_restore" {
			args["snapshot_id"] = "0123456789abcdef"
		}
		if r := mustStatus(t, old.call("POST", toolPath(pid, name), owner, Map{"arguments": args}), 409, name+" on 1.1.0"); errCode(r) != "tool_unavailable" {
			t.Fatalf("%s on a 1.1.0 node: %s", name, r.text)
		}
	}
	if on.count() != 0 {
		t.Fatalf("calls reached the 1.1.0 node: %d", on.count())
	}
}

// TestWorkspaceDiffRoute covers the gateway half of workspace_diff (fs-workspace 1.4.0): a read tool that viewers may
// call, whose arguments reach the node unchanged, whose path is checked before any node call, and that a node with
// an older toolkit is never asked for.
//
// SECURITY: read class, no approval, not counted as a change (NIST AC-6); traversal refused at the gateway (CWE-22).
func TestWorkspaceDiffRoute(t *testing.T) {
	tool := workspaceTools["workspace_diff"]
	if tool.Kind != toolKindHost || tool.Toolkit != "fs-workspace" || tool.Write || toolNeedsApproval(tool) ||
		toolAccessClass(tool) != "read" || toolChangesFiles(tool) || len(tool.PathArgs) != 1 || !tool.RootOK["path"] {
		t.Fatalf("workspace_diff: %+v", tool)
	}
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	args := Map{"snapshot_id": "0123456789abcdef", "path": "src", "max_files": float64(10), "diff": false}
	r := mustStatus(t, ae.call("POST", toolPath(pid, "workspace_diff"), viewer, Map{"arguments": args}), 200, "viewer diff")
	last := tn.last()
	got := last["arguments"].(Map)
	if last["tool"] != "workspace_diff" || got["snapshot_id"] != "0123456789abcdef" || got["path"] != "src" || got["max_files"] != float64(10) ||
		got["diff"] != false || r.json["untrusted"] != true {
		t.Fatalf("diff call: %v / %s", last, r.text)
	}
	sent := tn.count()
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "workspace_diff"), viewer, Map{"arguments": Map{"path": "../etc"}}), 400, "traversal"); tn.count() != sent {
		t.Fatalf("a traversal path reached the node: %s", r.text)
	}

	// A node with fs-workspace 1.3.0 does not offer it: 409, and it is not asked.
	old := toolsEnv(t, nil)
	_, on := newToolNode(t, old, toolCapsOf("1.3.0", append(append(append([]string{}, fsWorkspace10Tools...), fsWorkspace11Added...), fsWorkspace13Added...), false))
	owner, _, opid := copiedProject(t, old)
	if r := mustStatus(t, old.call("POST", toolPath(opid, "workspace_diff"), owner, Map{"arguments": Map{}}), 409, "diff on 1.3.0"); errCode(r) != "tool_unavailable" {
		t.Fatalf("workspace_diff on a 1.3.0 node: %s", r.text)
	}
	if on.count() != 0 {
		t.Fatalf("calls reached the 1.3.0 node: %d", on.count())
	}
}
