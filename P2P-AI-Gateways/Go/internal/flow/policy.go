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
	for _, k := range []string{"targets", "sync", "stages", "approvals", "limits", "network", "images", "models", "persist_universal", "windows"} {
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
