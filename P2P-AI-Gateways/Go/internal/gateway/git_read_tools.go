package gateway

// git_read_tools.go -- three more read-only tools of the `git` sandbox toolkit (0.2.0): git_show, git_blame and
// git_grep. Proposed in docs/features/tool-capability-plan.md (section 2): the public MCP "Git" reference server
// offers them, ours did not. They are written here on our own fixed-argument runner; nothing third-party is bundled.
//
//	git_show   {cwd?, rev?, path?, stat?}                  one commit: message and diff (or a summary)
//	git_blame  {cwd?, path, start_line?, end_line?}        who last changed each line of a file (at most 400 lines)
//	git_grep   {cwd?, pattern, path?, ignore_case?}        fixed-text search in tracked files, with line numbers
//
// Inputs: arguments written by a caller or a model (untrusted). Output: one sandboxStep (a fixed git command line)
// that the sandbox runner executes on a snapshot of the project copy, with no network.
//
// SECURITY controls (same model as git_status, git_diff and git_log in node_workspace_sandbox.go):
//   - Fixed program and flags (gitPrefix, gitEnv): no hooks, pager, fsmonitor, external diff or textconv, no system
//     or user configuration (CWE-78, CWE-829). The tools are ExecFixed: read class, no approval, but the exec policy
//     and the role still apply.
//   - No option injection (CWE-88): a revision must be a plain hexadecimal hash or HEAD with an optional ~N, and is
//     passed after --end-of-options; a pattern is passed after -e; paths go after "--".
//   - No path escape (CWE-22): paths are clean workspace paths that must lie inside cwd; git_show and git_grep pass
//     them as :(literal) pathspecs, so globs and pathspec magic do not apply.
//   - No regular expressions from the caller: git_grep searches fixed text only, so a pattern cannot cause
//     catastrophic backtracking (CWE-1333). Output is bounded by the sandbox runner's caps and by --max-count
//     (CWE-400); git_blame is limited to a window of gitBlameMaxLines lines.
//
// Dependencies: standard library only; git itself is the pinned package of the sandbox images.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	gitBlameMaxLines   = 400     // most lines one git_blame call may cover
	gitBlameMaxLine    = 1000000 // highest line number accepted
	gitGrepMaxPattern  = 256     // bytes
	gitGrepPerFileMax  = 50      // matches listed per file
	gitShowDefaultRev  = "HEAD"
	gitReadToolkitVers = "0.2.0"
)

// gitRevRe: a full or abbreviated commit hash (7-64 hex digits), or HEAD with an optional ~N (N up to 4 digits).
// SECURITY: nothing else is a revision here: no ref names, no "..", ":", "@{...}" or leading "-" (CWE-88, CWE-20).
var gitRevRe = regexp.MustCompile(`^(?:[0-9a-f]{7,64}|HEAD(?:~[0-9]{1,4})?)$`)

func init() {
	toolkitVersions["git"] = gitReadToolkitVers
	cwdOnly := map[string]bool{"cwd": true}
	cwd := Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root."}
	path := func(desc string) Map { return Map{"type": "string", "maxLength": 4096, "description": desc} }
	schema := func(props Map, required ...string) Map {
		props["cwd"] = cwd
		m := Map{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	specs := []sandboxToolSpec{
		{tool: workspaceTool{Name: "git_show", PathArgs: []string{"cwd", "path"}, RootOK: cwdOnly,
			Desc: "Show one commit of the workspace's git history (read only): its message and its diff, or only a summary per file. " +
				"Take the commit hash from git_log.",
			Params: schema(Map{
				"rev":  Map{"type": "string", "maxLength": 64, "description": "Commit hash from git_log (7-64 hex digits), or HEAD, HEAD~1, HEAD~2 ... (default HEAD)."},
				"path": path("Only this file or folder, relative to the workspace root and inside cwd."),
				"stat": Map{"type": "boolean", "description": "Only a summary per file (default false)."}})},
			args: map[string]bool{"cwd": true, "rev": true, "path": true, "stat": true}, build: buildGitShow},
		{tool: workspaceTool{Name: "git_blame", PathArgs: []string{"cwd", "path"}, RootOK: cwdOnly,
			Desc: "Show which commit and author last changed each line of a file (read only), for at most 400 lines per call.",
			Params: schema(Map{
				"path":       path("The file, relative to the workspace root and inside cwd."),
				"start_line": Map{"type": "integer", "minimum": 1, "maximum": gitBlameMaxLine, "description": "First line (default 1)."},
				"end_line":   Map{"type": "integer", "minimum": 1, "maximum": gitBlameMaxLine, "description": fmt.Sprintf("Last line (default start_line + %d).", gitBlameMaxLines-1)}}, "path")},
			args: map[string]bool{"cwd": true, "path": true, "start_line": true, "end_line": true}, build: buildGitBlame},
		{tool: workspaceTool{Name: "git_grep", PathArgs: []string{"cwd", "path"}, RootOK: cwdOnly,
			Desc: "Search the files tracked by git for a fixed text (not a regular expression) and list matches with file and line number " +
				"(read only). Files that git ignores, such as build output, are not searched.",
			Params: schema(Map{
				"pattern":     Map{"type": "string", "minLength": 1, "maxLength": gitGrepMaxPattern, "description": "Text to find, taken literally."},
				"path":        path("Only this file or folder, relative to the workspace root and inside cwd."),
				"ignore_case": Map{"type": "boolean", "description": "Ignore upper and lower case (default false)."}}, "pattern")},
			args: map[string]bool{"cwd": true, "pattern": true, "path": true, "ignore_case": true}, build: buildGitGrep},
	}
	for _, s := range specs {
		s.tool.Toolkit, s.tool.Kind, s.tool.Exec, s.tool.ExecFixed = "git", toolKindSandbox, true, true
		sandboxTools[s.tool.Name] = s
		workspaceTools[s.tool.Name] = s.tool
	}
}

// gitPathInCwd returns the "path" argument relative to cwd ("" when it is cwd itself or absent).
//
// SECURITY: the path must be a clean workspace path inside cwd (CWE-22); callers pass the result after "--".
func gitPathInCwd(args Map) (rel string, present bool, e *apiErr) {
	p, present := args["path"].(string)
	if !present {
		if _, given := args["path"]; given {
			return "", false, badToolArg("invalid path in argument path")
		}
		return "", false, nil
	}
	cwd, _ := args["cwd"].(string)
	rel, okPath := cleanRunPath(p)
	switch {
	case !okPath || rel != p || rel == "":
		return "", true, badToolArg("invalid path in argument path")
	case cwd == "":
	case rel == cwd:
		rel = ""
	case strings.HasPrefix(rel, cwd+"/"):
		rel = strings.TrimPrefix(rel, cwd+"/")
	default:
		return "", true, badToolArg("path must be inside cwd")
	}
	return rel, true, nil
}

// buildGitShow: git_show {cwd?, rev?, path?, stat?}.
func buildGitShow(args Map) (sandboxStep, *apiErr) {
	rev := gitShowDefaultRev
	if v, given := args["rev"]; given {
		s, isStr := v.(string)
		// SECURITY: allow-list of revision forms; anything else (a ref name, a range, an option) is refused.
		if !isStr || !gitRevRe.MatchString(s) {
			return sandboxStep{}, badToolArg("rev must be a commit hash from git_log (7-64 hex digits) or HEAD, HEAD~1, ...")
		}
		rev = s
	}
	stat, e := optBool(args, "stat")
	if e != nil {
		return sandboxStep{}, e
	}
	rel, _, e := gitPathInCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	sub := []string{"show", "--no-ext-diff", "--no-textconv", "--no-color", "--no-decorate", "--format=commit %H%nAuthor: %an%nDate: %aI%n%n%B"}
	if stat {
		sub = append(sub, "--stat")
	}
	// --end-of-options: even a value that slipped through the pattern could not be read as an option (CWE-88).
	sub = append(sub, "--end-of-options", rev, "--")
	if rel != "" {
		sub = append(sub, ":(literal)"+rel)
	}
	return gitStep(args, sub...)
}

// buildGitBlame: git_blame {cwd?, path, start_line?, end_line?}.
func buildGitBlame(args Map) (sandboxStep, *apiErr) {
	rel, present, e := gitPathInCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	if !present || rel == "" {
		return sandboxStep{}, badToolArg("path must name a file inside cwd")
	}
	start, okStart := wholeIn(args, "start_line", 1, gitBlameMaxLine, 1)
	if !okStart {
		return sandboxStep{}, badToolArg("start_line must be a whole number from 1 to 1000000")
	}
	end, okEnd := wholeIn(args, "end_line", 1, gitBlameMaxLine, start+gitBlameMaxLines-1)
	if !okEnd || end < start {
		return sandboxStep{}, badToolArg("end_line must be a whole number from start_line to 1000000")
	}
	// SECURITY: a bounded window, so one call cannot ask for the history of a huge file (CWE-400).
	if end-start+1 > gitBlameMaxLines {
		return sandboxStep{}, badToolArg("at most 400 lines per call; ask for a smaller range")
	}
	// blame takes a plain file path (not a pathspec) after "--", so a name starting with "-" is still a file.
	// SECURITY: --no-textconv. blame runs a file's textconv filter by default, and a project can name any program
	// as one in .gitattributes plus .git/config (CWE-829). TestGitReadToolsWithRealGit plants one.
	return gitStep(args, "blame", "--no-textconv", "--date=short", "-L", strconv.Itoa(start)+","+strconv.Itoa(end), "--", rel)
}

// buildGitGrep: git_grep {cwd?, pattern, path?, ignore_case?}.
func buildGitGrep(args Map) (sandboxStep, *apiErr) {
	pat, isStr := args["pattern"].(string)
	// SECURITY: one line of valid text; NUL and line breaks would split the pattern into several (CWE-20).
	if !isStr || pat == "" || len(pat) > gitGrepMaxPattern || !utf8.ValidString(pat) || strings.ContainsAny(pat, "\x00\r\n") {
		return sandboxStep{}, badToolArg("pattern must be one line of text, 1-256 bytes")
	}
	ignore, e := optBool(args, "ignore_case")
	if e != nil {
		return sandboxStep{}, e
	}
	rel, _, e := gitPathInCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	// --fixed-strings: the pattern is text, never a regular expression (CWE-1333). -I skips binary files.
	sub := []string{"grep", "--no-color", "--line-number", "-I", "--fixed-strings", "--no-textconv", "--no-recurse-submodules",
		"--max-count=" + strconv.Itoa(gitGrepPerFileMax)}
	if ignore {
		sub = append(sub, "--ignore-case")
	}
	// -e keeps a pattern that starts with "-" a pattern (CWE-88).
	sub = append(sub, "-e", pat, "--")
	if rel != "" {
		sub = append(sub, ":(literal)"+rel)
	}
	return gitStep(args, sub...)
}
