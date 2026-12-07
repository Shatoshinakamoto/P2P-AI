package gateway

// fit_routing_test.go — NR-15 (fit_routing.go): strict card parsing, ordering by predicted completion time inside a
// tier only, the gateway's measurement replacing and discounting cards, off by default, and the admin view keeping
// claimed and measured rates apart.

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func card(entries ...Map) Map {
	list := []any{}
	for _, e := range entries {
		list = append(list, map[string]any(e))
	}
	return Map{"models": list}
}

func TestParseFitCardStrict(t *testing.T) {
	ok := parseFitCard(map[string]any(card(Map{"model": "m", "decode_tps": 30.0, "prefill_tps": 900.0})))
	if ok == nil || ok.Models["m"].DecodeTPS != 30 || ok.Models["m"].PrefillTPS != 900 {
		t.Fatalf("valid card: %+v", ok)
	}
	many := []Map{}
	for i := 0; i < fitMaxModels+1; i++ {
		many = append(many, Map{"model": strings.Repeat("m", i+1), "decode_tps": 1.0})
	}
	for name, v := range map[string]any{
		"not an object":  "x",
		"no models":      map[string]any{},
		"too many":       map[string]any(card(many...)),
		"zero decode":    map[string]any(card(Map{"model": "m", "decode_tps": 0.0})),
		"huge decode":    map[string]any(card(Map{"model": "m", "decode_tps": 1e9})),
		"string decode":  map[string]any(card(Map{"model": "m", "decode_tps": "30"})),
		"bad prefill":    map[string]any(card(Map{"model": "m", "decode_tps": 3.0, "prefill_tps": -1.0})),
		"extra field":    map[string]any(card(Map{"model": "m", "decode_tps": 3.0, "measured": true})),
		"long name":      map[string]any(card(Map{"model": strings.Repeat("x", 201), "decode_tps": 3.0})),
		"one bad of two": map[string]any(card(Map{"model": "a", "decode_tps": 3.0}, Map{"model": "b"})),
	} {
		if parseFitCard(v) != nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestFitOrderMeasurementsDecide(t *testing.T) {
	fast, slow, blank, other := mk("fast", "mid"), mk("slow", "mid"), mk("blank", "mid"), mk("other", "apex")
	fast.Fit = parseFitCard(map[string]any(card(Map{"model": "m", "decode_tps": 50.0})))
	slow.Fit = parseFitCard(map[string]any(card(Map{"model": "m", "decode_tps": 20.0})))
	finals := []*Node{slow, blank, fast, other}
	if got := fabNames(fitOrder(finals, "m", 100, 256, nil)); got != "fast,blank,slow,other" {
		t.Fatalf("card order (blank gets the median, tiers kept): %s", got)
	}
	// The first timed job undercuts fast's claim by more than 20 %: the card is discounted at once.
	fitObserveLocked(fast, "m", 10)
	if _, _, src, disc := fitRates(fast, "m"); src != "measured" || !disc {
		t.Fatalf("discount: %s %v", src, disc)
	}
	if got := fabNames(fitOrder(finals, "m", 100, 256, nil)); got != "slow,blank,fast,other" {
		t.Fatalf("after the discount: %s", got)
	}
	// A card that holds up stays in use until three measurements; then the gateway's own rate decides.
	slow.Inflight = 0
	fitObserveLocked(slow, "m", 19)
	if d, _, src, _ := fitRates(slow, "m"); src != "card" || d != 20 {
		t.Fatalf("one honest sample keeps the card: %s %v", src, d)
	}
	fitObserveLocked(slow, "m", 19)
	fitObserveLocked(slow, "m", 19)
	if d, _, src, _ := fitRates(slow, "m"); src != "measured" || d < 18.9 || d > 19.1 {
		t.Fatalf("three samples decide: %s %v", src, d)
	}
	// Queue: work in flight pushes a node back.
	slow.Inflight = 5
	if got := fabNames(fitOrder([]*Node{slow, fast}, "m", 0, 256, nil)); got != "fast,slow" {
		t.Fatalf("inflight: %s", got)
	}
	// Unknown everywhere: order untouched.
	if got := fabNames(fitOrder([]*Node{mk("a", "mid"), mk("b", "mid")}, "m", 0, 256, nil)); got != "a,b" {
		t.Fatalf("no rates: %s", got)
	}
}

func TestFitRouteOffAndAdminView(t *testing.T) {
	g := &Gateway{Cfg: DefaultConfig()}
	g.Reg = NewRegistry(g.Cfg.Clusters, 30, func() float64 { return 1 })
	a, b := mk("a", "mid"), mk("b", "mid")
	a.Fit = parseFitCard(map[string]any(card(Map{"model": "m", "decode_tps": 9.0})))
	b.Fit = parseFitCard(map[string]any(card(Map{"model": "m", "decode_tps": 99.0})))
	c := &Canon{Model: "m", Messages: []Map{{"role": "user", "content": "hi"}}}
	if got := fabNames(g.fitRoute(c, []*Node{a, b})); got != "a,b" {
		t.Fatalf("off must not reorder: %s", got)
	}
	g.Cfg.Fabric.FitRouting = "on"
	if err := g.Cfg.Fabric.validate(); err != nil {
		t.Fatal(err)
	}
	if got := fabNames(g.fitRoute(c, []*Node{a, b})); got != "b,a" {
		t.Fatalf("on: %s", got)
	}
	g.Reg.Nodes = map[string]*Node{"b": b}
	fitObserveLocked(b, "m", 40)
	w := httptest.NewRecorder()
	if e := g.handleFitView(w, httptest.NewRequest("GET", "/v1/admin/fit", nil)); e != nil {
		t.Fatal(e.msg)
	}
	var v struct {
		Nodes []struct {
			Models []map[string]any `json:"models"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || len(v.Nodes) != 1 {
		t.Fatalf("view: %v %s", err, w.Body.String())
	}
	row := v.Nodes[0].Models[0]
	// Claimed and measured stay apart; the discounted card is labelled, never shown as measured (P2P-AI/08).
	if row["claimed_decode_tps"] != 99.0 || row["measured_decode_tps"] != 40.0 || row["source"] != "measured" ||
		row["discounted"] != true {
		t.Fatalf("row: %v", row)
	}
	e := setup(t, nil)
	if r := e.call("GET", "/v1/admin/fit", e.userKey(-1), nil); r.status != 403 {
		t.Fatalf("user key: %d", r.status)
	}
}
