// main_test.go -- tests of the federation-hub command's setting checks.
package main

import (
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/gateway"
)

// TestHubOnly checks that the command refuses a gateway without the hub and one with execution.
func TestHubOnly(t *testing.T) {
	c := gateway.DefaultConfig()
	if err := hubOnly(c); err == nil {
		t.Fatal("hub off accepted")
	}
	c.FederationHub, c.Exec = "on", "all"
	if err := hubOnly(c); err == nil {
		t.Fatal("GATEWAY_EXEC=all accepted on a hub")
	}
}
