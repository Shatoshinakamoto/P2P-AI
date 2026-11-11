// scratch_tools.go -- `run_python`, a scratch Python interpreter for models (toolkit exec-sandbox 0.2.0; guide
// docs/features/sandbox-workspace-tools.md; plan docs/features/tool-capability-plan.md, section 6, item 1).
//
// Purpose: "code as the action". One short Python program can do what would take a small model many tool calls:
// loop over files, count, filter, compute, try a function of the project. `run_command` can already run
// `python3 -c ...`, but it takes an argv list, which small models get wrong (quoting, list syntax). `run_python`
// takes the program as one string and builds the argv itself.
//
// How it works: the gateway builds the fixed step `python3 -B -X utf8 -c <code>` and runs it like every sandbox tool
// (node_workspace_sandbox.go): on a snapshot of the project's node copy, in the sandbox runner next to the node, with
// no network, and the snapshot is discarded afterwards, so nothing the program writes is kept.
//
// Inputs / trust boundary: `code` is written by a model or a client (untrusted). It is code chosen by the caller, so
// the tool is in the same class as `run_command`.
//
// SECURITY controls:
//   - Access class exec: GATEWAY_EXEC must allow the key, the editor role is needed, and in agent runs every call
//     waits for the approval of the run's owner, who sees the code (NIST AC-3, AC-6; OWASP LLM06). It is never offered
//     in MCP sessions.
//   - No shell: the program is one argv entry handed to execve; nothing is parsed by a shell (CWE-78). The
//     interpreter is fixed: the caller cannot choose another program through this tool.
//   - Isolation is the sandbox runner's (no network, non-root, read-only root, rlimits, a deadline); the program works
//     on a copy, never on the node's copy itself (CWE-250, CWE-400, CWE-918).
//   - Bounded: at most runPythonMaxBytes of code (one argv entry of the runner), no NUL byte (CWE-20, CWE-770).
//   - The output is untrusted, self-reported evidence like every sandbox result (OWASP LLM01).
//
// Dependencies: Go standard library only. The sandbox images already carry python3.
package gateway

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// runPythonMaxBytes is the largest program run_python takes. It must fit one argv entry of the gateway and of the
// sandbox runner (runMaxArgBytes, sandbox.Limits.MaxArgBytes: 4096 bytes).
const runPythonMaxBytes = 4000

func init() {
	spec := sandboxToolSpec{
		tool: workspaceTool{Name: "run_python", Toolkit: "exec-sandbox", PathArgs: []string{"cwd"}, RootOK: map[string]bool{"cwd": true},
			Desc: "Run a short Python 3 program on a snapshot of the workspace in the sandbox (no network) and return what it prints. " +
				"Use it to compute something, to inspect or count across many files, or to try a function of the project. " +
				"Print the result you need. Changes to the snapshot are not kept.",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"code"}, "properties": Map{
				"code": Map{"type": "string", "minLength": 1, "maxLength": runPythonMaxBytes,
					"description": fmt.Sprintf("The Python program, at most %d bytes. It must print what you want to see.", runPythonMaxBytes)},
				"cwd": Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root."},
			}}},
		args:  map[string]bool{"code": true, "cwd": true},
		build: buildRunPython,
	}
	// SECURITY: caller-chosen code: class exec, approval required (ExecFixed stays false).
	spec.tool.Kind, spec.tool.Exec = toolKindSandbox, true
	sandboxTools[spec.tool.Name] = spec
	workspaceTools[spec.tool.Name] = spec.tool
}

// buildRunPython: run_python {code, cwd?}.
//
// SECURITY: the code is passed as its own argv entry after -c, never through a shell. -B writes no bytecode files;
// -X utf8 makes input and output UTF-8 whatever the image's locale is. The working folder is first on the module
// path, so the program can import the project's own modules: that is intended, and it is why the tool is in the
// exec class.
func buildRunPython(args Map) (sandboxStep, *apiErr) {
	code, isStr := args["code"].(string)
	if !isStr || strings.TrimSpace(code) == "" {
		return sandboxStep{}, badToolArg("code must be a non-empty string holding a Python program")
	}
	if len(code) > runPythonMaxBytes {
		return sandboxStep{}, badToolArg(fmt.Sprintf("code is longer than %d bytes; write a shorter program or put it in a file and use run_command", runPythonMaxBytes))
	}
	if !utf8.ValidString(code) || strings.IndexByte(code, 0) >= 0 {
		return sandboxStep{}, badToolArg("code must be valid UTF-8 text without NUL bytes")
	}
	cwd, e := toolCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	return sandboxStep{argv: []string{"python3", "-B", "-X", "utf8", "-c", code}, cwd: cwd,
		env: Map{"PYTHONDONTWRITEBYTECODE": "1", "PYTHONIOENCODING": "utf-8"}}, nil
}
