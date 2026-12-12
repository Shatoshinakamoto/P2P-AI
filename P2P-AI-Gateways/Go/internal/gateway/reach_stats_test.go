package gateway

// reach_stats_test.go — operator statistics of the relay and rendezvous (reach_stats.go). Security cases: counts
// only, hostile field values dropped (CWE-20, CWE-117); per-gateway rows bounded by eviction, never cleared (ADR-053,
// CWE-770); counters saturate (CWE-190); the route is admin-only (NIST AC-6).

import (
	"math"
	"strings"
	"testing"
	"time"
)

func quietStats() (*reachStats, *[]string) {
	s := newReachStats()
	var lines []string
	s.print = func(l string) { lines = append(lines, l) }
	return s, &lines
}

func TestReachStatsCounts(t *testing.T) {
	s, lines := quietStats()
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	s.logf("reach relay kind=register gateway=%s outcome=ok", a)
	s.logf("reach relay kind=dial gateway=%s outcome=ok bytes_up=%d bytes_down=%d ms=%d", a, 100, 2000, 5)
	s.logf("reach relay kind=dial gateway=%s outcome=ok bytes_up=%d bytes_down=%d ms=%d", b, 10, 20, 5)
	s.logf("reach relay kind=dial gateway=%s outcome=refused:rate", a)
	s.logf("reach relay kind=dial gateway=%s outcome=failed:timeout", b)
	s.logf("reach rendezvous kind=connect outcome=refused:rate")
	s.logf("reach relay kind=dial gateway=<script> outcome=ok\x1b[31m bytes_up=x")
	s.logf("unrelated line")
	if len(*lines) != 8 {
		t.Fatalf("every line must still be logged: %d", len(*lines))
	}
	v := s.view("relay")
	if v["bytes_up"] != uint64(110) || v["bytes_down"] != uint64(2020) || v["quota_hits"] != uint64(1) {
		t.Fatalf("relay totals: %v", v)
	}
	rows := v["gateways"].([]Map)
	if len(rows) != 2 || rows[0]["gateway"] != a || rows[0]["ok"] != uint64(1) || rows[0]["refused"] != uint64(1) ||
		rows[1]["failed"] != uint64(1) {
		t.Fatalf("rows: %v", rows)
	}
	ev := v["events"].(Map)
	// The hostile line's outcome is not an allowed word, so it counts as "other" and adds no bytes.
	if ev["dial:ok"] != uint64(2) || ev["register:ok"] != uint64(1) || ev["dial:other"] != uint64(1) {
		t.Fatalf("events: %v", ev)
	}
	for k := range ev {
		if strings.ContainsAny(k, "<>\x1b") {
			t.Fatalf("hostile text kept in a key: %q", k)
		}
	}
	if rv := s.view("rendezvous"); rv["quota_hits"] != uint64(1) {
		t.Fatalf("rendezvous: %v", rv)
	}
}

// SECURITY (ADR-053, CWE-770, CWE-190): bounded rows by eviction, bounded event keys, saturating counters.
func TestReachStatsBounded(t *testing.T) {
	s, _ := quietStats()
	clock := time.Unix(1000, 0)
	s.now = func() time.Time { clock = clock.Add(time.Second); return clock }
	for i := 0; i < reachStatsMaxGateways+10; i++ {
		s.count("reach relay kind=dial gateway=" + strings.Repeat("0", 32) + hex8(i) + " outcome=ok")
	}
	svc := s.services["relay"]
	if len(svc.gateways) > reachStatsMaxGateways || len(svc.gateways) == 0 {
		t.Fatalf("rows %d", len(svc.gateways))
	}
	if _, ok := svc.gateways[strings.Repeat("0", 32)+hex8(reachStatsMaxGateways+9)]; !ok {
		t.Fatal("newest row evicted")
	}
	for i := 0; i < 200; i++ {
		s.count("reach relay kind=k" + strings.Repeat("x", i%20) + " outcome=o" + strings.Repeat("y", i%10))
	}
	if len(svc.events) > reachStatsMaxEvents {
		t.Fatalf("events %d", len(svc.events))
	}
	if satAdd(math.MaxUint64-1, 5) != math.MaxUint64 {
		t.Fatal("no saturation")
	}
}

func hex8(i int) string {
	const d = "0123456789abcdef"
	out := make([]byte, 8)
	for j := 7; j >= 0; j-- {
		out[j] = d[i&15]
		i >>= 4
	}
	return string(out)
}

// The route: null services when off; admin-only.
func TestReachStatsRoute(t *testing.T) {
	e := setup(t, nil)
	r := e.call("GET", "/v1/admin/reach/stats", adminKey, nil)
	if r.status != 200 || r.json["relay_offer"] != nil || r.json["rendezvous"] != nil {
		t.Fatalf("off: %d %v", r.status, r.json)
	}
	if r := e.call("GET", "/v1/admin/reach/stats", e.userKey(-1), nil); r.status != 403 {
		t.Fatalf("user key: %d", r.status)
	}
	e.gw.reachStats, _ = quietStats()
	e.gw.rv = newReachRendezvous(rendezvousConfig{MaxGateways: 7, Logf: e.gw.reachStats.logf})
	e.gw.reachStats.logf("reach rendezvous kind=connect gateway=%s outcome=ok", strings.Repeat("c", 40))
	r = e.call("GET", "/v1/admin/reach/stats", adminKey, nil)
	rv, _ := r.json["rendezvous"].(map[string]any)
	if r.status != 200 || rv == nil || rv["max_gateways"] != 7.0 || rv["registered"] != 0.0 || len(rv["gateways"].([]any)) != 1 {
		t.Fatalf("rendezvous view: %d %v", r.status, r.json)
	}
}
