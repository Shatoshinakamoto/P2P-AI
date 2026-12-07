package flow

// schema.go -- the one schema behind all four flow file forms (design section 6.3), and the
// allow-list check that turns a decoded tree into a *Flow.
//
// SECURITY: every key is on an allow-list and every value is checked for type, length, range and
// format; unknown keys are errors with the key path (CWE-20). Names that later reach programs
// (images, models, toolkits) use narrow character sets; stage commands are argument lists and are
// never joined into a shell string (CWE-78, CWE-88). Values that look like credentials are refused
// so a flow file never becomes a place to keep secrets (CWE-798, CWE-312).

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// Copy kinds a project can hold (design 5.1).
const (
	CopyUniversal = "universal"
	CopyLinux     = "linux"
	CopyWindows   = "windows"
	CopyMacOS     = "macos"
)

// CopyKinds lists every copy kind in a fixed order.
var CopyKinds = []string{CopyUniversal, CopyLinux, CopyWindows, CopyMacOS}

// OSKinds are the copy kinds that are real target operating systems.
var OSKinds = []string{CopyLinux, CopyWindows, CopyMacOS}

// Flow is the checked content of a flow file. Pointer and empty fields mean "not set": the preset
// or the owner's defaults apply (policy.go).
type Flow struct {
	Version          int               `json:"p2p_flow" yaml:"p2p_flow" toml:"p2p_flow"`
	Preset           string            `json:"preset,omitempty" yaml:"preset,omitempty" toml:"preset,omitempty"`
	Targets          *Targets          `json:"targets,omitempty" yaml:"targets,omitempty" toml:"targets,omitempty"`
	Images           map[string]string `json:"images,omitempty" yaml:"images,omitempty" toml:"images,omitempty"`
	Sync             *Sync             `json:"sync,omitempty" yaml:"sync,omitempty" toml:"sync,omitempty"`
	Stages           []Stage           `json:"stages,omitempty" yaml:"stages,omitempty" toml:"stages,omitempty"`
	Models           map[string]string `json:"models,omitempty" yaml:"models,omitempty" toml:"models,omitempty"`
	Approvals        *Approvals        `json:"approvals,omitempty" yaml:"approvals,omitempty" toml:"approvals,omitempty"`
	Limits           *Limits           `json:"limits,omitempty" yaml:"limits,omitempty" toml:"limits,omitempty"`
	PersistUniversal *bool             `json:"persist_universal,omitempty" yaml:"persist_universal,omitempty" toml:"persist_universal,omitempty"`
	Network          string            `json:"network,omitempty" yaml:"network,omitempty" toml:"network,omitempty"`
	// Instructions names a text file with notes for the model (forms C and D only).
	Instructions string `json:"instructions,omitempty" yaml:"instructions,omitempty" toml:"instructions,omitempty"`
	// Windows narrows which Windows sandbox backends the project's Windows copies may use.
	Windows *Windows `json:"windows,omitempty" yaml:"windows,omitempty" toml:"windows,omitempty"`
	// Linux picks the Linux sandbox backends a project's Linux copy may use (ADR-057): the
	// container runner, the built-in native sandbox, or both, in preference order. Narrow only.
	Linux *Linux `json:"linux,omitempty" yaml:"linux,omitempty" toml:"linux,omitempty"`
	// Licence records the project's licence tolerance and its ceiling on how the person's
	// accepted set is used (ADR-046 decision 1, ADR-047 decision 4, brainstorm page 12 §3.2).
	// The key set is fixed; an unknown key is a flow_invalid at validate time, never a runtime
	// surprise. Values narrow only: the policy's licence ceiling is the strictest of gateway
	// admin policy and the project owner's settings (policy.go).
	Licence *LicenceSettings `json:"licence,omitempty" yaml:"licence,omitempty" toml:"licence,omitempty"`
}

// LicenceSettings is the "licence" block of a flow file (ADR-047 decision 4, page 12 §3.2).
//
// Required and DenyUse are the project's tolerance, in registry flag terms. Accepted is the
// set of ids and SPDX expressions this project will name (it is narrowed by the owner's and
// the gateway's ceilings, never widened by a flow). Unknown and OnUnresolved are the policy
// for a model whose licence cannot be identified or whose descriptor is missing.
type LicenceSettings struct {
	// Required lists the registry flags the project's model must carry. Empty means the project
	// imposes no flag requirement.
	Required []string `json:"required,omitempty" yaml:"required,omitempty" toml:"required,omitempty"`
	// Accepted lists the licence ids and SPDX expressions the project will use. Each is parsed
	// against the 17-id registry when the file is checked; an id that is not in the registry is
	// an error here, not at run time.
	Accepted []string `json:"accepted,omitempty" yaml:"accepted,omitempty" toml:"accepted,omitempty"`
	// Unknown is what to do when a model's licence cannot be identified: "ask" (refuse and
	// surface the decision), "stop" (never route such a model) or "allow-this-request" (a
	// recorded, per-run exception).
	Unknown string `json:"unknown,omitempty" yaml:"unknown,omitempty" toml:"unknown,omitempty"`
	// DenyUse lists uses the accepted set must permit: "train", "redistribute", "copy-outputs".
	DenyUse []string `json:"deny_use,omitempty" yaml:"deny_use,omitempty" toml:"deny_use,omitempty"`
	// OnUnresolved is the same choice for a model whose descriptor is missing altogether.
	OnUnresolved string `json:"on_unresolved,omitempty" yaml:"on_unresolved,omitempty" toml:"on_unresolved,omitempty"`
}

// LicenceUnknownPolicy is the "unknown" / "on_unresolved" choice: never route an unidentified
// licence by default.
const (
	LicenceAsk              = "ask"
	LicenceStop             = "stop"
	LicenceAllowThisRequest = "allow-this-request"
)

// Linux holds the Linux copy settings (ADR-057 follow-up: linux.backends).
type Linux struct {
	// Backends is an allow-list of Linux sandbox backends (FlowLinuxBackends), in order of preference.
	Backends []string `json:"backends,omitempty" yaml:"backends,omitempty" toml:"backends,omitempty"`
}

// Windows holds the Windows copy settings (ADR-035 with the Codex Windows sandbox helper).
type Windows struct {
	// Backends is an allow-list of sandbox backends, in order of preference.
	Backends []string `json:"backends,omitempty" yaml:"backends,omitempty" toml:"backends,omitempty"`
}

// Windows sandbox backends a node can report (sandbox.backend in its capabilities record):
//   - vm: the Windows VM behind the node (isolation container);
//   - appcontainer: the AppContainer toolkit on the desktop (isolation host-os);
//   - codex-elevated: the Codex sandbox with its own sandbox user and firewall rules (host-os);
//   - codex-restricted: the Codex restricted-token mode, which does not limit reads or network;
//   - windows-mxc: the built-in native sandbox on Microsoft's MXC ProcessContainer (host-os, ADR-057).
const (
	BackendVM              = "vm"
	BackendAppContainer    = "appcontainer"
	BackendCodexElevated   = "codex-elevated"
	BackendCodexRestricted = "codex-restricted"
	BackendWindowsMXC      = "windows-mxc"
)

// BackendLinuxNative is the built-in native sandbox on Linux (p2p-nativebox: Landlock, seccomp,
// namespaces; isolation host-os, ADR-057).
const BackendLinuxNative = "linux-native"

// BackendCodexLinux is OpenAI Codex's Linux sandbox through p2p-codexbox-linux (system bubblewrap,
// seccomp, no_new_privs; isolation host-os, ADR-039 M11).
const BackendCodexLinux = "codex-linux"

// BackendContainer names a Linux runner that reports no backend: the container runner (isolation
// container) or an older host runner that GATEWAY_ACCEPT_HOST_RUNNERS already let in. Runners never
// report it themselves; the gateway gives it to them for the linux.backends allow-list (ADR-057).
const BackendContainer = "container"

// LinuxBackends lists every backend name a Linux runner may report. A Linux runner that reports
// none is the container runner (isolation container) or an older host runner.
var LinuxBackends = []string{BackendLinuxNative, BackendCodexLinux}

// FlowLinuxBackends are the Linux backends a flow, an owner or a gateway ceiling may name
// (linux.backends, GATEWAY_FLOW_LINUX_BACKENDS, owner linux_backends).
var FlowLinuxBackends = []string{BackendContainer, BackendLinuxNative, BackendCodexLinux}

// WindowsBackends lists every backend name a node may report, in a fixed order.
var WindowsBackends = []string{BackendVM, BackendAppContainer, BackendCodexElevated, BackendCodexRestricted, BackendWindowsMXC}

// FlowWindowsBackends are the backends a flow, an owner or a gateway ceiling may name.
// SECURITY: codex-restricted is left out on purpose: it limits neither reads nor network, so it
// is only for commands a person starts on their own computer, never for flow stages or other
// model-initiated work (CWE-269, NIST AC-6).
var FlowWindowsBackends = []string{BackendVM, BackendAppContainer, BackendCodexElevated, BackendWindowsMXC}

// Targets are the OS copies a run uses.
type Targets struct {
	Required []string `json:"required,omitempty" yaml:"required,omitempty" toml:"required,omitempty"`
	Optional []string `json:"optional,omitempty" yaml:"optional,omitempty" toml:"optional,omitempty"`
}

// Sync holds the sync rules (design 5.3, 5.5).
type Sync struct {
	Method      string   `json:"method,omitempty" yaml:"method,omitempty" toml:"method,omitempty"`
	When        string   `json:"when,omitempty" yaml:"when,omitempty" toml:"when,omitempty"`
	Conflicts   string   `json:"conflicts,omitempty" yaml:"conflicts,omitempty" toml:"conflicts,omitempty"`
	LineEndings string   `json:"line_endings,omitempty" yaml:"line_endings,omitempty" toml:"line_endings,omitempty"`
	Include     []string `json:"include,omitempty" yaml:"include,omitempty" toml:"include,omitempty"`
	Exclude     []string `json:"exclude,omitempty" yaml:"exclude,omitempty" toml:"exclude,omitempty"`
}

// Stage is one step of a flow.
type Stage struct {
	ID        string              `json:"id" yaml:"id" toml:"id"`
	On        []string            `json:"on" yaml:"on" toml:"on"`
	Tools     []string            `json:"tools,omitempty" yaml:"tools,omitempty" toml:"tools,omitempty"`
	Run       map[string][]string `json:"run,omitempty" yaml:"run,omitempty" toml:"run,omitempty"`
	Parallel  *bool               `json:"parallel,omitempty" yaml:"parallel,omitempty" toml:"parallel,omitempty"`
	Edit      *bool               `json:"edit,omitempty" yaml:"edit,omitempty" toml:"edit,omitempty"`
	MaxRounds int                 `json:"max_rounds,omitempty" yaml:"max_rounds,omitempty" toml:"max_rounds,omitempty"`
	SyncBack  *bool               `json:"sync_back,omitempty" yaml:"sync_back,omitempty" toml:"sync_back,omitempty"`
	Rerun     []string            `json:"rerun,omitempty" yaml:"rerun,omitempty" toml:"rerun,omitempty"`
}

// Approvals for model actions. Values only narrow the owner's settings (policy.go).
type Approvals struct {
	Writes string `json:"writes,omitempty" yaml:"writes,omitempty" toml:"writes,omitempty"`
	Exec   string `json:"exec,omitempty" yaml:"exec,omitempty" toml:"exec,omitempty"`
}

// Limits of a run; each may only lower the gateway's limit.
type Limits struct {
	MaxSteps    int `json:"max_steps,omitempty" yaml:"max_steps,omitempty" toml:"max_steps,omitempty"`
	WallMinutes int `json:"wall_minutes,omitempty" yaml:"wall_minutes,omitempty" toml:"wall_minutes,omitempty"`
}

// Allowed values (design 6.3).
var (
	syncMethods  = []string{"drafts", "shared-volume", "git"}
	syncWhen     = []string{"after-stage", "after-write", "manual"}
	syncConflict = []string{"stop", "prefer-universal", "prefer-os", "ask-model"}
	lineEndings  = []string{"keep", "native"}
	writeModes   = []string{"ask", "auto-in-copy"}
	execModes    = []string{"ask", "auto-in-sandbox"}
	networkModes = []string{"none", "registries"}
	stageOnExtra = []string{"failing", "all"}
)

var (
	// SECURITY: narrow grammars for names that reach other components (CWE-20, CWE-88).
	reImage   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	reModel   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
	reToolkit = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	reStageID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	rePreset  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	reTxtPath = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9._/-]{0,199}\.(md|txt)$`) // dot folders like .p2p-ai/ allowed; "." and ".." segments refused in safeTextPath
	// SECURITY: credential shapes (a subset of gitleaks' rules). Go's regexp is RE2, linear time.
	reSecret = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|\bAKIA[0-9A-Z]{16}\b|\bgh[pousr]_[A-Za-z0-9]{30,}|\bgithub_pat_[A-Za-z0-9_]{40,}|\bxox[abprs]-[A-Za-z0-9-]{10,}|\bsk-[A-Za-z0-9_-]{20,}|\bp2p_sk_[A-Za-z0-9_-]{8,}|\bAIza[0-9A-Za-z_-]{35}\b|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.)`)
)

var topKeys = map[string]bool{
	"p2p_flow": true, "preset": true, "targets": true, "images": true, "sync": true, "stages": true,
	"models": true, "approvals": true, "limits": true, "persist_universal": true, "network": true,
	"instructions": true, "windows": true, "linux": true, "licence": true,
}

// fromTree checks a decoded tree against the schema and builds the Flow.
func fromTree(tree any) (*Flow, error) {
	root, ok := tree.(map[string]any)
	if !ok {
		return nil, invalid("", 0, "the settings must be a mapping of keys to values")
	}
	if err := refuseSecrets(root, ""); err != nil {
		return nil, err
	}
	if err := onlyKeys(root, "", topKeys); err != nil {
		return nil, err
	}
	f := &Flow{}
	// Version first: a newer file is refused before anything else is read (fail closed).
	vRaw, ok := root["p2p_flow"]
	if !ok {
		return nil, invalid("p2p_flow", 0, "required (use 1)")
	}
	v, ok := vRaw.(int64)
	if !ok {
		return nil, invalid("p2p_flow", 0, "must be a whole number")
	}
	if v != SupportedVersion {
		return nil, &Error{Code: "flow_version_unsupported", Path: "p2p_flow",
			Message: fmt.Sprintf("this gateway reads version %d", SupportedVersion)}
	}
	f.Version = int(v)
	var err error
	if f.Preset, err = optString(root, "preset", "", func(s string) bool { return rePreset.MatchString(s) }); err != nil {
		return nil, err
	}
	if f.Preset != "" && Preset(f.Preset) == nil {
		return nil, invalid("preset", 0, "unknown preset (use one of %s)", strings.Join(PresetNames(), ", "))
	}
	if t, ok := root["targets"]; ok {
		if f.Targets, err = parseTargets(t); err != nil {
			return nil, err
		}
	}
	if m, ok := root["images"]; ok {
		if f.Images, err = stringMap(m, "images", CopyKinds, func(s string) bool { return reImage.MatchString(s) }); err != nil {
			return nil, err
		}
	}
	if s, ok := root["sync"]; ok {
		if f.Sync, err = parseSync(s); err != nil {
			return nil, err
		}
	}
	if s, ok := root["stages"]; ok {
		if f.Stages, err = parseStages(s); err != nil {
			return nil, err
		}
	}
	if m, ok := root["models"]; ok {
		keys := []string{"default"}
		for _, st := range f.Stages {
			keys = append(keys, st.ID)
		}
		if f.Preset != "" {
			for _, st := range Preset(f.Preset).Stages {
				keys = append(keys, st.ID)
			}
		}
		if f.Models, err = stringMap(m, "models", nil, func(s string) bool { return s == "same" || reModel.MatchString(s) }); err != nil {
			return nil, err
		}
		for k := range f.Models {
			if !contains(keys, k) {
				return nil, invalid("models."+k, 0, "keys are \"default\" or a stage id of this flow or its preset")
			}
		}
	}
	if a, ok := root["approvals"]; ok {
		am, ok := a.(map[string]any)
		if !ok {
			return nil, invalid("approvals", 0, "must be a mapping")
		}
		if err := onlyKeys(am, "approvals", map[string]bool{"writes": true, "exec": true}); err != nil {
			return nil, err
		}
		f.Approvals = &Approvals{}
		if f.Approvals.Writes, err = optString(am, "writes", "approvals", oneOf(writeModes)); err != nil {
			return nil, err
		}
		if f.Approvals.Exec, err = optString(am, "exec", "approvals", oneOf(execModes)); err != nil {
			return nil, err
		}
	}
	if l, ok := root["limits"]; ok {
		lm, ok := l.(map[string]any)
		if !ok {
			return nil, invalid("limits", 0, "must be a mapping")
		}
		if err := onlyKeys(lm, "limits", map[string]bool{"max_steps": true, "wall_minutes": true}); err != nil {
			return nil, err
		}
		f.Limits = &Limits{}
		if f.Limits.MaxSteps, err = optInt(lm, "max_steps", "limits", 1, 1000); err != nil {
			return nil, err
		}
		if f.Limits.WallMinutes, err = optInt(lm, "wall_minutes", "limits", 1, 24*60); err != nil {
			return nil, err
		}
	}
	if p, ok := root["persist_universal"]; ok {
		b, ok := p.(bool)
		if !ok {
			return nil, invalid("persist_universal", 0, "must be true or false")
		}
		f.PersistUniversal = &b
	}
	if f.Network, err = optString(root, "network", "", oneOf(networkModes)); err != nil {
		return nil, err
	}
	if f.Instructions, err = optString(root, "instructions", "", safeTextPath); err != nil {
		return nil, err
	}
	if w, ok := root["windows"]; ok {
		if f.Windows, err = parseWindows(w); err != nil {
			return nil, err
		}
	}
	if l, ok := root["linux"]; ok {
		if f.Linux, err = parseLinux(l); err != nil {
			return nil, err
		}
	}
	// licence is the last optional block: it narrows the person's accepted set and the project's
	// tolerance, nothing else about the flow. A mapping shape here is a validate-time error
	// (withLine maps it to the file line), never a surprise at run time.
	if l, ok := root["licence"]; ok {
		if f.Licence, err = parseLicence(l); err != nil {
			return nil, err
		}
	}
	if err := crossCheck(f); err != nil {
		return nil, err
	}
	return f, nil
}

// parseLicence checks the "licence" mapping. The key set is fixed: only "required",
// "accepted", "unknown", "deny_use" and "on_unresolved" are allowed, and every value is
// enumerated or bounded. A licence id that is not in the 17-id registry is an error here,
// at validate time, not at run time (ADR-047 decision 4).
//
// SECURITY: the accepted set is checked against the registry so a typo is not silently
// dropped into a permissively-accepted list (CWE-20, CWE-116). "accepted" names ids or
// SPDX strings; it never lists a use. The uses are separate ("deny_use") and are the
// only place a use is named, so the parser cannot confuse a licence id with a use.
// `unknown` and `on_unresolved` default to "ask", which is the strictest and the only
// value that ever lets an unidentified licence through, and only for this request.
// "deny_use" entries are uses the set must permit; a use that is not one of the three
// is refused rather than ignored (an ignored restriction would widen the set).
//
// What is checked here is only shape and vocabulary: whether the accepted set permits a
// particular model is a runtime decision made by internal/licence.Evaluate.
// parseLicence is the shared validator for a licence block (flow file "licence" key and
// the routing profile's lane, ADR-047 decision 4, page 12 §3.2). It decodes a fixed-key
// mapping into a *LicenceSettings, every entry allow-listed against the registry:
// required/accepted/deny_use are lists, unknown/on_unresolved are enums, and any other
// key, type, or value is an error, never a default (CWE-20 / CWE-116).
func parseLicence(v any) (*LicenceSettings, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid("licence", 0, "must be a mapping with fixed keys required, accepted, unknown, deny_use, on_unresolved")
	}
	if err := onlyKeys(m, "licence", map[string]bool{"required": true, "accepted": true, "unknown": true, "deny_use": true, "on_unresolved": true}); err != nil {
		return nil, err
	}
	// required: the 11 registry flags. A flag that is not in the registry is an error,
	// so a project cannot ask for a property the model registry does not record.
	req, err := optList(m, "required", "licence", oneOf(licence.Flags()))
	if err != nil {
		return nil, err
	}
	// accepted: ids and SPDX expressions. Each entry is resolved the way the runtime resolves
	// a model's declaration (licence.resolve semantics: a registry id in its canonical
	// lower-case spelling, or the SPDX string), so what validates is exactly what will
	// evaluate. "unknown" is refused here because accepting it would accept every unidentified
	// model (CWE-863). A bare expression such as "Apache-2.0 OR MIT" names several ids; each
	// id it names must resolve, which keeps an unrecognised id from hiding behind a recognised
	// one in the same entry.
	acc, err := optList(m, "accepted", "licence", licence.ValidAcceptedEntry)
	if err != nil {
		return nil, err
	}
	for _, s := range acc {
		// SECURITY: before 2026-12-07 this check let "unknown"/NOASSERTION through although the
		// comment above says it is refused; ValidAcceptedEntry now refuses it (CWE-863).
		if !licence.ValidAcceptedEntry(s) {
			return nil, invalid("licence.accepted", 0, "%q is not a licence id or SPDX expression in the registry", s)
		}
	}
	// unknown / on_unresolved: the same three values, and the strictest default.
	unknown, err := optString(m, "unknown", "licence", oneOf([]string{LicenceAsk, LicenceStop, LicenceAllowThisRequest}))
	if err != nil {
		return nil, err
	}
	onUnresolved, err := optString(m, "on_unresolved", "licence", oneOf([]string{LicenceAsk, LicenceStop, LicenceAllowThisRequest}))
	if err != nil {
		return nil, err
	}
	// deny_use: the uses the accepted set must permit. The names are the licence package's own,
	// so the flow vocabulary and the runtime's Accepted.Uses are one list, not two copies.
	deny, err := optList(m, "deny_use", "licence", oneOf(licence.Uses()))
	if err != nil {
		return nil, err
	}
	return &LicenceSettings{Required: req, Accepted: acc, Unknown: unknown, DenyUse: deny, OnUnresolved: onUnresolved}, nil
}

// ParseLicenceBlock validates a strict licence block (ADR-047 decision 4, page 12 §3.2)
// from a raw JSON object: the same five fixed keys and the same registry vocabulary as the
// flow file's "licence" key, so the routing profile and the flow file share one validator
// and cannot drift apart. Used by the gateway's routing-profile parser; the flow file
// itself keeps its own path (decodeYAML/TOML/JSON into map[string]any, then parseLicence).
func ParseLicenceBlock(raw json.RawMessage) (*LicenceSettings, error) {
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, invalid("licence", 0, "must be a mapping with fixed keys required, accepted, unknown, deny_use, on_unresolved")
	}
	return parseLicence(tree)
}

// parseWindows checks the "windows" mapping: only "backends", a non-empty list of distinct names
// from FlowWindowsBackends.
func parseWindows(v any) (*Windows, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid("windows", 0, "must be a mapping")
	}
	if err := onlyKeys(m, "windows", map[string]bool{"backends": true}); err != nil {
		return nil, err
	}
	if raw, ok := m["backends"].([]any); ok {
		for _, x := range raw {
			if x == BackendCodexRestricted {
				// SECURITY: named so the person sees why, not just "value not allowed".
				return nil, invalid("windows.backends", 0, "codex-restricted does not limit reads or network; it is only for commands a person starts, never for flows")
			}
		}
	}
	list, err := optList(m, "backends", "windows", oneOf(FlowWindowsBackends))
	if err != nil {
		return nil, err
	}
	if _, has := m["backends"]; has && len(list) == 0 {
		return nil, invalid("windows.backends", 0, "name at least one backend (%s)", strings.Join(FlowWindowsBackends, ", "))
	}
	return &Windows{Backends: list}, nil
}

// parseLinux checks the "linux" mapping: only "backends", a non-empty list of distinct names from
// FlowLinuxBackends.
//
// SECURITY: an allow-list (CWE-20); the policy check (policy.go) then keeps it inside the gateway's
// and the owner's lists, so a flow file can only narrow where its Linux copy runs (NIST AC-6).
func parseLinux(v any) (*Linux, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid("linux", 0, "must be a mapping")
	}
	if err := onlyKeys(m, "linux", map[string]bool{"backends": true}); err != nil {
		return nil, err
	}
	list, err := optList(m, "backends", "linux", oneOf(FlowLinuxBackends))
	if err != nil {
		return nil, err
	}
	if _, has := m["backends"]; has && len(list) == 0 {
		return nil, invalid("linux.backends", 0, "name at least one backend (%s)", strings.Join(FlowLinuxBackends, ", "))
	}
	return &Linux{Backends: list}, nil
}

func parseTargets(v any) (*Targets, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid("targets", 0, "must be a mapping with required and optional")
	}
	if err := onlyKeys(m, "targets", map[string]bool{"required": true, "optional": true}); err != nil {
		return nil, err
	}
	t := &Targets{}
	var err error
	if t.Required, err = optList(m, "required", "targets", oneOf(OSKinds)); err != nil {
		return nil, err
	}
	if t.Optional, err = optList(m, "optional", "targets", oneOf(OSKinds)); err != nil {
		return nil, err
	}
	for _, o := range t.Optional {
		if contains(t.Required, o) {
			return nil, invalid("targets.optional", 0, "%s is already required", o)
		}
	}
	return t, nil
}

func parseSync(v any) (*Sync, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid("sync", 0, "must be a mapping")
	}
	if err := onlyKeys(m, "sync", map[string]bool{"method": true, "when": true, "conflicts": true,
		"line_endings": true, "include": true, "exclude": true}); err != nil {
		return nil, err
	}
	s := &Sync{}
	var err error
	if s.Method, err = optString(m, "method", "sync", oneOf(syncMethods)); err != nil {
		return nil, err
	}
	if s.When, err = optString(m, "when", "sync", oneOf(syncWhen)); err != nil {
		return nil, err
	}
	if s.Conflicts, err = optString(m, "conflicts", "sync", oneOf(syncConflict)); err != nil {
		return nil, err
	}
	if s.LineEndings, err = optString(m, "line_endings", "sync", oneOf(lineEndings)); err != nil {
		return nil, err
	}
	if s.Include, err = optList(m, "include", "sync", ValidGlob); err != nil {
		return nil, err
	}
	if s.Exclude, err = optList(m, "exclude", "sync", ValidGlob); err != nil {
		return nil, err
	}
	return s, nil
}

func parseStages(v any) ([]Stage, error) {
	l, ok := v.([]any)
	if !ok {
		return nil, invalid("stages", 0, "must be a list")
	}
	if len(l) > MaxStages {
		return nil, invalid("stages", 0, "at most %d stages", MaxStages)
	}
	out := make([]Stage, 0, len(l))
	seen := map[string]bool{}
	for i, item := range l {
		p := fmt.Sprintf("stages[%d]", i)
		m, ok := item.(map[string]any)
		if !ok {
			return nil, invalid(p, 0, "each stage must be a mapping")
		}
		if err := onlyKeys(m, p, map[string]bool{"id": true, "on": true, "tools": true, "run": true,
			"parallel": true, "edit": true, "max_rounds": true, "sync_back": true, "rerun": true}); err != nil {
			return nil, err
		}
		var st Stage
		var err error
		if st.ID, err = optString(m, "id", p, func(s string) bool { return reStageID.MatchString(s) }); err != nil {
			return nil, err
		}
		if st.ID == "" {
			return nil, invalid(p+".id", 0, "required")
		}
		if seen[st.ID] {
			return nil, invalid(p+".id", 0, "duplicate stage id %q", st.ID)
		}
		seen[st.ID] = true
		// "on" is a single value or a list (design 6.2 uses both).
		switch on := m["on"].(type) {
		case nil:
			return nil, invalid(p+".on", 0, "required")
		case string:
			m["on"] = []any{on}
		}
		allowedOn := append(append([]string{}, CopyKinds...), stageOnExtra...)
		if st.On, err = optList(m, "on", p, oneOf(allowedOn)); err != nil {
			return nil, err
		}
		if len(st.On) == 0 {
			return nil, invalid(p+".on", 0, "required")
		}
		if (contains(st.On, "failing") || contains(st.On, "all")) && len(st.On) > 1 {
			return nil, invalid(p+".on", 0, "\"failing\" and \"all\" stand alone")
		}
		if st.Tools, err = optList(m, "tools", p, func(s string) bool { return reToolkit.MatchString(s) }); err != nil {
			return nil, err
		}
		if r, ok := m["run"]; ok {
			if st.Run, err = parseRun(r, p+".run"); err != nil {
				return nil, err
			}
		}
		if st.Parallel, err = optBool(m, "parallel", p); err != nil {
			return nil, err
		}
		if st.Edit, err = optBool(m, "edit", p); err != nil {
			return nil, err
		}
		if st.SyncBack, err = optBool(m, "sync_back", p); err != nil {
			return nil, err
		}
		if st.MaxRounds, err = optInt(m, "max_rounds", p, 1, 10); err != nil {
			return nil, err
		}
		if st.Rerun, err = optList(m, "rerun", p, func(s string) bool { return reStageID.MatchString(s) }); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	// rerun must name stages that exist and come earlier.
	for i, st := range out {
		for _, r := range st.Rerun {
			found := false
			for _, prev := range out[:i] {
				if prev.ID == r {
					found = true
				}
			}
			if !found {
				return nil, invalid(fmt.Sprintf("stages[%d].rerun", i), 0, "%q is not an earlier stage", r)
			}
		}
	}
	return out, nil
}

// parseRun checks a stage's fixed commands: copy kind -> argument list.
//
// Security: argument lists only; they run without a shell on the copy named, so no quoting or
// metacharacter can change what runs (CWE-78, CWE-88). NUL and control characters other than tab
// are refused.
func parseRun(v any, path string) (map[string][]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, invalid(path, 0, "must map a copy kind to an argument list")
	}
	out := map[string][]string{}
	for k, raw := range m {
		p := joinPath(path, k)
		if !contains(CopyKinds, k) {
			return nil, invalid(p, 0, "unknown copy kind (use %s)", strings.Join(CopyKinds, ", "))
		}
		l, ok := raw.([]any)
		if !ok || len(l) == 0 {
			return nil, invalid(p, 0, "must be a non-empty list of arguments, e.g. [\"make\", \"test\"]")
		}
		if len(l) > MaxRunArgs {
			return nil, invalid(p, 0, "at most %d arguments", MaxRunArgs)
		}
		total := 0
		args := make([]string, 0, len(l))
		for i, a := range l {
			s, ok := a.(string)
			if !ok || s == "" {
				return nil, invalid(fmt.Sprintf("%s[%d]", p, i), 0, "arguments are non-empty strings")
			}
			for _, r := range s {
				if r < 0x20 && r != '\t' || r == 0x7f {
					return nil, invalid(fmt.Sprintf("%s[%d]", p, i), 0, "control characters are not allowed")
				}
			}
			total += len(s)
			args = append(args, s)
		}
		if total > MaxRunBytes {
			return nil, invalid(p, 0, "arguments are over %d bytes", MaxRunBytes)
		}
		out[k] = args
	}
	return out, nil
}

// crossCheck checks rules that span keys.
func crossCheck(f *Flow) error {
	if f.Sync != nil && f.Sync.Method == "shared-volume" && f.Sync.LineEndings == "native" {
		return invalid("sync.line_endings", 0, "\"native\" needs the drafts or git method (a shared volume keeps bytes)")
	}
	return nil
}

// refuseSecrets walks every key and string value and refuses credential-like text.
func refuseSecrets(v any, path string) error {
	switch t := v.(type) {
	case map[string]any:
		for k, c := range t {
			if reSecret.MatchString(k) {
				return &Error{Code: "flow_secret_refused", Path: path, Message: "a key looks like a credential; flow files must not hold secrets"}
			}
			if err := refuseSecrets(c, joinPath(path, k)); err != nil {
				return err
			}
		}
	case []any:
		for i, c := range t {
			if err := refuseSecrets(c, fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	case string:
		if reSecret.MatchString(t) {
			// SECURITY: the value itself is never echoed (CWE-532).
			return &Error{Code: "flow_secret_refused", Path: path, Message: "this value looks like a credential; flow files must not hold secrets"}
		}
	}
	return nil
}

// CheckBodySecrets refuses a Markdown body or instructions text that holds a credential.
func CheckBodySecrets(text string) error {
	if reSecret.MatchString(text) {
		return &Error{Code: "flow_secret_refused", Path: "body", Message: "the notes look like they hold a credential; remove it"}
	}
	return nil
}

func onlyKeys(m map[string]any, path string, allowed map[string]bool) error {
	var bad []string
	for k := range m {
		if !allowed[k] {
			bad = append(bad, k)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return invalid(joinPath(path, bad[0]), 0, "unknown key")
}

func optString(m map[string]any, key, path string, ok func(string) bool) (string, error) {
	v, present := m[key]
	if !present || v == nil {
		return "", nil
	}
	s, isStr := v.(string)
	if !isStr {
		return "", invalid(joinPath(path, key), 0, "must be text")
	}
	if !ok(s) {
		return "", invalid(joinPath(path, key), 0, "value not allowed")
	}
	return s, nil
}

func optList(m map[string]any, key, path string, ok func(string) bool) ([]string, error) {
	v, present := m[key]
	if !present || v == nil {
		return nil, nil
	}
	l, isList := v.([]any)
	if !isList {
		return nil, invalid(joinPath(path, key), 0, "must be a list")
	}
	out := make([]string, 0, len(l))
	for i, item := range l {
		s, isStr := item.(string)
		p := fmt.Sprintf("%s[%d]", joinPath(path, key), i)
		if !isStr {
			return nil, invalid(p, 0, "must be text")
		}
		if !ok(s) {
			return nil, invalid(p, 0, "value not allowed")
		}
		if contains(out, s) {
			return nil, invalid(p, 0, "listed twice")
		}
		out = append(out, s)
	}
	return out, nil
}

func optBool(m map[string]any, key, path string) (*bool, error) {
	v, present := m[key]
	if !present || v == nil {
		return nil, nil
	}
	b, ok := v.(bool)
	if !ok {
		return nil, invalid(joinPath(path, key), 0, "must be true or false")
	}
	return &b, nil
}

func optInt(m map[string]any, key, path string, lo, hi int64) (int, error) {
	v, present := m[key]
	if !present || v == nil {
		return 0, nil
	}
	i, ok := v.(int64)
	if !ok {
		return 0, invalid(joinPath(path, key), 0, "must be a whole number")
	}
	if i < lo || i > hi {
		return 0, invalid(joinPath(path, key), 0, "must be between %d and %d", lo, hi)
	}
	return int(i), nil
}

// stringMap checks a mapping of names to strings. keys == nil allows any key that passes value
// checks (the caller checks keys).
func stringMap(v any, path string, keys []string, ok func(string) bool) (map[string]string, error) {
	m, isMap := v.(map[string]any)
	if !isMap {
		return nil, invalid(path, 0, "must be a mapping")
	}
	out := make(map[string]string, len(m))
	for k, raw := range m {
		p := joinPath(path, k)
		if keys != nil && !contains(keys, k) {
			return nil, invalid(p, 0, "unknown key (use %s)", strings.Join(keys, ", "))
		}
		s, isStr := raw.(string)
		if !isStr {
			return nil, invalid(p, 0, "must be text")
		}
		if !ok(s) {
			return nil, invalid(p, 0, "value not allowed")
		}
		out[k] = s
	}
	return out, nil
}

func oneOf(allowed []string) func(string) bool {
	return func(s string) bool { return contains(allowed, s) }
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// safeTextPath accepts a relative .md or .txt path without "..", absolute parts or backslashes
// (CWE-22). The caller still applies the workspace path grammar of projects.go.
func safeTextPath(p string) bool {
	if !reTxtPath.MatchString(p) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// SyncMethodNames lists the sync methods a flow may name (a copy, so callers cannot change it).
func SyncMethodNames() []string { return append([]string(nil), syncMethods...) }

// ValidImageName reports whether s is a well-formed image name for the images key (no registry,
// no tag syntax; the gateway's signed image list decides which names are allowed).
func ValidImageName(s string) bool { return reImage.MatchString(s) }
