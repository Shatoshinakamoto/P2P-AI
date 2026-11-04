// Package node implements the P2P-AI node spec (spec/NODE-SPEC.md) using only the Go standard library.
// Config: same keys/defaults/validation as every other implementation (NODE-SPEC section 10).
package node

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	Version      = "0.1.0"
	HardMaxModel = 2 // SECURITY/SPEC: a peer never loads more than 2 models
)

var modes = map[string]bool{"PUBLIC": true, "PRIVATE": true, "TRUSTED": true, "ADMIN_ONLY": true, "DISABLED": true}

type TLSConfig struct {
	CAFile         string `json:"ca_file"`
	ClientCertFile string `json:"client_cert_file"`
	ClientKeyFile  string `json:"client_key_file"`
	PinSHA256      string `json:"pin_sha256"`
}

type GPUConfig struct {
	Vendor string  `json:"vendor"`
	Model  string  `json:"model"`
	VRAMGB float64 `json:"vram_gb"`
}

type HardwareConfig struct {
	CPUCores int         `json:"cpu_cores"`
	RAMGB    float64     `json:"ram_gb"`
	GPUs     []GPUConfig `json:"gpus"`
}

type Config struct {
	NodeName             string         `json:"node_name"`
	GatewayURL           string         `json:"gateway_url"`
	GatewayID            string         `json:"gateway_id"`
	GatewayPublicKeyHex  string         `json:"gateway_public_key_hex"`
	IdentityKeyFile      string         `json:"identity_key_file"`
	OllamaURL            string         `json:"ollama_url"`
	Mode                 string         `json:"mode"`
	MaxLoadedModels      int            `json:"max_loaded_models"`
	AllowedModels        []string       `json:"allowed_models"`
	AllowPull            bool           `json:"allow_pull"`
	MaxContextTokens     int            `json:"max_context_tokens"`
	MaxGPUUtilPct        float64        `json:"max_gpu_util_pct"`
	MaxCPUUtilPct        float64        `json:"max_cpu_util_pct"`
	MaxTempC             float64        `json:"max_temp_c"`
	HeartbeatIntervalS   float64        `json:"heartbeat_interval_s"`
	RateLimitPerMin      int            `json:"rate_limit_per_min"`
	MaxConcurrentJobs    int            `json:"max_concurrent_jobs"`
	CompressMinBytes     int            `json:"compress_min_bytes"`
	CompressResults      bool           `json:"compress_results"`
	MaxDecompressedBytes int            `json:"max_decompressed_bytes"`
	MaxPromptBytes       int            `json:"max_prompt_bytes"`
	TLS                  TLSConfig      `json:"tls"`
	OllamaTLS            TLSConfig      `json:"ollama_tls"`
	OllamaTLS            TLSConfig      `json:"ollama_tls"`
	StatusListen         string         `json:"status_listen"`
	Hardware             HardwareConfig `json:"hardware"`
}

var ErrConfig = errors.New("config error")

func Defaults() Config {
	return Config{
		IdentityKeyFile: "node.key", OllamaURL: "http://127.0.0.1:11434", Mode: "PUBLIC", MaxLoadedModels: 2,
		AllowedModels: []string{}, MaxContextTokens: 8192, MaxGPUUtilPct: 95, MaxCPUUtilPct: 95, MaxTempC: 85,
		HeartbeatIntervalS: 5, RateLimitPerMin: 60, MaxConcurrentJobs: 2, CompressMinBytes: 1024, CompressResults: true,
		MaxDecompressedBytes: 16 * 1024 * 1024, MaxPromptBytes: 1024 * 1024, StatusListen: "127.0.0.1:8081",
	}
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func cfgErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrConfig, fmt.Sprintf(format, a...))
}

// validateTLSConfig rejects silently ignored TLS settings and malformed certificate pins.
func validateTLSConfig(base string, t TLSConfig) error {
	configured := t.CAFile != "" || t.ClientCertFile != "" || t.ClientKeyFile != "" || t.PinSHA256 != ""
	if configured && !strings.HasPrefix(base, "https://") {
		return errors.New("TLS options require an https URL")
	}
	if t.ClientKeyFile != "" && t.ClientCertFile == "" {
		return errors.New("client_key_file requires client_cert_file")
	}
	if t.PinSHA256 != "" {
		pin := strings.ToLower(strings.ReplaceAll(t.PinSHA256, ":", ""))
		if !hex64.MatchString(pin) {
			return errors.New("pin_sha256 must be a 32-byte SHA-256 hex digest")
		}
	}
	return nil
}

// ParseConfig decodes and validates a JSON config. Unknown keys are ignored.
func ParseConfig(data []byte) (Config, error) {
	c := Defaults()
	if err := json.Unmarshal(data, &c); err != nil {
		return c, cfgErr("invalid json")
	}
	c.GatewayPublicKeyHex = strings.ToLower(c.GatewayPublicKeyHex)
	if c.NodeName == "" || c.GatewayURL == "" || c.GatewayID == "" {
		return c, cfgErr("node_name, gateway_url and gateway_id are required")
	}
	if !strings.HasPrefix(c.GatewayURL, "http://") && !strings.HasPrefix(c.GatewayURL, "https://") {
		return c, cfgErr("gateway_url must be http(s)")
	}
	if c.OllamaURL == "" {
		return c, cfgErr("ollama_url must not be empty")
	}
	if !strings.HasPrefix(c.OllamaURL, "http://") && !strings.HasPrefix(c.OllamaURL, "https://") {
		return c, cfgErr("ollama_url must be http(s)")
	}
	if err := validateTLSConfig(c.GatewayURL, c.TLS); err != nil {
		return c, cfgErr("tls: %v", err)
	}
	if err := validateTLSConfig(c.OllamaURL, c.OllamaTLS); err != nil {
		return c, cfgErr("ollama_tls: %v", err)
	}
	if err := validateTLSConfig(c.OllamaURL, c.OllamaTLS); err != nil {
		return c, cfgErr("ollama_tls: %v", err)
	}
	if !hex64.MatchString(c.GatewayPublicKeyHex) {
		return c, cfgErr("gateway_public_key_hex must be 64 hex chars")
	}
	if !modes[c.Mode] {
		return c, cfgErr("mode invalid")
	}
	if c.MaxLoadedModels < 0 {
		return c, cfgErr("max_loaded_models must be >= 0")
	}
	pos := map[string]float64{"max_context_tokens": float64(c.MaxContextTokens), "rate_limit_per_min": float64(c.RateLimitPerMin),
		"max_concurrent_jobs": float64(c.MaxConcurrentJobs), "compress_min_bytes": float64(c.CompressMinBytes),
		"max_decompressed_bytes": float64(c.MaxDecompressedBytes), "max_prompt_bytes": float64(c.MaxPromptBytes),
		"heartbeat_interval_s": c.HeartbeatIntervalS}
	for k, v := range pos {
		if v <= 0 {
			return c, cfgErr("%s must be > 0", k)
		}
	}
	return c, nil
}

// LoadConfig reads the file (or $P2P_NODE_CONFIG) and resolves a relative key path next to the config.
func LoadConfig(file string) (Config, error) {
	if file == "" {
		file = os.Getenv("P2P_NODE_CONFIG")
	}
	if file == "" {
		return Config{}, cfgErr("--config or P2P_NODE_CONFIG required")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Config{}, cfgErr("cannot read config")
	}
	c, err := ParseConfig(data)
	if err != nil {
		return c, err
	}
	if !filepath.IsAbs(c.IdentityKeyFile) {
		abs, _ := filepath.Abs(file)
		c.IdentityKeyFile = filepath.Join(filepath.Dir(abs), c.IdentityKeyFile)
	}
	if !filepath.IsAbs(c.OllamaTLS.CAFile) && c.OllamaTLS.CAFile != "" {
		abs, _ := filepath.Abs(file)
		c.OllamaTLS.CAFile = filepath.Join(filepath.Dir(abs), c.OllamaTLS.CAFile)
	}
	if !filepath.IsAbs(c.OllamaTLS.ClientCertFile) && c.OllamaTLS.ClientCertFile != "" {
		abs, _ := filepath.Abs(file)
		c.OllamaTLS.ClientCertFile = filepath.Join(filepath.Dir(abs), c.OllamaTLS.ClientCertFile)
	}
	if !filepath.IsAbs(c.OllamaTLS.ClientKeyFile) && c.OllamaTLS.ClientKeyFile != "" {
		abs, _ := filepath.Abs(file)
		c.OllamaTLS.ClientKeyFile = filepath.Join(filepath.Dir(abs), c.OllamaTLS.ClientKeyFile)
	}
	return c, nil
}
