// Package gateway implements the gated gateway peer (SPEC.md).
// config.go: environment configuration. SECURITY: fail closed on weak/missing secrets (CWE-798).
package gateway

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Cluster is one routing tier.
type Cluster struct {
	Name  string
	MinGB float64
}

// Config holds all gateway settings (GATEWAY_* env vars).
type Config struct {
	Listen, GatewayID, AdminKey, EnrollToken, OllamaURL, SigningKey, StateFile, TLSCert, TLSKey string
	LocalVRAMGB                                                                                 float64
	Clusters                                                                                    []Cluster
	DistributedModels                                                                           []string
	RoutingMode                                                                                 string
	MaxBodyBytes                                                                                int64
	IPRateRPS, IPRateBurst, KeyRateRPS, KeyRateBurst                                            float64
	MaxConcurrentPerKey, MaxConcurrentGlobal, AuthFailLimit                                     int
	DefaultMonthlyTokens                                                                        int64
	HeartbeatTimeoutSec, RebalanceIntervalSec, NodeTimeoutSec                                   float64
	CompressMinBytes, ContextBudgetTokens                                                       int
	AllowPrivateNodes                                                                           bool
	AllowInsecureHTTP                                                                           bool
	P2POnly                                                                                     bool
	// NodeListen (GATEWAY_NODE_LISTEN, e.g. 0.0.0.0:8090) turns on the node attachment
	// listener (node_attach.go): NODE-SPEC nodes connect to it directly. Empty = off.
	// NodeKeyFile (GATEWAY_NODE_KEY_FILE) holds the private Ed25519 seed that signs node
	// commands (created 0600 if missing). NodePubKeyFile (GATEWAY_NODE_PUBKEY_FILE, optional)
	// receives the public key for nodes. NodeAllowedPeers (GATEWAY_NODE_ALLOWED_PEERS,
	// optional, comma-separated 40-hex peer ids) restricts which node identities may attach.
	NodeListen, NodeKeyFile, NodePubKeyFile string
	NodeAllowedPeers                        []string
	// NodeRequireApproval (GATEWAY_NODE_REQUIRE_APPROVAL, default false) keeps every newly
	// attached node out of routing until an admin approves its peer id; the approval caps the
	// hardware the gateway believes (node_approval.go). NodeApprovalsFile
	// (GATEWAY_NODE_APPROVALS_FILE, optional) stores approvals owner-only across restarts.
	NodeRequireApproval bool
	NodeApprovalsFile   string
	MaxAttachmentBytes  int64
	AttachmentDir       string
	WorkspaceDir        string
	ModelVRAMGB         map[string]float64
	// RedisURL (GATEWAY_REDIS_URL, secret: may embed a password) enables shared rate limits,
	// usage and API keys across replicas; empty = single-replica, in-process state.
	// RedisPrefix (GATEWAY_REDIS_PREFIX, default "p2pgw") namespaces this deployment's keys.
	RedisURL, RedisPrefix string
	// MetricsToken (GATEWAY_METRICS_TOKEN, secret) is the bearer token for GET /metrics.
	// Empty = the endpoint does not exist (404).
	MetricsToken string
	// LogFormat (GATEWAY_LOG_FORMAT, "text" default or "json") and AccessLog
	// (GATEWAY_ACCESS_LOG, default true: one line per request with its request id) are
	// described in logging.go. Neither ever logs prompts, keys or tokens.
	LogFormat string
	AccessLog bool
	// PlanKeyFile (GATEWAY_PLAN_KEY_FILE, optional) turns on signing of execution plans for
	// the distributed runtime (plan_sign.go). It holds a dedicated Ed25519 seed, created 0600
	// if missing, that must differ from GATEWAY_NODE_KEY_FILE (key separation). The plans'
	// gateway_id is GatewayID. Empty = plan signing is off and its endpoints answer 404.
	PlanKeyFile string
	// Exec (GATEWAY_EXEC: "off" default, "admin" or "all") turns on POST /v1/runs (runs.go):
	// a job runs in the sandbox runner of an attached peer. "off" answers 404. Needs
	// GATEWAY_NODE_LISTEN. RunMaxRequestBytes (GATEWAY_RUN_MAX_REQUEST_BYTES, 12 MiB) bounds the
	// request, RunMaxResultBytes (GATEWAY_RUN_MAX_RESULT_BYTES, 24 MiB) bounds a peer's result
	// for a run it was sent, and RunMaxConcurrent (GATEWAY_RUN_MAX_CONCURRENT, 4) caps runs in
	// flight, which bounds the memory runs can use.
	Exec               string
	RunMaxRequestBytes int64
	RunMaxResultBytes  int64
	RunMaxConcurrent   int
}

// DefaultConfig returns spec defaults (secrets empty: must be supplied).
func DefaultConfig() Config {
	return Config{
		Listen: "127.0.0.1:8080", GatewayID: "gw-1", LocalVRAMGB: 24,
		Clusters:    []Cluster{{"edge", 0}, {"mid", 16}, {"apex", 64}},
		RoutingMode: "climb", MaxBodyBytes: 4194304, IPRateRPS: 20, IPRateBurst: 40, KeyRateRPS: 5, KeyRateBurst: 10,
		MaxConcurrentPerKey: 4, MaxConcurrentGlobal: 256, AuthFailLimit: 10, DefaultMonthlyTokens: 1000000,
		HeartbeatTimeoutSec: 30, RebalanceIntervalSec: 15, NodeTimeoutSec: 300, CompressMinBytes: 1024,
		ContextBudgetTokens: 32768, AllowPrivateNodes: true, ModelVRAMGB: map[string]float64{},
		AttachmentDir: "/data/attachments", WorkspaceDir: "/data/workspaces", MaxAttachmentBytes: 8 << 20,
		LogFormat: "text", AccessLog: true,
		Exec: "off", RunMaxRequestBytes: 12 << 20, RunMaxResultBytes: 24 << 20, RunMaxConcurrent: 4,
	}
}

var clusterName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// ParseClusters parses "name:minvram,..." ; apex>=0 overrides the last cluster's minimum.
func ParseClusters(spec string, apex float64) ([]Cluster, error) {
	var out []Cluster
	for _, raw := range strings.Split(spec, ",") {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		name, v, _ := strings.Cut(part, ":")
		name = strings.TrimSpace(name)
		if !clusterName.MatchString(name) {
			return nil, fmt.Errorf("invalid cluster name %q", name)
		}
		n := 0.0
		if v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 {
				return nil, fmt.Errorf("invalid cluster vram in %q", part)
			}
			n = f
		}
		out = append(out, Cluster{name, n})
	}
	if len(out) == 0 {
		return nil, errors.New("at least one cluster is required")
	}
	if apex >= 0 {
		out[len(out)-1].MinGB = apex
	}
	seen := map[string]bool{}
	for i, c := range out {
		if i > 0 && c.MinGB <= out[i-1].MinGB {
			return nil, errors.New("cluster min_vram_gb must be strictly ascending")
		}
		if seen[c.Name] || c.Name == "distributed" {
			return nil, errors.New("cluster names must be unique and not 'distributed'")
		}
		seen[c.Name] = true
	}
	return out, nil
}

// ConfigFromEnv reads and validates configuration from a lookup function.
func ConfigFromEnv(get func(string) string) (Config, error) {
	c := DefaultConfig()
	g := func(k, d string) string {
		if v := get("GATEWAY_" + k); v != "" {
			return v
		}
		return d
	}
	var firstErr error
	num := func(k string, d float64) float64 {
		f, err := strconv.ParseFloat(g(k, strconv.FormatFloat(d, 'f', -1, 64)), 64)
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("GATEWAY_%s must be a number", k)
		}
		return f
	}
	c.Listen = g("LISTEN", c.Listen)
	c.GatewayID = g("ID", c.GatewayID)
	c.AdminKey, c.EnrollToken, c.SigningKey = g("ADMIN_KEY", ""), g("ENROLL_TOKEN", ""), g("SIGNING_KEY", "")
	c.OllamaURL = strings.TrimRight(g("OLLAMA_URL", ""), "/")
	c.LocalVRAMGB = num("LOCAL_VRAM_GB", c.LocalVRAMGB)
	apex := -1.0
	if g("APEX_MIN_VRAM_GB", "") != "" {
		apex = num("APEX_MIN_VRAM_GB", 0)
	}
	cl, err := ParseClusters(g("CLUSTERS", "edge:0,mid:16,apex:64"), apex)
	if err != nil {
		return c, err
	}
	c.Clusters = cl
	for _, m := range strings.Split(g("DISTRIBUTED_MODELS", ""), ",") {
		if m = strings.TrimSpace(m); m != "" {
			c.DistributedModels = append(c.DistributedModels, m)
		}
	}
	c.RoutingMode = g("ROUTING_MODE", "climb")
	c.MaxBodyBytes = int64(num("MAX_BODY_BYTES", float64(c.MaxBodyBytes)))
	c_Attach := strings.TrimSpace(g("ATTACHMENT_DIR", ""))
	if c_Attach != "" {
		c.AttachmentDir = c_Attach
	}
	cWorkspace := strings.TrimSpace(g("WORKSPACE_DIR", ""))
	if cWorkspace != "" {
		c.WorkspaceDir = cWorkspace
	}
	ma := int64(num("MAX_ATTACHMENT_BYTES", float64(c.MaxAttachmentBytes)))
	if ma > 0 {
		c.MaxAttachmentBytes = ma
	}
	c.IPRateRPS, c.IPRateBurst = num("IP_RATE_RPS", c.IPRateRPS), num("IP_RATE_BURST", c.IPRateBurst)
	c.KeyRateRPS, c.KeyRateBurst = num("KEY_RATE_RPS", c.KeyRateRPS), num("KEY_RATE_BURST", c.KeyRateBurst)
	c.MaxConcurrentPerKey = int(num("MAX_CONCURRENT_PER_KEY", float64(c.MaxConcurrentPerKey)))
	c.MaxConcurrentGlobal = int(num("MAX_CONCURRENT_GLOBAL", float64(c.MaxConcurrentGlobal)))
	c.AuthFailLimit = int(num("AUTH_FAIL_LIMIT", float64(c.AuthFailLimit)))
	c.DefaultMonthlyTokens = int64(num("DEFAULT_MONTHLY_TOKENS", float64(c.DefaultMonthlyTokens)))
	c.HeartbeatTimeoutSec = num("HEARTBEAT_TIMEOUT_SEC", c.HeartbeatTimeoutSec)
	c.RebalanceIntervalSec = num("REBALANCE_INTERVAL_SEC", c.RebalanceIntervalSec)
	c.NodeTimeoutSec = num("NODE_TIMEOUT_SEC", c.NodeTimeoutSec)
	c.CompressMinBytes = int(num("COMPRESS_MIN_BYTES", float64(c.CompressMinBytes)))
	c.ContextBudgetTokens = int(num("CONTEXT_BUDGET_TOKENS", float64(c.ContextBudgetTokens)))
	switch strings.ToLower(g("ALLOW_PRIVATE_NODES", "true")) {
	case "0", "false", "no", "off":
		c.AllowPrivateNodes = false
	}
	switch strings.ToLower(g("ALLOW_INSECURE_HTTP", "false")) {
	case "1", "true", "yes", "on":
		c.AllowInsecureHTTP = true
	}
	switch strings.ToLower(g("P2P_ONLY", "false")) {
	case "1", "true", "yes", "on":
		c.P2POnly = true
	}
	c.NodeListen, c.NodeKeyFile, c.NodePubKeyFile = g("NODE_LISTEN", ""), g("NODE_KEY_FILE", ""), g("NODE_PUBKEY_FILE", "")
	switch strings.ToLower(g("NODE_REQUIRE_APPROVAL", "false")) {
	case "1", "true", "yes", "on":
		c.NodeRequireApproval = true
	}
	c.NodeApprovalsFile = g("NODE_APPROVALS_FILE", "")
	c.PlanKeyFile = strings.TrimSpace(g("PLAN_KEY_FILE", ""))
	c.Exec = strings.ToLower(strings.TrimSpace(g("EXEC", c.Exec)))
	c.RunMaxRequestBytes = int64(num("RUN_MAX_REQUEST_BYTES", float64(c.RunMaxRequestBytes)))
	c.RunMaxResultBytes = int64(num("RUN_MAX_RESULT_BYTES", float64(c.RunMaxResultBytes)))
	c.RunMaxConcurrent = int(num("RUN_MAX_CONCURRENT", float64(c.RunMaxConcurrent)))
	for _, p := range strings.Split(g("NODE_ALLOWED_PEERS", ""), ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			c.NodeAllowedPeers = append(c.NodeAllowedPeers, p)
		}
	}
	if mv := g("MODEL_VRAM_GB", ""); mv != "" {
		if err := json.Unmarshal([]byte(mv), &c.ModelVRAMGB); err != nil {
			return c, errors.New("GATEWAY_MODEL_VRAM_GB must be JSON")
		}
	}
	c.StateFile, c.TLSCert, c.TLSKey = g("STATE_FILE", ""), g("TLS_CERT", ""), g("TLS_KEY", "")
	c.RedisURL, c.RedisPrefix = g("REDIS_URL", ""), g("REDIS_PREFIX", "p2pgw")
	c.MetricsToken = g("METRICS_TOKEN", "")
	c.LogFormat = strings.ToLower(strings.TrimSpace(g("LOG_FORMAT", "text")))
	// SECURITY: the access log is an audit record (NIST AU-2), so only an explicit "off" value
	// disables it; anything unrecognised is a configuration error rather than a silent default.
	switch strings.ToLower(strings.TrimSpace(g("ACCESS_LOG", "true"))) {
	case "1", "true", "yes", "on":
		c.AccessLog = true
	case "0", "false", "no", "off":
		c.AccessLog = false
	default:
		return c, errors.New("GATEWAY_ACCESS_LOG must be true or false")
	}
	if firstErr != nil {
		return c, firstErr
	}
	return c, c.Validate()
}

// ConfigFromOS reads os.Getenv.
func ConfigFromOS() (Config, error) { return ConfigFromEnv(os.Getenv) }

// Validate enforces secure minimums.
func (c *Config) Validate() error {
	switch {
	case len(c.AdminKey) < 16:
		return errors.New("GATEWAY_ADMIN_KEY is required and must be at least 16 characters")
	case c.EnrollToken != "" && len(c.EnrollToken) < 16:
		return errors.New("GATEWAY_ENROLL_TOKEN must be at least 16 characters")
	case c.MetricsToken != "" && len(c.MetricsToken) < 16:
		return errors.New("GATEWAY_METRICS_TOKEN must be at least 16 characters")
	// SECURITY: a scraper's credential must not double as the admin or enrollment secret
	// (least privilege, NIST AC-6).
	case c.MetricsToken != "" && (SafeEqual(c.MetricsToken, c.AdminKey) || SafeEqual(c.MetricsToken, c.EnrollToken)):
		return errors.New("GATEWAY_METRICS_TOKEN must differ from GATEWAY_ADMIN_KEY and GATEWAY_ENROLL_TOKEN")
	case c.P2POnly && c.OllamaURL != "":
		return errors.New("GATEWAY_P2P_ONLY forbids GATEWAY_OLLAMA_URL; direct Ollama fallback is disabled")
	case c.RoutingMode != "climb" && c.RoutingMode != "tiered":
		return errors.New("GATEWAY_ROUTING_MODE must be climb or tiered")
	case c.LogFormat != "" && validLogFormat(c.LogFormat) != nil:
		return validLogFormat(c.LogFormat)
	case len(c.Clusters) < 1 || len(c.Clusters) > 16:
		return errors.New("cluster count must be 1..16")
	case c.MaxBodyBytes < 1024:
		return errors.New("GATEWAY_MAX_BODY_BYTES too small")
	case (c.TLSCert == "") != (c.TLSKey == ""):
		return errors.New("TLS_CERT and TLS_KEY must be set together")
	case c.MaxAttachmentBytes < 1024:
		return errors.New("GATEWAY_MAX_ATTACHMENT_BYTES too small")
	case c.WorkspaceDir == "":
		return errors.New("GATEWAY_WORKSPACE_DIR required")
	case c.TLSCert == "" && !c.AllowInsecureHTTP && !isLoopbackListen(c.Listen):
		return errors.New("public non-loopback HTTP is disabled; configure TLS_CERT/TLS_KEY or explicitly set GATEWAY_ALLOW_INSECURE_HTTP=true for development")
	case c.NodeListen != "" && c.EnrollToken == "":
		// SECURITY: node attachment is authenticated by the enrollment token (CWE-306).
		return errors.New("GATEWAY_NODE_LISTEN requires GATEWAY_ENROLL_TOKEN")
	case c.NodeListen != "" && c.NodeKeyFile == "":
		// A random per-start key would break every node's pinned gateway_public_key_hex.
		return errors.New("GATEWAY_NODE_LISTEN requires GATEWAY_NODE_KEY_FILE")
	case c.NodeListen != "" && c.TLSCert == "" && !c.AllowInsecureHTTP && !isLoopbackListen(c.NodeListen):
		return errors.New("a non-loopback GATEWAY_NODE_LISTEN needs TLS_CERT/TLS_KEY or GATEWAY_ALLOW_INSECURE_HTTP=true for development")
	}
	if c.NodeListen != "" {
		if _, _, err := net.SplitHostPort(c.NodeListen); err != nil {
			return errors.New("GATEWAY_NODE_LISTEN must be host:port")
		}
		if c.NodeListen == c.Listen {
			return errors.New("GATEWAY_NODE_LISTEN must differ from GATEWAY_LISTEN")
		}
	}
	// SECURITY: refuse approval settings that would not do what the operator expects, rather
	// than run with approval silently off (fail closed, CWE-636).
	if c.NodeRequireApproval && c.NodeListen == "" {
		return errors.New("GATEWAY_NODE_REQUIRE_APPROVAL needs GATEWAY_NODE_LISTEN")
	}
	if c.NodeApprovalsFile != "" && !c.NodeRequireApproval {
		return errors.New("GATEWAY_NODE_APPROVALS_FILE is set but GATEWAY_NODE_REQUIRE_APPROVAL is not true")
	}
	for _, p := range c.NodeAllowedPeers {
		if !peerIDRe.MatchString(p) {
			return errors.New("GATEWAY_NODE_ALLOWED_PEERS must list 40-hex-character peer ids")
		}
	}
	if err := validPlanConfig(c); err != nil {
		return err
	}
	if err := validRunConfig(c); err != nil {
		return err
	}
	// SECURITY: checked after the switch so that enabling TLS no longer skips the checks above
	// (previously a passing TLS case ended the switch early).
	if c.TLSCert != "" {
		if _, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey); err != nil {
			return fmt.Errorf("cannot load TLS certificate/key pair: %w", err)
		}
	}
	return c.validateRedis()
}

var redisPrefixRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// validateRedis checks GATEWAY_REDIS_URL / GATEWAY_REDIS_PREFIX.
// SECURITY: rediss:// (TLS) is required for a non-loopback Redis unless
// GATEWAY_ALLOW_INSECURE_HTTP is set for development (CWE-319, NIST SC-8). Error messages
// never include the URL, which may carry a password (CWE-532).
func (c *Config) validateRedis() error {
	if c.RedisURL == "" {
		return nil
	}
	if !redisPrefixRe.MatchString(c.RedisPrefix) {
		return errors.New("GATEWAY_REDIS_PREFIX must be 1-32 characters of [A-Za-z0-9_-]")
	}
	u, err := url.Parse(c.RedisURL)
	if err != nil || u.Host == "" || (u.Scheme != "redis" && u.Scheme != "rediss") {
		return errors.New("GATEWAY_REDIS_URL must be a redis:// or rediss:// URL with a host")
	}
	if u.Scheme == "redis" && !c.AllowInsecureHTTP {
		ip := net.ParseIP(u.Hostname())
		if !strings.EqualFold(u.Hostname(), "localhost") && (ip == nil || !ip.IsLoopback()) {
			return errors.New("GATEWAY_REDIS_URL must use rediss:// (TLS) for a non-loopback Redis; redis:// needs GATEWAY_ALLOW_INSECURE_HTTP=true (development only)")
		}
	}
	return nil
}

func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil || host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
