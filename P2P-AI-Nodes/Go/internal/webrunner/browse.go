package webrunner

// browse.go -- web_browse: one browser job in Playwright MCP, through the egress proxy only
// (docs/features/web-browse.md; part A of docs/features/node-net-compose-desktop-design.md and
// slice 3 of docs/features/volunteer-all-in-one.md).
//
// Purpose: some pages only show their content after scripts run, and some answers need a click
// or a search box. web_browse opens one public page in a headless Chromium driven by Playwright
// MCP (Microsoft, Apache-2.0), runs at most BrowseMaxSteps simple actions on it (click, type,
// press a key, select, wait, go back, hover) and returns the page's accessibility snapshot as
// text, with the element references the next call can act on.
//
// How it works: every job starts its own Playwright MCP process over stdio (JSON-RPC 2.0, one
// message per line) with a fixed command line, an in-memory browser profile and a fresh temporary
// HOME, so no cookie, storage or file survives the job. The runner calls only the tools of
// mcpToolFor, in order: browser_navigate, the steps, browser_snapshot, browser_close. Then the
// whole process group is killed and the temporary folder removed. Each call is stateless: the
// gateway replays the steps from the first page on every call.
//
// Inputs / trust boundaries:
//   - The URL and the steps are written by a model (untrusted) inside a command the gateway
//     signed and the server verified. They are validated here against allow-lists.
//   - Everything Playwright MCP prints comes from web pages (untrusted): it is parsed for a few
//     fixed lines, cleaned of control characters, cut to the limits and returned as data.
//
// SECURITY:
//   - Allow-listed tools only (mcpToolFor). Playwright MCP also offers browser_evaluate,
//     browser_run_code_unsafe, browser_file_upload, cookie and storage tools, network routes,
//     tracing and more; they are never called, so a model cannot run code in the runner, read a
//     file or change the proxy rules (OWASP LLM06, CWE-94, CWE-73; NIST CM-7).
//   - The browser's only way out is the egress proxy: Playwright MCP gets --proxy-server, and the
//     container sits on an internal network without a route (route.go), so a request that
//     ignores the proxy reaches nothing (NIST SC-7, CWE-918). The proxy refuses private
//     addresses and applies the volunteer's host list.
//   - The page must stay on the site of the signed URL: when the browser lands on another host
//     (a redirect or a click), the job stops and reports that address without its content, so
//     the gateway's approval rule for new hosts cannot be walked around (CWE-601; OWASP LLM02).
//   - Steps are bounded and shaped: 8 steps, element references only (no selectors), typed text
//     of at most 512 bytes without control characters, key names from a small grammar, waits of
//     at most 10 s (CWE-20, CWE-400).
//   - The child gets a minimal environment (PATH and a temporary HOME; never HTTP_PROXY or any
//     setting of the runner) and runs in its own process group, killed at the end or at the
//     deadline (CWE-400, CWE-404). Messages from the child are bounded (browseMaxMessage).
//   - Results are text only (--image-responses omit), cleaned and cut (CWE-116, CWE-770); error
//     texts of pages are cut to one short line, and fixed codes decide everything (CWE-209).
//
// Dependencies: standard library. At run time: Node.js, Playwright MCP 0.0.83 with playwright
// and playwright-core of the same build, and Debian's chromium (deploy/Dockerfile.web, target
// browser), each pinned there.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// BrowseMaxSteps is the most actions one job runs after opening the page.
	BrowseMaxSteps = 8
	// browseMaxTyped bounds the text of one type step. SECURITY: typed text can carry project data
	// to a page (OWASP LLM02); the gateway asks the run owner before a run types anything.
	browseMaxTyped = 512
	// browseMaxMessage bounds one JSON-RPC message from Playwright MCP (CWE-770).
	browseMaxMessage = 8 << 20
	// browseMaxErrorText bounds the error line of a failed step.
	browseMaxErrorText = 300
	// browseMaxTitle bounds the page title.
	browseMaxTitle = 300
	// mcpProtocolVersion is the MCP protocol version the runner asks for.
	mcpProtocolVersion = "2025-06-18"
)

// Error codes of web_browse besides those of a fetch.
const (
	// CodeBrowserUnavailable means Playwright MCP or the browser could not start or answer.
	CodeBrowserUnavailable = "browser_unavailable"
)

// mcpToolFor maps the runner's actions to the Playwright MCP tools it may call.
// SECURITY: this is the complete allow-list; no other tool name is ever sent (OWASP LLM06).
var mcpToolFor = map[string]string{
	"navigate": "browser_navigate",
	"click":    "browser_click",
	"hover":    "browser_hover",
	"type":     "browser_type",
	"press":    "browser_press_key",
	"select":   "browser_select_option",
	"wait":     "browser_wait_for",
	"back":     "browser_navigate_back",
	"snapshot": "browser_snapshot",
	"close":    "browser_close",
}

var (
	// browseRefRe is an element reference from a snapshot ("e12", "f1e3"). SECURITY: references
	// only, never selectors, so a step names an element the model saw (CWE-20).
	browseRefRe = regexp.MustCompile(`^[a-z]{1,2}[0-9]{1,6}([a-z][0-9]{1,6})?$`)
	// browseKeyRe is a key name with up to three modifiers ("Enter", "ArrowDown", "Control+a").
	browseKeyRe = regexp.MustCompile(`^[A-Za-z0-9]{1,16}(\+[A-Za-z0-9]{1,16}){0,3}$`)
	// browseIDRe is the shape of web_browse.request_id; it only labels the log line.
	browseIDRe = regexp.MustCompile(`^wb_[0-9a-f]{16,64}$`)
	// mcpVersionRe is the shape of a Playwright MCP version read from its package.json.
	mcpVersionRe = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,6}$`)
	// proxyRefusedRe is the egress proxy's answer to a refused plain-http request
	// (internal/egress proxy.go deny), as the browser shows it.
	proxyRefusedRe = regexp.MustCompile(`egress proxy refused this request: ([a-z_]{1,40})`)
)

// BrowseStep is one validated action.
type BrowseStep struct {
	Action  string   `json:"action"`
	Target  string   `json:"target,omitempty"`
	Text    string   `json:"text,omitempty"`
	Submit  bool     `json:"submit,omitempty"`
	Key     string   `json:"key,omitempty"`
	Values  []string `json:"values,omitempty"`
	Seconds int      `json:"seconds,omitempty"`
}

// StepResult says how one step ended.
type StepResult struct {
	Action string `json:"action"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"` // one cleaned line of the page's or the browser's error
}

// BrowseResult is the page after the steps.
type BrowseResult struct {
	URL        string       `json:"url"`                   // the page's address as the browser reports it
	Status     int          `json:"status,omitempty"`      // HTTP status when it was not 2xx
	Title      string       `json:"title,omitempty"`       // the page title
	Text       string       `json:"text"`                  // the accessibility snapshot (YAML-like text)
	Steps      []StepResult `json:"steps"`                 // the steps that ran, in order
	Truncated  bool         `json:"truncated"`             // the text was cut at the limit
	LeftSite   bool         `json:"left_site"`             // the browser landed on another host: no text
	RedirectTo string       `json:"redirect_to,omitempty"` // that host's address, when it is valid
}

// BrowseLimits bound one browser job.
type BrowseLimits struct {
	MaxTextBytes int           // bytes of snapshot text returned; default 200 KiB
	Timeout      time.Duration // the whole job, start of the browser included; default 60 s
}

// Browser runs browser jobs with Playwright MCP. Create it with NewBrowser.
type Browser struct {
	Limits     BrowseLimits
	MCPVersion string // Playwright MCP's version, from its package.json
	node       string // path of the Node.js binary
	script     string // path of Playwright MCP's cli.js
	chromium   string // path of the Chromium binary
	proxy      string // host:port of the egress proxy
	tmpRoot    string // where each job's temporary HOME is made ("" = os.TempDir())
	// command builds the child process; tests replace it with a fake MCP server.
	command func(ctx context.Context, home string) *exec.Cmd
}

// NewBrowser checks the paths and returns a Browser. proxy is host:port of the egress proxy.
//
// SECURITY: the three paths are absolute regular files fixed by the image (CWE-427: no lookup in
// PATH); the version of Playwright MCP is read from its own package.json, bounded (CWE-770).
func NewBrowser(node, script, chromium, proxy string, lim BrowseLimits) (*Browser, error) {
	for _, p := range []string{node, script, chromium} {
		if !strings.HasPrefix(p, "/") || len(p) > 200 {
			return nil, errors.New("browser paths must be absolute and at most 200 bytes")
		}
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			return nil, fmt.Errorf("browser file not found: %s", p)
		}
	}
	if !proxyHostPortRe.MatchString(proxy) {
		return nil, errors.New("the proxy must be host:port")
	}
	ver := ""
	if f, err := os.Open(strings.TrimSuffix(script, "cli.js") + "package.json"); err == nil {
		var pkg struct {
			Version string `json:"version"`
		}
		if json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&pkg) == nil && mcpVersionRe.MatchString(pkg.Version) {
			ver = pkg.Version
		}
		f.Close()
	}
	if lim.MaxTextBytes <= 0 {
		lim.MaxTextBytes = 200 << 10
	}
	if lim.Timeout <= 0 {
		lim.Timeout = 60 * time.Second
	}
	b := &Browser{Limits: lim, MCPVersion: ver, node: node, script: script, chromium: chromium, proxy: proxy}
	b.command = b.mcpCommand
	return b, nil
}

// proxyHostPortRe is the shape of the proxy address (the same rule as P2P_WEB_PROXY).
var proxyHostPortRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?:[0-9]{1,5}$`)

// mcpCommand is the fixed Playwright MCP command line of one job.
//
// SECURITY: every flag is fixed here; nothing in it comes from the command or the page.
func (b *Browser) mcpCommand(ctx context.Context, home string) *exec.Cmd {
	navMS := strconv.Itoa(int(b.Limits.Timeout/time.Millisecond) / 2)
	cmd := exec.CommandContext(ctx, b.node, b.script,
		"--headless",
		// SECURITY: an in-memory profile: no cookie or storage outlives the job.
		"--isolated",
		"--browser", "chromium", "--executable-path", b.chromium,
		// SECURITY: every request of the browser goes to the egress proxy (NIST SC-7).
		"--proxy-server", "http://"+b.proxy,
		// Text only: no screenshots in answers (smaller, and no image data from pages).
		"--image-responses", "omit",
		// SECURITY: a service worker could keep running and fetching after the page is closed.
		"--block-service-workers",
		// SECURITY: tools a page registers through the WebMCP API are not offered (OWASP LLM01).
		"--no-webmcp",
		// Action answers carry no snapshot (it would be written to a file); the runner asks once
		// at the end. No generated code in answers.
		"--snapshot-mode", "none", "--codegen", "none",
		"--output-dir", home+"/out", "--output-max-size", strconv.Itoa(16<<20),
		"--timeout-navigation", navMS, "--timeout-action", "5000",
		"--viewport-size", "1280x720",
		// SECURITY-WARNING: Chromium's own sandbox needs user namespaces, which the container's
		// seccomp profile and no-new-privileges refuse. The container is the sandbox instead:
		// non-root, no capabilities, read-only root, no workspace or secret, an internal network
		// (docs/features/web-browse.md section 3, accepted risk in docs/SECURITY-LOG.md).
		"--no-sandbox")
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + home, "TMPDIR=" + home,
		// Playwright looks for browsers here only when no executable path is given; set to a
		// folder that does not exist so it never downloads or picks another browser.
		"PLAYWRIGHT_BROWSERS_PATH=" + home + "/no-browsers"}
	cmd.Dir = home
	return cmd
}

// ParseSteps validates the steps of a web_browse command.
//
// v is the JSON value of "steps" (nil or a list). Returns the steps, or an Error with code
// "invalid_argument" and a fixed sentence that does not echo the input.
//
// SECURITY: allow-listed actions and fields; every field bounded (CWE-20, CWE-400).
func ParseSteps(v any) ([]BrowseStep, *Error) {
	bad := func(msg string) ([]BrowseStep, *Error) {
		return nil, &Error{Code: "invalid_argument", Message: msg}
	}
	if v == nil {
		return nil, nil
	}
	list, isList := v.([]any)
	if !isList || len(list) > BrowseMaxSteps {
		return bad(fmt.Sprintf("steps must be a list of at most %d actions", BrowseMaxSteps))
	}
	out := make([]BrowseStep, 0, len(list))
	for _, x := range list {
		m, isMap := x.(map[string]any)
		if !isMap {
			return bad("each step must be an object with an action")
		}
		action, _ := m["action"].(string)
		allowed := map[string]map[string]bool{
			"click":  {"target": true},
			"hover":  {"target": true},
			"type":   {"target": true, "text": true, "submit": true},
			"press":  {"key": true},
			"select": {"target": true, "values": true},
			"wait":   {"seconds": true, "text": true},
			"back":   {},
		}[action]
		if allowed == nil {
			return bad("step action must be click, hover, type, press, select, wait or back")
		}
		for k := range m {
			if k != "action" && !allowed[k] {
				return bad("a step has a field its action does not take")
			}
		}
		s := BrowseStep{Action: action}
		if allowed["target"] {
			t, _ := m["target"].(string)
			if !browseRefRe.MatchString(t) {
				return bad("target must be an element reference from the page snapshot, for example e12")
			}
			s.Target = t
		}
		switch action {
		case "type":
			t, isStr := m["text"].(string)
			if !isStr || t == "" || len(t) > browseMaxTyped || !utf8.ValidString(t) || hasControl(t) {
				return bad("text must be 1 to 512 bytes of text without control characters")
			}
			s.Text = t
			if sub, has := m["submit"]; has {
				bv, isBool := sub.(bool)
				if !isBool {
					return bad("submit must be true or false")
				}
				s.Submit = bv
			}
		case "press":
			k, _ := m["key"].(string)
			if !browseKeyRe.MatchString(k) {
				return bad("key must be a key name such as Enter, Tab, ArrowDown or Control+a")
			}
			s.Key = k
		case "select":
			vals, isList := m["values"].([]any)
			if !isList || len(vals) == 0 || len(vals) > 8 {
				return bad("values must be a list of 1 to 8 option values")
			}
			for _, val := range vals {
				str, isStr := val.(string)
				if !isStr || str == "" || len(str) > 200 || !utf8.ValidString(str) || hasControl(str) {
					return bad("each option value must be 1 to 200 bytes of text")
				}
				s.Values = append(s.Values, str)
			}
		case "wait":
			sec, hasSec := m["seconds"]
			txt, hasTxt := m["text"]
			if hasSec == hasTxt {
				return bad("wait takes seconds (1 to 10) or text, not both")
			}
			if hasSec {
				f, isNum := sec.(float64)
				if !isNum || f != float64(int(f)) || f < 1 || f > 10 {
					return bad("seconds must be a whole number from 1 to 10")
				}
				s.Seconds = int(f)
			} else {
				t, isStr := txt.(string)
				if !isStr || t == "" || len(t) > 200 || !utf8.ValidString(t) || hasControl(t) {
					return bad("wait text must be 1 to 200 bytes of text")
				}
				s.Text = t
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// hasControl reports whether s holds a control character (newlines included).
func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

// arguments returns the Playwright MCP arguments of step s.
func (s BrowseStep) arguments() map[string]any {
	switch s.Action {
	case "click", "hover":
		return map[string]any{"target": s.Target}
	case "type":
		return map[string]any{"target": s.Target, "text": s.Text, "submit": s.Submit}
	case "press":
		return map[string]any{"key": s.Key}
	case "select":
		return map[string]any{"target": s.Target, "values": s.Values}
	case "wait":
		if s.Seconds > 0 {
			return map[string]any{"time": s.Seconds}
		}
		return map[string]any{"text": s.Text}
	}
	return map[string]any{}
}

// Browse opens raw, runs steps and returns the page, or an Error.
//
// SECURITY: see the file header. The URL is checked with CheckURL (the same rules as a fetch);
// the child is killed when ctx ends or the job's deadline passes.
func (b *Browser) Browse(ctx context.Context, raw string, steps []BrowseStep) (*BrowseResult, *Error) {
	start, uerr := CheckURL(raw)
	if uerr != nil {
		return nil, uerr
	}
	if len(steps) > BrowseMaxSteps {
		return nil, &Error{Code: "invalid_argument", Message: "too many steps"}
	}
	ctx, cancel := context.WithTimeout(ctx, b.Limits.Timeout)
	defer cancel()
	unavailable := &Error{Code: CodeBrowserUnavailable, Message: "the browser could not be started or did not answer"}
	// SECURITY: a fresh folder for HOME, the profile and any download; removed at the end (0700).
	home, err := os.MkdirTemp(b.tmpRoot, "browse-")
	if err != nil {
		return nil, unavailable
	}
	defer os.RemoveAll(home)
	cmd := b.command(ctx, home)
	setProcessGroup(cmd)
	stdin, err1 := cmd.StdinPipe()
	stdout, err2 := cmd.StdoutPipe()
	if err1 != nil || err2 != nil {
		return nil, unavailable
	}
	cmd.Stderr = io.Discard // SECURITY: the child's log can hold page text; it is not kept (CWE-532)
	if err := cmd.Start(); err != nil {
		return nil, unavailable
	}
	defer func() {
		_ = stdin.Close()
		killProcessGroup(cmd)
		_ = cmd.Wait()
	}()
	c := &mcpClient{w: stdin, r: bufio.NewReaderSize(stdout, 64<<10)}
	if _, err := c.call("initialize", map[string]any{"protocolVersion": mcpProtocolVersion, "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "p2pweb", "version": Version}}); err != nil {
		return nil, timeoutOr(ctx, unavailable)
	}
	if err := c.notify("notifications/initialized"); err != nil {
		return nil, timeoutOr(ctx, unavailable)
	}
	// SECURITY: the tools the runner needs must be there; it never calls any other (fail closed).
	raw2, err := c.call("tools/list", map[string]any{})
	if err != nil {
		return nil, timeoutOr(ctx, unavailable)
	}
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(raw2, &listed)
	have := map[string]bool{}
	for _, t := range listed.Tools {
		have[t.Name] = true
	}
	for _, need := range []string{"navigate", "snapshot"} {
		if !have[mcpToolFor[need]] {
			return nil, unavailable
		}
	}
	for _, s := range steps {
		if !have[mcpToolFor[s.Action]] {
			return nil, unavailable
		}
	}

	res := &BrowseResult{Steps: []StepResult{}}
	// stay checks the page address an answer reports; false means the browser left the site.
	stay := func(a *toolAnswer) bool {
		if a.pageURL == "" {
			return true
		}
		u, err := url.Parse(a.pageURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return true // about:blank or an error page: judged by the answer's error
		}
		if sameSite(start, u) {
			res.URL = a.pageURL
			return true
		}
		res.LeftSite = true
		if v, verr := CheckURL(a.pageURL); verr == nil {
			res.RedirectTo = v.String()
		}
		return false
	}
	nav, err := c.tool(mcpToolFor["navigate"], map[string]any{"url": start.String()})
	if err != nil {
		return nil, timeoutOr(ctx, unavailable)
	}
	if nav.isError {
		return nil, navigationError(nav.errorText)
	}
	res.URL = start.String()
	if !stay(nav) {
		return res, nil
	}
	// A plain-http page the proxy refused arrives as its 403 page: look before any step runs on it.
	if nav.status >= 400 {
		if peek, err := c.tool(mcpToolFor["snapshot"], map[string]any{}); err == nil {
			if e := pageRefusal(peek); e != nil {
				return nil, e
			}
		}
	}
	for _, s := range steps {
		a, err := c.tool(mcpToolFor[s.Action], s.arguments())
		if err != nil {
			return nil, timeoutOr(ctx, unavailable)
		}
		sr := StepResult{Action: s.Action, OK: !a.isError}
		if a.isError {
			sr.Error = firstLine(a.errorText, browseMaxErrorText)
		}
		res.Steps = append(res.Steps, sr)
		if !stay(a) {
			return res, nil
		}
		if a.isError {
			break // later steps act on what this one should have done
		}
	}
	snap, err := c.tool(mcpToolFor["snapshot"], map[string]any{})
	if err != nil {
		return nil, timeoutOr(ctx, unavailable)
	}
	if !stay(snap) {
		return res, nil
	}
	if snap.isError {
		return nil, &Error{Code: CodeUnreachable, Message: "the page could not be read"}
	}
	if e := pageRefusal(snap); e != nil {
		return nil, e
	}
	res.Title = firstLine(snap.pageTitle, browseMaxTitle)
	res.Status = snap.status
	res.Text, res.Truncated = cleanText(snap.snapshot, b.Limits.MaxTextBytes)
	_, _ = c.tool(mcpToolFor["close"], map[string]any{}) // best effort; the process is killed anyway
	return res, nil
}

// timeoutOr returns a timeout error when ctx has ended, else e.
func timeoutOr(ctx context.Context, e *Error) *Error {
	if ctx.Err() != nil {
		return &Error{Code: CodeTimeout, Message: "the browser job did not finish in time"}
	}
	return e
}

// pageRefusal returns a refused error when the page is the egress proxy's own refusal of a
// plain-http request (an HTTP error status and the proxy's fixed sentence), else nil. Over https
// the proxy refuses the CONNECT instead, which navigationError maps.
func pageRefusal(a *toolAnswer) *Error {
	if a.status < 400 {
		return nil
	}
	if m := proxyRefusedRe.FindStringSubmatch(a.snapshot); m != nil {
		return &Error{Code: CodeRefused, Reason: m[1], Message: "the egress proxy refused this host"}
	}
	return nil
}

// navigationError maps a failed browser_navigate to a fixed code. The proxy answers a refused
// CONNECT with 403, which Chromium reports as ERR_TUNNEL_CONNECTION_FAILED.
func navigationError(text string) *Error {
	switch {
	case strings.Contains(text, "ERR_TUNNEL_CONNECTION_FAILED"), strings.Contains(text, "ERR_PROXY_CONNECTION_FAILED"),
		strings.Contains(text, "ERR_BLOCKED_BY_CLIENT"):
		return &Error{Code: CodeRefused, Message: "the egress proxy refused this host"}
	case strings.Contains(text, "ERR_TIMED_OUT"), strings.Contains(text, "Timeout"):
		return &Error{Code: CodeTimeout, Message: "the page did not answer in time"}
	}
	return &Error{Code: CodeUnreachable, Message: "the page could not be reached"}
}

// cleanText keeps printable text, newlines and tabs, made valid UTF-8, cut to max bytes on a
// character boundary. SECURITY: page text is data; control characters and invalid bytes could
// confuse a terminal, a log or a model's parser (CWE-116, CWE-150).
func cleanText(s string, max int) (string, bool) {
	s = strings.ToValidUTF8(s, "�")
	var sb strings.Builder
	for _, r := range s {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			sb.WriteRune(r)
		}
	}
	out := sb.String()
	if len(out) <= max {
		return out, false
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(out[cut]) {
		cut--
	}
	return out[:cut], true
}

// firstLine returns the first non-empty line of s, cleaned and cut to max bytes.
func firstLine(s string, max int) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out, _ := cleanText(line, max)
		return out
	}
	return ""
}

// toolAnswer is the useful part of one tools/call answer of Playwright MCP.
type toolAnswer struct {
	isError   bool
	errorText string // the "### Error" section
	pageURL   string // "- Page URL: ..." of the "### Page" section
	pageTitle string // "- Page Title: ..."
	status    int    // "- HTTP status: 404 Not Found"
	snapshot  string // the "### Snapshot" section without its code fence
}

// parseAnswer reads the sections Playwright MCP writes ("### Error", "### Page", "### Snapshot").
// Lines it does not know are ignored; nothing in the text decides more than these fields.
func parseAnswer(text string, isError bool) *toolAnswer {
	a := &toolAnswer{isError: isError}
	for _, sec := range strings.Split("\n"+text, "\n### ")[1:] {
		name, body, _ := strings.Cut(sec, "\n")
		switch strings.TrimSpace(name) {
		case "Error":
			a.isError = true
			a.errorText = body
		case "Page":
			for _, line := range strings.Split(body, "\n") {
				switch {
				case strings.HasPrefix(line, "- Page URL: "):
					a.pageURL = strings.TrimSpace(strings.TrimPrefix(line, "- Page URL: "))
				case strings.HasPrefix(line, "- Page Title: "):
					a.pageTitle = strings.TrimSpace(strings.TrimPrefix(line, "- Page Title: "))
				case strings.HasPrefix(line, "- HTTP status: "):
					f := strings.Fields(strings.TrimPrefix(line, "- HTTP status: "))
					if len(f) > 0 {
						if n, err := strconv.Atoi(f[0]); err == nil && n >= 100 && n <= 999 {
							a.status = n
						}
					}
				}
			}
		case "Snapshot":
			body = strings.TrimSpace(body)
			body = strings.TrimPrefix(body, "```yaml")
			body = strings.TrimSuffix(body, "```")
			a.snapshot = strings.Trim(body, "\n")
		}
	}
	return a
}

// mcpClient speaks JSON-RPC 2.0 over the child's stdin and stdout, one message per line.
type mcpClient struct {
	w    io.Writer
	r    *bufio.Reader
	next int
}

// send writes one message.
func (c *mcpClient) send(msg map[string]any) error {
	msg["jsonrpc"] = "2.0"
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = c.w.Write(append(data, '\n'))
	return err
}

func (c *mcpClient) notify(method string) error {
	return c.send(map[string]any{"method": method})
}

// readMessage reads one line of at most browseMaxMessage bytes.
// SECURITY: a child that writes a huge line is cut off, not buffered without end (CWE-770).
func (c *mcpClient) readMessage() ([]byte, error) {
	var buf []byte
	for {
		part, err := c.r.ReadSlice('\n')
		buf = append(buf, part...)
		if len(buf) > browseMaxMessage {
			return nil, errors.New("message too large")
		}
		if err == nil {
			return bytes.TrimSpace(buf), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return nil, err
		}
	}
}

// call sends a request and waits for its answer. Requests from the child are refused with
// "method not found"; notifications and answers to other ids are skipped.
func (c *mcpClient) call(method string, params any) (json.RawMessage, error) {
	c.next++
	id := c.next
	if err := c.send(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		line, err := c.readMessage()
		if err != nil {
			return nil, err
		}
		if len(line) == 0 {
			continue
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &m) != nil {
			continue // a stray line (for example a log line on stdout) is not a message
		}
		if m.Method != "" {
			if len(m.ID) > 0 && string(m.ID) != "null" {
				// SECURITY: the runner offers the child nothing (no roots, no sampling) (CWE-862).
				_ = c.send(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "method not found"}})
			}
			continue
		}
		if string(m.ID) != strconv.Itoa(id) {
			continue
		}
		if m.Error != nil {
			return nil, fmt.Errorf("mcp error %d", m.Error.Code)
		}
		return m.Result, nil
	}
}

// tool calls one Playwright MCP tool and returns its parsed answer.
func (c *mcpClient) tool(name string, args map[string]any) (*toolAnswer, error) {
	raw, err := c.call("tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return nil, errors.New("invalid tool answer")
	}
	var sb strings.Builder
	for _, p := range r.Content {
		if p.Type == "text" {
			sb.WriteString(p.Text)
			sb.WriteString("\n")
		}
	}
	return parseAnswer(sb.String(), r.IsError), nil
}
