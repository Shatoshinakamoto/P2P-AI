// Command gateway runs the P2P gated gateway peer. Configuration: GATEWAY_* environment variables (see SPEC.md).
// The body lives in package gatewayrun (ADR-051 RS-1) so a private build can run the same gateway with extensions;
// this public command registers none.
package main

import (
	"os"

	"github.com/p2p-network-gpu/p2p-ai-gateway/gatewayrun"
)

func main() {
	os.Exit(gatewayrun.Main("p2p-gateway"))
}
