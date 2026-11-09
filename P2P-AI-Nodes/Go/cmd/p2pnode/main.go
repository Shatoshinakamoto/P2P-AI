// Command p2pnode: p2pnode --config node.json [--once] [--print-capabilities] [--version]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/node"
)

func main() { os.Exit(run()) }

func run() int {
	fs := flag.NewFlagSet("p2pnode", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "config file")
	once := fs.Bool("once", false, "run one cycle and exit")
	caps := fs.Bool("print-capabilities", false, "print capabilities and exit")
	ver := fs.Bool("version", false, "print version")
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
