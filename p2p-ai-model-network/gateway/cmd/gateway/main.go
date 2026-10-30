// Command gateway is the P2P Network GPU control-plane server.
//
// It exposes an Ollama-compatible HTTP API (/api/chat, /api/generate, /api/tags)
// backed by inference adapters. The first adapter is LocalOllama, which forwards
// to a locally running Ollama instance. Future adapters route to P2P workers via
// the control plane and to Project A's distributed pipeline.
//
// Security:
//   - Listens on a configured host/port; TLS is terminated at the edge (or by
//   a reverse proxy). mTLS to workers is handled by the Connect stream (TODO).
//   - All API input is size-limited and validated by the ollama.Handler.
//   - No arbitrary command execution; adapters expose typed inference ops only.
//
// CWE-20, CWE-400, ASVS V5, NIST AC-3, SC-7.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/p2p-network-gpu/gateway/internal/ollama"
)

func main() {
	var (
		listenAddr   = flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
		ollamaURL    = flag.String("ollama-url", "http://127.0.0.1:11434", "Local Ollama instance base URL")
		maxReqBytes  = flag.Int64("max-request-bytes", 16*1024*1024, "Max request body bytes")
		streamTimeout = flag.Duration("stream-timeout", 5*time.Minute, "Streaming request timeout")
	)
	flag.Parse()

	local := ollama.NewLocalOllama(*ollamaURL)

	// Preflight health check (non-fatal; local Ollama may start later).
	if err := local.Health(context.Background()); err != nil {
		log.Printf("WARNING: local Ollama at %s is not reachable: %v", *ollamaURL, err)
	} else {
		log.Printf("Local Ollama at %s is reachable", *ollamaURL)
	}

	handler := ollama.NewHandler(ollama.HandlerOptions{
		Adapters:        []ollama.Adapter{local},
		MaxRequestBytes: *maxReqBytes,
		StreamTimeout:   *streamTimeout,
	})

	mux := http.NewServeMux()
	for pattern, hfn := range handler.Routes() {
		parts := strings.SplitN(pattern, " ", 2)
		if len(parts) != 2 {
			log.Fatalf("invalid route pattern: %q", pattern)
		}
		mux.HandleFunc(parts[0]+" "+parts[1], hfn)
	}

	server := &http.Server{
		Addr:         *listenAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 0, // streaming responses may run long; context enforces timeout
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown on SIGINT/SIGTERM.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("P2P Network GPU gateway listening on %s", *listenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	<-quit
	log.Println("Shutting down gateway...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("server shutdown failed: %v", err)
	}

	if err := local.Close(); err != nil {
		log.Printf("adapter close warning: %v", err)
	}

	log.Println("Gateway stopped")
}
