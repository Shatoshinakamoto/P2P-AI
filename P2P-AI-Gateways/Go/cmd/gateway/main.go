// Command gateway runs the P2P gated gateway peer. Configuration: GATEWAY_* environment variables (see SPEC.md).
package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/gateway"
)

func main() {
	cfg, err := gateway.ConfigFromOS()
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration error:", err)
		os.Exit(2)
	}
	gw := gateway.New(cfg)
	if err := gw.InitErr(); err != nil {
		fmt.Fprintln(os.Stderr, "startup error:", err)
		os.Exit(1)
	}
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM)
		<-c
		gw.Close()
	}()
	fmt.Printf("p2p-gateway listening on %s\n", cfg.Listen)
	if err := gw.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
