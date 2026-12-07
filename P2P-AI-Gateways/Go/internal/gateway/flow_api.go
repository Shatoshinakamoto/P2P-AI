package gateway

// flow_api.go -- the project's flow file over HTTP (ADR-035 phase U5b, docs/files/flow-file.md).
//
// Routes (all under /v1/projects/{id}, after authentication in handleProjects):
//
//	GET  /flow             viewer  the effective flow of the main version, where each value came from
//	                               (?name=<flow> reads .p2p-ai/flows/<name>.{md,yaml,json}; ?preset= previews a preset)
//	POST /flow/validate    viewer  check a candidate file {text, path? | format?, convert_to?}; errors carry
//	                               a stable code, the key path and the line
//	GET  /flow/settings    viewer  the owner's flow settings and the gateway ceiling
//	PUT  /flow/settings    owner   change the owner's flow settings
//
// Trust boundaries: the flow file and the notes are project content written by members and,
// through promoted drafts, by models; they are untrusted. The gateway ceiling comes from the
// operator's environment (config.go, GATEWAY_FLOW_*). The owner's settings sit between the two.
//
// SECURITY:
//   - The flow is read from the project's MAIN version only, never from a draft or a copy, so a
//     model cannot widen its own run mid-way (design 6.4; CWE-15, CWE-269, NIST AC-6).
//   - Effective rights are the intersection of the gateway ceiling, the owner's settings and the
//     file (flow.Resolve is narrow-only); a stored settings value outside the ceiling has no
//     effect (CWE-20, NIST AC-3).
//   - Every read is size-capped before parsing (CWE-400, CWE-770); notes that look like they hold
//     a credential are refused and never echoed (CWE-798, CWE-532).
//   - Errors are fixed codes plus messages built by the flow package, which never quotes file
//     content (CWE-209).
//   - Notes are returned with "untrusted": true so clients and models treat them as data
//     (OWASP LLM01).
//
// Dependencies: internal/flow (this repository) and the standard library.

import (
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
)

// FlowSettings are a project owner's choices for its runs. Every field narrows the gateway's
// ceiling; nothing here can grant more than GATEWAY_FLOW_* allows.
type FlowSettings struct {
	// CopyKinds the owner allows (subset of GATEWAY_FLOW_COPY_KINDS); empty means all of the
	// gateway's kinds.
	CopyKinds []string `json:"copy_kinds,omitempty"`
	// SyncMethods the owner allows (subset of GATEWAY_FLOW_SYNC_METHODS); empty means "drafts".
	SyncMethods []string `json:"sync_methods,omitempty"`
	// Public marks the project as public trust: shared-volume is then refused.
	Public bool `json:"public,omitempty"`
	// AllowRegistries lets flows ask for network "registries" when the gateway allows it.
	AllowRegistries bool `json:"allow_registries,omitempty"`
	// AutoWrites / AutoExec allow "auto-in-copy" / "auto-in-sandbox" approvals.
	AutoWrites bool `json:"auto_writes,omitempty"`
	AutoExec   bool `json:"auto_exec,omitempty"`
	// DefaultPreset for runs without a flow file (empty = the gateway's default).
	DefaultPreset string `json:"default_preset,omitempty"`
	// PersistUniversal keeps the universal copy between runs by default.
	PersistUniversal bool `json:"persist_universal,omitempty"`
	// WindowsBackends the owner allows for Windows copies (subset of GATEWAY_FLOW_WINDOWS_BACKENDS,
	// in the gateway's order); empty means all of the gateway's.
	WindowsBackends []string `json:"windows_backends,omitempty"`
	// LinuxBackends the owner allows for Linux copies (subset of GATEWAY_FLOW_LINUX_BACKENDS, in
	// the gateway's order); empty means all of the gateway's.
	LinuxBackends []string `json:"linux_backends,omitempty"`
	UpdatedAt     int64    `json:"updated_at,omitempty"`
	UpdatedBy     string   `json:"updated_by,omitempty"`
}

func (s *FlowSettings) clone() *FlowSettings {
	c := *s
	c.CopyKinds = append([]string(nil), s.CopyKinds...)
	c.SyncMethods = append([]string(nil), s.SyncMethods...)
	c.WindowsBackends = append([]string(nil), s.WindowsBackends...)
	c.LinuxBackends = append([]string(nil), s.LinuxBackends...)
	return &c
}

const (
	flowDir            = ".p2p-ai/flows/"
	agentsFile         = "AGENTS.md"
	maxFlowRequestBody = 2*flow.MaxFileBytes + 16<<10 // JSON escaping can double the text
)

// reFlowName is the grammar of a named flow (.p2p-ai/flows/<name>.md).
var reFlowName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// validateFlowConfig checks the GATEWAY_FLOW_* ceiling at start-up.
//
// SECURITY: fail closed; an unknown copy kind, sync method, preset or image is a start-up error
// rather than a silently different policy (CWE-20, NIST CM-6, CM-7).
func validateFlowConfig(c *Config) error {
	c.flowDefaults()
	for _, k := range c.FlowCopyKinds {
		if !containsStr(flow.CopyKinds, k) {
			return errors.New("GATEWAY_FLOW_COPY_KINDS: unknown copy kind (use universal, linux, windows, macos)")
		}
	}
	for _, m := range c.FlowSyncMethods {
		if !containsStr(flow.SyncMethodNames(), m) {
			return errors.New("GATEWAY_FLOW_SYNC_METHODS: unknown method (use drafts, shared-volume, git)")
		}
	}
	if flow.Preset(c.FlowDefaultPreset) == nil {
		return errors.New("GATEWAY_FLOW_DEFAULT_PRESET: unknown preset")
	}
	if c.FlowMaxSteps < 1 || c.FlowMaxSteps > 1000 {
		return errors.New("GATEWAY_FLOW_MAX_STEPS must be 1 to 1000")
	}
	if c.FlowWallMinutes < 1 || c.FlowWallMinutes > 24*60 {
		return errors.New("GATEWAY_FLOW_WALL_MINUTES must be 1 to 1440")
	}
	for _, b := range c.FlowWindowsBackends {
		if !containsStr(flow.FlowWindowsBackends, b) {
			// SECURITY: codex-restricted lands here too: it is never a backend for model work.
			return errors.New("GATEWAY_FLOW_WINDOWS_BACKENDS: use vm, appcontainer, codex-elevated, windows-mxc (codex-restricted is not allowed)")
		}
	}
	for _, b := range c.FlowLinuxBackends {
		if !containsStr(flow.FlowLinuxBackends, b) {
			// SECURITY: allow-list (CWE-20); an unknown name never reaches placement.
			return errors.New("GATEWAY_FLOW_LINUX_BACKENDS: use container, linux-native, codex-linux")
		}
	}
	for kind, names := range c.FlowImages {
		if !containsStr(flow.CopyKinds, kind) {
			return errors.New("GATEWAY_FLOW_IMAGES: unknown copy kind (use kind=name)")
		}
		for _, n := range names {
			if !flow.ValidImageName(n) {
				return errors.New("GATEWAY_FLOW_IMAGES: invalid image name")
			}
		}
	}
	return nil
}

// flowDefaults fills unset flow ceilings with the safe defaults (a Config built in code, such as
// in tests or the admin wizard, gets the same values as an empty environment).
func (c *Config) flowDefaults() {
	if len(c.FlowCopyKinds) == 0 {
		c.FlowCopyKinds = []string{flow.CopyUniversal, flow.CopyLinux}
	}
	if len(c.FlowSyncMethods) == 0 {
		c.FlowSyncMethods = []string{"drafts"}
	}
	if c.FlowDefaultPreset == "" {
		c.FlowDefaultPreset = flow.DefaultPreset
	}
	if c.FlowMaxSteps == 0 {
		c.FlowMaxSteps = 200
	}
	if c.FlowWallMinutes == 0 {
		c.FlowWallMinutes = 120
	}
	if len(c.FlowWindowsBackends) == 0 {
		c.FlowWindowsBackends = []string{flow.BackendVM, flow.BackendAppContainer, flow.BackendCodexElevated, flow.BackendWindowsMXC}
	}
	if len(c.FlowLinuxBackends) == 0 {
		c.FlowLinuxBackends = []string{flow.BackendContainer, flow.BackendLinuxNative, flow.BackendCodexLinux}
	}
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// intersect keeps the values of want that are also in allowed, in allowed's order.
func intersect(allowed, want []string) []string {
	var out []string
	for _, a := range allowed {
		if containsStr(want, a) {
			out = append(out, a)
		}
	}
	return out
}

// flowPolicy is the ceiling for one project: the gateway's GATEWAY_FLOW_* values narrowed by the
// owner's settings.
//
// SECURITY: every list is an intersection and every boolean an AND with the gateway, so a stored
// or tampered settings record can only narrow (CWE-269, NIST AC-6).
func (g *Gateway) flowPolicy(p *Project) flow.Policy {
	s := p.Flow
	if s == nil {
		s = &FlowSettings{}
	}
	kinds := append([]string(nil), g.Cfg.FlowCopyKinds...)
	if len(s.CopyKinds) > 0 {
		kinds = intersect(kinds, s.CopyKinds)
	}
	owner := s.SyncMethods
	if len(owner) == 0 {
		owner = []string{"drafts"} // SECURITY: the safest method unless the owner opts in
	}
	methods := intersect(g.Cfg.FlowSyncMethods, owner)
	if len(methods) == 0 {
		// The gateway refuses all the owner's methods: an impossible "none" entry makes every
		// flow fail with policy_narrow_only rather than fall back to something wider.
		methods = []string{"none"}
	}
	preset := g.Cfg.FlowDefaultPreset
	if s.DefaultPreset != "" && flow.Preset(s.DefaultPreset) != nil {
		preset = s.DefaultPreset
	}
	win := append([]string(nil), g.Cfg.FlowWindowsBackends...)
	if len(s.WindowsBackends) > 0 {
		win = intersect(win, s.WindowsBackends)
	}
	// SECURITY: defence in depth; a tampered config or record can never pass codex-restricted.
	win = intersect(win, flow.FlowWindowsBackends)
	if len(win) == 0 {
		// Nothing left: an impossible entry so every Windows copy is refused rather than widened.
		win = []string{"none"}
	}
	lin := append([]string(nil), g.Cfg.FlowLinuxBackends...)
	if len(s.LinuxBackends) > 0 {
		lin = intersect(lin, s.LinuxBackends)
	}
	lin = intersect(lin, flow.FlowLinuxBackends) // SECURITY: defence in depth against a tampered record
	if len(lin) == 0 {
		// Nothing left: an impossible entry so every Linux copy is refused rather than widened.
		lin = []string{"none"}
	}
	images := map[string][]string{}
	for k, v := range g.Cfg.FlowImages {
		images[k] = append([]string(nil), v...)
	}
	return flow.Policy{
		CopyKinds:       kinds,
		SyncMethods:     methods,
		PublicProject:   s.Public || g.Cfg.NodeTrust == "public", // SECURITY: public nodes mean public trust
		AllowRegistries: g.Cfg.FlowAllowRegistries && s.AllowRegistries,
		AllowAutoWrites: s.AutoWrites,
		// SECURITY: running commands without asking needs the gateway's exec policy on too.
		AllowAutoExec:    s.AutoExec && g.Cfg.Exec != "" && g.Cfg.Exec != "off",
		MaxSteps:         g.Cfg.FlowMaxSteps,
		WallMinutes:      g.Cfg.FlowWallMinutes,
		DefaultPreset:    preset,
		PersistUniversal: s.PersistUniversal,
		Images:           images,
		WindowsBackends:  win,
		LinuxBackends:    lin,
	}
}

// windowsBackendsFor is the list of Windows sandbox backends a project's Windows copies may use,
// in preference order: the policy's list (gateway ceiling AND owner settings), or the flow file's
// windows.backends when it sets one, which must stay inside the policy.
//
// SECURITY: read from the main version only, like every flow value; a draft cannot widen it.
// Errors (an unreadable, ambiguous or invalid flow file, or a wider list) are returned so the
// caller fails closed (CWE-15, NIST AC-6).
func (g *Gateway) windowsBackendsFor(pr *Project) ([]string, error) {
	pol := g.flowPolicy(pr)
	pf, err := g.loadProjectFlow(pr, "")
	if err != nil {
		return nil, err
	}
	if pf.parsed == nil || pf.parsed.Flow.Windows == nil || len(pf.parsed.Flow.Windows.Backends) == 0 {
		return pol.WindowsBackends, nil
	}
	want := pf.parsed.Flow.Windows.Backends
	for _, b := range want {
		if !containsStr(pol.WindowsBackends, b) {
			return nil, &flow.Error{Code: "policy_narrow_only", Path: "windows.backends",
				Message: "the Windows backends allowed for this project are " + strings.Join(pol.WindowsBackends, ", ")}
		}
	}
	return append([]string(nil), want...), nil
}

// linuxBackendsFor is the list of Linux sandbox backends a project's Linux copy may use, in
// preference order: the policy's list, or the flow file's linux.backends when it sets one, which
// must stay inside the policy. Same rules as windowsBackendsFor.
//
// SECURITY: main version only; errors are returned so the caller fails closed (CWE-15, NIST AC-6).
func (g *Gateway) linuxBackendsFor(pr *Project) ([]string, error) {
	pol := g.flowPolicy(pr)
	pf, err := g.loadProjectFlow(pr, "")
	if err != nil {
		return nil, err
	}
	if pf.parsed == nil || pf.parsed.Flow.Linux == nil || len(pf.parsed.Flow.Linux.Backends) == 0 {
		return pol.LinuxBackends, nil
	}
	want := pf.parsed.Flow.Linux.Backends
	for _, b := range want {
		if !containsStr(pol.LinuxBackends, b) {
			return nil, &flow.Error{Code: "policy_narrow_only", Path: "linux.backends",
				Message: "the Linux backends allowed for this project are " + strings.Join(pol.LinuxBackends, ", ")}
		}
	}
	return append([]string(nil), want...), nil
}

// flowAPIErr turns a flow problem into a 422 error for routes that are not flow routes (the copy
// request). Flow messages are plain text that never quotes file content (flow package).
func flowAPIErr(err error) *apiErr {
	var fe *flow.Error
	if errors.As(err, &fe) {
		msg := "the project's flow file: " + fe.Message
		if fe.Path != "" {
			msg = "the project's flow file: " + fe.Path + ": " + fe.Message
		}
		return newErr(422, msg, fe.Code)
	}
	return newErr(500, "could not read the project's flow file", "internal")
}

// sendFlowErr writes a flow problem as 422 with its stable code, key path, line and files.
func sendFlowErr(w http.ResponseWriter, err error) *apiErr {
	fe, isFlow := flow.AsError(err)
	if !isFlow {
		log.Printf("flow: unexpected error: %v", err)
		return newErr(500, "flow could not be read", "internal")
	}
	body := Map{"message": fe.Message, "type": fe.Code, "code": fe.Code}
	if fe.Path != "" {
		body["path"] = fe.Path
	}
	if fe.Line > 0 {
		body["line"] = fe.Line
	}
	if len(fe.Files) > 0 {
		body["files"] = fe.Files
	}
	send(w, 422, Map{"error": body}, nil)
	return nil
}

// readProjectText reads one main-version file of a project, at most max bytes.
//
// SECURITY: the size is checked from the manifest and again while reading, so a wrong manifest
// size cannot make the gateway read an unbounded file (CWE-400).
func (g *Gateway) readProjectText(pr *Project, path string, max int) ([]byte, error) {
	e, has := pr.Files[path]
	if !has {
		return nil, os.ErrNotExist
	}
	if e.Size > int64(max) {
		return nil, &flow.Error{Code: "flow_too_large", Path: path, Message: "file is too large"}
	}
	p, _, err := g.AttachmentStore.ContentPath(pr.recordOwner(), e.FileID)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		return nil, &flow.Error{Code: "flow_too_large", Path: path, Message: "file is too large"}
	}
	return data, nil
}

// projectFlow is a loaded flow source.
type projectFlow struct {
	path   string // "" when the project has no flow file
	parsed *flow.Parsed
	notes  string // Markdown body or instructions file
	notesP string // where the notes came from
}

// loadProjectFlow finds and parses the project's flow (or the named flow) on the main version.
func (g *Gateway) loadProjectFlow(pr *Project, name string) (*projectFlow, error) {
	exists := func(p string) bool { _, has := pr.Files[p]; return has }
	var path string
	if name == "" {
		p, fe := flow.Source(exists)
		if fe != nil {
			return nil, fe
		}
		path = p
	} else {
		if !reFlowName.MatchString(name) {
			return nil, &flow.Error{Code: "flow_invalid", Path: "name", Message: "flow names are lower-case letters, digits, - and _"}
		}
		var found []string
		for _, ext := range []string{".md", ".yaml", ".json"} {
			if exists(flowDir + name + ext) {
				found = append(found, flowDir+name+ext)
			}
		}
		switch len(found) {
		case 0:
			return nil, &flow.Error{Code: "flow_not_found", Path: "name", Message: "no flow with that name in the project"}
		case 1:
			path = found[0]
		default:
			// SECURITY: fail closed, same rule as the project flow (design 6.1).
			return nil, &flow.Error{Code: "flow_ambiguous", Files: found, Message: "more than one file for that flow name; keep one"}
		}
	}
	out := &projectFlow{path: path}
	if path == "" {
		return out, nil
	}
	data, err := g.readProjectText(pr, path, flow.MaxFileBytes)
	if err != nil {
		return nil, flowReadErr(err)
	}
	format, fe := flow.FormatForPath(path, data)
	if fe != nil {
		return nil, fe
	}
	parsed, err := flow.Parse(format, data)
	if err != nil {
		return nil, err
	}
	out.parsed = parsed
	out.notes, out.notesP = parsed.Body, path
	if parsed.Flow.Instructions != "" {
		text, err := g.readProjectText(pr, parsed.Flow.Instructions, flow.MaxBodyBytes)
		if errors.Is(err, os.ErrNotExist) {
			return nil, &flow.Error{Code: "flow_invalid", Path: "instructions", Message: "the instructions file is not in the project"}
		}
		if err != nil {
			return nil, flowReadErr(err)
		}
		out.notes, out.notesP = string(text), parsed.Flow.Instructions
	}
	if err := flow.CheckBodySecrets(out.notes); err != nil {
		return nil, err
	}
	return out, nil
}

// isFlowPath reports whether path is one of the three project flow files or a named flow.
func isFlowPath(path string) bool {
	if path == flow.FileMarkdown || path == flow.FileYAML || path == flow.FileJSON {
		return true
	}
	name, isNamed := strings.CutPrefix(path, flowDir)
	if !isNamed {
		return false
	}
	for _, ext := range []string{".md", ".yaml", ".json"} {
		if base, has := strings.CutSuffix(name, ext); has {
			return reFlowName.MatchString(base)
		}
	}
	return false
}

func flowReadErr(err error) error {
	if _, isFlow := flow.AsError(err); isFlow {
		return err
	}
	log.Printf("flow: reading a project file failed: %v", err)
	return &flow.Error{Code: "flow_unreadable", Message: "the flow file could not be read; try again"}
}

// handleFlow routes /v1/projects/{id}/flow...
func (g *Gateway) handleFlow(w http.ResponseWriter, r *http.Request, k *APIKey, id, sub string) *apiErr {
	switch {
	case sub == "/flow" && r.Method == http.MethodGet:
		return g.getFlow(w, r, k, id)
	case sub == "/flow/validate" && r.Method == http.MethodPost:
		return g.validateFlow(w, r, k, id)
	case sub == "/flow/settings" && r.Method == http.MethodGet:
		pr, _, err := g.projects.Get(k.ID, id)
		if err != nil {
			return projectErr(err)
		}
		return ok(w, g.flowSettingsResponse(pr))
	case sub == "/flow/settings" && r.Method == http.MethodPut:
		return g.putFlowSettings(w, r, k, id)
	case sub == "/flow" || sub == "/flow/validate" || sub == "/flow/settings":
		return newErr(405, "method not allowed", "method_not_allowed")
	}
	return newErr(404, "not found", "not_found")
}

// getFlow returns the effective flow of the main version.
func (g *Gateway) getFlow(w http.ResponseWriter, r *http.Request, k *APIKey, id string) *apiErr {
	pr, _, err := g.projects.Get(k.ID, id)
	if err != nil {
		return projectErr(err)
	}
	q := r.URL.Query()
	preset := q.Get("preset")
	if preset != "" && flow.Preset(preset) == nil {
		return sendFlowErr(w, &flow.Error{Code: "flow_invalid", Path: "preset", Message: "unknown preset"})
	}
	pf, err := g.loadProjectFlow(pr, q.Get("name"))
	if err != nil {
		return sendFlowErr(w, err)
	}
	var file *flow.Flow
	if pf.parsed != nil {
		file = pf.parsed.Flow
	}
	eff, err := flow.Resolve(g.flowPolicy(pr), file, preset)
	if err != nil {
		return sendFlowErr(w, err)
	}
	resp := Map{"object": "project.flow", "project_id": pr.ID, "version": pr.Version, "source": pf.path,
		"flow": eff.Flow, "sources": eff.Sources, "kinds": eff.Flow.Kinds()}
	if pf.parsed != nil {
		resp["format"] = pf.parsed.Format
	}
	if pf.notes != "" {
		// SECURITY: notes are project text for the model, never instructions to the gateway (OWASP LLM01).
		resp["instructions"] = Map{"path": pf.notesP, "text": pf.notes, "untrusted": true}
	}
	if _, has := pr.Files[agentsFile]; has {
		text, err := g.readProjectText(pr, agentsFile, flow.MaxBodyBytes)
		switch {
		case err != nil:
			resp["agents_md"] = Map{"path": agentsFile, "skipped": "too large or unreadable"}
		case flow.CheckBodySecrets(string(text)) != nil:
			resp["agents_md"] = Map{"path": agentsFile, "skipped": "looks like it holds a credential"}
		default:
			resp["agents_md"] = Map{"path": agentsFile, "text": string(text), "untrusted": true}
		}
	}
	return ok(w, resp)
}

// validateFlow checks a candidate flow file without saving it and can convert it to another form.
//
// Body: {"text": "<file>", "path": "P2P-AI.md" | ".p2p-ai/flow.yaml" | ... (or "format": "md-yaml" |
// "md-toml" | "yaml" | "json"), "convert_to": <format>?}.
func (g *Gateway) validateFlow(w http.ResponseWriter, r *http.Request, k *APIKey, id string) *apiErr {
	pr, _, err := g.projects.Get(k.ID, id)
	if err != nil {
		return projectErr(err)
	}
	b, e := g.readBodyLimit(w, r, maxFlowRequestBody)
	if e != nil {
		return e
	}
	text, isStr := b["text"].(string)
	if !isStr {
		return newErr(400, "text must be the flow file as a string", "invalid_request")
	}
	path, _ := b["path"].(string)
	fmtName, _ := b["format"].(string)
	var format flow.Format
	switch {
	case fmtName != "":
		format = flow.Format(fmtName)
	case path != "":
		if !isFlowPath(path) {
			return sendFlowErr(w, &flow.Error{Code: "flow_invalid", Path: "path", Message: "not a flow file path"})
		}
		var fe *flow.Error
		if format, fe = flow.FormatForPath(path, []byte(text)); fe != nil {
			return sendFlowErr(w, fe)
		}
	default:
		format = flow.FormatMarkdownYAML
	}
	parsed, err := flow.Parse(format, []byte(text))
	if err != nil {
		return sendFlowErr(w, err)
	}
	if err := flow.CheckBodySecrets(parsed.Body); err != nil {
		return sendFlowErr(w, err)
	}
	eff, err := flow.Resolve(g.flowPolicy(pr), parsed.Flow, "")
	if err != nil {
		return sendFlowErr(w, err)
	}
	resp := Map{"object": "project.flow.validation", "valid": true, "format": parsed.Format,
		"flow": eff.Flow, "sources": eff.Sources, "kinds": eff.Flow.Kinds()}
	if to, _ := b["convert_to"].(string); to != "" {
		conv, err := flow.Convert(parsed.Flow, parsed.Body, flow.Format(to))
		if err != nil {
			return sendFlowErr(w, err)
		}
		resp["converted"] = conv
	}
	return ok(w, resp)
}

func (g *Gateway) flowSettingsResponse(pr *Project) Map {
	s := pr.Flow
	if s == nil {
		s = &FlowSettings{}
	}
	pol := g.flowPolicy(pr)
	return Map{"object": "project.flow_settings", "project_id": pr.ID, "settings": s,
		"gateway": Map{"copy_kinds": g.Cfg.FlowCopyKinds, "sync_methods": g.Cfg.FlowSyncMethods,
			"default_preset": g.Cfg.FlowDefaultPreset, "allow_registries": g.Cfg.FlowAllowRegistries,
			"max_steps": g.Cfg.FlowMaxSteps, "wall_minutes": g.Cfg.FlowWallMinutes, "images": g.Cfg.FlowImages,
			"windows_backends": g.Cfg.FlowWindowsBackends, "linux_backends": g.Cfg.FlowLinuxBackends, "exec": g.Cfg.Exec != "" && g.Cfg.Exec != "off"},
		"effective": Map{"copy_kinds": pol.CopyKinds, "sync_methods": pol.SyncMethods, "public": pol.PublicProject,
			"allow_registries": pol.AllowRegistries, "auto_writes": pol.AllowAutoWrites, "auto_exec": pol.AllowAutoExec,
			"default_preset": pol.DefaultPreset, "persist_universal": pol.PersistUniversal,
			"windows_backends": pol.WindowsBackends, "linux_backends": pol.LinuxBackends},
		"presets": flow.PresetNames()}
}

// putFlowSettings replaces the owner's flow settings. Owner only.
//
// SECURITY: values are allow-listed against the gateway's own lists, so the stored record never
// names something the gateway does not offer (CWE-20); every change is logged (NIST AU-2, AU-12).
func (g *Gateway) putFlowSettings(w http.ResponseWriter, r *http.Request, k *APIKey, id string) *apiErr {
	b, e := g.readBody(w, r)
	if e != nil {
		return e
	}
	allowedKeys := map[string]bool{"copy_kinds": true, "sync_methods": true, "public": true, "allow_registries": true,
		"auto_writes": true, "auto_exec": true, "default_preset": true, "persist_universal": true, "windows_backends": true, "linux_backends": true}
	for key := range b {
		if !allowedKeys[key] {
			return newErr(400, "unknown setting", "invalid_request")
		}
	}
	s := &FlowSettings{}
	list := func(key string, allowed []string, dst *[]string) *apiErr {
		v, has := b[key]
		if !has || v == nil {
			return nil
		}
		arr, isArr := v.([]any)
		if !isArr || len(arr) > 8 {
			return newErr(400, key+" must be a short list", "invalid_request")
		}
		for _, x := range arr {
			str, isStr := x.(string)
			if !isStr || !containsStr(allowed, str) {
				return newErr(400, key+" holds a value this gateway does not offer", "invalid_request")
			}
			if !containsStr(*dst, str) {
				*dst = append(*dst, str)
			}
		}
		return nil
	}
	if e := list("copy_kinds", g.Cfg.FlowCopyKinds, &s.CopyKinds); e != nil {
		return e
	}
	if e := list("sync_methods", g.Cfg.FlowSyncMethods, &s.SyncMethods); e != nil {
		return e
	}
	// SECURITY: only backends the gateway offers, which never include codex-restricted (CWE-20).
	if e := list("windows_backends", g.Cfg.FlowWindowsBackends, &s.WindowsBackends); e != nil {
		return e
	}
	// SECURITY: only Linux backends the gateway offers (CWE-20).
	if e := list("linux_backends", g.Cfg.FlowLinuxBackends, &s.LinuxBackends); e != nil {
		return e
	}
	flag := func(key string, dst *bool) *apiErr {
		v, has := b[key]
		if !has || v == nil {
			return nil
		}
		bv, isBool := v.(bool)
		if !isBool {
			return newErr(400, key+" must be true or false", "invalid_request")
		}
		*dst = bv
		return nil
	}
	for key, dst := range map[string]*bool{"public": &s.Public, "allow_registries": &s.AllowRegistries,
		"auto_writes": &s.AutoWrites, "auto_exec": &s.AutoExec, "persist_universal": &s.PersistUniversal} {
		if e := flag(key, dst); e != nil {
			return e
		}
	}
	if v, has := b["default_preset"]; has && v != nil {
		str, isStr := v.(string)
		if !isStr || (str != "" && flow.Preset(str) == nil) {
			return newErr(400, "default_preset must be one of the presets", "invalid_request")
		}
		s.DefaultPreset = str
	}
	if s.AllowRegistries && !g.Cfg.FlowAllowRegistries {
		return newErr(400, "this gateway does not allow package registries", "invalid_request")
	}
	if s.AutoExec && (g.Cfg.Exec == "" || g.Cfg.Exec == "off") {
		return newErr(400, "this gateway does not run commands (GATEWAY_EXEC is off)", "invalid_request")
	}
	s.UpdatedAt, s.UpdatedBy = time.Now().Unix(), k.ID
	updated, err := g.projects.Update(k.ID, id, roleOwner, func(p *Project) error {
		p.Flow = s
		return nil
	})
	if err != nil {
		return projectErr(err)
	}
	log.Printf("projects: key %s changed the flow settings of project %s (auto_writes=%t auto_exec=%t registries=%t public=%t)",
		k.ID, id, s.AutoWrites, s.AutoExec, s.AllowRegistries, s.Public)
	return ok(w, g.flowSettingsResponse(updated))
}
