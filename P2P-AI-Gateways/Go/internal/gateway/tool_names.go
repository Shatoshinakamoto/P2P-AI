package gateway

// tool_names.go -- OS-named workspace tools (ADR-035 U1 with ADR-033 N5,
// docs/features/node-workspace-tools.md "OS-named tools").
//
// A project can hold a default (Linux) copy and a Windows copy at the same time (U1b). A tool
// that works on a copy is then also listed under the OS of each copy, as
// "<os>.<toolkit>.<tool>": linux.filesystem.read_file goes to the Linux copy and
// windows.filesystem.read_file to the Windows copy. Tools that use no copy (gateway-side
// toolkits such as context-pool, and internet tools) are named "gateway.<toolkit>.<tool>". The
// wire name uses dots because many MCP clients and tool parsers refuse ":" (shown as
// "linux:filesystem").
//
// Inputs: a tool name from the URL path of POST .../workspace/tools/{tool} (untrusted).
// Outputs: the plain tool and the copy kind it must run on.
//
// SECURITY: the name is matched against a fixed grammar and the gateway's own tool table; the
// prefix picks the copy STRICTLY: a linux. call never runs on the Windows copy or the other way
// round, and a missing copy is copy_os_unavailable, never a fall back (CWE-20, NIST AC-4).
// With two copies, an unprefixed call without "os" is os_prefix_required, so a model never
// edits the wrong OS by accident.

import (
	"regexp"
	"sort"
	"strings"
)

// Prefixes of OS-named tools.
const (
	toolPrefixLinux     = "linux"
	toolPrefixWindows   = "windows"
	toolPrefixUniversal = "universal" // the universal sandbox copy (ADR-035 U2)
	toolPrefixGateway   = "gateway"
)

// copyPrefix is the tool prefix of a copy kind ("" is the default Linux copy).
func copyPrefix(osName string) string {
	if osName == "" || osName == copyOSLinux {
		return toolPrefixLinux
	}
	return osName
}

// copyOSLinux is the toolCall.os of a call that named the Linux copy explicitly
// (linux.<toolkit>.<tool>): resolveLocked maps it to the default copy's slot with no fall back.
const copyOSLinux = "linux"

// toolkitAliases are the short toolkit names used in OS-named tools (the registry names of
// ADR-019 stay the toolkit field); a toolkit not listed keeps its registry name.
var toolkitAliases = map[string]string{
	"fs-workspace":  "filesystem",
	"exec-sandbox":  "exec",
	"os-linux":      "os",
	"os-windows":    "os",
	"shell-session": "shell",
}

// reQualifiedTool is the grammar of an OS-named tool: prefix, toolkit alias, tool.
var reQualifiedTool = regexp.MustCompile(`^(linux|windows|universal|gateway)\.([a-z][a-z0-9-]{0,31})\.([a-z][a-z0-9_]{0,63})$`)

// toolkitAlias is the name of a toolkit inside an OS-named tool.
func toolkitAlias(toolkit string) string {
	if a, ok := toolkitAliases[toolkit]; ok {
		return a
	}
	return toolkit
}

// toolUsesCopy reports whether a tool works on a project copy (and so is named per OS): node
// tools of every kind, compose tests (they read the file from the copy) and gateway tools that
// are built on node tools (gatewayToolNeeds).
func toolUsesCopy(t workspaceTool) bool {
	switch t.Kind {
	case toolKindHost, toolKindSandbox, toolKindCompose:
		return true
	case toolKindGateway:
		return len(gatewayToolNeeds[t.Name]) > 0
	}
	return false
}

// qualifiedToolName is the OS-named form of tool t on a copy of kind osName ("" or copyOSLinux
// for the default copy, syncOSWindows for the Windows copy); tools that use no copy get the
// gateway prefix whatever osName is.
func qualifiedToolName(t workspaceTool, osName string) string {
	prefix := toolPrefixGateway
	if toolUsesCopy(t) {
		prefix = copyPrefix(osName)
	}
	return prefix + "." + toolkitAlias(t.Toolkit) + "." + t.Name
}

// parseQualifiedTool reads an OS-named tool. It returns the tool, the toolCall.os it runs on
// (copyOSLinux, syncOSWindows, or "" for a gateway. tool) and false when the name is not an
// OS-named tool of this gateway: unknown prefix, toolkit or tool, a toolkit that does not
// provide the tool, or a prefix that does not fit the tool (an OS prefix on a tool that uses no
// copy, gateway. on one that does).
func parseQualifiedTool(name string) (workspaceTool, string, bool) {
	m := reQualifiedTool.FindStringSubmatch(name)
	if m == nil {
		return workspaceTool{}, "", false
	}
	t, known := workspaceTools[m[3]]
	if !known || toolkitAlias(t.Toolkit) != m[2] {
		return workspaceTool{}, "", false
	}
	uses := toolUsesCopy(t)
	switch m[1] {
	case toolPrefixLinux:
		if !uses {
			return workspaceTool{}, "", false
		}
		return t, copyOSLinux, true
	case toolPrefixWindows, toolPrefixUniversal:
		if !uses {
			return workspaceTool{}, "", false
		}
		return t, m[1], true
	default: // gateway
		if uses {
			return workspaceTool{}, "", false
		}
		return t, "", true
	}
}

// readyCopyKinds lists the kinds of project pid's ready copies, as tool prefixes, in
// nodeCopyOS order. Takes wsync.mu.
func (a *nodeAttach) readyCopyKinds(pid string) []string {
	a.wsync.mu.Lock()
	defer a.wsync.mu.Unlock()
	a.wsync.initLocked()
	var out []string
	for _, osName := range nodeCopyOS {
		if st := a.wsync.projects[copyKey(pid, osName)]; st != nil && st.State == "ready" {
			out = append(out, copyPrefix(osName))
		}
	}
	return out
}

// osPrefixChoices are the OS-named forms of tool t for the given copy kinds, sorted, for the
// os_prefix_required answer.
func osPrefixChoices(t workspaceTool, kinds []string) []string {
	out := make([]string, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, qualifiedToolName(t, k))
	}
	sort.Strings(out)
	return out
}

// isQualifiedToolName reports whether a requested name has the OS-named shape (has a dot).
func isQualifiedToolName(name string) bool { return strings.Contains(name, ".") }
