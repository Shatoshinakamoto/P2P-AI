package node

// shared_backend_test.go -- a node on a shared backend (the host Ollama behind ollama-guard) sees only the
// models it may serve. Found by the PC setup.ps1 check on 2026-11-12: the host's own loaded model was advertised
// to the gateway, blocked auto_load and could be unloaded by Reconcile.
//
// Security: the node must not advertise or touch models outside allowed_models (CWE-200, NIST AC-3, CM-7).

import "testing"

func TestSharedBackendOtherModelsAreInvisible(t *testing.T) {
	_, ol, n := setup(t)
	n.Cfg.AllowedModels = []string{"llama3.2:1b"}
	n.Cfg.AutoLoad = true
	n.Cfg.MaxLoadedModels = 1
	// The PC owner loaded a model of their own on the shared Ollama.
	ol.mu.Lock()
	ol.Loaded["qwen2.5:7b"] = true
	ol.mu.Unlock()

	if got := n.loaded(); len(got) != 0 {
		t.Fatalf("loaded() shows models the node may not serve: %+v", got)
	}
	for _, m := range n.Capabilities()["loaded"].([]map[string]any) {
		if m["name"] == "qwen2.5:7b" {
			t.Fatal("capabilities advertise the owner's own model")
		}
	}
	// Installed models are listed only when the node may serve them (CWE-200).
	for _, name := range n.Capabilities()["models"].([]string) {
		if name != "llama3.2:1b" {
			t.Fatalf("capabilities list an installed model the node may not serve: %s", name)
		}
	}
	// auto_load is not blocked by the owner's model: the allowed model gets loaded.
	cycle(t, n)
	waitFor(t, func() bool { ol.mu.Lock(); defer ol.mu.Unlock(); return ol.Loaded["llama3.2:1b"] })
	n.wg.Wait()
	// Reconcile keeps the node under max_loaded_models without unloading the owner's model.
	n.Reconcile()
	ol.mu.Lock()
	defer ol.mu.Unlock()
	if !ol.Loaded["qwen2.5:7b"] {
		t.Fatal("Reconcile unloaded a model the node does not own")
	}
	if !ol.Loaded["llama3.2:1b"] {
		t.Fatal("the node's own model was unloaded")
	}
}
