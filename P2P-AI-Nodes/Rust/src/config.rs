//! Config (NODE-SPEC section 10): same keys/defaults/validation as every other implementation.
use serde_json::{json, Value};
use std::path::{Path, PathBuf};

pub const VERSION: &str = "0.1.0";
pub const HARD_MAX_MODELS: usize = 2;
const MODES: [&str; 5] = ["PUBLIC", "PRIVATE", "TRUSTED", "ADMIN_ONLY", "DISABLED"];

#[derive(Clone, Debug)]
pub struct Config {
    pub node_name: String,
    pub gateway_url: String,
    pub gateway_id: String,
    pub gateway_public_key_hex: String,
    pub identity_key_file: PathBuf,
    /// File holding the gateway enrollment token (sent on hello); empty = none.
    pub enroll_token_file: PathBuf,
    /// JSON file holding the capability record v1 (NODE-SPEC section 10); empty = none.
    pub platform_file: PathBuf,
    pub ollama_url: String,
    pub mode: String,
    pub max_loaded_models: usize,
    pub allowed_models: Vec<String>,
    pub allow_pull: bool,
    /// Re-load one allowed, already-installed model when Ollama has none loaded (never pulls).
    pub auto_load: bool,
    pub max_context_tokens: f64,
    pub max_gpu_util_pct: f64,
    pub max_cpu_util_pct: f64,
    pub max_temp_c: f64,
    pub heartbeat_interval_s: f64,
    pub rate_limit_per_min: u32,
    pub max_concurrent_jobs: usize,
    pub compress_min_bytes: usize,
    pub compress_results: bool,
    pub max_decompressed_bytes: usize,
    pub max_prompt_bytes: usize,
    pub status_listen: String,
    pub hw_cpu_cores: usize,
    pub hw_ram_gb: f64,
    pub hw_gpu_vram_gb: Vec<f64>,
    pub hw_gpu_vendors: Vec<String>,
}

fn get<'a>(v: &'a Value, k: &str) -> Option<&'a Value> {
    v.get(k).filter(|x| !x.is_null())
}
fn s(v: &Value, k: &str, d: &str) -> Result<String, String> {
    match get(v, k) {
        None => Ok(d.to_string()),
        Some(x) => x
            .as_str()
            .map(|x| x.to_string())
            .ok_or(format!("{k} must be a string")),
    }
}
fn f(v: &Value, k: &str, d: f64) -> Result<f64, String> {
    match get(v, k) {
        None => Ok(d),
        Some(x) => x.as_f64().ok_or(format!("{k} must be a number")),
    }
}
fn b(v: &Value, k: &str, d: bool) -> Result<bool, String> {
    match get(v, k) {
        None => Ok(d),
        Some(x) => x.as_bool().ok_or(format!("{k} must be a boolean")),
    }
}

/// Parses and validates a config. SECURITY: TLS pin / client-cert / CA settings are not supported by
/// this build; they are rejected (fail closed) rather than silently ignored.
pub fn parse(text: &str) -> Result<Config, String> {
    let v: Value = serde_json::from_str(text).map_err(|_| "invalid json".to_string())?;
    if !v.is_object() {
        return Err("config must be an object".into());
    }
    if let Some(t) = get(&v, "tls") {
        for k in [
            "ca_file",
            "client_cert_file",
            "client_key_file",
            "pin_sha256",
        ] {
            if t.get(k)
                .and_then(|x| x.as_str())
                .map_or(false, |x| !x.is_empty())
            {
                return Err(format!("tls.{k} is not supported by the Rust build (see README); use the Go/Python/TypeScript node or a TLS sidecar"));
            }
        }
    }
    let hw = get(&v, "hardware").cloned().unwrap_or(json!({}));
    let c = Config {
        node_name: s(&v, "node_name", "")?,
        gateway_url: s(&v, "gateway_url", "")?,
        gateway_id: s(&v, "gateway_id", "")?,
        gateway_public_key_hex: s(&v, "gateway_public_key_hex", "")?.to_lowercase(),
        identity_key_file: PathBuf::from(s(&v, "identity_key_file", "node.key")?),
        enroll_token_file: PathBuf::from(s(&v, "enroll_token_file", "")?),
        platform_file: PathBuf::from(s(&v, "platform_file", "")?),
        ollama_url: s(&v, "ollama_url", "http://127.0.0.1:11434")?,
        mode: s(&v, "mode", "PUBLIC")?,
        max_loaded_models: f(&v, "max_loaded_models", 2.0)?.max(-1.0) as i64 as usize,
        allowed_models: match get(&v, "allowed_models") {
            None => vec![],
            Some(Value::Array(a)) => a
                .iter()
                .filter_map(|x| x.as_str().map(String::from))
                .collect(),
            _ => return Err("allowed_models must be a list".into()),
        },
        allow_pull: b(&v, "allow_pull", false)?,
        auto_load: b(&v, "auto_load", false)?,
        max_context_tokens: f(&v, "max_context_tokens", 8192.0)?,
        max_gpu_util_pct: f(&v, "max_gpu_util_pct", 95.0)?,
        max_cpu_util_pct: f(&v, "max_cpu_util_pct", 95.0)?,
        max_temp_c: f(&v, "max_temp_c", 85.0)?,
        heartbeat_interval_s: f(&v, "heartbeat_interval_s", 5.0)?,
        rate_limit_per_min: f(&v, "rate_limit_per_min", 60.0)? as u32,
        max_concurrent_jobs: f(&v, "max_concurrent_jobs", 2.0)? as usize,
        compress_min_bytes: f(&v, "compress_min_bytes", 1024.0)? as usize,
        compress_results: b(&v, "compress_results", true)?,
        max_decompressed_bytes: f(&v, "max_decompressed_bytes", 16.0 * 1024.0 * 1024.0)? as usize,
        max_prompt_bytes: f(&v, "max_prompt_bytes", 1024.0 * 1024.0)? as usize,
        status_listen: s(&v, "status_listen", "127.0.0.1:8081")?,
        hw_cpu_cores: f(&hw, "cpu_cores", 0.0)? as usize,
        hw_ram_gb: f(&hw, "ram_gb", 0.0)?,
        hw_gpu_vendors: hw
            .get("gpus")
            .and_then(|g| g.as_array())
            .map(|a| {
                a.iter()
                    .map(|g| {
                        g.get("vendor")
                            .and_then(|x| x.as_str())
                            .unwrap_or("")
                            .to_string()
                    })
                    .collect()
            })
            .unwrap_or_default(),
        hw_gpu_vram_gb: hw
            .get("gpus")
            .and_then(|g| g.as_array())
            .map(|a| {
                a.iter()
                    .map(|g| g.get("vram_gb").and_then(|x| x.as_f64()).unwrap_or(0.0))
                    .collect()
            })
            .unwrap_or_default(),
    };
    if c.node_name.is_empty() || c.gateway_url.is_empty() || c.gateway_id.is_empty() {
        return Err("node_name, gateway_url and gateway_id are required".into());
    }
    if !(c.gateway_url.starts_with("http://") || c.gateway_url.starts_with("https://")) {
        return Err("gateway_url must be http(s)".into());
    }
    if c.gateway_public_key_hex.len() != 64
        || !c
            .gateway_public_key_hex
            .chars()
            .all(|x| matches!(x, '0'..='9' | 'a'..='f'))
    {
        return Err("gateway_public_key_hex must be 64 hex chars".into());
    }
    if !MODES.contains(&c.mode.as_str()) {
        return Err("mode invalid".into());
    }
    if get(&v, "max_loaded_models")
        .and_then(|x| x.as_f64())
        .map_or(false, |x| x < 0.0)
    {
        return Err("max_loaded_models must be >= 0".into());
    }
    for (k, val) in [
        ("max_context_tokens", c.max_context_tokens),
        ("rate_limit_per_min", c.rate_limit_per_min as f64),
        ("max_concurrent_jobs", c.max_concurrent_jobs as f64),
        ("compress_min_bytes", c.compress_min_bytes as f64),
        ("max_decompressed_bytes", c.max_decompressed_bytes as f64),
        ("max_prompt_bytes", c.max_prompt_bytes as f64),
        ("heartbeat_interval_s", c.heartbeat_interval_s),
    ] {
        if val <= 0.0 {
            return Err(format!("{k} must be > 0"));
        }
    }
    Ok(c)
}

/// Reads the gateway enrollment token from `path` (config `enroll_token_file`); "" when empty.
///
/// Security: the token is a secret, so it lives in its own file (e.g. a Docker secret), never in
/// the JSON config (CWE-798). It must be 16-512 visible ASCII characters, which also keeps it out
/// of header injection (CWE-113). Fails closed.
pub fn read_enroll_token(path: &Path) -> Result<String, String> {
    if path.as_os_str().is_empty() {
        return Ok(String::new());
    }
    let text =
        std::fs::read_to_string(path).map_err(|_| "cannot read enroll_token_file".to_string())?;
    let tok = text.trim();
    if !(16..=512).contains(&tok.len()) || !tok.bytes().all(|b| (0x21..=0x7e).contains(&b)) {
        return Err("enroll_token_file must contain a 16-512 character token".into());
    }
    Ok(tok.to_string())
}

/// Upper bound on the size of `platform_file` (NODE-SPEC section 10).
pub const MAX_PLATFORM_BYTES: u64 = 16384;

/// Reads the capability record v1 from `path` (config `platform_file`); `None` when empty.
///
/// The record is sent as `platform` in capabilities. Only its shape is checked here (a JSON
/// object whose `capabilities_version` is 1): it is a routing hint the gateway validates field
/// by field.
///
/// Security: at most 16384 bytes are read (CWE-770); any problem is a config error, so the node
/// fails closed at start-up (CWE-20).
pub fn read_platform(path: &Path) -> Result<Option<Value>, String> {
    use std::io::Read;
    if path.as_os_str().is_empty() {
        return Ok(None);
    }
    let file = std::fs::File::open(path).map_err(|_| "cannot read platform_file".to_string())?;
    let mut data = Vec::new();
    // SECURITY: read one byte past the limit so an oversized file is detected without reading
    // all of it into memory (CWE-770).
    file.take(MAX_PLATFORM_BYTES + 1)
        .read_to_end(&mut data)
        .map_err(|_| "cannot read platform_file".to_string())?;
    if data.len() as u64 > MAX_PLATFORM_BYTES {
        return Err("platform_file is larger than 16384 bytes".into());
    }
    let rec: Value = serde_json::from_slice(&data)
        .map_err(|_| "platform_file must hold a JSON object".to_string())?;
    if !rec.is_object() {
        return Err("platform_file must hold a JSON object".into());
    }
    if rec.get("capabilities_version").and_then(Value::as_f64) != Some(1.0) {
        return Err("platform_file capabilities_version must be 1".into());
    }
    Ok(Some(rec))
}

pub fn load(file: Option<&str>) -> Result<Config, String> {
    let p = match file {
        Some(p) if !p.is_empty() => p.to_string(),
        _ => std::env::var("P2P_NODE_CONFIG")
            .map_err(|_| "--config or P2P_NODE_CONFIG required".to_string())?,
    };
    let text = std::fs::read_to_string(&p).map_err(|_| "cannot read config".to_string())?;
    let mut c = parse(&text)?;
    if !c.identity_key_file.is_absolute() {
        let base = Path::new(&p)
            .canonicalize()
            .ok()
            .and_then(|x| x.parent().map(|y| y.to_path_buf()))
            .unwrap_or_default();
        c.identity_key_file = base.join(&c.identity_key_file);
    }
    if !c.enroll_token_file.as_os_str().is_empty() && !c.enroll_token_file.is_absolute() {
        let base = Path::new(&p)
            .canonicalize()
            .ok()
            .and_then(|x| x.parent().map(|y| y.to_path_buf()))
            .unwrap_or_default();
        c.enroll_token_file = base.join(&c.enroll_token_file);
    }
    if !c.platform_file.as_os_str().is_empty() && !c.platform_file.is_absolute() {
        let base = Path::new(&p)
            .canonicalize()
            .ok()
            .and_then(|x| x.parent().map(|y| y.to_path_buf()))
            .unwrap_or_default();
        c.platform_file = base.join(&c.platform_file);
    }
    Ok(c)
}
