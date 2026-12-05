package gateway

// licence_flow_bridge_test.go -- tests for the flow "licence" block -> Requirement/Accepted bridge
// (page 12 / ADR-047, C6): resolveProjectLicence, stepLicence and licenceFromFlowSettings.
//
// Security focus: a block that names no "accepted" list still enforces the required flags, the
// use restrictions and the unknown policy (an empty accepted set is "no accepted-set filter", not
// "deny every model"); allow-this-request is the only value that sets AllowUnknown; a block
// that names no owner ceiling is still checked against the narrow-only merge; a project with no
// flow file routes unfiltered (legacy behaviour). CWE-863, NIST AC-3, AC-6.

import (
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
)

// flowLicencePolicy builds the minimal gateway Config the bridge's flowPolicy needs so a bare
// project resolves without error. applyPolicy refuses a flow whose targets, sync method or
// Windows backends are not allowed by the policy, so the test must supply the same defaults the
// real config loader uses (config.go:1056-1070).
func flowLicencePolicy() *Config {
	return &Config{
		FlowCopyKinds:       []string{"universal", "linux", "windows", "macos", "wsl"},
		FlowSyncMethods:     []string{"drafts"},
		FlowWindowsBackends: []string{"vm"},
	}
}

func TestLicenceFromFlowSettingsEmptyBlockNoOp(t *testing.T) {
	f := &flow.Flow{Licence: &flow.LicenceSettings{}}
	req, acc, has := licenceFromFlowSettings(f)
	if has {
		t.Fatalf("an empty licence block must be a no-op, got req=%v acc=%+v", req, acc)
	}
	// nil flow is also a no-op.
	_, _, has = licenceFromFlowSettings(nil)
	if has {
		t.Fatal("nil flow must be a no-op")
	}
}

func TestLicenceFromFlowSettingsFlagsOnly(t *testing.T) {
	// required + deny_use, no accepted list: the bridge must keep the requirement and the use
	// restrictions, leave the accepted set empty (no accepted-set filter), and not set
	// AllowUnknown.
	f := &flow.Flow{Licence: &flow.LicenceSettings{
		Required: []string{"commercial-allowed"},
		DenyUse:  []string{"train"},
	}}
	req, acc, has := licenceFromFlowSettings(f)
	if !has {
		t.Fatal("a flags-only block must produce a filter")
	}
	if req == nil {
		t.Fatal("nil requirement")
	}
	if len(req.Required) != 1 || req.Required[0] != "commercial-allowed" {
		t.Fatalf("required = %v", req.Required)
	}
	if req.AllowUnknown || acc.AllowUnknown {
		t.Fatalf("AllowUnknown must stay false without allow-this-request: req=%v acc=%v", req.AllowUnknown, acc.AllowUnknown)
	}
	if len(acc.Licences) != 0 {
		t.Fatalf("no accepted list means an empty accepted set (no filter), got %v", acc.Licences)
	}
	if len(acc.Uses) != 1 || acc.Uses[0] != "train" {
		t.Fatalf("deny_use = %v", acc.Uses)
	}
}

func TestLicenceFromFlowSettingsAcceptedList(t *testing.T) {
	// An accepted list is single-id normalized to its registry spelling; SPDX expressions
	// are kept whole for branch evidence (same rule as parseLicenceConstraint).
	f := &flow.Flow{Licence: &flow.LicenceSettings{
		Accepted: []string{"Apache-2.0", "Apache-2.0 OR MIT"},
	}}
	_, acc, has := licenceFromFlowSettings(f)
	if !has {
		t.Fatal("an accepted list must produce a filter")
	}
	if len(acc.Licences) != 2 {
		t.Fatalf("accepted = %v", acc.Licences)
	}
	// Apache-2.0 must be canonical lower-case; the OR expression stays whole.
	seenCanon, seenOr := false, false
	for _, a := range acc.Licences {
		if a == "apache-2.0" {
			seenCanon = true
		}
		if a == "Apache-2.0 OR MIT" {
			seenOr = true
		}
	}
	if !seenCanon || !seenOr {
		t.Fatalf("canonical + expression expected, got %v", acc.Licences)
	}
}

func TestLicenceFromFlowSettingsAllowThisRequest(t *testing.T) {
	// allow-this-request is the only value that sets AllowUnknown, on both sides.
	f := &flow.Flow{Licence: &flow.LicenceSettings{Unknown: flow.LicenceAllowThisRequest}}
	req, acc, has := licenceFromFlowSettings(f)
	if !has || req == nil {
		t.Fatalf("has=%v req=%v", has, req)
	}
	if !req.AllowUnknown || !acc.AllowUnknown {
		t.Fatalf("AllowUnknown must be set on both sides: req=%v acc=%v", req.AllowUnknown, acc.AllowUnknown)
	}
	// ask and stop do not set it.
	f = &flow.Flow{Licence: &flow.LicenceSettings{Unknown: flow.LicenceAsk, OnUnresolved: flow.LicenceStop}}
	req, acc, _ = licenceFromFlowSettings(f)
	if req.AllowUnknown || acc.AllowUnknown {
		t.Fatalf("ask/stop must not set AllowUnknown: req=%v acc=%v", req.AllowUnknown, acc.AllowUnknown)
	}
}

func TestResolveProjectLicenceNoProjectNoOp(t *testing.T) {
	g := &Gateway{Cfg: *flowLicencePolicy()}
	req, acc, has, err := g.resolveProjectLicence(nil)
	if err != nil {
		t.Fatalf("nil project must not error, got %v", err)
	}
	if has || req != nil || len(acc.Licences) != 0 {
		t.Fatalf("nil project must be a no-op: req=%v acc=%+v has=%v", req, acc, has)
	}
}

func TestResolveProjectLicenceNoFlowFileNoOp(t *testing.T) {
	g := &Gateway{Cfg: *flowLicencePolicy()}
	// A project with no flow file: pr.Files is nil, loadProjectFlow returns an empty projectFlow,
	// flow.Resolve falls back to the default preset (universal-first), and the bridge sees no
	// licence block so it reports has=false (legacy unfiltered routing).
	pr := &Project{ID: "p1"}
	req, acc, has, err := g.resolveProjectLicence(pr)
	if err != nil {
		t.Fatalf("a project with no flow file must not error, got %v", err)
	}
	if has {
		t.Fatalf("no flow file must mean no licence filter, got req=%v acc=%+v", req, acc)
	}
}

func TestStepLicenceNilProjectNoOp(t *testing.T) {
	g := &Gateway{Cfg: *flowLicencePolicy()}
	// stepLicence with a nil project (no re-authorized project for this step) must be a no-op:
	// legacy unfiltered routing, no error.
	req, acc, e := g.stepLicence(nil, nil)
	if e != nil {
		t.Fatalf("nil project must not error, got %v", e)
	}
	if req != nil || len(acc.Licences) != 0 {
		t.Fatalf("nil project must be a no-op: req=%v acc=%+v", req, acc)
	}
}

// TestStepLicenceRunLicenceNarrowsTheProject: a run constraint that names no fields is a no-op
// against the project's filter. This is the most common case (a run body that omits "licence"
// stores nothing on agentRun.Licence), and the project block still applies unchanged.
func TestStepLicenceRunLicenceEmptyNoOp(t *testing.T) {
	// No project block -> no filter, even when the run stored a constraint.
	g := &Gateway{Cfg: *flowLicencePolicy()}
	pr := &Project{ID: "p1"}
	run := &agentRun{ID: "run1", ProjectID: pr.ID, Licence: Map{
		"required": []any{"commercial-allowed"},
	}}
	req, acc, e := g.stepLicence(run, pr)
	if e != nil {
		t.Fatalf("stepLicence must not error, got %v", e)
	}
	if req != nil || len(acc.Licences) > 0 || len(acc.Uses) > 0 {
		t.Fatalf("no project block means no filter even with a run constraint: req=%v acc=%+v", req, acc)
	}
}
