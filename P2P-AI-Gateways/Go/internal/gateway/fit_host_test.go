// fit_host_test.go - NR-15 host bandwidth budget (fit_host.go): nodes on one machine share their in-flight work in
// the predicted completion time; a host id is bound to the sign-in address, so it cannot be used to slow a node on
// another address; malformed ids are ignored (CWE-20).
package gateway

import (
	"strings"
	"testing"
	"time"
)

func TestFitHostIDAndKey(t *testing.T) {
	good := strings.Repeat("ab", 16)
	if fitHostID(map[string]any{"host": good}) != good {
		t.Fatal("valid id refused")
	}
	for _, bad := range []any{"short", strings.Repeat("A", 32), strings.Repeat("g", 32), strings.Repeat("a", 65), 7, nil} {
		if fitHostID(map[string]any{"host": bad}) != "" {
			t.Fatalf("bad id accepted: %v", bad)
		}
	}
	if fitHostKey(good, "") != "" || fitHostKey("", "192.0.2.1") != "" {
		t.Fatal("key without both parts")
	}
	if fitHostKey(good, "192.0.2.1") == fitHostKey(good, "192.0.2.2") || fitHostKey(good, "192.0.2.1") != fitHostKey(good, "192.0.2.1") {
		t.Fatal("key must bind the address")
	}
	// Neither part appears in the key (CWE-200).
	if k := fitHostKey(good, "192.0.2.1"); strings.Contains(k, good) || strings.Contains(k, "192") {
		t.Fatal("key leaks its parts")
	}
}

func TestFitHostBudgetReorders(t *testing.T) {
	card := func(tps float64) *fitCard { return &fitCard{Models: map[string]fitClaim{"m": {DecodeTPS: tps}}} }
	fast, sibling, other := mk("fast", "mid"), mk("sibling", "mid"), mk("other", "mid")
	fast.Fit, sibling.Fit, other.Fit = card(100), card(100), card(60)
	host := fitHostKey(strings.Repeat("ab", 16), "198.51.100.7")
	fast.FitHost, sibling.FitHost = host, host
	sibling.Inflight = 3
	nodes := map[string]*Node{"fast": fast, "sibling": sibling, "other": other}
	// Without the host budget the fast node wins; with it, the 3 jobs on its machine make it slower than "other".
	if got := fabNames(fitOrder([]*Node{fast, other}, "m", 0, 256, nil)); got != "fast,other" {
		t.Fatalf("no budget: %s", got)
	}
	if got := fabNames(fitOrder([]*Node{fast, other}, "m", 0, 256, fitHostInflight(nodes))); got != "other,fast" {
		t.Fatalf("host budget: %s", got)
	}
	// A claim from another address does not join the host: "fast" is not slowed by it.
	liar := mk("liar", "mid")
	liar.Fit, liar.Inflight = card(100), 50
	liar.FitHost = fitHostKey(strings.Repeat("ab", 16), "203.0.113.9")
	nodes["liar"] = liar
	sibling.Inflight = 0
	if got := fabNames(fitOrder([]*Node{fast, other}, "m", 0, 256, fitHostInflight(nodes))); got != "fast,other" {
		t.Fatalf("another address joined the host: %s", got)
	}
}

func TestFitHostFromAttachedCapabilities(t *testing.T) {
	ae := setupAttach(t, nil)
	n := newFakeNode(t, ae)
	n.extraCaps = Map{"fit_card": Map{"models": []Map{{"model": "m", "decode_tps": 50.0}}, "host": strings.Repeat("cd", 16)}}
	n.attach(enroll)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		for _, x := range attachedNodes(ae.gw) {
			ae.gw.Reg.mu.Lock()
			h, fit := x.FitHost, x.Fit
			ae.gw.Reg.mu.Unlock()
			if fit != nil {
				if h == "" || h != fitHostKey(strings.Repeat("cd", 16), "127.0.0.1") {
					t.Fatalf("host key %q", h)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("node with a fit card never registered")
}
