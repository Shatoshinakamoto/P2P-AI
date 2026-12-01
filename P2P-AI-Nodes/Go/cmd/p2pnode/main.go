// Command p2pnode: p2pnode --config node.json [--once] [--print-capabilities] [--version]
//
//	p2pnode --keygen FILE   create the node identity key in FILE once (owner-only, keyfile*.go) or read the
//	                        existing one, print the node's peer id and exit. The volunteer setup uses it to name
//	                        the gateway's own tools node (GATEWAY_LOCAL_TOOL_PEERS, ADR-037 P3) before it starts.
//	                        Only the public peer id is printed, never the key (CWE-532).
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
	keygen := fs.String("keygen", "", "create (or read) the identity key in this file, print the peer id and exit")
	disc := fs.Bool("discover", false, "list gateways found through the configured discovery directories, ranked by latency, and exit (needs discovery=suggest)")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	if *ver {
		fmt.Println("p2pnode-go " + node.Version)
		return 0
	}
	if *keygen != "" {
		// SECURITY: the same file checks as a normal start (permissions, no links, size; keyfile*.go).
		id, err := node.LoadOrCreateIdentity(*keygen)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Println(id.PeerID)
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
	auto := cfg.Discovery == "auto"
	base := cfg // the config as written (no gateway yet): every re-selection starts from it
	currentID := ""
	if auto {
		var ok bool
		if cfg, currentID, ok = pickGateway(base, nil); !ok {
			return 1
		}
	}
	stop := make(chan struct{}) // closed by SIGINT/SIGTERM: the process is ending, not switching gateways
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; close(stop) }()
	for {
		n, err := node.NewNode(cfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, "init error:", err)
			return 2
		}
		if *caps {
			b, _ := json.MarshalIndent(n.Capabilities(), "", " ")
			fmt.Println(string(b))
			n.Shutdown()
			return 0
		}
		switched := make(chan struct{})
		runDone := make(chan struct{})
		if auto && !*once {
			// Re-check the discovery directories every reselectEvery; a clearly better open gateway (or the loss of the
			// current one) drains this node gracefully and joins the better one. Same hysteresis as the first choice.
			go func(cur string) {
				t := time.NewTicker(reselectEvery)
				defer t.Stop()
				for {
					select {
					case <-runDone:
						return
					case <-stop:
						return
					case <-t.C:
						ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
						_, pick, changed, rerr := node.ReselectAuto(ctx, base, cur, time.Now, nil, false)
						cancel()
						if rerr == nil && changed {
							fmt.Fprintf(os.Stderr, "discovery: switching to gateway %s (%.0f ms)\n", pick.GatewayID, pick.MedianMS)
							close(switched)
							n.Shutdown()
							return
						}
					}
				}
			}(currentID)
		}
		go func() {
			select {
			case <-stop:
				n.Shutdown()
			case <-runDone:
			}
		}()
		code := n.Run(*once)
		close(runDone)
		n.Shutdown() // stops the workspace toolkit and removes its folder; idempotent
		select {
		case <-switched:
			var ok bool // the watcher already applied the hysteresis rule
			if cfg, currentID, ok = pickGateway(base, stop); !ok {
				return 0
			}
			continue
		default:
			return code
		}
	}
}

// reselectEvery is how often an auto-mode node looks at the discovery directories again.
const reselectEvery = 15 * time.Minute

// pickGateway returns base with the best open gateway filled in, retrying with a growing pause until one qualifies, and that
// gateway's advert id.
func pickGateway(base node.Config, stop <-chan struct{}) (node.Config, string, bool) {
	wait := 5 * time.Second
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		c2, pick, _, rerr := node.ReselectAuto(ctx, base, "", time.Now, nil, false)
		cancel()
		if rerr == nil {
			fmt.Fprintf(os.Stderr, "discovery: joining gateway %s (%.0f ms, region %q) without a token; this node will be public trust there\n", pick.GatewayID, pick.MedianMS, pick.Region)
			return c2, pick.GatewayID, true
		}
		fmt.Fprintf(os.Stderr, "discovery: %v; retrying in %s\n", rerr, wait)
		select { // a SIGINT/SIGTERM during the pause ends the process
		case <-stop:
			return base, "", false
		case <-time.After(wait):
		}
		if wait < 5*time.Minute {
			wait *= 2
		}
	}
}
