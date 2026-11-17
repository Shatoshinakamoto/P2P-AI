package node

// workspace_tool.go - the signed workspace_tool command: run one tool of the built-in
// toolkit in one workspace on this node (MASTER-TODO section 4, slice F1; NODE-SPEC section
// 3.4; guide docs/features/node-workspace-tools.md).
//
// Command (Go node extension of NODE-SPEC section 3.2, signed like every command):
//
//	workspace_tool {workspace_id, tool, arguments: {...}, timeout_ms?, origin}
//
// Result data: {workspace_id, tool, is_error, untrusted: true, structured | text}. A tool
// that ran but failed (for example "no such file") is ok:true with is_error:true, as in MCP;
// ok:false means the call did not run (refused, timed out, toolkit down).
//
// Inputs / trust boundaries: the command is Ed25519-signed by the trusted gateway (checked
// before this file runs) and passed the WORKSPACE policy (handleWorkspaceFamily), but the
// tool arguments were written by a model, so they are checked again here before the call
// reaches the toolkit; the toolkit checks them a third time.
//
// SECURITY controls:
//   - Deny by default: only a tool in the pinned manifest; write tools refused in read-only
//     mode; the workspace must be an existing real folder directly under the root whose name
//     matches the workspace id pattern and does not start with '.' (CWE-22, CWE-59, AC-3).
//   - Every path argument must be a canonical, portable workspace-relative path
//     (validSyncPath; "" only where the tool means the workspace itself) (CWE-22, CWE-41).
//   - Arguments are capped at 4 MiB encoded; the deadline is capped by call_timeout_s
//     (CWE-400).
//   - One operation per workspace at a time: the call holds the workspace's sync lock, so it
//     never interleaves with a copy, delta or drop of the same workspace (CWE-362).
//   - Snapshot tools (fs-workspace 1.3.0) run only on project copies (prj-<id>): their store,
//     .snap-<workspace id> under the root, is removed with the copy (CWE-459, NIST SI-12).
//   - Results are marked untrusted: they are data for the model, never instructions or
//     policy (OWASP LLM01 prompt injection).
//   - Logs carry the tool name, workspace id, outcome and duration only, never arguments or
//     results (CWE-532).
//
// Dependencies: Go standard library only.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// workspaceToolsFeature is advertised in workspace.features while the toolkit runs.
	workspaceToolsFeature = "tools_v1"
	// maxToolArgBytes caps the encoded arguments of one call.
	maxToolArgBytes = 4 << 20
	// minToolTimeout is the shortest deadline a command may ask for.
	minToolTimeout = time.Second
)

// runWorkspaceTool checks a workspace_tool command and runs it.
func (n *Node) runWorkspaceTool(body map[string]any) (map[string]any, error) {
	h := n.Tools
	if h == nil {
		return nil, failSync("unavailable", "workspace tools are off on this node")
	}
	wsID := str(body, "workspace_id")
	// SECURITY: '.'-prefixed folders are the node's own (copies being built, metadata).
	if !workspaceIDPattern.MatchString(wsID) || strings.HasPrefix(wsID, ".") {
		return nil, failSync("invalid_argument", "invalid workspace id")
	}
	tool := str(body, "tool")
	spec, ok := h.kit.Tools[tool]
	if !ok {
		return nil, failSync("invalid_argument", "unknown tool")
	}
	if spec.Write && h.cfg.ReadOnly {
		return nil, failSync("permission_denied", "this node runs workspace tools read-only")
	}
	// SECURITY: snapshots live outside the workspace folder; they are kept only for copies
	// whose whole life cycle (drop, prune, refresh) this node manages, so none is left behind
	// (data minimization, NIST SI-12; CWE-459).
	if spec.CopyOnly && !syncCopyIDRe.MatchString(wsID) {
		return nil, failSync("failed_precondition", "snapshots are kept for project copies only")
	}
	args := map[string]any{}
	if raw, present := body["arguments"]; present && raw != nil {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, failSync("invalid_argument", "arguments must be an object")
		}
		args = m
	}
	if b, err := json.Marshal(args); err != nil || len(b) > maxToolArgBytes {
		return nil, failSync("resource_exhausted", "the arguments are too large")
	}
	for _, key := range spec.PathArgs {
		v, present := args[key]
		if !present {
			continue // the toolkit reports missing required arguments
		}
		p, ok := v.(string)
		if !ok || !validToolPath(p, spec.RootOK[key], n.Workspaces.limits.MaxNameBytes) {
			return nil, failSync("invalid_argument", "invalid path in argument "+key)
		}
	}
	timeout := toolTimeout(h.cfg.CallTimeoutS, intField(body, "timeout_ms", 0))
	// SECURITY: lstat, so a link standing in for a workspace is refused (CWE-59).
	st, err := os.Lstat(filepath.Join(n.Workspaces.rootPath, wsID))
	if err != nil || !st.IsDir() {
		return nil, failSync("not_found", "no such workspace on this node")
	}
	release, ok := lockWorkspace(n.Workspaces, wsID)
	if !ok {
		return nil, failSync("unavailable", "the workspace is busy; retry shortly")
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// The call also ends when the node shuts down.
	go func() {
		select {
		case <-n.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	// File history (file_history.go): what the paths held before a write tool runs, on project copies only.
	// SECURITY: contents are read only to count lines and never kept (CWE-200).
	root := n.Workspaces.rootPath
	var before map[string]fileState
	if spec.Write && histEnabled(wsID) {
		before = map[string]fileState{}
		for _, p := range histPaths(tool, args) {
			before[p] = statePath(root, wsID, p)
		}
	}
	start := time.Now()
	res, err := h.Call(ctx, wsID, tool, args)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		var se *syncErr
		if !errors.As(err, &se) {
			se = failSync("internal", "the tool call failed")
		}
		log.Printf("workspace tool: %s in %s failed (%s) after %d ms", tool, wsID, se.code, ms)
		return nil, se
	}
	outcome := "ok"
	if res.IsError {
		outcome = "tool error"
	}
	log.Printf("workspace tool: %s in %s: %s in %d ms", tool, wsID, outcome, ms)
	if before != nil && !res.IsError {
		after := map[string]fileState{}
		for _, p := range histPaths(tool, args) {
			after[p] = statePath(root, wsID, p)
		}
		recordChanges(root, wsID, time.Now(), toolChanges(tool, args, before, after, res.Structured))
	}
	out := map[string]any{"workspace_id": wsID, "tool": tool, "is_error": res.IsError, "untrusted": true}
	if res.Structured != nil {
		out["structured"] = res.Structured
	} else {
		out["text"] = res.Text
	}
	return out, nil
}

// toolTimeout is the deadline of one call: the command's timeout_ms when given, at least
// one second, and never more than call_timeout_s (CWE-400).
func toolTimeout(callTimeoutS, timeoutMS int) time.Duration {
	limit := time.Duration(callTimeoutS) * time.Second
	if timeoutMS <= 0 {
		return limit
	}
	return min(limit, max(minToolTimeout, time.Duration(timeoutMS)*time.Millisecond))
}

// validToolPath reports whether p is an acceptable path argument: "" when rootOK, otherwise
// a canonical portable path (validSyncPath) that does not use the toolkit's reserved
// temporary-file prefix.
func validToolPath(p string, rootOK bool, maxName int) bool {
	if p == "" {
		return rootOK
	}
	if !validSyncPath(p, maxName) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if strings.HasPrefix(seg, ".p2p-tmp-") {
			return false
		}
	}
	return true
}
