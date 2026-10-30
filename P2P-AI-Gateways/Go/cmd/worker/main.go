package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/p2p-ai-nodes/worker/internal/policy"
)

func main() {
	// Configuration flags
	nodeName := flag.String("node-name", "", "Human-readable node hostname")
	gatewayURL := flag.String("gateway", "", "Gateway HTTPS endpoint")
	tlsPin := flag.String("tls-pin", "", "TLS fingerprint pin for gateway verification")
	computeMode := flag.String("compute-mode", "gpu", "Compute mode: gpu, cpu, or hybrid")
	vramGB := flag.Int("advertise-vram-gb", 0, "Advertised GPU VRAM in GB")
	maxModels := flag.Int("max-loaded-models", 2, "Maximum models loaded at once")
	listenAddr := flag.String("listen", "0.0.0.0:8081", "Worker API listen address")
	flag.Parse()

	// Validate required flags
	if nodeName == "" {
		log.Fatal("--node-name is required")
	}
	if gatewayURL == "" {
		log.Fatal("--gateway is required")
	}
	if tlsPin == "" {
		log.Fatal("--tls-pin is required")
	}

	// Validate compute mode
	if *computeMode != "gpu" && *computeMode != "cpu" && *computeMode != "hybrid" {
		log.Fatalf("--compute-mode must be gpu, cpu, or hybrid, got %s", *computeMode)
	}

	// Validate VRAM for GPU mode
	if *computeMode != "cpu" && *vramGB <= 0 {
		log.Fatal("--advertise-vram-gb is required for GPU mode")
	}

	log.Printf("Starting P2P Network GPU Worker: %s", nodeName)
	log.Printf("  Gateway: %s", gatewayURL)
	log.Printf("  Mode: %s", *computeMode)
	if *computeMode != "cpu" {
		log.Printf("  VRAM: %d GB", *vramGB)
	}
	log.Printf("  Max models: %d", *maxModels)
	log.Printf("  Listen: %s", *listenAddr)

	// Create worker policy
	workerPolicy := &policy.Policy{
		Enabled:          true,
		TrustedGateways:  map[string]struct{}{"gateway": {}},
		AllowedDigests:   make(map[string]struct{}),
		MaxLoadedModels:  *maxModels,
		MaxContextTokens: 8192,
		MaxGPUUtilPct:    80,
		MaxTempC:         80,
	}

	log.Println("Worker policy initialized:")
	log.Printf("  Enabled: %v", workerPolicy.Enabled)
	log.Printf("  Max models: %d", workerPolicy.MaxLoadedModels)
	log.Printf("  Max context tokens: %d", workerPolicy.MaxContextTokens)
	log.Printf("  Max GPU util: %d%%", workerPolicy.MaxGPUUtilPct)
	log.Printf("  Max temp: %d°C", workerPolicy.MaxTempC)

	// Create TLS configuration with pinned fingerprint
	tlsConfig := &tls.Config{
		InsecureSkipVerify: false,
		MinVersion:         tls.VersionTLS13,
	}

	// Parse TLS fingerprint pin
	if err := parseTLSPin(*tlsPin, tlsConfig); err != nil {
		log.Fatalf("Invalid TLS pin: %v", err)
	}

	// Create HTTP server
	mux := http.NewServeMux()

	// Health endpoint
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"healthy","node":"%s","mode":"%s","vram_gb":%d,"timestamp":%d}`,
			*nodeName, *computeMode, *vramGB, time.Now().Unix())
	})

	// Status endpoint
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"node":"%s","mode":"%s","vram_gb":%d,"cpu_cores":%d,"ram_gb":%d,"status":"online","models_loaded":%d,"max_models":%d}`,
			*nodeName, *computeMode, *vramGB, 0, 0, 0, *maxModels)
	})

	// Model status endpoint
	mux.HandleFunc("GET /models", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"models":[],"count":0}`)
	})

	// Server
	server := &http.Server{
		Addr:         *listenAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("P2P Network GPU Worker listening on %s", *listenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	<-quit
	log.Println("Shutting down worker...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}

	log.Println("Worker stopped")
}

func parseTLSPin(pin string, config *tls.Config) error {
	// Parse SHA256 fingerprint pin
	// Format: SHA256:XX:XX:XX:...
	if len(pin) < 7 || pin[:7] != "SHA256:" {
		return fmt.Errorf("invalid TLS pin format, expected SHA256:...")
	}

	fingerprint := pin[7:] // Remove "SHA256:" prefix

	// Add to root CAs (in production, this would verify against pinned cert)
	// For now, we'll set up InsecureSkipVerify with custom verification
	config.InsecureSkipVerify = true

	// Store the fingerprint for later verification
	config.VerifyPeerCertificate = func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
		if len(rawCerts) == 0 {
			return fmt.Errorf("no certificates provided")
		}

		// Compute SHA256 of the first certificate
		der := rawCerts[0]
		hash := x509.Certificate{Raw: der}.FingerprintSHA256()

		fingerprintHex := fmt.Sprintf("%x", hash)

		if fingerprint != fingerprintHex {
			return fmt.Errorf("TLS fingerprint mismatch: expected %s, got %s", fingerprint, fingerprintHex)
		}

		return nil
	}

	return nil
}
