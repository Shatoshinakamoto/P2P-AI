// Command gateway runs the P2P gated gateway peer. Configuration: GATEWAY_* environment variables (see SPEC.md).
package main

import (
	"fmt"
	"log"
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
	// GATEWAY_LOG_FORMAT=json turns every log line into JSON; set it up before anything logs.
	gateway.SetupLogging(cfg)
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
	log.Printf("p2p-gateway listening on %s", cfg.Listen)
	if err := gw.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
