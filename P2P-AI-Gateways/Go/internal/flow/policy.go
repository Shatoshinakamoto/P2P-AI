package flow

// policy.go -- the effective flow of a run: preset, then flow file, checked against what the
// gateway operator and the project owner allow (design 6.3: "effective settings are always the
// strictest of gateway admin policy, project owner settings, the flow file, the run request").
//
// SECURITY: a flow file can only NARROW the policy. Asking for a copy kind, sync method, network
// mode, approval mode, image or limit beyond what the policy allows is an error
// (policy_narrow_only), never a silent upgrade and never a silent downgrade either, so the person
// sees exactly why (CWE-15 external control of configuration, CWE-269, NIST AC-3, AC-6, CM-7).
// A missing flow file means the default preset with the owner's defaults, never "everything".

import (
	"fmt"
	"strings"
)

// Policy is what the gateway and the project owner allow for a project's runs.
type Policy struct {
	// CopyKinds the project may use (gateway has the runner, owner allows it, trust level fits).
	CopyKinds []string
	// SyncMethods the owner allows; empty means only "drafts".
	SyncMethods []string
	// PublicProject: the project is at the public trust level; "shared-volume" is refused.
	PublicProject bool
	// AllowRegistries: the operator and the owner allow network "registries".
	AllowRegistries bool
	// AllowAutoWrites / AllowAutoExec: the owner allows "auto-in-copy" / "auto-in-sandbox".
	AllowAutoWrites bool
	AllowAutoExec   bool
	// MaxSteps / WallMinutes: gateway limits (0 = no flow may set the limit).
	MaxSteps    int
	WallMinutes int
	// DefaultPreset for projects without a flow file (S3; empty = universal-first).
	DefaultPreset string
	// PersistUniversal is the setup default for keeping universal copies (S5).
	PersistUniversal bool
	// Images allowed per copy kind (signed image list); nil means the setup default only.
	Images map[string][]string
	// WindowsBackends the gateway and the owner allow for Windows copies, in preference order;
	// empty means "vm" only. Never contains codex-restricted (FlowWindowsBackends).
	WindowsBackends []string
	// LinuxBackends the gateway and the owner allow for Linux copies (FlowLinuxBackends), in
	// preference order; empty means "container" only, the behaviour before ADR-057.
	LinuxBackends []string
	// Licence is the owner's ceiling on the "licence" block: the strictest of the gateway's and
	// the owner's settings. A flow may only narrow it (page 12 §3.5): its required flags must be
	// a subset, its accepted list a subset, its unknown/on_unresolved value no more permissive
	// than the ceiling's, and its deny_use a superset. nil means the owner set no ceiling, so the
	// flow's block is only checked against the registry vocabulary (schema.go), never widened.
	Licence *LicenceSettings
}

// Effective is the resolved flow plus where each top-level value came from.
type Effective struct {
	Flow    *Flow             `json:"flow"`
	Sources map[string]string `json:"sources"` // key -> "preset" | "file" | "policy" | "request"
}

func narrow(path, format string, args ...any) *Error {
	return &Error{Code: "policy_narrow_only", Path: path, Message: fmt.Sprintf(format, args...)}
}

// Resolve builds the effective flow for a run.
//
// presetOverride is a preset named in the run request (empty for none). file may be nil (no flow
// file in the project). The result never holds more rights than p.
func Resolve(p Policy, file *Flow, presetOverride string) (*Effective, error) {
	src := map[string]string{}
	name := p.DefaultPreset
	from := "policy"
	if name == "" {
		name = DefaultPreset
	}
	if file != nil && file.Preset != "" {
		name, from = file.Preset, "file"
	}
	if presetOverride != "" {
		name, from = presetOverride, "request"
	}
	base := Preset(name)
	if base == nil {
		return nil, invalid("preset", 0, "unknown preset %q", name)
	}
	src["preset"] = from
	for _, k := range []string{"targets", "sync", "stages", "approvals", "limits", "network", "images", "models", "persist_universal", "windows", "linux", "licence"} {
		src[k] = "preset"
	}
	eff := base
	if file != nil {
		if file.Targets != nil {
			eff.Targets = file.Targets.cloneTargets()
			src["targets"] = "file"
		}
		if file.Sync != nil {
			// Field by field: a file that sets only "conflicts" keeps the preset's method.
			s := *eff.Sync
			if file.Sync.Method != "" {
				s.Method = file.Sync.Method
			}
			if file.Sync.When != "" {
				s.When = file.Sync.When
			}
			if file.Sync.Conflicts != "" {
				s.Conflicts = file.Sync.Conflicts
			}
			if file.Sync.LineEndings != "" {
				s.LineEndings = file.Sync.LineEndings
			}
			if file.Sync.Include != nil {
				s.Include = append([]string(nil), file.Sync.Include...)
			}
			if file.Sync.Exclude != nil {
				s.Exclude = append([]string(nil), file.Sync.Exclude...)
			}
			eff.Sync = &s
			src["sync"] = "file"
		}
		if file.Stages != nil {
			eff.Stages = file.Clone().Stages
			src["stages"] = "file"
		}
		if file.Approvals != nil {
			a := Approvals{}
			if eff.Approvals != nil {
				a = *eff.Approvals
			}
			if file.Approvals.Writes != "" {
				a.Writes = file.Approvals.Writes
			}
			if file.Approvals.Exec != "" {
				a.Exec = file.Approvals.Exec
			}
			eff.Approvals = &a
			src["approvals"] = "file"
		}
		if file.Limits != nil {
			l := *file.Limits
			eff.Limits = &l
			src["limits"] = "file"
		}
		if file.Network != "" {
			eff.Network = file.Network
			src["network"] = "file"
		}
		if file.Images != nil {
			eff.Images = cloneMap(file.Images)
			src["images"] = "file"
		}
		if file.Models != nil {
			eff.Models = cloneMap(file.Models)
			src["models"] = "file"
		}
		if file.PersistUniversal != nil {
			eff.PersistUniversal = bp(*file.PersistUniversal)
			src["persist_universal"] = "file"
		}
		if file.Windows != nil && file.Windows.Backends != nil {
			eff.Windows = &Windows{Backends: append([]string(nil), file.Windows.Backends...)}
			src["windows"] = "file"
		}
		if file.Linux != nil && file.Linux.Backends != nil {
			eff.Linux = &Linux{Backends: append([]string(nil), file.Linux.Backends...)}
			src["linux"] = "file"
		}
		// Licence is merged key by key: a file that sets only "unknown" keeps the preset's
		// (or policy's) required, accepted and deny_use. applyPolicy then checks the result
		// against the owner's ceiling.
		if file.Licence != nil {
			l := &LicenceSettings{}
			if eff.Licence != nil {
				l = eff.Licence.CloneLicenceSettings()
			}
			if len(file.Licence.Required) > 0 {
				l.Required = append([]string(nil), file.Licence.Required...)
			}
			if len(file.Licence.Accepted) > 0 {
				l.Accepted = append([]string(nil), file.Licence.Accepted...)
			}
			if file.Licence.Unknown != "" {
				l.Unknown = file.Licence.Unknown
			}
			if len(file.Licence.DenyUse) > 0 {
				l.DenyUse = append([]string(nil), file.Licence.DenyUse...)
			}
			if file.Licence.OnUnresolved != "" {
				l.OnUnresolved = file.Licence.OnUnresolved
			}
			eff.Licence = l
			src["licence"] = "file"
		}
		eff.Instructions = file.Instructions
	}
	eff.Preset = name
	eff.Version = SupportedVersion
	if err := applyPolicy(p, eff, src); err != nil {
		return nil, err
	}
	return &Effective{Flow: eff, Sources: src}, nil
}

func (t *Targets) cloneTargets() *Targets {
	return &Targets{Required: append([]string(nil), t.Required...), Optional: append([]string(nil), t.Optional...)}
}

// applyPolicy fills owner defaults and refuses anything wider than the policy.
func applyPolicy(p Policy, f *Flow, src map[string]string) error {
	allowedKinds := p.CopyKinds
	// Targets: every required OS must be allowed; optional ones that are not allowed are dropped
	// (they never block a run by definition) and recorded.
	if f.Targets == nil {
		f.Targets = &Targets{}
	}
	for _, r := range f.Targets.Required {
		if !contains(allowedKinds, r) {
			return narrow("targets.required", "%s copies are not available for this project", r)
		}
	}
	var opt []string
	for _, o := range f.Targets.Optional {
		if contains(allowedKinds, o) {
			opt = append(opt, o)
		}
	}
	f.Targets.Optional = opt
	if len(f.Targets.Required) == 0 && len(f.Targets.Optional) == 0 {
		return invalid("targets", 0, "a flow needs at least one target OS")
	}
	// Stages may only use copies the run has.
	have := append([]string{}, f.Targets.Required...)
	have = append(have, f.Targets.Optional...)
	for i, st := range f.Stages {
		for _, on := range st.On {
			if on == "all" || on == "failing" {
				continue
			}
			if on == CopyUniversal {
				if !contains(allowedKinds, CopyUniversal) {
					return narrow(fmt.Sprintf("stages[%d].on", i), "the universal sandbox is not available for this project")
				}
				continue
			}
			if !contains(have, on) {
				return invalid(fmt.Sprintf("stages[%d].on", i), 0, "%s is not one of this flow's targets", on)
			}
		}
		for k := range st.Run {
			if k != CopyUniversal && !contains(have, k) {
				return invalid(fmt.Sprintf("stages[%d].run.%s", i, k), 0, "%s is not one of this flow's targets", k)
			}
		}
	}
	// Sync method.
	methods := p.SyncMethods
	if len(methods) == 0 {
		methods = []string{"drafts"}
	}
	if !contains(methods, f.Sync.Method) {
		return narrow("sync.method", "the owner allows %s", strings.Join(methods, ", "))
	}
	if f.Sync.Method == "shared-volume" && p.PublicProject {
		// SECURITY: copies on one host would read each other's live files (design 5.5).
		return narrow("sync.method", "shared-volume is refused for public projects")
	}
	// Windows backends: the file may only pick from what the gateway and the owner allow; without
	// a file value the policy's list applies. SECURITY: never wider than the policy, and
	// codex-restricted can never get in (the policy list cannot hold it either) (NIST AC-6).
	winAllowed := p.WindowsBackends
	if len(winAllowed) == 0 {
		winAllowed = []string{BackendVM}
	}
	if f.Windows == nil || len(f.Windows.Backends) == 0 {
		f.Windows = &Windows{Backends: append([]string(nil), winAllowed...)}
		src["windows"] = "policy"
	} else {
		for _, b := range f.Windows.Backends {
			if !contains(winAllowed, b) || b == BackendCodexRestricted {
				return narrow("windows.backends", "the Windows backends allowed for this project are %s", strings.Join(winAllowed, ", "))
			}
		}
	}
	// Linux backends: the same narrow-only rule as Windows. SECURITY: never wider than the policy
	// (NIST AC-6); without a file value the policy's list applies.
	linAllowed := p.LinuxBackends
	if len(linAllowed) == 0 {
		linAllowed = []string{BackendContainer}
	}
	if f.Linux == nil || len(f.Linux.Backends) == 0 {
		f.Linux = &Linux{Backends: append([]string(nil), linAllowed...)}
		src["linux"] = "policy"
	} else {
		for _, b := range f.Linux.Backends {
			if !contains(linAllowed, b) {
				return narrow("linux.backends", "the Linux backends allowed for this project are %s", strings.Join(linAllowed, ", "))
			}
		}
	}
	// Network.
	if f.Network == "" {
		f.Network = "none"
	}
	if f.Network == "registries" && !p.AllowRegistries {
		return narrow("network", "package registries are not allowed for this project")
	}
	// Approvals: owner modes are the ceiling; the safest mode is the default.
	if f.Approvals == nil {
		f.Approvals = &Approvals{}
	}
	if f.Approvals.Writes == "" {
		f.Approvals.Writes = "ask"
		if p.AllowAutoWrites {
			f.Approvals.Writes = "auto-in-copy"
		}
		src["approvals"] = mergeSrc(src["approvals"])
	}
	if f.Approvals.Exec == "" {
		f.Approvals.Exec = "ask"
		if p.AllowAutoExec {
			f.Approvals.Exec = "auto-in-sandbox"
		}
		src["approvals"] = mergeSrc(src["approvals"])
	}
	if f.Approvals.Writes == "auto-in-copy" && !p.AllowAutoWrites {
		return narrow("approvals.writes", "the owner requires approval for writes")
	}
	if f.Approvals.Exec == "auto-in-sandbox" && !p.AllowAutoExec {
		return narrow("approvals.exec", "the owner requires approval for commands")
	}
	// Limits: up to the gateway's.
	if f.Limits == nil {
		f.Limits = &Limits{}
	}
	if f.Limits.MaxSteps == 0 {
		f.Limits.MaxSteps = p.MaxSteps
	} else if p.MaxSteps > 0 && f.Limits.MaxSteps > p.MaxSteps {
		return narrow("limits.max_steps", "the gateway allows at most %d", p.MaxSteps)
	}
	if f.Limits.WallMinutes == 0 {
		f.Limits.WallMinutes = p.WallMinutes
	} else if p.WallMinutes > 0 && f.Limits.WallMinutes > p.WallMinutes {
		return narrow("limits.wall_minutes", "the gateway allows at most %d", p.WallMinutes)
	}
	// Images: only from the signed list.
	for kind, img := range f.Images {
		if !contains(CopyKinds, kind) {
			return invalid("images."+kind, 0, "unknown copy kind")
		}
		if !contains(p.Images[kind], img) {
			return narrow("images."+kind, "image %q is not in this gateway's image list", img)
		}
	}
	if f.PersistUniversal == nil {
		f.PersistUniversal = bp(p.PersistUniversal)
		src["persist_universal"] = "policy"
	}
	// Licence: a flow block may only narrow the owner's ceiling (page 12 §3.5). nil ceiling means
	// the owner set no limit and the flow's block stands as-is. SECURITY: a flow must never be
	// able to widen an accepted set or loosen an unknown/on_unresolved policy, so each field is
	// checked against the ceiling and a violation is a narrow error naming the field (CWE-15).
	if p.Licence != nil && f.Licence != nil {
		// required flags: the flow's set must be a subset of the ceiling's. A flag the ceiling
		// does not allow would let a model in that the owner does not tolerate.
		for _, r := range f.Licence.Required {
			if !contains(p.Licence.Required, r) {
				return narrow("licence.required", "the owner allows required flags %s", strings.Join(p.Licence.Required, ", "))
			}
		}
		// accepted: the flow's list must be a subset of the ceiling's. Widing the accepted set is
		// the one move that could route a model the owner did not accept, so it is refused.
		for _, a := range f.Licence.Accepted {
			if !contains(p.Licence.Accepted, a) {
				return narrow("licence.accepted", "the owner's accepted set does not include %q", a)
			}
		}
		// unknown / on_unresolved: the flow's value must not be more permissive (higher rank)
		// than the ceiling's. stop is the strictest (rank 0); "allow-this-request" is the
		// most permissive (rank 2). A flow may tighten the ceiling but not loosen it.
		// SECURITY: the check is rank(flow) > rank(ceiling) → refuse. An empty ceiling value
		// means the owner did not set one, so the flow's value stands unchallenged.
		rankUnknown := func(v string) int {
			switch v {
			case LicenceStop:
				return 0
			case LicenceAsk:
				return 1
			case LicenceAllowThisRequest:
				return 2
			default:
				return -1
			}
		}
		if p.Licence.Unknown != "" && rankUnknown(f.Licence.Unknown) > rankUnknown(p.Licence.Unknown) {
			return narrow("licence.unknown", "the owner allows %q for unidentified licences", p.Licence.Unknown)
		}
		if p.Licence.OnUnresolved != "" && rankUnknown(f.Licence.OnUnresolved) > rankUnknown(p.Licence.OnUnresolved) {
			return narrow("licence.on_unresolved", "the owner allows %q for a missing descriptor", p.Licence.OnUnresolved)
		}
	}
	// Fill the owner's licence defaults for fields the flow left empty, then check the result
	// against the ceiling. The fill only ever adds the owner's own values, so a flow that
	// named nothing can never end up wider than the ceiling: the filled value is the ceiling
	// itself. The deny_use check runs on the filled list for exactly this reason. SECURITY:
	// a flow's own entries were checked before the fill, and the filled entries are the
	// owner's, so no entry ever appears in the effective block that the owner did not allow
	// (CWE-15, NIST AC-6). A fill is recorded in the source tag the way the windows backend
	// default is: the effective value came from the policy for that key.
	if p.Licence != nil && f.Licence != nil {
		changed := false
		if len(f.Licence.Required) == 0 {
			f.Licence.Required = append([]string(nil), p.Licence.Required...)
			changed = true
		}
		if len(f.Licence.Accepted) == 0 {
			f.Licence.Accepted = append([]string(nil), p.Licence.Accepted...)
			changed = true
		}
		if f.Licence.Unknown == "" {
			f.Licence.Unknown = p.Licence.Unknown
			changed = true
		}
		if len(f.Licence.DenyUse) == 0 {
			f.Licence.DenyUse = append([]string(nil), p.Licence.DenyUse...)
			changed = true
		}
		if f.Licence.OnUnresolved == "" {
			f.Licence.OnUnresolved = p.Licence.OnUnresolved
			changed = true
		}
		// deny_use: the effective set (the flow's plus the filled-in owner's) must be a
		// superset of the ceiling's. The fill already copied the owner's uses when the flow
		// named none, so this catches only a flow that named a non-empty set that dropped
		// one of the owner's uses — which the fill would not patch up.
		for _, d := range p.Licence.DenyUse {
			if !contains(f.Licence.DenyUse, d) {
				return narrow("licence.deny_use", "the owner denies %q; the flow may not permit it", d)
			}
		}
		if changed {
			src["licence"] = "file+policy"
		}
	}
	return nil
}

func mergeSrc(s string) string {
	if s == "file" {
		return "file+policy"
	}
	return "policy"
}

// Kinds returns every copy kind the effective flow touches: its targets plus universal when a
// stage runs there.
func (f *Flow) Kinds() []string {
	var out []string
	uses := false
	for _, st := range f.Stages {
		if contains(st.On, CopyUniversal) {
			uses = true
		}
		if _, ok := st.Run[CopyUniversal]; ok {
			uses = true
		}
	}
	if uses {
		out = append(out, CopyUniversal)
	}
	if f.Targets != nil {
		out = append(out, f.Targets.Required...)
		out = append(out, f.Targets.Optional...)
	}
	return out
}
