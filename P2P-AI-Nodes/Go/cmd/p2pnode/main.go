// Command p2pnode: p2pnode --config node.json [--once] [--print-capabilities] [--version]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

func main() { os.Exit(run()) }

func run() int {
	fs := flag.NewFlagSet("p2pnode", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "config file")
	once := fs.Bool("once", false, "run one cycle and exit")
	caps := fs.Bool("print-capabilities", false, "print capabilities and exit")
	ver := fs.Bool("version", false, "print version")
	disc := fs.Bool("discover", false, "list gateways found through the configured discovery directories, ranked by latency, and exit (needs discovery=suggest)")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	if *ver {
		fmt.Println("p2pnode-go " + node.Version)
		return 0
	}
	cfg, err := node.LoadConfig(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if *disc {
		// Suggest mode only: list, never connect (docs/features/node-discovery.md).
		if cfg.Discovery != "suggest" && cfg.Discovery != "auto" {
			fmt.Fprintln(os.Stderr, `discovery is off: set "discovery": "suggest" (or "auto") and "discovery_directories" in the config`)
			return 2
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		list, rejected := node.Discover(ctx, cfg, time.Now, nil, false)
		b, _ := json.MarshalIndent(map[string]any{"gateways": list, "rejected": rejected}, "", " ")
		fmt.Println(string(b))
		return 0
	}
	if cfg.Discovery == "auto" {
		// Opt-in auto mode: choose the lowest-latency open gateway from verified adverts, retrying with a growing pause
		// until one qualifies. Chosen once per start; a restart re-evaluates (docs/features/node-discovery.md).
		wait := 5 * time.Second
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			c2, pick, rerr := node.ResolveAuto(ctx, cfg, time.Now, nil, false)
			cancel()
			if rerr == nil {
				cfg = c2
				fmt.Fprintf(os.Stderr, "discovery: joining gateway %s (%.0f ms, region %q) without a token; this node will be public trust there\n", pick.GatewayID, pick.MedianMS, pick.Region)
				break
			}
			fmt.Fprintf(os.Stderr, "discovery: %v; retrying in %s\n", rerr, wait)
			time.Sleep(wait)
			if wait < 5*time.Minute {
				wait *= 2
			}
		}
	}
	n, err := node.NewNode(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "init error:", err)
		return 2
	}
	// Stops the workspace toolkit (and removes its folder) on every way out, including
	// --print-capabilities; Shutdown is idempotent.
	defer n.Shutdown()
	if *caps {
		b, _ := json.MarshalIndent(n.Capabilities(), "", " ")
		fmt.Println(string(b))
		return 0
	}
	// NODE-SPEC 11: SIGINT and SIGTERM start a graceful shutdown. On Windows Go delivers Ctrl+C and Ctrl+Break as
	// os.Interrupt, and closing the console, logoff and system shutdown as SIGTERM. Run returns after draining the
	// jobs (at most ShutdownGraceS); os.Exit then ends any job still blocked in Ollama.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; n.Shutdown() }()
	return n.Run(*once)
}
