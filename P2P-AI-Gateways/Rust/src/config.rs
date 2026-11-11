//! config.rs: environment configuration (SPEC.md section 3).
//! SECURITY: fail closed on weak or missing secrets (CWE-798, NIST IA-5); bounded numeric limits; an unsafe or
//! invalid GATEWAY_MODEL_CATALOG_FILE stops start-up (model_catalog.rs, CWE-636).

use std::collections::HashMap;
use std::sync::Arc;

use crate::core::Trust;
use crate::model_catalog::{load_model_catalog, ModelCatalog};

/// One routing tier.
#[derive(Clone, Debug, PartialEq)]
pub struct Cluster {
    pub name: String,
    pub min_gb: f64,
}

/// All gateway settings (`GATEWAY_*` environment variables).
#[derive(Clone, Debug)]
pub struct Config {
    /// GATEWAY_LOG_FORMAT: "text" or "json" (docs/features/gateway-structured-logs.md).
    pub log_format: String,
    /// GATEWAY_ACCESS_LOG: one line per request; the audit record (NIST AU-2, AU-12). Default true.
    pub access_log: bool,
    pub listen: String,
    pub admin_key: String,
    pub enroll_token: String,
    pub ollama_url: String,
    pub signing_key: String,
    pub state_file: String,
    /// GATEWAY_ADMIN_ALLOW_CIDRS: only these client addresses may use admin API paths (admin_observe.rs).
    pub admin_allow_cidrs: Vec<String>,
    /// GATEWAY_ADMIN_HISTORY_FILE keeps the admin usage history and audit trail across restarts; _DAYS is the audit retention.
    pub admin_history_file: String,
    pub admin_history_days: i64,
    pub tls_cert: String,
    pub tls_key: String,
    pub allow_insecure_http: bool,
    /// Bearer token for GET /metrics (secret, from a secrets manager). Empty: the endpoint does not exist (404).
    pub metrics_token: String,
    pub local_vram_gb: f64,
    pub clusters: Vec<Cluster>,
    pub distributed_models: Vec<String>,
    pub routing_mode: String,
    pub max_body_bytes: usize,
    /// GATEWAY_MAX_OUTPUT_TOKENS: the default and the cap for the tokens one request may generate (options.rs
    /// `cap_output`, CWE-770). 1..1000000, default 4096.
    pub max_output_tokens: i64,
    pub ip_rate_rps: f64,
    pub ip_rate_burst: f64,
    pub key_rate_rps: f64,
    pub key_rate_burst: f64,
    pub max_concurrent_per_key: usize,
    pub max_concurrent_global: usize,
    pub auth_fail_limit: usize,
    pub default_monthly_tokens: i64,
    pub heartbeat_timeout_sec: f64,
    pub rebalance_interval_sec: f64,
    pub node_timeout_sec: f64,
    pub compress_min_bytes: usize,
    pub context_budget_tokens: usize,
    pub allow_private_nodes: bool,
    pub model_vram_gb: HashMap<String, f64>,
    /// GATEWAY_NODE_TRUST: level of every node that enrolls with the shared token (trusted or public, never private).
    pub node_trust: Trust,
    /// GATEWAY_DEFAULT_MIN_TRUST: lowest node level a key may use when its admin did not set `min_trust`.
    pub default_min_trust: Trust,
    /// GATEWAY_MODEL_CATALOG_FILE: the operator's model allow-list with pinned digests (model_catalog.rs). Empty: off.
    pub model_catalog_file: String,
    /// GATEWAY_MODEL_AUTO_PROVISION: Go gateway only (needs attached nodes); `validate` refuses true here.
    pub model_auto_provision: bool,
    /// The loaded catalog (`from_lookup` loads it, so a bad file is a configuration error at start-up).
    pub model_catalog: Option<Arc<ModelCatalog>>,
}

impl Default for Config {
    fn default() -> Self {
        Config {
            log_format: "text".into(),
            access_log: true,
            listen: "127.0.0.1:8080".into(),
            admin_key: String::new(),
            enroll_token: String::new(),
            ollama_url: String::new(),
            signing_key: String::new(),
            state_file: String::new(),
            admin_allow_cidrs: Vec::new(),
            admin_history_file: String::new(),
            admin_history_days: 30,
            tls_cert: String::new(),
            tls_key: String::new(),
            allow_insecure_http: false,
            metrics_token: String::new(),
            local_vram_gb: 24.0,
            clusters: vec![
                Cluster {
                    name: "edge".into(),
                    min_gb: 0.0,
                },
                Cluster {
                    name: "mid".into(),
                    min_gb: 16.0,
                },
                Cluster {
                    name: "apex".into(),
                    min_gb: 64.0,
                },
            ],
            distributed_models: vec![],
            routing_mode: "climb".into(),
            max_body_bytes: 4_194_304,
            max_output_tokens: crate::options::DEFAULT_MAX_OUTPUT,
            ip_rate_rps: 20.0,
            ip_rate_burst: 40.0,
            key_rate_rps: 5.0,
            key_rate_burst: 10.0,
            max_concurrent_per_key: 4,
            max_concurrent_global: 256,
            auth_fail_limit: 10,
            default_monthly_tokens: 1_000_000,
            heartbeat_timeout_sec: 30.0,
            rebalance_interval_sec: 15.0,
            node_timeout_sec: 300.0,
            compress_min_bytes: 1024,
            context_budget_tokens: 32768,
            allow_private_nodes: true,
            model_vram_gb: HashMap::new(),
            node_trust: Trust::Trusted,
            default_min_trust: Trust::Trusted,
            model_catalog_file: String::new(),
            model_auto_provision: false,
            model_catalog: None,
        }
    }
}

fn valid_cluster_name(s: &str) -> bool {
    !s.is_empty()
        && s.chars()
            .all(|c| c.is_ascii_alphanumeric() || c == '_' || c == '-')
}

/// Parses `name:minvram,...`; `apex >= 0` overrides the last cluster's minimum.
pub fn parse_clusters(spec: &str, apex: f64) -> Result<Vec<Cluster>, String> {
    let mut out: Vec<Cluster> = vec![];
    for raw in spec.split(',') {
        let part = raw.trim();
        if part.is_empty() {
            continue;
        }
        let (name, v) = part.split_once(':').unwrap_or((part, ""));
        let name = name.trim();
        if !valid_cluster_name(name) {
            return Err(format!("invalid cluster name {:?}", name));
        }
        let mut n = 0.0;
        if !v.is_empty() {
            n = v
                .trim()
                .parse::<f64>()
                .map_err(|_| format!("invalid cluster vram in {:?}", part))?;
            if !n.is_finite() || n < 0.0 {
                return Err(format!("invalid cluster vram in {:?}", part));
            }
        }
        out.push(Cluster {
            name: name.to_string(),
            min_gb: n,
        });
    }
    if out.is_empty() {
        return Err("at least one cluster is required".into());
    }
    if apex >= 0.0 {
        let last = out.len() - 1;
        out[last].min_gb = apex;
    }
    for i in 0..out.len() {
        if i > 0 && out[i].min_gb <= out[i - 1].min_gb {
            return Err("cluster min_vram_gb must be strictly ascending".into());
        }
        if out[i].name == "distributed" || out[..i].iter().any(|c| c.name == out[i].name) {
            return Err("cluster names must be unique and not 'distributed'".into());
        }
    }
    Ok(out)
}

const SECRET_FILE_VARS: [&str; 4] = ["ADMIN_KEY", "ENROLL_TOKEN", "SIGNING_KEY", "METRICS_TOKEN"];
const MAX_SECRET_FILE_BYTES: u64 = 4096;

/// Reads GATEWAY_<NAME>_FILE for the secret settings into GATEWAY_<NAME> values.
/// SECURITY: secrets in files (Compose/Kubernetes secrets) stay out of `docker inspect` and
/// /proc/<pid>/environ (CWE-526, ASVS V2.10.4). Both forms set is an error (no silent precedence); the file
/// must be a regular, non-empty file of at most 4 KiB (CWE-400); errors never include the content (CWE-209).
fn read_secret_files(get: &dyn Fn(&str) -> Option<String>) -> Result<HashMap<String, String>, String> {
    let mut out = HashMap::new();
    for n in SECRET_FILE_VARS {
        let path = get(&format!("GATEWAY_{n}_FILE")).unwrap_or_default();
        let path = path.trim();
        if path.is_empty() {
            continue;
        }
        if get(&format!("GATEWAY_{n}")).map_or(false, |v| !v.is_empty()) {
            return Err(format!("set only one of GATEWAY_{n} and GATEWAY_{n}_FILE"));
        }
        let bad = || format!("GATEWAY_{n}_FILE must name a readable regular file of at most {MAX_SECRET_FILE_BYTES} bytes");
        let meta = std::fs::metadata(path).map_err(|_| bad())?;
        if !meta.is_file() || meta.len() > MAX_SECRET_FILE_BYTES {
            return Err(bad());
        }
        let v = std::fs::read_to_string(path).map_err(|_| bad())?;
        let v = v.strip_suffix('\n').unwrap_or(&v);
        let v = v.strip_suffix('\r').unwrap_or(v);
        if v.is_empty() {
            return Err(format!("GATEWAY_{n}_FILE is empty"));
        }
        out.insert(format!("GATEWAY_{n}"), v.to_string());
    }
    Ok(out)
}

impl Config {
    /// Builds and validates a configuration from an env-style lookup.
    pub fn from_lookup(get_in: &dyn Fn(&str) -> Option<String>) -> Result<Config, String> {
        let files = read_secret_files(get_in)?;
        let get = |k: &str| -> Option<String> { files.get(k).cloned().or_else(|| get_in(k)) };
        let get: &dyn Fn(&str) -> Option<String> = &get;
        let mut c = Config::default();
        let g = |k: &str, d: &str| -> String {
            match get(&format!("GATEWAY_{k}")) {
                Some(v) if !v.is_empty() => v,
                _ => d.to_string(),
            }
        };
        let num = |k: &str, d: f64| -> Result<f64, String> {
            let f: f64 = g(k, &d.to_string())
                .trim()
                .parse()
                .map_err(|_| format!("GATEWAY_{k} must be a number"))?;
            if !f.is_finite() {
                return Err(format!("GATEWAY_{k} must be a number"));
            }
            Ok(f)
        };
        c.listen = g("LISTEN", &c.listen);
        c.log_format = g("LOG_FORMAT", "text").trim().to_lowercase();
        // SECURITY: the access log is the audit record; only an explicit false value turns it off and a typo stops
        // start-up instead of silently disabling it (fail closed, NIST AU-12, CWE-778).
        c.access_log = match g("ACCESS_LOG", "true").trim().to_lowercase().as_str() {
            "1" | "true" | "yes" | "on" => true,
            "0" | "false" | "no" | "off" => false,
            _ => return Err("GATEWAY_ACCESS_LOG must be true or false".into()),
        };
        c.admin_key = g("ADMIN_KEY", "");
        c.enroll_token = g("ENROLL_TOKEN", "");
        c.signing_key = g("SIGNING_KEY", "");
        c.ollama_url = g("OLLAMA_URL", "").trim_end_matches('/').to_string();
        c.local_vram_gb = num("LOCAL_VRAM_GB", c.local_vram_gb)?;
        let apex = if g("APEX_MIN_VRAM_GB", "").is_empty() {
            -1.0
        } else {
            num("APEX_MIN_VRAM_GB", 0.0)?
        };
        c.clusters = parse_clusters(&g("CLUSTERS", "edge:0,mid:16,apex:64"), apex)?;
        c.distributed_models = g("DISTRIBUTED_MODELS", "")
            .split(',')
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty())
            .collect();
        c.routing_mode = g("ROUTING_MODE", "climb");
        c.max_body_bytes = num("MAX_BODY_BYTES", c.max_body_bytes as f64)?.max(0.0) as usize;
        let mot = num("MAX_OUTPUT_TOKENS", c.max_output_tokens as f64)?;
        if mot.fract() != 0.0 || !(1.0..=1_000_000.0).contains(&mot) {
            return Err("GATEWAY_MAX_OUTPUT_TOKENS must be 1..1000000".into());
        }
        c.max_output_tokens = mot as i64;
        c.ip_rate_rps = num("IP_RATE_RPS", c.ip_rate_rps)?;
        c.ip_rate_burst = num("IP_RATE_BURST", c.ip_rate_burst)?;
        c.key_rate_rps = num("KEY_RATE_RPS", c.key_rate_rps)?;
        c.key_rate_burst = num("KEY_RATE_BURST", c.key_rate_burst)?;
        c.max_concurrent_per_key =
            num("MAX_CONCURRENT_PER_KEY", c.max_concurrent_per_key as f64)?.max(0.0) as usize;
        c.max_concurrent_global =
            num("MAX_CONCURRENT_GLOBAL", c.max_concurrent_global as f64)?.max(0.0) as usize;
        c.auth_fail_limit = num("AUTH_FAIL_LIMIT", c.auth_fail_limit as f64)?.max(1.0) as usize;
        c.default_monthly_tokens =
            num("DEFAULT_MONTHLY_TOKENS", c.default_monthly_tokens as f64)? as i64;
        c.heartbeat_timeout_sec = num("HEARTBEAT_TIMEOUT_SEC", c.heartbeat_timeout_sec)?;
        c.rebalance_interval_sec =
            num("REBALANCE_INTERVAL_SEC", c.rebalance_interval_sec)?.max(0.1);
        c.node_timeout_sec = num("NODE_TIMEOUT_SEC", c.node_timeout_sec)?.max(1.0);
        c.compress_min_bytes =
            num("COMPRESS_MIN_BYTES", c.compress_min_bytes as f64)?.max(0.0) as usize;
        c.context_budget_tokens =
            num("CONTEXT_BUDGET_TOKENS", c.context_budget_tokens as f64)?.max(1.0) as usize;
        if matches!(
            g("ALLOW_PRIVATE_NODES", "true").to_lowercase().as_str(),
            "0" | "false" | "no" | "off"
        ) {
            c.allow_private_nodes = false;
        }
        let mv = g("MODEL_VRAM_GB", "");
        if !mv.is_empty() {
            c.model_vram_gb = serde_json::from_str(&mv)
                .map_err(|_| "GATEWAY_MODEL_VRAM_GB must be JSON".to_string())?;
        }
        c.state_file = g("STATE_FILE", "");
        c.admin_allow_cidrs = g("ADMIN_ALLOW_CIDRS", "").split(',').map(|x| x.trim().to_string()).filter(|x| !x.is_empty()).collect();
        c.admin_history_file = g("ADMIN_HISTORY_FILE", "");
        c.admin_history_days = g("ADMIN_HISTORY_DAYS", "30").trim().parse().map_err(|_| "GATEWAY_ADMIN_HISTORY_DAYS must be 1..90".to_string())?;
        c.metrics_token = g("METRICS_TOKEN", "");
        c.tls_cert = g("TLS_CERT", "");
        c.tls_key = g("TLS_KEY", "");
        c.allow_insecure_http = matches!(
            g("ALLOW_INSECURE_HTTP", "false").to_lowercase().as_str(),
            "1" | "true" | "yes" | "on"
        );
        // SECURITY: allow-listed levels; an unknown value stops start-up instead of guessing (fail closed, CWE-20).
        c.node_trust = Trust::parse(&g("NODE_TRUST", "trusted"))
            .ok_or("GATEWAY_NODE_TRUST must be trusted or public")?;
        c.default_min_trust = Trust::parse(&g("DEFAULT_MIN_TRUST", "trusted"))
            .ok_or("GATEWAY_DEFAULT_MIN_TRUST must be private, trusted or public")?;
        c.model_catalog_file = g("MODEL_CATALOG_FILE", "");
        c.model_auto_provision = matches!(
            g("MODEL_AUTO_PROVISION", "false").to_lowercase().as_str(),
            "1" | "true" | "yes" | "on"
        );
        c.validate()?;
        // SECURITY: an unreadable, unsafe or invalid catalog stops start-up instead of serving without the allow-list
        // (fail closed, CWE-636). The message names the problem, never file content (CWE-117).
        c.model_catalog = load_model_catalog(&c.model_catalog_file)
            .map_err(|e| format!("GATEWAY_MODEL_CATALOG_FILE: {e}"))?
            .map(Arc::new);
        Ok(c)
    }

    /// Reads the process environment.
    pub fn from_env() -> Result<Config, String> {
        Config::from_lookup(&|k| std::env::var(k).ok())
    }

    /// Enforces secure minimums.
    pub fn validate(&self) -> Result<(), String> {
        crate::admin_observe::parse_admin_allow(&self.admin_allow_cidrs)?;
        if self.log_format != "text" && self.log_format != "json" {
            return Err("GATEWAY_LOG_FORMAT must be text or json".into());
        }
        if !(1..=90).contains(&self.admin_history_days) {
            return Err("GATEWAY_ADMIN_HISTORY_DAYS must be 1..90".into());
        }
        if self.admin_key.len() < 16 {
            return Err("GATEWAY_ADMIN_KEY is required and must be at least 16 characters".into());
        }
        if !self.enroll_token.is_empty() && self.enroll_token.len() < 16 {
            return Err("GATEWAY_ENROLL_TOKEN must be at least 16 characters".into());
        }
        // SECURITY: the scrape token is its own least-privilege credential (NIST AC-6): long enough to resist
        // guessing and never equal to a secret that can do more (same rule as the Go gateway).
        if !self.metrics_token.is_empty() && self.metrics_token.len() < 16 {
            return Err("GATEWAY_METRICS_TOKEN must be at least 16 characters".into());
        }
        if !self.metrics_token.is_empty()
            && (crate::core::safe_equal(&self.metrics_token, &self.admin_key)
                || (!self.enroll_token.is_empty()
                    && crate::core::safe_equal(&self.metrics_token, &self.enroll_token)))
        {
            return Err(
                "GATEWAY_METRICS_TOKEN must differ from GATEWAY_ADMIN_KEY and GATEWAY_ENROLL_TOKEN"
                    .into(),
            );
        }
        if self.routing_mode != "climb" && self.routing_mode != "tiered" {
            return Err("GATEWAY_ROUTING_MODE must be climb or tiered".into());
        }
        // SECURITY: anyone holding the shared enrollment token would get this level, so it can never be private; an
        // admin raises single nodes instead (docs/public-network.md 2.2, CWE-807, NIST AC-6).
        if self.node_trust == Trust::Private {
            return Err("GATEWAY_NODE_TRUST must be trusted or public".into());
        }
        // Auto-provisioning sends signed load_model commands to attached NODE-SPEC nodes; this gateway has none, so
        // the setting is refused rather than silently ignored (docs/features/model-catalog.md).
        if self.model_auto_provision {
            return Err(
                "GATEWAY_MODEL_AUTO_PROVISION needs attached nodes, which only the Go gateway has"
                    .into(),
            );
        }
        if self.clusters.is_empty() || self.clusters.len() > 16 {
            return Err("cluster count must be 1..16".into());
        }
        if self.max_body_bytes < 1024 {
            return Err("GATEWAY_MAX_BODY_BYTES too small".into());
        }
        // SECURITY: every request's output is bounded (CWE-770, OWASP API4)
        if !(1..=1_000_000).contains(&self.max_output_tokens) {
            return Err("GATEWAY_MAX_OUTPUT_TOKENS must be 1..1000000".into());
        }
        if self.tls_cert.is_empty() != self.tls_key.is_empty() {
            return Err("TLS_CERT and TLS_KEY must be set together".into());
        }
        if self.tls_cert.is_empty()
            && !self.allow_insecure_http
            && !is_loopback_listen(&self.listen)
        {
            return Err("public non-loopback HTTP is disabled; configure TLS_CERT/TLS_KEY or explicitly set GATEWAY_ALLOW_INSECURE_HTTP=true for development".into());
        }
        Ok(())
    }
}

fn is_loopback_listen(listen: &str) -> bool {
    let Some((raw_host, _)) = listen.rsplit_once(':') else {
        return false;
    };
    let host = raw_host
        .strip_prefix('[')
        .and_then(|s| s.strip_suffix(']'))
        .unwrap_or(raw_host);
    if host.eq_ignore_ascii_case("localhost") {
        return true;
    }
    host.parse::<std::net::IpAddr>()
        .map(|ip| ip.is_loopback())
        .unwrap_or(false)
}
