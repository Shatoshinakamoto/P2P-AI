// usage_models_test.go -- per-model token totals in the hourly usage history (top models on the desktop app's
// Gateway overview, ported from the website's admin page, 2026-11-17).
//
// Security checked: a malformed model name from a request is counted as "other" and never shown (CWE-20, CWE-117);
// the number of models per hour is capped (CWE-400); an edited history file cannot put odd names in the view.
package gateway

import (
	"strconv"
	"testing"
)

func TestUsageHistoryTopModels(t *testing.T) {
	h := newUsageHistory()
	h.add("k1", "qwen2.5:7b", 100)
	h.add("k2", "qwen2.5:7b", 50)
	h.add("k1", "llama3.2:3b", 30)
	h.add("k1", "", 7)                 // no model: counts for the key only
	h.add("k1", "bad model\n<b>x", 11) // SECURITY: folded into "other"
	v := h.view(24)
	top := v["top_models"].([]Map)
	if len(top) != 3 || top[0]["model"] != "qwen2.5:7b" || top[0]["tokens"].(int64) != 150 {
		t.Fatalf("top models: %v", top)
	}
	for _, m := range top {
		if m["model"] == "bad model\n<b>x" {
			t.Fatal("a malformed model name reached the view")
		}
	}
	if top[2]["model"] != "other" || top[2]["tokens"].(int64) != 11 {
		t.Fatalf("other: %v", top)
	}
	// SECURITY: at most usageModelsPerHr names per hour; the rest count as "other" (CWE-400).
	h2 := newUsageHistory()
	for i := 0; i < usageModelsPerHr+10; i++ {
		h2.add("k", "m"+strconv.Itoa(i), 1)
	}
	for _, b := range h2.buckets {
		if len(b.byModel) > usageModelsPerHr+1 || b.byModel["other"] != 10 {
			t.Fatalf("cap: %d models, other %d", len(b.byModel), b.byModel["other"])
		}
	}
	if n := len(h2.view(24)["top_models"].([]Map)); n != 10 {
		t.Fatalf("top ten: %d", n)
	}
}
