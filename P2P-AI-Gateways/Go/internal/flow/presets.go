package flow

// presets.go -- the built-in flows (design section 7). A flow file starts from one of them and
// changes what it names. The maintainer chose (S3, 2026-11-23) that universal-first, os-direct and
// universal-only can each be the default; the shipped default is universal-first.
//
// Security: presets hold no approvals or network settings of their own beyond the safest values,
// so starting from a preset never widens anything (policy.go applies the owner's settings).

import "sort"

// DefaultPreset is used when neither the run, the flow file nor the owner names one.
const DefaultPreset = "universal-first"

func bp(b bool) *bool { return &b }

var presets = map[string]Flow{
	// Edit in universal, test on every target, fix on the failing OS copies, sync back, re-test.
	"universal-first": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux}},
		Sync:    &Sync{Method: "drafts", When: "after-stage", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "edit", On: []string{CopyUniversal}, Edit: bp(true)},
			{ID: "test", On: []string{"all"}, Edit: bp(false), Parallel: bp(true)},
			{ID: "debug", On: []string{"failing"}, Edit: bp(true), MaxRounds: 3},
			{ID: "converge", On: []string{"all"}, Edit: bp(false), SyncBack: bp(true), Rerun: []string{"test"}},
		},
		Network: "none",
	},
	// Edit directly in each OS copy (one at a time), sync between them through the draft.
	"os-direct": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux}},
		Sync:    &Sync{Method: "drafts", When: "after-stage", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "edit", On: []string{"all"}, Edit: bp(true), Parallel: bp(false)},
			{ID: "test", On: []string{"all"}, Edit: bp(false), Parallel: bp(true)},
			{ID: "debug", On: []string{"failing"}, Edit: bp(true), MaxRounds: 3},
			{ID: "converge", On: []string{"all"}, Edit: bp(false), SyncBack: bp(true), Rerun: []string{"test"}},
		},
		Network: "none",
	},
	// Edit and test in universal; OS copies only for a final check.
	"universal-only": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux}},
		Sync:    &Sync{Method: "drafts", When: "after-stage", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "edit", On: []string{CopyUniversal}, Edit: bp(true)},
			{ID: "test", On: []string{CopyUniversal}, Edit: bp(false)},
			{ID: "check", On: []string{"all"}, Edit: bp(false), Parallel: bp(true)},
		},
		Network: "none",
	},
	// No edits: build and test on every target and report.
	"matrix-test": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux}},
		Sync:    &Sync{Method: "drafts", When: "manual", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "test", On: []string{"all"}, Edit: bp(false), Parallel: bp(true)},
		},
		Network: "none",
	},
	// Read-only tools everywhere and a written report.
	"review": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux}},
		Sync:    &Sync{Method: "drafts", When: "manual", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "review", On: []string{CopyUniversal}, Edit: bp(false), Tools: []string{"filesystem", "git", "code", "quality", "security"}},
		},
		Approvals: &Approvals{Writes: "ask", Exec: "ask"},
		Network:   "none",
	},
	// One draft line per target OS, edited on its own, merged at the end with conflict stops.
	"port": {
		Version: SupportedVersion,
		Targets: &Targets{Required: []string{CopyLinux, CopyWindows}},
		Sync:    &Sync{Method: "drafts", When: "after-stage", Conflicts: "stop", LineEndings: "keep"},
		Stages: []Stage{
			{ID: "edit", On: []string{"all"}, Edit: bp(true), Parallel: bp(true)},
			{ID: "test", On: []string{"all"}, Edit: bp(false), Parallel: bp(true)},
			{ID: "debug", On: []string{"failing"}, Edit: bp(true), MaxRounds: 3},
			{ID: "converge", On: []string{CopyUniversal}, Edit: bp(false), SyncBack: bp(true), Rerun: []string{"test"}},
		},
		Network: "none",
	},
}

// Preset returns a deep copy of a built-in flow, or nil for an unknown name.
func Preset(name string) *Flow {
	p, ok := presets[name]
	if !ok {
		return nil
	}
	c := p.Clone()
	c.Preset = name
	return c
}

// PresetNames lists the built-in flows, sorted.
func PresetNames() []string {
	out := make([]string, 0, len(presets))
	for k := range presets {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CloneLicenceSettings deep-copies the three lists of a licence block. A nil receiver is a no-op.
func (f *LicenceSettings) CloneLicenceSettings() *LicenceSettings {
	if f == nil {
		return nil
	}
	return &LicenceSettings{
		Required:     append([]string(nil), f.Required...),
		Accepted:     append([]string(nil), f.Accepted...),
		Unknown:      f.Unknown,
		DenyUse:      append([]string(nil), f.DenyUse...),
		OnUnresolved: f.OnUnresolved,
	}
}

// Clone returns a deep copy, so callers can change a preset without touching the table.
func (f Flow) Clone() *Flow {
	c := f
	if f.Targets != nil {
		t := Targets{Required: append([]string(nil), f.Targets.Required...), Optional: append([]string(nil), f.Targets.Optional...)}
		c.Targets = &t
	}
	if f.Sync != nil {
		s := *f.Sync
		s.Include = append([]string(nil), f.Sync.Include...)
		s.Exclude = append([]string(nil), f.Sync.Exclude...)
		c.Sync = &s
	}
	if f.Approvals != nil {
		a := *f.Approvals
		c.Approvals = &a
	}
	if f.Limits != nil {
		l := *f.Limits
		c.Limits = &l
	}
	if f.PersistUniversal != nil {
		c.PersistUniversal = bp(*f.PersistUniversal)
	}
	if f.Windows != nil {
		c.Windows = &Windows{Backends: append([]string(nil), f.Windows.Backends...)}
	}
	if f.Linux != nil {
		c.Linux = &Linux{Backends: append([]string(nil), f.Linux.Backends...)}
	}
	// Licence: a fresh copy of the three lists; the two strings are values already copied by the
	// shallow copy above. The lists are what a caller could otherwise mutate in place.
	c.Licence = f.Licence.CloneLicenceSettings()
	c.Images = cloneMap(f.Images)
	c.Models = cloneMap(f.Models)
	c.Stages = make([]Stage, len(f.Stages))
	for i, s := range f.Stages {
		n := s
		n.On = append([]string(nil), s.On...)
		n.Tools = append([]string(nil), s.Tools...)
		n.Rerun = append([]string(nil), s.Rerun...)
		if s.Run != nil {
			n.Run = map[string][]string{}
			for k, v := range s.Run {
				n.Run[k] = append([]string(nil), v...)
			}
		}
		for _, p := range []**bool{&n.Parallel, &n.Edit, &n.SyncBack} {
			if *p != nil {
				*p = bp(**p)
			}
		}
		c.Stages[i] = n
	}
	if len(f.Stages) == 0 {
		c.Stages = nil
	}
	return &c
}

func cloneMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
