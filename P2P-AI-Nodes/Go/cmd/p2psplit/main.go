// Command p2psplit is the split helper: it runs one big model across two GPUs of this computer as a split session
// of the volunteer gateway in the same setup folder (docs/commands/p2psplit.md, docs/features/split-sessions.md).
//
//	p2psplit init  --setup DIR --model FILE.gguf [--split K] [--backend vulkan] [--head-gpu 0] [--tail-gpu 1] ...
//	p2psplit run   --setup DIR [--bin DIR]
//	p2psplit check --setup DIR [--bin DIR]
//	p2psplit version
//
// The desktop app's "Split a big model across my GPUs" checkbox runs init through setup.sh (--split-model) and
// then keeps `run` going while the app is open.
//
// Inputs / trust boundaries: flags (validated in internal/splitlocal with allow-lists, CWE-20); the setup folder
// (the operator's own); the model file (untrusted, pinned by SHA-256).
// Security: refuses root (CWE-250); no shell (CWE-78); every secret file owner-only (CWE-732); errors name the
// problem, never a secret (CWE-532, CWE-209).
// Dependencies: Go standard library and this module's internal/splitlocal.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/splitlocal"
)

const version = "0.1.0"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run is main without os.Exit. Exit codes: 0 ok, 1 runtime failure, 2 usage or setup problem.
func run(args []string, stdout, stderr io.Writer) int {
	// SECURITY: nothing here needs privilege (CWE-250). Geteuid is -1 on Windows.
	if os.Geteuid() == 0 && os.Getenv("P2PSPLIT_TEST_ALLOW_ROOT") != "1" {
		fmt.Fprintln(stderr, "p2psplit: refusing to run as root")
		return 2
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: p2psplit init|run|check --setup DIR [flags] | p2psplit version")
		return 2
	}
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	setup := fs.String("setup", "", "the setup folder (deploy/volunteer after setup.sh)")
	self, _ := os.Executable()
	bin := fs.String("bin", filepath.Dir(self), "folder with p2pshard, p2p_stage_head and p2p_stage_worker (and nexus-runtime for the NEXUS engine)")
	// ADR-038 E5: stage engine. init stores it; run and check may override it for one run.
	engine := fs.String("engine", "", "stage engine: auto (NEXUS when usable, else C++), cpp or nexus")
	switch cmd {
	case "version", "--version":
		fmt.Fprintln(stdout, "p2psplit", version)
		return 0
	case "init":
		o := splitlocal.InitOptions{}
		fs.StringVar(&o.Model, "model", "", "the GGUF model file (required)")
		fs.StringVar(&o.ModelName, "name", "", "model name clients ask for (default: file name + \":split\")")
		fs.StringVar(&o.SHA256, "model-sha256", "", "the file's SHA-256 when already known (skips hashing)")
		fs.IntVar(&o.Split, "split", 0, "first tail layer (default: 70% of the layers on the head)")
		fs.StringVar(&o.Backend, "backend", "vulkan", "cpu, vulkan, rocm, hip, cuda or metal")
		fs.IntVar(&o.HeadGPU, "head-gpu", 0, "GPU index of the head (the bigger card)")
		tail := fs.Int("tail-gpu", 1, "GPU index of the tail")
		fs.IntVar(&o.NCtx, "n-ctx", 4096, "context size, 16-32768")
		fs.StringVar(&o.Listen, "listen", "", "head node address (default 127.0.0.1:11500, docker0 on Linux)")
		fs.IntVar(&o.TailPort, "tail-port", 7400, "tail stage port on 127.0.0.1")
		fs.IntVar(&o.MaxTokens, "max-new-tokens", 512, "upper bound per answer, 1-4096")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 || *setup == "" || o.Model == "" {
			fmt.Fprintln(stderr, "p2psplit init: --setup DIR and --model FILE are required")
			return 2
		}
		o.SetupDir, o.TailGPU, o.TailSet, o.Engine = *setup, *tail, true, *engine
		s, err := splitlocal.Init(o)
		if err != nil {
			fmt.Fprintln(stderr, "p2psplit init:", err)
			return 2
		}
		fmt.Fprintf(stdout, "p2psplit: ready to serve %s: %s, %d layers, head [0,%d) on %s GPU %d, tail [%d,%d) on GPU %d, engine %s\n",
			s.ModelName, s.Arch, s.Layers, s.Split, s.Backend, s.HeadGPU, s.Split, s.Layers, s.TailGPU, s.Engine)
		return 0
	case "run", "check":
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 || *setup == "" {
			fmt.Fprintf(stderr, "p2psplit %s: --setup DIR is required\n", cmd)
			return 2
		}
		o := splitlocal.RunOptions{SetupDir: *setup, BinDir: *bin, Log: stdout, Engine: *engine}
		if cmd == "check" {
			s, err := splitlocal.Check(o)
			if err != nil {
				fmt.Fprintln(stderr, "p2psplit check:", err)
				return 2
			}
			eng, why, _ := splitlocal.ResolveEngine(s, o)
			fmt.Fprintf(stdout, "p2psplit: ok for %s (head [0,%d), tail [%d,%d)), engine %s (%s)\n", s.ModelName, s.Split, s.Split, s.Layers, eng, why)
			return 0
		}
		if _, err := splitlocal.Check(o); err != nil {
			fmt.Fprintln(stderr, "p2psplit run:", err)
			return 2
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := splitlocal.Run(ctx, o); err != nil {
			fmt.Fprintln(stderr, "p2psplit run:", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "p2psplit: unknown command (init, run, check, version)")
		return 2
	}
}
