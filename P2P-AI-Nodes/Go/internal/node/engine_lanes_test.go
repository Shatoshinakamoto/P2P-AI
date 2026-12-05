package node

// engine_lanes_test.go — tests for the `engines` capabilities list (engine_lanes.go), including hostile handshake
// feature words (CWE-20, CWE-117).

import (
	"strings"
	"testing"
)

func TestEnginesWireOllamaOnly(t *testing.T) {
	got := enginesWire(ModelEngineOllama, nil)
	if len(got) != 1 || got[0]["kind"] != "ollama" {
		t.Fatalf("ollama: %v", got)
	}
}

func TestEnginesWireProxyFiltersFeatures(t *testing.T) {
	feats := []string{"toolcards", "airlock", "BAD", "x\nlog", strings.Repeat("a", 40)}
	for i := 0; i < 30; i++ {
		feats = append(feats, "f"+strings.Repeat("x", i%5))
	}
	got := enginesWire(ModelEngineNexusProxy, &NexusInfo{Features: feats})
	if len(got) != 2 || got[1]["kind"] != "nexus-proxy" || got[1]["front_of"] != "ollama" {
		t.Fatalf("proxy: %v", got)
	}
	fs := got[1]["features"].([]string)
	if len(fs) != maxLaneFeatures || fs[0] != "toolcards" || fs[1] != "airlock" {
		t.Fatalf("features: %v", fs)
	}
	for _, f := range fs {
		if !laneFeatureRe.MatchString(f) {
			t.Fatalf("unfiltered feature %q", f)
		}
	}
	// No native lane is ever sent before ADR-038 E4.
	for _, l := range got {
		if l["kind"] == "nexus-native" || l["kind"] == "nexus-swarm" {
			t.Fatal("native lane advertised")
		}
	}
}
