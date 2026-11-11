//! core.rs: rate limiting, API keys, metering, compression, registry, validation, request signing, trust levels.
//! Controls: CWE-770 (buckets/caps), CWE-307 (lockout), CWE-918 (SSRF), CWE-208 (constant-time),
//! CWE-256 (hash-only key storage), NIST SC-5, IA-5, SC-13; per-key model allow-lists (`may_use`, OWASP API5,
//! CWE-639) that fail closed when a stored list is malformed (CWE-636).
//! Trust levels (docs/public-network.md section 2): a node's level is set by the gateway, never by the node
//! (CWE-807), and routing only uses nodes at or above the level a request needs (NIST AC-4, SC-24 fail closed).
//! Model catalog (model_catalog.rs, GATEWAY_MODEL_CATALOG_FILE): under a catalog, `Registry::catalog_reason` keeps
//! every unlisted model and every node that does not prove the pinned digest out of routing (CWE-494, CWE-345).

use std::collections::HashMap;
use std::io::Write;
use std::sync::{Arc, Mutex, OnceLock};
use std::time::{Instant, SystemTime, UNIX_EPOCH};

use base64::Engine;
use hmac::{Hmac, Mac};
use rand::RngCore;
use regex::Regex;
use serde::{Deserialize, Serialize};
use serde_json::{json, Map, Value};
use sha2::{Digest, Sha256};
use subtle::ConstantTimeEq;

use crate::config::Cluster;
use crate::model_catalog::{model_key, ModelCatalog};

/// Seconds source; injectable for tests.
pub type Clock = Arc<dyn Fn() -> f64 + Send + Sync>;

/// Monotonic seconds since process start.
pub fn mono_clock() -> Clock {
    static START: OnceLock<Instant> = OnceLock::new();
    let s = *START.get_or_init(Instant::now);
    Arc::new(move || s.elapsed().as_secs_f64())
}

pub fn lock<T>(m: &Mutex<T>) -> std::sync::MutexGuard<'_, T> {
    m.lock().unwrap_or_else(|e| e.into_inner())
}

pub fn rand_hex(n: usize) -> String {
    let mut b = vec![0u8; n];
    rand::rngs::OsRng.fill_bytes(&mut b); // SECURITY: OS CSPRNG
    hex::encode(b)
}

pub fn sha256_hex(b: &[u8]) -> String {
    hex::encode(Sha256::digest(b))
}

/// Constant-time secret comparison (hashing equalises length).
pub fn safe_equal(a: &str, b: &str) -> bool {
    let ha = Sha256::digest(a.as_bytes());
    let hb = Sha256::digest(b.as_bytes());
    ha.as_slice().ct_eq(hb.as_slice()).into()
}

/// ceil(len/4) token estimate.
pub fn estimate_tokens(s: &str) -> i64 {
    s.len().div_ceil(4) as i64
}

fn civil(secs: i64) -> (i64, u32, u32, u32, u32, u32) {
    let days = secs.div_euclid(86400);
    let rem = secs.rem_euclid(86400);
    let z = days + 719468;
    let era = z.div_euclid(146097);
    let doe = z.rem_euclid(146097);
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
    let y = yoe + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let m = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    let y = if m <= 2 { y + 1 } else { y };
    (
        y,
        m,
        d,
        (rem / 3600) as u32,
        ((rem % 3600) / 60) as u32,
        (rem % 60) as u32,
    )
}

pub fn unix_now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0)
}

/// UTC YYYY-MM metering period.
pub fn month_key() -> String {
    let (y, m, ..) = civil(unix_now());
    format!("{y:04}-{m:02}")
}

pub fn rfc3339_now() -> String {
    let (y, mo, d, h, mi, s) = civil(unix_now());
    format!("{y:04}-{mo:02}-{d:02}T{h:02}:{mi:02}:{s:02}Z")
}

// ---------------------------------------------------------------- token bucket / limiter

pub struct TokenBucket {
    rate: f64,
    burst: f64,
    tokens: f64,
    last: f64,
}

impl TokenBucket {
    pub fn new(rate: f64, burst: f64, now: f64) -> Self {
        TokenBucket {
            rate,
            burst,
            tokens: burst,
            last: now,
        }
    }

    /// Takes one token; returns (allowed, retry_after_seconds).
    pub fn allow(&mut self, now: f64) -> (bool, f64) {
        self.tokens = self.burst.min(self.tokens + (now - self.last) * self.rate);
        self.last = now;
        if self.tokens >= 1.0 {
            self.tokens -= 1.0;
            return (true, 0.0);
        }
        if self.rate > 0.0 {
            return (false, (1.0 - self.tokens) / self.rate);
        }
        (false, 3600.0)
    }
}

/// Keyed buckets with bounded memory (CWE-400).
pub struct RateLimiter {
    rate: f64,
    burst: f64,
    clock: Clock,
    max_keys: usize,
    buckets: Mutex<HashMap<String, TokenBucket>>,
}

impl RateLimiter {
    pub fn new(rate: f64, burst: f64, clock: Clock, max_keys: usize) -> Self {
        RateLimiter {
            rate,
            burst,
            clock,
            max_keys,
            buckets: Mutex::new(HashMap::new()),
        }
    }

    /// `rate <= 0` selects the limiter defaults.
    pub fn allow(&self, key: &str, rate: f64, burst: f64) -> (bool, f64) {
        let now = (self.clock)();
        let mut m = lock(&self.buckets);
        if !m.contains_key(key) {
            if m.len() >= self.max_keys {
                m.retain(|_, v| v.tokens + (now - v.last) * v.rate < v.burst);
                if m.len() >= self.max_keys {
                    m.clear();
                }
            }
            let (r, b) = if rate <= 0.0 {
                (self.rate, self.burst)
            } else {
                (rate, burst)
            };
            m.insert(key.to_string(), TokenBucket::new(r, b, now));
        }
        m.get_mut(key).map(|b| b.allow(now)).unwrap_or((true, 0.0))
    }

    pub fn size(&self) -> usize {
        lock(&self.buckets).len()
    }
}

/// Per-IP failure timestamps (seconds) and per-IP lockout deadlines, kept under one lock.
type FailState = (HashMap<String, Vec<f64>>, HashMap<String, f64>);

/// Locks an IP out after repeated auth failures (CWE-307).
pub struct AuthFailTracker {
    limit: usize,
    window: f64,
    lockout: f64,
    clock: Clock,
    inner: Mutex<FailState>,
}

impl AuthFailTracker {
    pub fn new(limit: usize, window: f64, lockout: f64, clock: Clock) -> Self {
        AuthFailTracker {
            limit,
            window,
            lockout,
            clock,
            inner: Mutex::new((HashMap::new(), HashMap::new())),
        }
    }

    /// Remaining lockout seconds, or 0.
    pub fn locked_for(&self, ip: &str) -> f64 {
        let now = (self.clock)();
        let mut g = lock(&self.inner);
        if let Some(&u) = g.1.get(ip) {
            if u > now {
                return u - now;
            }
            g.1.remove(ip);
        }
        0.0
    }

    pub fn failure(&self, ip: &str) {
        let now = (self.clock)();
        let mut g = lock(&self.inner);
        if g.0.len() > 50_000 {
            g.0.clear();
        }
        let window = self.window;
        let list = g.0.entry(ip.to_string()).or_default();
        list.retain(|t| now - t < window);
        list.push(now);
        if list.len() >= self.limit {
            g.0.remove(ip);
            g.1.insert(ip.to_string(), now + self.lockout);
        }
    }

    pub fn success(&self, ip: &str) {
        lock(&self.inner).0.remove(ip);
    }
}

// ---------------------------------------------------------------- keys & metering

// ---------------------------------------------------------------- trust levels

/// Who may see a request: `Private` (operator only) > `Trusted` (approved contributors) > `Public` (anyone).
/// The derived order follows the declaration order, so `a >= b` means "a is at least as trusted as b".
/// `Default` is `Public`, the lowest level, so a node built without an explicit level can never serve more than
/// public requests (fail closed).
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, PartialOrd, Ord, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Trust {
    #[default]
    Public,
    Trusted,
    Private,
}

impl Trust {
    /// Allow-list parse (CWE-20): exactly `private`, `trusted` or `public`; no case folding or trimming.
    pub fn parse(s: &str) -> Option<Trust> {
        match s {
            "private" => Some(Trust::Private),
            "trusted" => Some(Trust::Trusted),
            "public" => Some(Trust::Public),
            _ => None,
        }
    }

    pub fn as_str(self) -> &'static str {
        match self {
            Trust::Private => "private",
            Trust::Trusted => "trusted",
            Trust::Public => "public",
        }
    }

    /// True when a node at this level may serve a request that needs `required`.
    pub fn meets(self, required: Trust) -> bool {
        self >= required
    }
}

/// State-file reader for `min_trust`: an unknown value (a hand-edited file) becomes `None` instead of failing the
/// whole file, and `KeyStore::load` then gives the key the operator's default, never a wider level.
fn lenient_trust<'de, D: serde::Deserializer<'de>>(d: D) -> Result<Option<Trust>, D::Error> {
    let v = Option::<Value>::deserialize(d)?;
    Ok(v.as_ref().and_then(|v| v.as_str()).and_then(Trust::parse))
}

/// `min_trust`: the lowest node level this key's requests may use (docs/public-network.md 2.3). It is `None` only
/// while a key saved before trust levels is being loaded; `KeyStore` fills it in.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct ApiKey {
    pub id: String,
    pub name: String,
    pub role: String,
    pub hash: String,
    pub monthly_cap: Option<i64>,
    pub rps: Option<f64>,
    #[serde(default, deserialize_with = "lenient_trust")]
    pub min_trust: Option<Trust>,
    /// Optional model allow-list (see `may_use`): exact names (":latest" optional) or prefixes ending in "*".
    /// None or empty: every model. Validated by `valid_model_scope` on create and on load.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub models: Option<Vec<String>>,
}

impl ApiKey {
    /// The key's level. SECURITY: a missing value means the strictest level (fail closed), although `KeyStore`
    /// always sets one.
    pub fn trust(&self) -> Trust {
        self.min_trust.unwrap_or(Trust::Private)
    }
}

/// Longest allow-list a key may carry (CWE-770: bounded per-request matching work).
pub const MAX_KEY_MODELS: usize = 64;

/// Whether s is a model name this gateway accepts: Ollama names, tags and namespaces (`hf.co/org/x:Q4_K_M`), at
/// most 200 bytes, no spaces or control characters (CWE-20, CWE-117: names are logged).
pub fn valid_model_name(s: &str) -> bool {
    static RE: OnceLock<Regex> = OnceLock::new();
    RE.get_or_init(|| Regex::new(r"^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$").unwrap())
        .is_match(s)
}

/// Validate a requested allow-list (JSON from the admin API or the state file).
/// Returns Ok(None) for absent/null or an empty list (every model), Ok(Some(list)) for a valid list, or Err with a
/// 400 message. Each entry is "*", a valid model name, or a valid model name followed by "*" (prefix match).
///
/// SECURITY: allow-list validation (CWE-20); bounded length (CWE-770).
pub fn valid_model_scope(v: Option<&Value>) -> Result<Option<Vec<String>>, String> {
    let l = match v {
        None | Some(Value::Null) => return Ok(None),
        Some(Value::Array(l)) if l.len() <= MAX_KEY_MODELS => l,
        _ => return Err("models must be a list of at most 64 model names".into()),
    };
    let mut out = Vec::with_capacity(l.len());
    for m in l {
        let Some(s) = m.as_str() else {
            return Err("invalid model in models".into());
        };
        let core = s.strip_suffix('*').unwrap_or(s);
        if s != "*" && !valid_model_name(core) {
            return Err("invalid model in models".into());
        }
        out.push(s.to_string());
    }
    Ok(if out.is_empty() { None } else { Some(out) })
}

/// Drop a ":latest" tag, which Ollama treats as the same model.
pub fn model_base(m: &str) -> &str {
    m.strip_suffix(":latest").unwrap_or(m)
}

/// Whether key may list and use model.
///
/// SECURITY: the single entitlement check for the catalog and every inference route (OWASP API5, CWE-639); deny
/// by default once a list is set. Admin keys and keys without a list may use every model.
pub fn may_use(key: &ApiKey, model: &str) -> bool {
    if key.role == "admin" {
        return true;
    }
    let Some(list) = key.models.as_ref().filter(|l| !l.is_empty()) else {
        return true;
    };
    let b = model_base(model);
    list.iter().any(|e| match e.strip_suffix('*') {
        Some(prefix) => model.starts_with(prefix),
        None => model_base(e) == b,
    })
}

#[derive(Clone, Debug, Default, Serialize, Deserialize)]
pub struct Usage {
    pub prompt_tokens: i64,
    pub completion_tokens: i64,
    pub requests: i64,
}

#[derive(Default, Serialize, Deserialize)]
struct Persisted {
    keys: Vec<ApiKey>,
    usage: HashMap<String, HashMap<String, Usage>>,
}

/// The state file as read: keys stay raw JSON so one malformed key is skipped on its own (see `KeyStore::load`).
#[derive(Default, Deserialize)]
struct PersistedIn {
    #[serde(default)]
    keys: Vec<Value>,
    #[serde(default)]
    usage: HashMap<String, HashMap<String, Usage>>,
}

#[derive(Default)]
struct KeyInner {
    keys: HashMap<String, ApiKey>,
    by_hash: HashMap<String, String>,
    usage: HashMap<String, HashMap<String, Usage>>,
    dirty: bool,
}

/// Keeps only SHA-256 key hashes (CWE-256) and monthly usage.
pub struct KeyStore {
    inner: Mutex<KeyInner>,
    default_cap: i64,
    state_file: String,
    /// GATEWAY_DEFAULT_MIN_TRUST: root admin key, new keys without min_trust, and keys saved before trust levels.
    default_min_trust: Trust,
    /// Hourly usage for the admin charts (admin_observe.rs).
    pub hist: crate::admin_observe::UsageHistory,
}

pub fn valid_name(s: &str) -> bool {
    (1..=64).contains(&s.chars().count())
        && s.chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '_' | ' ' | '.' | '@' | '-'))
}

impl KeyStore {
    /// A store whose default key level is `trusted` (the GATEWAY_DEFAULT_MIN_TRUST default).
    pub fn new(admin_key: &str, default_cap: i64, state_file: &str) -> Self {
        KeyStore::with_min_trust(admin_key, default_cap, state_file, Trust::Trusted)
    }

    /// A store with an explicit default key level (GATEWAY_DEFAULT_MIN_TRUST).
    pub fn with_min_trust(
        admin_key: &str,
        default_cap: i64,
        state_file: &str,
        default_min_trust: Trust,
    ) -> Self {
        let ks = KeyStore {
            inner: Mutex::new(KeyInner::default()),
            default_cap,
            state_file: state_file.to_string(),
            default_min_trust,
            hist: Default::default(),
        };
        {
            let mut g = lock(&ks.inner);
            let root = ApiKey {
                id: "admin-root".into(),
                name: "root".into(),
                role: "admin".into(),
                hash: sha256_hex(admin_key.as_bytes()),
                monthly_cap: None,
                rps: None,
                min_trust: Some(default_min_trust),
                models: None,
            };
            g.by_hash.insert(root.hash.clone(), root.id.clone());
            g.keys.insert(root.id.clone(), root);
        }
        ks.load();
        ks
    }

    /// Returns the key record and the secret (shown once). The key gets the default level.
    /// `models`: the optional allow-list as JSON (absent/null = every model), validated by `valid_model_scope`.
    pub fn create(
        &self,
        name: &str,
        role: &str,
        cap: Option<i64>,
        rps: Option<f64>,
        models: Option<&Value>,
    ) -> Result<(ApiKey, String), String> {
        self.create_with_trust(name, role, cap, rps, models, None)
    }

    /// Like `create`, with the key's `min_trust`. SECURITY: `None` takes the operator's default, never the most
    /// permissive level; the caller has already allow-listed the value (`Trust::parse`).
    pub fn create_with_trust(
        &self,
        name: &str,
        role: &str,
        cap: Option<i64>,
        rps: Option<f64>,
        models: Option<&Value>,
        min_trust: Option<Trust>,
    ) -> Result<(ApiKey, String), String> {
        let role = if role.is_empty() { "user" } else { role };
        if role != "user" && role != "admin" {
            return Err("role must be user or admin".into());
        }
        if !valid_name(name) {
            return Err("invalid name".into());
        }
        let models = valid_model_scope(models)?; // SECURITY: validated allow-list (CWE-20)
        let mut raw = [0u8; 32];
        rand::rngs::OsRng.fill_bytes(&mut raw);
        let secret = format!(
            "p2p-{}",
            base64::engine::general_purpose::URL_SAFE_NO_PAD.encode(raw)
        );
        let h = sha256_hex(secret.as_bytes());
        let key = ApiKey {
            id: format!("k{}", &h[..10]),
            name: name.to_string(),
            role: role.to_string(),
            hash: h.clone(),
            monthly_cap: if role == "user" {
                Some(cap.unwrap_or(self.default_cap))
            } else {
                None
            },
            rps,
            min_trust: Some(min_trust.unwrap_or(self.default_min_trust)),
            models,
        };
        let mut g = lock(&self.inner);
        g.keys.insert(key.id.clone(), key.clone());
        g.by_hash.insert(h, key.id.clone());
        g.dirty = true;
        Ok((key, secret))
    }

    pub fn delete(&self, id: &str) -> bool {
        let mut g = lock(&self.inner);
        if id == "admin-root" {
            return false;
        }
        match g.keys.remove(id) {
            Some(k) => {
                g.by_hash.remove(&k.hash);
                g.dirty = true;
                true
            }
            None => false,
        }
    }

    /// Digest lookup: no timing oracle on the secret.
    pub fn authenticate(&self, token: &str) -> Option<ApiKey> {
        if token.is_empty() {
            return None;
        }
        let g = lock(&self.inner);
        g.by_hash
            .get(&sha256_hex(token.as_bytes()))
            .and_then(|id| g.keys.get(id))
            .cloned()
    }

    pub fn record(&self, id: &str, p: i64, c: i64) {
        self.hist.add(id, p + c);
        let mut g = lock(&self.inner);
        let u = g
            .usage
            .entry(id.to_string())
            .or_default()
            .entry(month_key())
            .or_default();
        u.prompt_tokens += p;
        u.completion_tokens += c;
        u.requests += 1;
        g.dirty = true;
    }

    /// (prompt, completion, requests) for the current month.
    pub fn used(&self, id: &str) -> (i64, i64, i64) {
        let g = lock(&self.inner);
        g.usage
            .get(id)
            .and_then(|m| m.get(&month_key()))
            .map(|u| (u.prompt_tokens, u.completion_tokens, u.requests))
            .unwrap_or((0, 0, 0))
    }

    pub fn report(&self, id: &str) -> Value {
        let key = lock(&self.inner).keys.get(id).cloned();
        let (p, c, r) = self.used(id);
        let mut out = json!({"key_id": id, "name": key.as_ref().map(|k| k.name.clone()).unwrap_or_default(),
            "role": key.as_ref().map(|k| k.role.clone()).unwrap_or_default(), "period": month_key(),
            "prompt_tokens": p, "completion_tokens": c, "total_tokens": p + c, "requests": r,
            "monthly_cap": null, "remaining": null});
        if let Some(k) = key {
            if k.role != "admin" {
                if let Some(cap) = k.monthly_cap {
                    out["monthly_cap"] = json!(cap);
                    out["remaining"] = json!((cap - (p + c)).max(0));
                }
            }
        }
        out
    }

    pub fn public(key: &ApiKey) -> Value {
        json!({"id": key.id, "name": key.name, "role": key.role, "monthly_cap": key.monthly_cap, "rps": key.rps,
            "min_trust": key.trust().as_str(), "models": key.models.as_ref().filter(|l| !l.is_empty())})
    }

    pub fn list(&self) -> Vec<Value> {
        let g = lock(&self.inner);
        let mut ids: Vec<&String> = g.keys.keys().collect();
        ids.sort();
        ids.into_iter()
            .map(|i| KeyStore::public(&g.keys[i]))
            .collect()
    }

    pub fn ids(&self) -> Vec<String> {
        let g = lock(&self.inner);
        let mut ids: Vec<String> = g.keys.keys().cloned().collect();
        ids.sort();
        ids
    }

    /// Writes hashes only, atomically, mode 0600 where supported.
    pub fn save(&self) {
        if self.state_file.is_empty() {
            return;
        }
        let data = {
            let mut g = lock(&self.inner);
            if !g.dirty {
                return;
            }
            g.dirty = false;
            let p = Persisted {
                keys: g
                    .keys
                    .values()
                    .filter(|k| k.id != "admin-root")
                    .cloned()
                    .collect(),
                usage: g.usage.clone(),
            };
            serde_json::to_vec(&p).unwrap_or_default()
        };
        let tmp = format!("{}.tmp", self.state_file);
        let mut opts = std::fs::OpenOptions::new();
        opts.write(true).create(true).truncate(true);
        #[cfg(unix)]
        {
            use std::os::unix::fs::OpenOptionsExt;
            opts.mode(0o600);
        }
        if let Ok(mut f) = opts.open(&tmp) {
            if f.write_all(&data).is_ok() {
                drop(f);
                let _ = std::fs::rename(&tmp, &self.state_file);
            }
        }
    }

    fn load(&self) {
        if self.state_file.is_empty() {
            return;
        }
        let Ok(b) = std::fs::read(&self.state_file) else {
            return;
        };
        let Ok(p) = serde_json::from_slice::<PersistedIn>(&b) else {
            return;
        };
        let mut g = lock(&self.inner);
        for raw in p.keys {
            // SECURITY: a malformed allow-list must not become "every model" (fail closed, CWE-636): the key is
            // skipped, so it does not authenticate. The id is cut and filtered before it is logged (CWE-117).
            let parsed = valid_model_scope(raw.get("models"))
                .ok()
                .and_then(|_| serde_json::from_value::<ApiKey>(raw.clone()).ok());
            let Some(mut k) = parsed else {
                let id: String = raw
                    .get("id")
                    .and_then(|v| v.as_str())
                    .unwrap_or("?")
                    .chars()
                    .filter(|c| c.is_ascii_alphanumeric())
                    .take(16)
                    .collect();
                crate::logging::event("WARN", &format!("skipping key {id} in state file: invalid record or model allow-list"));
                continue;
            };
            if k.id == "admin-root" {
                continue; // the root key comes from GATEWAY_ADMIN_KEY only
            }
            // A key saved before trust levels (or with an unknown value) gets the operator's default.
            k.min_trust = Some(k.min_trust.unwrap_or(self.default_min_trust));
            g.by_hash.insert(k.hash.clone(), k.id.clone());
            g.keys.insert(k.id.clone(), k);
        }
        g.usage = p.usage;
    }
}

// ---------------------------------------------------------------- compression

fn compress_text(s: &str) -> String {
    static WS: OnceLock<Regex> = OnceLock::new();
    static NL: OnceLock<Regex> = OnceLock::new();
    let ws = WS.get_or_init(|| Regex::new(r"[ \t]+").unwrap());
    let nl = NL.get_or_init(|| Regex::new(r"\n{3,}").unwrap());
    nl.replace_all(&ws.replace_all(s, " "), "\n\n")
        .trim()
        .to_string()
}

pub fn content_of(m: &Value) -> String {
    m.get("content")
        .and_then(|c| c.as_str())
        .unwrap_or("")
        .to_string()
}

/// Collapses whitespace, drops consecutive duplicates and trims the oldest non-system turns to the budget.
pub fn compress_messages(msgs: &[Value], budget: usize) -> Vec<Value> {
    let mut out: Vec<Value> = vec![];
    for orig in msgs {
        let mut m = orig.clone();
        if let Some(s) = orig.get("content").and_then(|c| c.as_str()) {
            m["content"] = Value::String(compress_text(s));
        }
        if let Some(last) = out.last() {
            if last.get("role") == m.get("role")
                && content_of(last) == content_of(&m)
                && m.get("tool_calls").is_none_or(|v| v.is_null())
            {
                continue;
            }
        }
        out.push(m);
    }
    let mut total: i64 = out.iter().map(|m| estimate_tokens(&content_of(m))).sum();
    let mut drop = vec![false; out.len()];
    let mut i = 0;
    while total > budget as i64 && i + 1 < out.len() {
        if out[i].get("role").and_then(|r| r.as_str()) != Some("system") {
            total -= estimate_tokens(&content_of(&out[i]));
            drop[i] = true;
        }
        i += 1;
    }
    out.into_iter()
        .zip(drop)
        .filter(|(_, d)| !d)
        .map(|(m, _)| m)
        .collect()
}

/// gzip only when worthwhile; returns (bytes, compressed?).
pub fn gzip_body(data: &[u8], min: usize) -> (Vec<u8>, bool) {
    if data.len() < min {
        return (data.to_vec(), false);
    }
    let mut enc = flate2::write::GzEncoder::new(Vec::new(), flate2::Compression::new(5));
    if enc.write_all(data).is_err() {
        return (data.to_vec(), false);
    }
    match enc.finish() {
        Ok(z) if z.len() < data.len() => (z, true),
        _ => (data.to_vec(), false),
    }
}

// ---------------------------------------------------------------- validation

pub fn validate_tools(tools: &Value) -> Option<&'static str> {
    if tools.is_null() {
        return None;
    }
    let Some(l) = tools.as_array() else {
        return Some("tools must be a list of at most 128 entries");
    };
    if l.len() > 128 {
        return Some("tools must be a list of at most 128 entries");
    }
    static RE: OnceLock<Regex> = OnceLock::new();
    let re = RE.get_or_init(|| Regex::new(r"^[A-Za-z0-9_.-]{1,64}$").unwrap());
    for t in l {
        if !t.is_object() {
            return Some("invalid tool definition");
        }
        if let Some(ty) = t.get("type") {
            if ty != "function" {
                return Some("invalid tool definition");
            }
        }
        let name = t.pointer("/function/name").and_then(|n| n.as_str());
        if !t.get("function").is_some_and(|f| f.is_object())
            || !name.is_some_and(|n| re.is_match(n))
        {
            return Some("invalid tool definition");
        }
        if serde_json::to_vec(t).map_or(0, |b| b.len()) > 32768 {
            return Some("tool definition too large");
        }
    }
    None
}

pub fn validate_messages(msgs: &Value) -> Option<&'static str> {
    let Some(l) = msgs.as_array() else {
        return Some("messages must be a non-empty list");
    };
    if l.is_empty() || l.len() > 4096 {
        return Some("messages must be a non-empty list");
    }
    for m in l {
        match m.get("role").and_then(|r| r.as_str()) {
            Some("system" | "user" | "assistant" | "tool") => {}
            _ => return Some("invalid message role"),
        }
        if let Some(c) = m.get("content") {
            if !c.is_null() && !c.is_string() {
                return Some("message content must be a string");
            }
        }
    }
    None
}

/// Drops model-emitted calls to functions the client did not declare (the gateway never executes tools).
pub fn filter_tool_calls(calls: &Value, tools: &[Value]) -> Vec<Value> {
    let allowed: Vec<&str> = tools
        .iter()
        .filter_map(|t| t.pointer("/function/name").and_then(|n| n.as_str()))
        .collect();
    calls
        .as_array()
        .map(|l| {
            l.iter()
                .filter(|c| {
                    c.is_object()
                        && c.pointer("/function/name")
                            .and_then(|n| n.as_str())
                            .is_some_and(|n| allowed.contains(&n))
                })
                .cloned()
                .collect()
        })
        .unwrap_or_default()
}

/// Estimated VRAM (GB) to serve a model tag.
pub fn model_vram_gb(model: &str, over: &HashMap<String, f64>) -> f64 {
    if let Some(v) = over.get(model) {
        return *v;
    }
    if model.ends_with("-cloud") || model.contains(":cloud") {
        return 0.0;
    }
    static RE: OnceLock<Regex> = OnceLock::new();
    let re = RE.get_or_init(|| Regex::new(r"(\d+(?:\.\d+)?)b").unwrap());
    if let Some(c) = re.captures(&model.to_lowercase()) {
        let f: f64 = c[1].parse().unwrap_or(0.0);
        return ((f * 0.6 + 1.0) * 10.0).round() / 10.0;
    }
    4.0
}

/// SSRF guard for node endpoints (CWE-918). Returns an error message or None.
pub fn check_endpoint(raw: &str, allow_private: bool) -> Option<&'static str> {
    let Ok(u) = url_parts(raw) else {
        return Some("invalid endpoint");
    };
    let (scheme, userinfo, host) = u;
    if (scheme != "http" && scheme != "https") || host.is_empty() || userinfo {
        return Some("endpoint must be http(s) without credentials");
    }
    match host.parse::<std::net::IpAddr>() {
        Err(_) => {
            if host.eq_ignore_ascii_case("metadata.google.internal") {
                Some("endpoint not allowed")
            } else {
                None
            }
        }
        Ok(ip) => {
            let (link_local, unspecified, multicast, private, loopback) = match ip {
                std::net::IpAddr::V4(v) => (
                    v.is_link_local(),
                    v.is_unspecified(),
                    v.is_multicast(),
                    v.is_private(),
                    v.is_loopback(),
                ),
                std::net::IpAddr::V6(v) => {
                    let s = v.segments();
                    (
                        (s[0] & 0xffc0) == 0xfe80,
                        v.is_unspecified(),
                        v.is_multicast(),
                        (s[0] & 0xfe00) == 0xfc00,
                        v.is_loopback(),
                    )
                }
            };
            if link_local || unspecified || multicast {
                return Some("endpoint address not allowed");
            }
            if !allow_private && (private || loopback) {
                return Some("private endpoints disabled");
            }
            None
        }
    }
}

/// Minimal URL split: (scheme, has_userinfo, host without brackets/port).
fn url_parts(raw: &str) -> Result<(String, bool, String), ()> {
    let (scheme, rest) = raw.split_once("://").ok_or(())?;
    let authority = rest.split(['/', '?', '#']).next().unwrap_or("");
    if authority.is_empty() || raw.chars().any(|c| c.is_whitespace() || c.is_control()) {
        return Err(());
    }
    let (userinfo, hostport) = match authority.rsplit_once('@') {
        Some((_, h)) => (true, h),
        None => (false, authority),
    };
    let host = if let Some(r) = hostport.strip_prefix('[') {
        r.split(']').next().unwrap_or("").to_string()
    } else {
        hostport
            .rsplit_once(':')
            .map_or(hostport, |(h, p)| {
                if p.chars().all(|c| c.is_ascii_digit()) {
                    h
                } else {
                    hostport
                }
            })
            .to_string()
    };
    Ok((scheme.to_lowercase(), userinfo, host))
}

/// Returns the X-P2P-* headers; the MAC covers sha256 of the uncompressed body.
pub fn sign_request(
    key: &[u8],
    body: &[u8],
    ts: Option<i64>,
    nonce: Option<&str>,
) -> Vec<(&'static str, String)> {
    let t = ts.unwrap_or_else(unix_now).to_string();
    let nonce = nonce.map(|s| s.to_string()).unwrap_or_else(|| rand_hex(16));
    let mut mac = Hmac::<Sha256>::new_from_slice(key).expect("hmac accepts any key length");
    mac.update(format!("{}.{}.{}", t, nonce, sha256_hex(body)).as_bytes());
    vec![
        ("X-P2P-Gateway", "p2p-gateway".to_string()),
        ("X-P2P-Timestamp", t),
        ("X-P2P-Nonce", nonce),
        ("X-P2P-Signature", hex::encode(mac.finalize().into_bytes())),
    ]
}

// ---------------------------------------------------------------- registry

#[derive(Clone, Debug, Default)]
pub struct Node {
    pub id: String,
    pub name: String,
    pub kind: String,
    pub endpoint: String,
    pub token_hash: String,
    pub cluster: String,
    pub vram_gb: f64,
    pub ram_gb: f64,
    pub cpu_cores: i64,
    pub models: Vec<String>,
    pub accepts_gzip: bool,
    pub is_static: bool,
    pub last_seen: f64,
    pub inflight: i64,
    pub failures: i64,
    /// Set by the gateway (static node = private, enrolled = GATEWAY_NODE_TRUST, or an admin), never by the node.
    pub trust: Trust,
    /// model_key(name) -> sha256 hex of the content the node holds. Only the gateway fills it, from the local
    /// Ollama's /api/tags (`Gateway::refresh_local`); HTTP-registered nodes report names only, so theirs stays empty.
    pub digests: HashMap<String, String>,
}

impl Node {
    pub fn can_serve(&self, model: &str, need: f64) -> bool {
        if !self.models.is_empty() {
            let latest = format!("{model}:latest");
            if !self.models.iter().any(|m| m == model || *m == latest) {
                return false;
            }
        }
        let cap = if self.kind == "cpu" {
            self.ram_gb * 0.8
        } else {
            self.vram_gb
        };
        cap >= need
    }
}

pub struct Registry {
    pub nodes: Mutex<HashMap<String, Node>>,
    pub clusters: Vec<Cluster>,
    timeout: f64,
    pub clock: Clock,
    /// The operator's model allow-list (GATEWAY_MODEL_CATALOG_FILE); None = the catalog rules are off. Set once
    /// before the registry is shared (Gateway::new).
    pub model_catalog: Option<Arc<ModelCatalog>>,
}

impl Registry {
    pub fn new(clusters: Vec<Cluster>, timeout: f64, clock: Clock) -> Self {
        Registry {
            nodes: Mutex::new(HashMap::new()),
            clusters,
            timeout,
            clock,
            model_catalog: None,
        }
    }

    /// Why `n` may not serve `model` under the model catalog ("" = it may; always "" without a catalog).
    /// SECURITY: the digest is the model's identity (CWE-494, CWE-345, ADR-005). A node is used for a catalog model
    /// only when it proves exactly the pinned digest, so a node serving other weights under the same tag gets no
    /// work. Distributed workers get no signed execution plan in this gateway, so they cannot prove a digest either.
    pub fn catalog_reason(&self, n: &Node, model: &str) -> &'static str {
        let Some(cat) = &self.model_catalog else {
            return "";
        };
        let Some(m) = cat.lookup(model) else {
            return "model not in the gateway catalog";
        };
        match n.digests.get(model_key(model)) {
            None => "node does not report the model's digest",
            Some(d) if d.is_empty() => "node does not report the model's digest",
            Some(d) if *d != m.digest => "node's model digest differs from the catalog",
            Some(_) => "",
        }
    }

    /// Replaces the digests a node proves (the local Ollama's /api/tags, read by Gateway::refresh_local).
    pub fn set_digests(&self, id: &str, digests: HashMap<String, String>) {
        if let Some(n) = lock(&self.nodes).get_mut(id) {
            n.digests = digests;
        }
    }

    pub fn tier_index(&self) -> HashMap<String, usize> {
        self.clusters
            .iter()
            .enumerate()
            .map(|(i, c)| (c.name.clone(), i))
            .collect()
    }

    fn assign(&self, kind: &str, vram: f64) -> String {
        if kind == "distributed" {
            return "distributed".into();
        }
        if kind == "cpu" {
            return self.clusters[0].name.clone();
        }
        let mut best = self.clusters[0].name.clone();
        for c in &self.clusters {
            if vram >= c.min_gb {
                best = c.name.clone();
            }
        }
        best
    }

    /// Adds or replaces a node by name; returns its secret token. `n.trust` comes from the caller (gateway config or
    /// the static-node rule), never from the node's request, and a re-registration starts again at that level.
    pub fn register(&self, mut n: Node) -> (Node, String) {
        let token = rand_hex(32);
        n.id = rand_hex(8);
        n.token_hash = sha256_hex(token.as_bytes());
        n.last_seen = (self.clock)();
        n.cluster = self.assign(&n.kind, n.vram_gb);
        let mut g = lock(&self.nodes);
        g.retain(|_, o| o.name != n.name);
        g.insert(n.id.clone(), n.clone());
        (n, token)
    }

    pub fn by_token(&self, token: &str) -> Option<Node> {
        let h = sha256_hex(token.as_bytes());
        lock(&self.nodes)
            .values()
            .find(|n| safe_equal(&n.token_hash, &h))
            .cloned()
    }

    pub fn get(&self, id: &str) -> Option<Node> {
        lock(&self.nodes).get(id).cloned()
    }

    pub fn remove(&self, id: &str) {
        lock(&self.nodes).remove(id);
    }

    /// Admin action: sets one node's level; returns (name, previous level), or None for an unknown node.
    pub fn set_trust(&self, id: &str, t: Trust) -> Option<(String, Trust)> {
        let mut g = lock(&self.nodes);
        let n = g.get_mut(id)?;
        let prev = n.trust;
        n.trust = t;
        Some((n.name.clone(), prev))
    }

    pub fn heartbeat(&self, id: &str, models: Option<Vec<String>>) {
        let now = (self.clock)();
        if let Some(n) = lock(&self.nodes).get_mut(id) {
            n.last_seen = now;
            n.failures = 0;
            if let Some(m) = models {
                n.models = m;
            }
        }
    }

    fn online_at(&self, n: &Node, now: f64) -> bool {
        n.is_static || now - n.last_seen <= self.timeout
    }

    pub fn online(&self, n: &Node) -> bool {
        self.online_at(n, (self.clock)())
    }

    pub fn add_inflight(&self, id: &str, d: i64) {
        if let Some(n) = lock(&self.nodes).get_mut(id) {
            n.inflight += d;
        }
    }

    pub fn add_failure(&self, id: &str) {
        if let Some(n) = lock(&self.nodes).get_mut(id) {
            n.failures += 1;
        }
    }

    /// Re-evaluates cluster membership and prunes long-dead nodes.
    pub fn rebalance(&self) -> Vec<Value> {
        let now = (self.clock)();
        let mut moved = vec![];
        let mut g = lock(&self.nodes);
        let ids: Vec<String> = g.keys().cloned().collect();
        for id in ids {
            let (kind, vram) = (g[&id].kind.clone(), g[&id].vram_gb);
            let c = self.assign(&kind, vram);
            let n = g.get_mut(&id).unwrap();
            if c != n.cluster {
                moved.push(json!({"node": n.name, "from": n.cluster, "to": c}));
                n.cluster = c;
            }
            if !n.is_static && now - n.last_seen > self.timeout * 10.0 {
                g.remove(&id);
            }
        }
        moved
    }

    /// Online normal-cluster nodes able to serve the model at or above `min_trust`, ordered by (tier, inflight).
    /// SECURITY: `min_trust` is a required argument so no caller can forget the trust filter (NIST AC-4).
    pub fn candidates(&self, model: &str, need: f64, min_trust: Trust) -> Vec<Node> {
        let now = (self.clock)();
        let order = self.tier_index();
        let g = lock(&self.nodes);
        let mut out: Vec<Node> = g
            .values()
            .filter(|n| {
                self.online_at(n, now)
                    && n.failures < 3
                    && n.cluster != "distributed"
                    && n.trust.meets(min_trust)
                    && n.can_serve(model, need)
                    && self.catalog_reason(n, model).is_empty() // SECURITY: digest pin (CWE-494)
            })
            .cloned()
            .collect();
        out.sort_by(|a, b| {
            order[&a.cluster]
                .cmp(&order[&b.cluster])
                .then(a.inflight.cmp(&b.inflight))
                .then(a.name.cmp(&b.name))
        });
        out
    }

    /// Online distributed-cluster nodes for the model at or above `min_trust` (same rule as `candidates`).
    pub fn distributed(&self, model: &str, min_trust: Trust) -> Vec<Node> {
        let now = (self.clock)();
        let g = lock(&self.nodes);
        let mut out: Vec<Node> = g
            .values()
            .filter(|n| {
                self.online_at(n, now)
                    && n.cluster == "distributed"
                    && n.failures < 3
                    && n.trust.meets(min_trust)
                    && (n.models.is_empty() || n.models.iter().any(|m| m == model))
                    && self.catalog_reason(n, model).is_empty() // SECURITY: digest pin (CWE-494)
            })
            .cloned()
            .collect();
        out.sort_by(|a, b| a.inflight.cmp(&b.inflight).then(a.name.cmp(&b.name)));
        out
    }

    pub fn tiers_status(&self) -> Vec<Value> {
        let now = (self.clock)();
        let g = lock(&self.nodes);
        self.clusters
            .iter()
            .enumerate()
            .map(|(i, c)| {
                let ns: Vec<&Node> = g.values().filter(|n| n.cluster == c.name).collect();
                json!({"name": c.name, "tier": i, "min_vram_gb": c.min_gb, "apex": i == self.clusters.len() - 1,
                    "nodes_total": ns.len(), "nodes_online": ns.iter().filter(|n| self.online_at(n, now)).count(),
                    "total_vram_gb": ns.iter().map(|n| n.vram_gb).sum::<f64>()})
            })
            .collect()
    }

    pub fn distributed_status(&self) -> Value {
        let now = (self.clock)();
        let g = lock(&self.nodes);
        let ns: Vec<&Node> = g.values().filter(|n| n.cluster == "distributed").collect();
        json!({"name": "distributed", "nodes_total": ns.len(),
            "nodes_online": ns.iter().filter(|n| self.online_at(n, now)).count(),
            "total_vram_gb": ns.iter().map(|n| n.vram_gb).sum::<f64>()})
    }
}

pub type Map_ = Map<String, Value>;
