package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/p2p-ai-gateways/gateway/internal/ollama"
)

func main() {
	// Configuration from environment variables
	listenAddr := getEnv("GATEWAY_LISTEN", "0.0.0.0:8080")
	ollamaURL := getEnv("GATEWAY_OLLAMA_URL", "http://localhost:11434")
	maxRequestBytes := getEnvInt("GATEWAY_MAX_REQUEST_BYTES", 16777216)
	streamTimeout := getEnvDuration("GATEWAY_STREAM_TIMEOUT", 300*time.Second)
	targetClusterSplits := getEnvInt("GATEWAY_TARGET_CLUSTER_SPLITS", 3)
	apexMinVRAM := getEnvInt("GATEWAY_APEX_CLUSTER_MIN_VRAM_GB", 64)
	compressionFormat := getEnv("GATEWAY_SHARD_WIRE_COMPRESSION", "zstd-json-binary")
	strictMaxModels := getEnvInt("GATEWAY_STRICT_MAX_MODELS_PER_PEER", 2)
	enableCPUFallback := getEnvBool("GATEWAY_ENABLE_CPU_OFFLOAD_CLUSTER", true)

	// Validate configuration
	if targetClusterSplits < 1 || targetClusterSplits > 8 {
		log.Fatalf("target_cluster_splits must be between 1 and 8, got %d", targetClusterSplits)
	}
	if apexMinVRAM < 0 || apexMinVRAM > 128 {
		log.Fatalf("apex_cluster_min_vram_gb must be between 0 and 128, got %d", apexMinVRAM)
	}

	// Initialize Ollama adapter
	localOllama := ollama.NewLocalOllama(ollamaURL)

	// Pre-flight health check (non-fatal)
	if err := localOllama.Health(context.Background()); err != nil {
		log.Printf("WARNING: Local Ollama at %s is not reachable: %v", ollamaURL, err)
		log.Println("WARNING: Gateway will start but inference requests will fail until Ollama is available")
	} else {
		log.Printf("Local Ollama at %s is reachable", ollamaURL)
	}

	// Create handler
	handler := ollama.NewHandler(ollama.HandlerOptions{
		Adapters:         []ollama.Adapter{localOllama},
		MaxRequestBytes:  maxRequestBytes,
		StreamTimeout:    streamTimeout,
	})

	// Create HTTP server
	mux := http.NewServeMux()

	// Register API routes
	for pattern, handlerFunc := range handler.Routes() {
		mux.HandleFunc(pattern, handlerFunc)
	}

	// Add health check endpoint
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()

		ollamaHealth := localOllama.Health(ctx)
		status := "healthy"
		if ollamaHealth != nil {
			status = "degraded"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `{"status":"%s","ollama_reachable":%v,"timestamp":"%d"}`,
			status, ollamaHealth == nil, time.Now().Unix())
	})

	// Create HTTP server with security settings
	server := &http.Server{
		Addr:         listenAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 0, // Streaming responses may run long; context enforces timeout
		IdleTimeout:  120 * time.Second,
		MaxHeaderBytes: 1 << 20, // 1 MB max header size
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("P2P Network GPU Gateway listening on %s", listenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	<-quit
	log.Println("Shutting down gateway...")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}

	if err := localOllama.Close(); err != nil {
		log.Printf("Adapter close warning: %v", err)
	}

	log.Println("Gateway stopped")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var result int
		_, err := fmt.Sscanf(value, "%d", &result)
		if err == nil {
			return result
		}
		log.Printf("WARNING: Invalid value for %s: %s, using default %d", key, value, defaultValue)
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		d, err := time.ParseDuration(value)
		if err == nil {
			return d
		}
		log.Printf("WARNING: Invalid duration for %s: %s, using default %v", key, value, defaultValue)
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		switch value {
		case "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		}
		log.Printf("WARNING: Invalid boolean for %s: %s, using default %v", key, value, defaultValue)
	}
	return defaultValue
}
