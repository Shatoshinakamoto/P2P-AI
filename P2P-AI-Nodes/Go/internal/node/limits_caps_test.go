package node

// limits_caps_test.go -- the node reports its own job limits in its capabilities (NODE-SPEC 7), so the gateway sends
// no more work than it would accept.

import "testing"

func TestCapabilitiesReportTheJobLimits(t *testing.T) {
	_, _, n := setup(t)
	n.Cfg.MaxConcurrentJobs, n.Cfg.RateLimitPerMin = 3, 90
	l, ok := n.Capabilities()["limits"].(map[string]any)
	if !ok || l["max_concurrent_jobs"] != 3 || l["rate_limit_per_min"] != 90 {
		t.Fatalf("limits = %#v", n.Capabilities()["limits"])
	}
}
