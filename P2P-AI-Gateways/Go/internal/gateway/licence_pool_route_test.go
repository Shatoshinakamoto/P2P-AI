package gateway

// licence_pool_route_test.go -- LIC-10: the licence filter leaves out OPTIONAL manifest units only when
// GATEWAY_LICENCE_POOLS is on AND the node lists licence_pool_v1, and the node body then carries the exclusion.
// SECURITY: everything else keeps the strict D31 rule (every unit required, CWE-863).

import (
	"reflect"
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

func TestLicencePoolRouting(t *testing.T) {
	cat, err := parseModelCatalog([]byte(`{"version":1,"models":[{"name":"mix:1b","digest":"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","licence":"apache-2.0",
		"manifest":[{"id":"backbone","declared":"apache-2.0","scope":"model"},
		            {"id":"nc-expert","declared":"cc-by-nc-4.0","scope":"merged-component","optional":true}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	mk := func(pools bool) *Gateway {
		g := &Gateway{Reg: &Registry{catalog: cat}}
		g.Cfg.LicencePools = pools
		return g
	}
	req := licence.Requirement{MaxEntries: 8}
	acc := licence.Accepted{Licences: []string{"apache-2.0", "mit"}, MaxEntries: 8}
	canon := func() *Canon { return &Canon{Model: "mix:1b", Licence: &req, LicenceAccepted: acc} }
	poolNode := &Node{Name: "nexus", LicencePools: true}
	plainNode := &Node{Name: "ollama"}

	// Pools off: both nodes refused with the pool-denied reason (strict D31).
	c := canon()
	if r := mk(false).licenceReasonLocked(c, poolNode); r == "" || licenceErrorCode(r) != "licence_pool_denied" {
		t.Fatalf("pools off: reason %q", r)
	}
	if len(c.LicencePoolExclude) != 0 {
		t.Fatalf("pools off must not exclude: %v", c.LicencePoolExclude)
	}
	// Pools on: the pool node routes with the NC unit left out; the plain node is still refused.
	g := mk(true)
	c = canon()
	if r := g.licenceReasonLocked(c, plainNode); r == "" {
		t.Fatal("a node without licence_pool_v1 must stay refused")
	}
	if r := g.licenceReasonLocked(c, poolNode); r != "" {
		t.Fatalf("pool node refused: %q", r)
	}
	if !reflect.DeepEqual(c.LicencePoolExclude, []string{"nc-expert"}) {
		t.Fatalf("exclude = %v", c.LicencePoolExclude)
	}
	b := c.nodeBody(nil, false, nil, Map{})
	lp, _ := b["licence_pool"].(Map)
	if lp == nil || !reflect.DeepEqual(lp["exclude"], []string{"nc-expert"}) {
		t.Fatalf("node body licence_pool = %#v", b["licence_pool"])
	}
	// A request that accepts the NC licence too needs no pool and sends none.
	acc2 := licence.Accepted{Licences: []string{"apache-2.0", "cc-by-nc-4.0"}, MaxEntries: 8}
	c = &Canon{Model: "mix:1b", Licence: &req, LicenceAccepted: acc2}
	if r := g.licenceReasonLocked(c, poolNode); r != "" || len(c.LicencePoolExclude) != 0 {
		t.Fatalf("full fit: %q %v", r, c.LicencePoolExclude)
	}
	if _, has := c.nodeBody(nil, false, nil, Map{})["licence_pool"]; has {
		t.Fatal("no exclusion must mean no licence_pool key")
	}
}
