package gateway

// routing_profile_test.go — strict routing_profile schema and the engine+licence
// lane-selection intersection (ADR-045 decision 4, ADR-047 routing, brainstorm page 12 §6).
//
// The profile is studio-UI-produced gateway data: its schema is strict (unknown keys and
// unknown values are errors, never defaults) and its licence lane can only narrow a route.
//
// Security (page 12 §4):
//   - CWE-20 / CWE-116: unknown key/id/flag/value refused, not mapped to permissive.
//   - CWE-863 / NIST AC-3: engine lane and licence decision are intersected, never either
//     alone; a refusal records the licence (policy) outcome, not a node name.

import (
	"strings"
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

func TestParseRoutingProfile_StrictKeys(t *testing.T) {
	// SECURITY (CWE-20): only "routing_profile" and "licence" exist at the top level.
	// A stray key is a hard error so the studio UI is the only producer (page 12 §6).
	bad := []string{
		`{"routing_profile":0,"licence":{},"extra":1}`,
		`{"lane":"nexus-proxy"}`,
		`{"routing_profile":"two"}`,
		`{"routing_profile":2}`,
		`not-json`,
		``,
		"{\"licence\":{\"required\":[\"permissive\"],\x00\"accepted\":[]}}",
	}
	for _, doc := range bad {
		if _, err := ParseRoutingProfile([]byte(doc)); err == nil {
			t.Fatalf("ParseRoutingProfile accepted bad document %q", doc)
		}
	}
}

func TestParseRoutingProfile_LicenceBlockFixedKeys(t *testing.T) {
	// SECURITY (CWE-20): the licence block is the same five fixed keys as the flow file.
	// An unknown key is refused, never dropped.
	bad := []string{
		`{"licence":{"required":["permissive"],"oops":true}}`,
		`{"licence":{"accepted":["not-a-real-licence"]}}`,
		`{"licence":{"required":["not-a-flag"]}}`,
		`{"licence":{"unknown":"maybe"}}`,
		`{"licence":{"deny_use":["fly"]}}`,
		`{"licence":"stop"}`,
	}
	for _, doc := range bad {
		if _, err := ParseRoutingProfile([]byte(doc)); err == nil {
			t.Fatalf("ParseRoutingProfile accepted bad licence block %q", doc)
		}
	}
}

func TestParseRoutingProfile_AcceptsValidBlocks(t *testing.T) {
	// A profile with no licence block is valid (no lane imposed, behaves as today).
	p, err := ParseRoutingProfile([]byte(`{"routing_profile":0}`))
	if err != nil || p.Licence != nil {
		t.Fatalf("empty-lane profile: p=%+v err=%v", p, err)
	}
	// Omitted version is accepted (page 12 §6: version bumps only when the key set changes).
	p, err = ParseRoutingProfile([]byte(`{"licence":{"unknown":"stop"}}`))
	if err != nil || p.Licence == nil || p.Licence.Unknown != "stop" {
		t.Fatalf("unknown-only profile: p=%+v err=%v", p, err)
	}
	// Full block: the five fixed keys, registry-vocabulary values only.
	doc := `{"routing_profile":0,"licence":{"required":["permissive","commercial-allowed"],"accepted":["apache-2.0","mit","Apache-2.0 OR MIT"],"unknown":"ask","deny_use":["train","redistribute"],"on_unresolved":"stop"}}`
	p, err = ParseRoutingProfile([]byte(doc))
	if err != nil {
		t.Fatalf("full profile: %v", err)
	}
	if p.Licence == nil || len(p.Licence.Required) != 2 || len(p.Licence.Accepted) != 3 {
		t.Fatalf("full profile not parsed: %+v", p.Licence)
	}
	if p.Licence.Unknown != "ask" || p.Licence.OnUnresolved != "stop" {
		t.Fatalf("policies wrong: %+v", p.Licence)
	}
}

func TestParseRoutingProfile_UnknownNeverMappedPermissive(t *testing.T) {
	// SECURITY (CWE-116): an unrecognised id is refused, not defaulted to permissive.
	_, err := ParseRoutingProfile([]byte(`{"licence":{"accepted":["mit","Totally-Made-Up-1.0"]}}`))
	if err == nil {
		t.Fatal("unrecognised licence id must be refused")
	}
	if !strings.Contains(err.Error(), "routing profile") {
		t.Fatalf("error should name the profile: %v", err)
	}
}

func TestApplyProfileLane_Intersection(t *testing.T) {
	// SECURITY (CWE-863, NIST AC-3): the engine lane and the licence decision intersect.
	// A node that fails the licence filter is already gone before this runs (plan() does
	// that); this test proves the lane selector itself never widens and that the recorded
	// licence outcome surfaces over a generic capacity answer.
	g := &Gateway{}
	nx := &Node{ModelEngine: "nexus-proxy"}
	ol := &Node{ModelEngine: "ollama"}
	finals := []*Node{nx, ol}

	// No licence, no lane: no-op (behaves exactly as today, page 12 §6).
	kept, refused := g.ApplyProfileLane(finals, &Canon{}, "")
	if len(kept) != 2 || refused != "" {
		t.Fatalf("no-op: kept=%d refused=%q", len(kept), refused)
	}

	// Lane only (no licence constraint): narrows to the named engine, generic refusal.
	kept, refused = g.ApplyProfileLane(finals, &Canon{}, "ollama")
	if len(kept) != 1 || kept[0] != ol || refused != "" {
		t.Fatalf("ollama lane: kept=%d refused=%q", len(kept), refused)
	}

	// Licence constraint active + lane miss: the licence outcome wins over capacity.
	c := &Canon{Licence: &licence.Requirement{Required: []string{"permissive"}}, LicenceOutcome: "node's model licence is not in the request's accepted set"}
	kept, refused = g.ApplyProfileLane([]*Node{nx}, c, "ollama")
	if len(kept) != 0 || refused != c.LicenceOutcome {
		t.Fatalf("licence outcome must surface: kept=%d refused=%q", len(kept), refused)
	}

	// Licence constraint active + lane matches: node kept (licence already filtered by plan).
	kept, refused = g.ApplyProfileLane([]*Node{ol}, c, "ollama")
	if len(kept) != 1 || refused != "" {
		t.Fatalf("matching lane + licence: kept=%d refused=%q", len(kept), refused)
	}
}

func TestRoutingProfile_LicenceBlockMatchesFlowValidator(t *testing.T) {
	// The profile and the flow file share one validator (page 12 §6). A block that the
	// flow accepts must parse as a profile licence; a block the flow rejects must be
	// rejected here too.
	good := `{"licence":{"required":["permissive"],"accepted":["apache-2.0"],"unknown":"stop","deny_use":["train"],"on_unresolved":"ask"}}`
	p, err := ParseRoutingProfile([]byte(good))
	if err != nil {
		t.Fatalf("good block: %v", err)
	}
	// Sanity: the same structure is a valid flow licence block when parsed directly.
	raw := []byte(`{"required":["permissive"],"accepted":["apache-2.0"],"unknown":"stop","deny_use":["train"],"on_unresolved":"ask"}`)
	ls, err := flow.ParseLicenceBlock(raw)
	if err != nil {
		t.Fatalf("flow.ParseLicenceBlock: %v", err)
	}
	if p.Licence.Required[0] != ls.Required[0] || p.Licence.Unknown != ls.Unknown {
		t.Fatalf("profile/flow diverged: profile=%+v flow=%+v", p.Licence, ls)
	}
}
