//go:build linux

// Tests for the Linux runner's native-backend helpers (ADR-057, docs/features/native-sandbox.md).
//
// Security: the gateway accepts a linux-native record only from a runner whose platform record
// says os.family linux (runs.go parseSandboxBackend); these tests pin that the record is built
// from the Go runtime alone, with no value taken from the environment (CWE-20).
package main

import (
	"runtime"
	"testing"
)

// TestNativePlatformNamesLinux checks the record a linux-native runner sends with "auto".
func TestNativePlatformNamesLinux(t *testing.T) {
	t.Setenv("P2P_NODE_IMAGE_NAME", "spoofed")
	rec := nativePlatform()
	osRec, _ := rec["os"].(map[string]any)
	if rec["capabilities_version"] != 1 || osRec["family"] != "linux" || osRec["arch"] != runtime.GOARCH {
		t.Fatalf("record = %v", rec)
	}
	if img, _ := rec["image"].(map[string]any); img["name"] != "p2p-sandbox-native" {
		t.Fatalf("image = %v", rec["image"])
	}
}
