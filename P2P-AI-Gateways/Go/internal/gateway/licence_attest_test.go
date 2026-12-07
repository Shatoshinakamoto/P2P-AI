package gateway

// licence_attest_test.go -- LIC-7b: a licence report fills a model's MISSING catalogue licence only when it comes,
// fresh, from a node on GATEWAY_LICENCE_ATTESTERS and is bound to the catalogue's pinned digest. Uses the fake
// attached node of node_attach_test.go. SECURITY cases: other nodes, unpinned models, conflicts, `unknown`, a
// declared catalogue licence (always wins), and the start-up checks of the setting (CWE-345, CWE-494, CWE-863).

import (
	"strings"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// attestInfo is honestInfo plus a NEXUS licence hint naming id.
func attestInfo(id string) Map {
	r := honestInfo()
	r["model_info"].(Map)["licence_hint"] = Map{"id": id, "source": "model_card"}
	return r
}

// attestSetup attaches one model_info node under a catalogue whose entry for "m" pins digA; trusted says whether
// the node's peer id is on GATEWAY_LICENCE_ATTESTERS (otherwise another id is).
func attestSetup(t *testing.T, catalogue string, reply Map, trusted bool) (*attachEnv, *infoNode) {
	t.Helper()
	cat := writeCatalog(t, catalogue)
	ae := setupAttach(t, func(c *Config) { c.ModelCatalogFile = cat })
	f := newFakeNode(t, ae)
	in := &infoNode{f: f, reply: reply}
	f.onCmd = in.handle
	f.extraCaps = Map{"features": []any{"model_info_v1"}}
	// Set before the node attaches, so no goroutine reads the list while it changes.
	if trusted {
		ae.gw.Cfg.LicenceAttesters = []string{f.peer}
	} else {
		ae.gw.Cfg.LicenceAttesters = []string{strings.Repeat("b", 40)}
	}
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	waitFor(t, func() bool { return len(attachedNodes(ae.gw)) == 1 }, "node routed")
	return ae, in
}

func mitOnly() *Canon {
	req := licence.Requirement{MaxEntries: 8}
	return &Canon{Model: "m", Licence: &req, LicenceAccepted: licence.Accepted{Licences: []string{"mit"}, MaxEntries: 8}}
}

const unlicensedCatalogue = `{"version":1,"models":[{"name":"m","digest":"sha256:` + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + `"}]}`

// TestLicenceAttestationFillsMissingLicence: first request unknown (fail closed) and a collection starts; once the
// trusted node answered, the model routes under its attested licence, and the audit trail names the node.
func TestLicenceAttestationFillsMissingLicence(t *testing.T) {
	ae, in := attestSetup(t, unlicensedCatalogue, attestInfo("mit"), true)
	g := ae.gw
	n := attachedNodes(g)[0]
	if r := g.licenceReasonLocked(mitOnly(), n); r == "" {
		t.Fatal("no attestation yet: the model must be unknown, not routed")
	}
	waitFor(t, func() bool { return g.attestedLicence("m") == "mit" }, "attestation recorded")
	if r := g.licenceReasonLocked(mitOnly(), n); r != "" {
		t.Fatalf("attested mit, accepted mit: refused %q", r)
	}
	if in.count() != 1 {
		t.Fatalf("model_info commands = %d", in.count())
	}
	ev, _ := g.auditView(50)
	found := false
	for _, e := range ev {
		if e.Kind == "licence" && e.Path == "licence-attested:mit" && e.Subject == n.attachPeer {
			found = true
		}
	}
	if !found {
		t.Fatal("attestation not in the audit trail")
	}
	// A request that accepts only apache-2.0 is still refused: the attestation names mit.
	req := licence.Requirement{MaxEntries: 8}
	c := &Canon{Model: "m", Licence: &req, LicenceAccepted: licence.Accepted{Licences: []string{"apache-2.0"}, MaxEntries: 8}}
	if g.licenceReasonLocked(c, n) == "" {
		t.Fatal("attested licence outside the accepted set must be refused")
	}
}

// TestLicenceAttestationOnlyFromListedNodes: a node not on the list is never asked for an attestation, and its
// /api/show answer (shown as advisory) never routes.
func TestLicenceAttestationOnlyFromListedNodes(t *testing.T) {
	ae, in := attestSetup(t, unlicensedCatalogue, attestInfo("mit"), false)
	g := ae.gw
	n := attachedNodes(g)[0]
	if g.licenceReasonLocked(mitOnly(), n) == "" {
		t.Fatal("unlisted node: must stay unknown")
	}
	r := ae.call("POST", "/api/show", ae.userKey(-1), Map{"model": "m"})
	adv, _ := r.json["licence_advisory"].(Map)
	if adv == nil || adv["routes"] != false {
		t.Fatalf("advisory = %#v", r.json["licence_advisory"])
	}
	time.Sleep(200 * time.Millisecond)
	if g.attestedLicence("m") != "" || g.licenceReasonLocked(mitOnly(), n) == "" {
		t.Fatal("an unlisted node's report must never route")
	}
	if in.count() != 1 {
		t.Fatalf("only the /api/show command may reach the node, got %d", in.count())
	}
}

// TestLicenceAttestationCatalogueWins: a declared catalogue licence is never replaced by an attestation.
func TestLicenceAttestationCatalogueWins(t *testing.T) {
	ae, in := attestSetup(t, `{"version":1,"models":[{"name":"m","digest":"sha256:`+digA+`","licence":"cc-by-nc-4.0"}]}`, attestInfo("mit"), true)
	g := ae.gw
	n := attachedNodes(g)[0]
	if g.licenceReasonLocked(mitOnly(), n) == "" {
		t.Fatal("catalogue says cc-by-nc-4.0: a mit-only request must be refused")
	}
	time.Sleep(200 * time.Millisecond)
	if in.count() != 0 {
		t.Fatal("a declared licence needs no attestation, so no node is asked")
	}
}

// TestRecordLicenceAttestationRules: unit checks of every condition (pin, digest, peer, id, conflict).
func TestRecordLicenceAttestationRules(t *testing.T) {
	cat, err := parseModelCatalog([]byte(unlicensedCatalogue))
	if err != nil {
		t.Fatal(err)
	}
	peer := strings.Repeat("c", 40)
	g := &Gateway{Reg: &Registry{catalog: cat}}
	g.Cfg.LicenceAttesters = []string{peer}
	pin := pinOf(g, "m")
	adv := func(id string, conflict bool) Map {
		a := Map{"id": id, "routes": false}
		if conflict {
			a["conflict"] = true
		}
		return Map{"licence_advisory": a}
	}
	for name, call := range map[string]func(){
		"unpinned":    func() { g.recordLicenceAttestation("m", "", pin, peer, adv("mit", false)) },
		"digest":      func() { g.recordLicenceAttestation("m", pin, strings.Repeat("d", 64), peer, adv("mit", false)) },
		"other peer":  func() { g.recordLicenceAttestation("m", pin, pin, strings.Repeat("e", 40), adv("mit", false)) },
		"unknown":     func() { g.recordLicenceAttestation("m", pin, pin, peer, adv("unknown", false)) },
		"composite":   func() { g.recordLicenceAttestation("m", pin, pin, peer, adv("composite", false)) },
		"conflict":    func() { g.recordLicenceAttestation("m", pin, pin, peer, adv("mit", true)) },
		"no advisory": func() { g.recordLicenceAttestation("m", pin, pin, peer, Map{}) },
		"not an id":   func() { g.recordLicenceAttestation("m", pin, pin, peer, adv("MIT License", false)) },
	} {
		call()
		if got := g.attestedLicence("m"); got != "" {
			t.Fatalf("%s: recorded %q", name, got)
		}
	}
	g.recordLicenceAttestation("m", pin, pin, peer, adv("mit", false))
	if g.attestedLicence("m") != "mit" {
		t.Fatal("a valid attestation must be recorded")
	}
	// Expired attestations do not count.
	g.licenceAttest.mu.Lock()
	a := g.licenceAttest.byDigest[pin]
	a.At = time.Now().Add(-licenceAttestTTL - time.Minute)
	g.licenceAttest.byDigest[pin] = a
	g.licenceAttest.mu.Unlock()
	if g.attestedLicence("m") != "" {
		t.Fatal("an expired attestation must not count")
	}
	// Off when the list is empty.
	g.Cfg.LicenceAttesters = nil
	g.recordLicenceAttestation("m", pin, pin, peer, adv("mit", false))
	if g.attestedLicence("m") != "" {
		t.Fatal("no attesters configured: nothing may count")
	}
}

// TestLicenceAttestersConfig: the setting is checked at start-up (CWE-20).
func TestLicenceAttestersConfig(t *testing.T) {
	good := DefaultConfig()
	good.AdminKey = adminKey
	good.LicenceAttesters = []string{strings.Repeat("a", 40)}
	if err := good.validateRules(); err != nil {
		t.Fatalf("good list refused: %v", err)
	}
	for name, list := range map[string][]string{
		"short":   {strings.Repeat("a", 39)},
		"not hex": {strings.Repeat("z", 40)},
		"too many": func() []string {
			l := make([]string, licenceAttestMaxPeers+1)
			for i := range l {
				l[i] = strings.Repeat("a", 40)
			}
			return l
		}(),
	} {
		c := good
		c.LicenceAttesters = list
		if c.validateRules() == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}
