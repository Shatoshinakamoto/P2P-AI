//! api_routes.rs: model catalog, completions, embeddings, show, ps and pull routes (parity with the Go gateway's
//! api_*.go, the Python gateway's api_routes.py and the TypeScript gateway's api_routes.ts).
//!
//! Purpose: stock OpenAI and Ollama clients (agents, RAG pipelines, the Ollama CLI) need more than chat. This module
//! adds
//!   GET  /v1/models, GET /v1/models/{id}, GET /api/tags, GET /api/ps   live catalog filtered by the key's allow-list
//!   POST /api/show                                                    model metadata
//!   POST /v1/completions                                              legacy OpenAI text completion (parser here)
//!   POST /v1/embeddings, POST /api/embed, POST /api/embeddings        embeddings via signed /api/embed node calls
//!   POST /api/pull (admin)                                            pull into the gateway's own Ollama, digest checked
//! Wire formats are those of the Go gateway (docs/features/gateway-api-routes.md). This gateway has no attached
//! NODE-SPEC nodes, so /api/pull targets only the local Ollama ("peer_ids" answers 404).
//!
//! Inputs / trust boundaries: client bodies (untrusted, capped by GATEWAY_MAX_BODY_BYTES, validated here); node
//! answers (untrusted contributor data, read through a size limit and validated); the local Ollama (operator
//! trusted, bounded).
//!
//! Security controls:
//!   - OWASP API5 / CWE-639: one entitlement check (core::may_use) for listing and use; a refused model answers 404
//!     like an unknown one, so allow-lists cannot be probed (CWE-204).
//!   - Trust levels (docs/features/gateway-trust-levels.md, NIST AC-4, SC-24): the catalog lists only models that
//!     nodes at or above the key's min_trust serve; embeddings go only to nodes at or above the required level
//!     (`required_trust`, the same rule as chat), with no fallback to a lower level.
//!   - OWASP API4 / CWE-770 / NIST SC-5: rate limit, quota and concurrency limits as for chat; <= 256 embedding
//!     inputs; slots are released by a drop guard, so a client that disconnects cannot leak them.
//!   - CWE-400 / CWE-20: bounded reads of node and Ollama answers; vectors checked (count, equal length, numbers).
//!   - CWE-345 / CWE-522: node calls HMAC-signed; client credentials never forwarded; redirects not followed
//!     (CWE-918, the gateway's HTTP client has no redirect policy).
//!   - CWE-200: /api/show never returns modelfile or license (paths on the gateway host); no endpoints or node ids.
//!   - CWE-494 / NIST SI-7: a pulled model whose digest does not match, or cannot be checked, is kept out of routing
//!     and deleted again. The pull runs in its own task, so the check also runs when the admin disconnects.
//!   - NIST AC-6, AU-2: /api/pull is admin only, one at a time, and logged with the admin key id (never the key).
//!   - CWE-494 / CWE-345: under GATEWAY_MODEL_CATALOG_FILE (model_catalog.rs) the lists show a model only where
//!     routing would use it (listed, and the node proves the pinned digest); embeddings refuse unlisted models;
//!     /api/pull pulls only catalog models and always checks the pinned digest (a different "digest" is 400).
//!
//! Dependencies: crates already used by the gateway (axum, reqwest, serde_json, base64, sha2 via core).

use super::*;
use crate::options::check_options;
use base64::Engine;
use std::collections::{BTreeMap, BTreeSet};
use std::sync::atomic::Ordering;

pub(super) const MAX_EMBED_INPUTS: usize = 256;
const MAX_EMBED_DIMS: usize = 65536;
const MAX_EMBED_REPLY: usize = 64 << 20;
const MAX_SHOW_BYTES: usize = 4 << 20;
const MAX_TAGS_BYTES: usize = 4 << 20;
const SHOW_TIMEOUT: Duration = Duration::from_secs(10);
/// A non-streamed Ollama pull only answers when the download is done.
const PULL_TIMEOUT: Duration = Duration::from_secs(30 * 60);
/// Fields /api/show passes through from the local Ollama; "modelfile" and "license" are left out (CWE-200).
const SHOW_FIELDS: [&str; 6] = [
    "parameters",
    "template",
    "details",
    "model_info",
    "capabilities",
    "modified_at",
];
/// Digest stored for a local model name whose pull could not be checked: every digest of it is rejected.
pub(super) const ANY_DIGEST: &str = "*";

fn bad(msg: &str) -> ApiErr {
    err(400, msg, "invalid_request")
}

/// One answer for unknown, unserved and not-allowed models (CWE-204).
pub(super) fn model_not_found() -> ApiErr {
    err(404, "model not found", "model_not_found")
}

/// JavaScript-style truthiness, used where the other gateways write `b.model || b.name`.
fn truthy(v: Option<&Value>) -> bool {
    match v {
        None | Some(Value::Null) | Some(Value::Bool(false)) => false,
        Some(Value::String(s)) => !s.is_empty(),
        Some(Value::Number(n)) => n.as_f64().is_some_and(|f| f != 0.0),
        Some(Value::Array(_)) | Some(Value::Object(_)) | Some(Value::Bool(true)) => true,
    }
}

/// The model named by "model" (or "name" when "model" is empty), as a valid model name (CWE-20).
fn model_field(b: &Value) -> Result<String, ApiErr> {
    let v = if truthy(b.get("model")) {
        b.get("model")
    } else {
        b.get("name")
    };
    match v.and_then(|x| x.as_str()) {
        Some(m) if valid_model_name(m) => Ok(m.to_string()),
        _ => Err(bad("model is required")),
    }
}

/// An integral JSON number (5 and 5.0 both count).
fn int_of(v: &Value) -> Option<i64> {
    v.as_f64()
        .filter(|f| f.is_finite() && f.fract() == 0.0 && f.abs() < 9.0e15)
        .map(|f| f as i64)
}

/// Strict percent-decoding of a path segment; None for a bad escape or invalid UTF-8 (the route answers 404).
fn percent_decode(s: &str) -> Option<String> {
    let b = s.as_bytes();
    let mut out = Vec::with_capacity(b.len());
    let mut i = 0;
    while i < b.len() {
        if b[i] == b'%' {
            let h = s.get(i + 1..i + 3)?;
            out.push(u8::from_str_radix(h, 16).ok()?);
            i += 3;
        } else {
            out.push(b[i]);
            i += 1;
        }
    }
    String::from_utf8(out).ok()
}

/// Read a JSON object from a response through a size limit (CWE-400). None when too large or not an object.
async fn json_limited(resp: reqwest::Response, limit: usize) -> Option<Value> {
    read_limited(resp, limit)
        .await
        .and_then(|d| serde_json::from_slice::<Value>(&d).ok())
        .filter(|v| v.is_object())
}

// ---------------------------------------------------------------- completions

/// Validate a /v1/completions body and return the canonical request (api Completions).
///
/// Accepted: model, prompt (string or list of one string), max_tokens (default 16, as in the OpenAI API; lowered to
/// GATEWAY_MAX_OUTPUT_TOKENS in infer), temperature, top_p and seed (ranges as in options::check_options), stop
/// (string or <= 4 strings), stream, stream_options.include_usage, user (ignored). Refused with 400: suffix, echo,
/// logprobs, n/best_of other than 1, several prompts, token-id prompts (CWE-20: options that would change the
/// meaning are refused, not ignored).
pub(super) fn parse_completion(b: &Value) -> Result<Canon, ApiErr> {
    let model = model_of(b)?;
    let prompt = match b.get("prompt") {
        Some(Value::String(s)) => s.clone(),
        Some(Value::Array(l)) => match l.as_slice() {
            [Value::String(s)] => s.clone(),
            _ => return Err(bad("prompt must be a string or a list of one string")),
        },
        _ => return Err(bad("prompt is required")),
    };
    if truthy(b.get("suffix")) {
        return Err(bad("suffix is not supported"));
    }
    if b.get("echo") == Some(&Value::Bool(true)) {
        return Err(bad("echo is not supported"));
    }
    if b.get("logprobs").is_some_and(|v| !v.is_null()) {
        return Err(bad("logprobs is not supported"));
    }
    for f in ["n", "best_of"] {
        if let Some(v) = b.get(f).filter(|v| !v.is_null()) {
            if int_of(v) != Some(1) {
                return Err(bad(&format!("{f} must be 1")));
            }
        }
    }
    let msgs = vec![json!({"role": "user", "content": prompt})];
    if let Some(e) = validate_messages(&Value::Array(msgs.clone())) {
        return Err(bad(e));
    }
    let mut opts = Map::new();
    opts.insert("num_predict".into(), json!(16));
    if let Some(v) = b.get("max_tokens").filter(|v| !v.is_null()) {
        match int_of(v) {
            Some(n) if (1..=1_000_000).contains(&n) => {
                opts.insert("num_predict".into(), json!(n));
            }
            _ => return Err(bad("max_tokens must be a positive integer")),
        }
    }
    for f in ["temperature", "top_p", "seed"] {
        if let Some(v) = b.get(f).filter(|v| !v.is_null()) {
            opts.insert(f.into(), v.clone());
        }
    }
    match b.get("stop") {
        None | Some(Value::Null) => {}
        Some(Value::String(s)) if s.len() <= 200 => {
            opts.insert("stop".into(), json!([s]));
        }
        Some(Value::Array(l))
            if l.len() <= 4 && l.iter().all(|x| x.as_str().is_some_and(|s| s.len() <= 200)) =>
        {
            opts.insert("stop".into(), Value::Array(l.clone()));
        }
        _ => return Err(bad("invalid stop")),
    }
    // SECURITY: the same type and range checks as every inference API (CWE-20)
    if let Some(e) = check_options(&mut opts) {
        return Err(bad(&e));
    }
    Ok(Canon {
        model,
        messages: msgs,
        tools: vec![],
        stream: b.get("stream").and_then(|s| s.as_bool()).unwrap_or(false),
        options: Value::Object(opts),
        api: Api::Completions,
        include_usage: b
            .pointer("/stream_options/include_usage")
            .and_then(|s| s.as_bool())
            .unwrap_or(false),
    })
}

/// "length" when the node stopped at the token limit, else "stop".
pub(super) fn finish_reason(r: &Value) -> &'static str {
    if r.get("done_reason").and_then(|d| d.as_str()) == Some("length") {
        "length"
    } else {
        "stop"
    }
}

/// A text_completion object (usage only on the non-streamed answer).
pub(super) fn completion_body(
    model: &str,
    id: &str,
    created: i64,
    text: &str,
    fr: Value,
    usage: Option<Value>,
) -> Value {
    let mut d = json!({"id": id, "object": "text_completion", "created": created, "model": model,
        "choices": [{"text": text, "index": 0, "logprobs": null, "finish_reason": fr}]});
    if let Some(u) = usage {
        d["usage"] = u;
    }
    d
}

// ---------------------------------------------------------------- catalog

pub(super) struct CatalogEntry {
    pub id: String,
    pub providers: usize,
    pub clusters: Vec<String>,
    pub digests: Vec<String>,
    /// Providers that are HTTP nodes (embeddings possible).
    pub http: usize,
}

/// Models that an online node with fewer than 3 failures and enough memory serves now, filtered by key. A node past
/// its heartbeat timeout drops out at once (stale-node expiry), as routing stops using it.
///
/// SECURITY: only nodes at or above the key's min_trust count, so a key never sees a model that only lower-trust
/// nodes serve (gateway-trust-levels.md, NIST AC-4); then the key's model allow-list (`may_use`, OWASP API5).
pub(super) fn catalog(g: &Gateway, key: &ApiKey) -> Vec<CatalogEntry> {
    let min_trust = key.trust();
    let mut agg: BTreeMap<String, (usize, BTreeSet<String>, usize)> = BTreeMap::new();
    {
        let nodes = lock(&g.reg.nodes);
        for n in nodes.values() {
            // SECURITY: only nodes routing would use are advertised (no stale or failing nodes)
            if !g.reg.online(n) || n.failures >= 3 {
                continue;
            }
            if !n.trust.meets(min_trust) {
                continue; // SECURITY: trust filter, the same rule as routing
            }
            for m in &n.models {
                let dist = n.cluster == "distributed";
                if !dist && !n.can_serve(m, model_vram_gb(m, &g.cfg.model_vram_gb)) {
                    continue;
                }
                if !g.reg.catalog_reason(n, m).is_empty() {
                    continue; // SECURITY: under the model catalog, the routing digest rule (CWE-494)
                }
                let a = agg.entry(m.clone()).or_default();
                a.0 += 1;
                a.1.insert(n.cluster.clone());
                if !dist {
                    a.2 += 1;
                }
            }
        }
    }
    agg.into_iter()
        .filter(|(m, _)| may_use(key, m)) // SECURITY: per-key allow-list (OWASP API5)
        .map(|(id, (providers, clusters, http))| CatalogEntry {
            id,
            providers,
            clusters: clusters.into_iter().collect(),
            digests: vec![],
            http,
        })
        .collect()
}

/// The catalog entry for model (":latest" optional), as this key sees it.
fn catalog_entry(g: &Gateway, key: &ApiKey, model: &str) -> Option<CatalogEntry> {
    catalog(g, key)
        .into_iter()
        .find(|c| c.id == model || model_base(&c.id) == model_base(model))
}

fn openai_model(g: &Gateway, c: &CatalogEntry) -> Value {
    json!({"id": c.id, "object": "model", "created": g.started_unix, "owned_by": "p2p-network",
        "p2p": {"providers": c.providers, "clusters": c.clusters, "digests": c.digests, "embeddings": c.http > 0}})
}

fn ollama_model(c: &CatalogEntry) -> Value {
    json!({"name": c.id, "model": c.id, "size": 0, "details": {},
        "p2p": {"providers": c.providers, "digests": c.digests}})
}

/// JSON with an ETag; 304 when If-None-Match matches. Per-key content: private, revalidate.
fn cacheable(headers: &HeaderMap, body: &Value) -> Response {
    let data = serde_json::to_vec(body).unwrap_or_default();
    let tag = format!("\"{}\"", &sha256_hex(&data)[..24]);
    let inm = headers
        .get("if-none-match")
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    let hit = inm.split(',').map(|t| t.trim()).any(|t| {
        let t = t.strip_prefix("W/").unwrap_or(t);
        t == tag || t == "*"
    });
    let mut r = Response::builder()
        .status(if hit { 304 } else { 200 })
        .header("ETag", &tag)
        .header("Cache-Control", "private, no-cache")
        .header("Vary", "Authorization, x-api-key")
        .header("X-Content-Type-Options", "nosniff")
        .header("Referrer-Policy", "no-referrer");
    if hit {
        return r.body(Body::empty()).unwrap_or_default();
    }
    r = r.header("Content-Type", "application/json");
    r.body(Body::from(data)).unwrap_or_default()
}

/// True when the raw query string has a "requirements" parameter (the Go gateway's /v1/models filter).
///
/// Security: parameter names are percent-decoded before the compare, and a name that does not decode counts as the
/// filter, so an encoded spelling cannot get the unfiltered list (fail closed, CWE-172, CWE-636).
fn has_requirements_param(query: &str) -> bool {
    query.split('&').filter(|kv| !kv.is_empty()).any(|kv| {
        percent_decode(kv.split('=').next().unwrap_or("")).is_none_or(|name| name == "requirements")
    })
}

/// GET /v1/models. A requirements filter (GET /v1/models?requirements=..., Go gateway) gives an empty list.
pub(super) fn list_openai(
    g: &Gateway,
    ip: &str,
    headers: &HeaderMap,
    query: &str,
) -> Result<Response, ApiErr> {
    let k = g.auth(ip, headers, false)?;
    // SECURITY: deny by default (NIST AC-3): this gateway keeps no peer capability records, so for a requirements
    // filter no peer qualifies and the list is empty, never unfiltered.
    let data: Vec<Value> = if has_requirements_param(query) {
        Vec::new()
    } else {
        catalog(g, &k).iter().map(|c| openai_model(g, c)).collect()
    };
    Ok(cacheable(headers, &json!({"object": "list", "data": data})))
}

/// GET /v1/models/{id}: 404 for an unknown, unserved or not-allowed model (CWE-204).
pub(super) fn get_openai(
    g: &Gateway,
    ip: &str,
    headers: &HeaderMap,
    raw_id: &str,
) -> Result<Response, ApiErr> {
    let k = g.auth(ip, headers, false)?;
    let id = percent_decode(raw_id).unwrap_or_default();
    let e = if valid_model_name(&id) {
        catalog_entry(g, &k, &id)
    } else {
        None
    };
    let e = e.ok_or_else(model_not_found)?;
    Ok(cacheable(headers, &openai_model(g, &e)))
}

/// GET /api/tags.
pub(super) fn list_tags(g: &Gateway, ip: &str, headers: &HeaderMap) -> Result<Response, ApiErr> {
    let k = g.auth(ip, headers, false)?;
    let ms: Vec<Value> = catalog(g, &k).iter().map(ollama_model).collect();
    Ok(cacheable(headers, &json!({"models": ms})))
}

/// GET /api/ps: what the network serves now (no VRAM figures: those would describe contributors' machines).
pub(super) fn list_ps(g: &Gateway, ip: &str, headers: &HeaderMap) -> Result<Response, ApiErr> {
    let k = g.auth(ip, headers, false)?;
    let ms: Vec<Value> = catalog(g, &k)
        .iter()
        .map(|c| {
            let mut m = ollama_model(c);
            m["size_vram"] = json!(0);
            m
        })
        .collect();
    Ok(send_json(200, &json!({"models": ms}), &[]))
}

/// Endpoint of the gateway's own Ollama (the static node), serving model when given.
fn static_endpoint(g: &Gateway, model: Option<&str>) -> String {
    lock(&g.reg.nodes)
        .values()
        .find(|n| n.is_static && model.is_none_or(|m| n.models.iter().any(|x| x == m)))
        .map(|n| n.endpoint.clone())
        .unwrap_or_default()
}

/// POST /api/show: the local Ollama's metadata without modelfile and license (CWE-200), or a minimal answer
/// built from the catalog for a model only remote nodes serve.
pub(super) async fn show(
    g: &Arc<Gateway>,
    ip: &str,
    headers: &HeaderMap,
    body: Body,
) -> Result<Response, ApiErr> {
    let key = g.auth(ip, headers, false)?;
    let b = read_body(g, body).await?;
    let model = model_field(&b)?;
    let e = catalog_entry(g, &key, &model).ok_or_else(model_not_found)?;
    let mut out = json!({"details": {}, "model_info": {}, "capabilities": ["completion"]});
    let ep = static_endpoint(g, Some(&e.id));
    if !ep.is_empty() {
        let r = g
            .client
            .post(format!("{ep}/api/show"))
            .timeout(SHOW_TIMEOUT)
            .json(&json!({"model": e.id}))
            .send()
            .await;
        // best effort: any failure falls back to the catalog answer
        if let Ok(r) = r.filter_status_200() {
            if let Some(meta) = json_limited(r, MAX_SHOW_BYTES).await {
                for f in SHOW_FIELDS {
                    if let Some(v) = meta.get(f) {
                        out[f] = v.clone(); // SECURITY: allow-listed fields only (CWE-200)
                    }
                }
            }
        }
    }
    out["p2p"] = json!({"providers": e.providers, "clusters": e.clusters, "digests": e.digests});
    Ok(send_json(200, &out, &[]))
}

/// Keeps only 200 answers (anything else is dropped, closing its body).
trait Status200 {
    fn filter_status_200(self) -> Result<reqwest::Response, ()>;
}

impl Status200 for Result<reqwest::Response, reqwest::Error> {
    fn filter_status_200(self) -> Result<reqwest::Response, ()> {
        match self {
            Ok(r) if r.status().as_u16() == 200 => Ok(r),
            _ => Err(()),
        }
    }
}

// ---------------------------------------------------------------- embeddings

#[derive(Clone, Copy, PartialEq)]
enum EmbedApi {
    OpenAi,
    Ollama,
    Legacy,
}

struct EmbedReq {
    model: String,
    inputs: Vec<String>,
    api: EmbedApi,
    base64: bool,
    node: Map<String, Value>,
}

/// Validate an embeddings body for /v1/embeddings, /api/embed or /api/embeddings (CWE-20).
fn parse_embed(b: &Value, path: &str) -> Result<EmbedReq, ApiErr> {
    let model = match b.get("model").and_then(|m| m.as_str()) {
        Some(m) if valid_model_name(m) => m.to_string(),
        _ => return Err(bad("model is required")),
    };
    let api = match path {
        "/v1/embeddings" => EmbedApi::OpenAi,
        "/api/embed" => EmbedApi::Ollama,
        _ => EmbedApi::Legacy,
    };
    let field = if api == EmbedApi::Legacy {
        "prompt"
    } else {
        "input"
    };
    let inputs: Vec<String> = match b.get(field) {
        Some(Value::String(s)) => vec![s.clone()],
        Some(Value::Array(l)) if api != EmbedApi::Legacy => {
            if l.is_empty() || l.len() > MAX_EMBED_INPUTS {
                return Err(bad(&format!(
                    "input must hold 1 to {MAX_EMBED_INPUTS} strings"
                )));
            }
            l.iter()
                .map(|x| x.as_str().map(String::from))
                .collect::<Option<Vec<_>>>()
                .ok_or_else(|| bad("input must be a string or a list of strings"))?
        }
        None | Some(Value::Null) => return Err(bad(&format!("{field} is required"))),
        _ if api == EmbedApi::Legacy => return Err(bad("prompt must be a string")),
        _ => return Err(bad("input must be a string or a list of strings")),
    };
    if inputs.iter().any(|s| s.is_empty()) {
        return Err(bad(&format!("{field} must not be empty")));
    }
    let fmt = match b.get("encoding_format") {
        None | Some(Value::Null) => "float",
        Some(v) => v.as_str().unwrap_or("?"),
    };
    if api == EmbedApi::OpenAi && fmt != "float" && fmt != "base64" {
        return Err(bad("encoding_format must be float or base64"));
    }
    let mut node = Map::new();
    if let Some(v) = b.get("dimensions").filter(|v| !v.is_null()) {
        match int_of(v) {
            Some(d) if d >= 1 && d <= MAX_EMBED_DIMS as i64 => {
                node.insert("dimensions".into(), json!(d));
            }
            _ => return Err(bad("dimensions out of range")),
        }
    }
    if api != EmbedApi::OpenAi {
        if let Some(v) = b.get("truncate").filter(|v| !v.is_null()) {
            let t = v
                .as_bool()
                .ok_or_else(|| bad("truncate must be a boolean"))?;
            node.insert("truncate".into(), json!(t));
        }
        // SECURITY: allow-listed option only; anything else in "options" is dropped (CWE-20)
        if let Some(n) = b
            .pointer("/options/num_ctx")
            .and_then(int_of)
            .filter(|n| (1..=1 << 20).contains(n))
        {
            node.insert("options".into(), json!({"num_ctx": n}));
        }
    }
    Ok(EmbedReq {
        model,
        inputs,
        api,
        base64: api == EmbedApi::OpenAi && fmt == "base64",
        node,
    })
}

/// Node vectors: want rows of equal, bounded length holding numbers (serde_json numbers are always finite).
fn valid_vectors(v: Option<&Value>, want: usize) -> bool {
    let Some(rows) = v.and_then(|x| x.as_array()) else {
        return false;
    };
    if want == 0 || rows.len() != want {
        return false;
    }
    let Some(dims) = rows[0].as_array().map(|r| r.len()) else {
        return false;
    };
    if dims == 0 || dims > MAX_EMBED_DIMS {
        return false;
    }
    rows.iter().all(|r| {
        r.as_array()
            .is_some_and(|r| r.len() == dims && r.iter().all(|x| x.is_number()))
    })
}

/// Little-endian float32 vector, base64 (OpenAI encoding_format "base64").
fn float32_b64(vec: &Value) -> String {
    let mut b = vec![];
    for x in vec.as_array().map(|v| v.as_slice()).unwrap_or(&[]) {
        b.extend_from_slice(&(x.as_f64().unwrap_or(0.0) as f32).to_le_bytes());
    }
    base64::engine::general_purpose::STANDARD.encode(b)
}

/// Concurrency slots and metering for one embeddings request. Dropping it (also when the client disconnects and
/// the handler is cancelled) releases the slots and records the usage, so slots cannot leak (CWE-770).
struct EmbedSlot<'a> {
    g: &'a Gateway,
    key: String,
    /// Prompt tokens to meter; starts at the estimate (the node may already be working when a client goes away).
    pt: i64,
}

impl Drop for EmbedSlot<'_> {
    fn drop(&mut self) {
        {
            let mut s = lock(&self.g.state);
            s.global_in = s.global_in.saturating_sub(1);
            if let Some(n) = s.key_in.get_mut(&self.key) {
                *n = n.saturating_sub(1);
            }
        }
        self.g.keys.record(&self.key, self.pt, 0);
    }
}

/// One in-flight request on a node, released on drop.
struct NodeInflight<'a>(&'a Registry, String);

impl Drop for NodeInflight<'_> {
    fn drop(&mut self) {
        self.0.add_inflight(&self.1, -1);
    }
}

/// POST /v1/embeddings, /api/embed, /api/embeddings.
pub(super) async fn embeddings(
    g: &Arc<Gateway>,
    ip: &str,
    headers: &HeaderMap,
    path: &str,
    body: Body,
) -> Result<Response, ApiErr> {
    let key = g.auth(ip, headers, false)?;
    g.enforce(&key)?;
    let b = read_body(g, body).await?;
    let q = parse_embed(&b, path)?;
    if !may_use(&key, &q.model) {
        return Err(model_not_found()); // SECURITY: OWASP API5, CWE-204
    }
    // SECURITY: an unlisted model is not served under the model catalog (CWE-494); candidates() below also keeps only
    // nodes that prove the pinned digest.
    if g.reg
        .model_catalog
        .as_ref()
        .is_some_and(|cat| cat.lookup(&q.model).is_none())
    {
        return Err(model_not_found());
    }
    // SECURITY: embedding inputs are prompts too, so they go only to nodes at or above the required level (the same
    // rule as chat, NIST AC-4, SC-24). No fallback: the unfiltered list only picks the error code (CWE-636).
    let trust = required_trust(headers, &key)?;
    let need = model_vram_gb(&q.model, &g.cfg.model_vram_gb);
    let cands = g.reg.candidates(&q.model, need, trust);
    let mut slot = {
        let mut s = lock(&g.state);
        if s.global_in >= g.cfg.max_concurrent_global {
            return Err(err_retry(503, "gateway busy", "overloaded", 1.0));
        }
        if key.role != "admin"
            && s.key_in.get(&key.id).copied().unwrap_or(0) >= g.cfg.max_concurrent_per_key
        {
            return Err(err_retry(
                429,
                "too many concurrent requests",
                "concurrency_limit",
                1.0,
            ));
        }
        if cands.is_empty() {
            if trust != Trust::Public && !g.reg.candidates(&q.model, need, Trust::Public).is_empty()
            {
                return Err(err_retry(
                    503,
                    "no node at the required trust level is available",
                    "no_eligible_node",
                    2.0,
                ));
            }
            return Err(err_retry(
                503,
                "no capacity for this model",
                "no_capacity",
                2.0,
            ));
        }
        s.global_in += 1;
        *s.key_in.entry(key.id.clone()).or_insert(0) += 1;
        EmbedSlot {
            g,
            key: key.id.clone(),
            pt: q.inputs.iter().map(|s| estimate_tokens(s)).sum(),
        }
    };
    let mut nb = json!({"model": q.model, "input": q.inputs});
    for (k, v) in &q.node {
        nb[k] = v.clone();
    }
    let (vecs, node_pt) = match call_embed(g, &cands, &nb, q.inputs.len()).await {
        Ok(r) => r,
        Err(e) => {
            slot.pt = 0; // nothing was produced: not metered (as in the other gateways)
            return Err(e);
        }
    };
    if node_pt > 0 {
        slot.pt = node_pt;
    }
    let pt = slot.pt;
    drop(slot);
    let out = match q.api {
        EmbedApi::Legacy => json!({"embedding": vecs[0]}),
        EmbedApi::Ollama => {
            json!({"model": q.model, "embeddings": vecs, "prompt_eval_count": pt})
        }
        EmbedApi::OpenAi => {
            let data: Vec<Value> = vecs
                .iter()
                .enumerate()
                .map(|(i, v)| {
                    let emb = if q.base64 {
                        json!(float32_b64(v))
                    } else {
                        v.clone()
                    };
                    json!({"object": "embedding", "index": i, "embedding": emb})
                })
                .collect();
            json!({"object": "list", "model": q.model, "data": data,
                "usage": {"prompt_tokens": pt, "total_tokens": pt}})
        }
    };
    Ok(send_json(200, &out, &[]))
}

/// Signed /api/embed on each node in turn; 404/405/501 = no embeddings there (skipped, not a failure).
/// Returns the node's vectors (validated, passed through unchanged) and its prompt token count (0 if absent).
async fn call_embed(
    g: &Gateway,
    nodes: &[Node],
    body: &Value,
    want: usize,
) -> Result<(Vec<Value>, i64), ApiErr> {
    let raw = serde_json::to_vec(body).unwrap_or_default();
    let mut last = "no capacity".to_string();
    for n in nodes {
        let (data, gz) = if n.accepts_gzip {
            gzip_body(&raw, g.cfg.compress_min_bytes)
        } else {
            (raw.clone(), false)
        };
        let mut req = g
            .client
            .post(format!("{}/api/embed", n.endpoint))
            .timeout(Duration::from_secs_f64(g.cfg.node_timeout_sec))
            .header("Content-Type", "application/json");
        // SECURITY: signed like chat calls; the client's Authorization is never forwarded (CWE-345, CWE-522)
        for (k, v) in sign_request(&g.sign_key, &raw, None, None) {
            req = req.header(k, v);
        }
        if gz {
            req = req.header("Content-Encoding", "gzip");
        }
        g.reg.add_inflight(&n.id, 1);
        let _inflight = NodeInflight(&g.reg, n.id.clone());
        let resp = match req.body(data).send().await {
            Ok(r) => r,
            Err(_) => {
                g.reg.add_failure(&n.id);
                last = "node unreachable".into();
                continue;
            }
        };
        let st = resp.status().as_u16();
        if matches!(st, 404 | 405 | 501) {
            last = "node does not offer embeddings".into();
            continue;
        }
        if st >= 500 {
            g.reg.add_failure(&n.id);
            last = format!("node error {st}");
            continue;
        }
        if st != 200 {
            return Err(err(
                502,
                &format!("upstream rejected request ({st})"),
                "upstream_error",
            ));
        }
        let Some(out) = json_limited(resp, MAX_EMBED_REPLY).await else {
            g.reg.add_failure(&n.id);
            last = "node returned invalid response".into();
            continue;
        };
        // SECURITY: untrusted node output validated (CWE-20)
        if !valid_vectors(out.get("embeddings"), want) {
            g.reg.add_failure(&n.id);
            last = "node returned invalid response".into();
            continue;
        }
        let pec = out
            .get("prompt_eval_count")
            .and_then(|v| v.as_f64())
            .filter(|f| *f > 0.0 && *f < 1e9)
            .map(|f| f.floor() as i64)
            .unwrap_or(0);
        let vecs = out["embeddings"].as_array().cloned().unwrap_or_default();
        return Ok((vecs, pec));
    }
    Err(err(502, &last, "upstream_error"))
}

// ---------------------------------------------------------------- pull

/// Clears the single-pull flag when the pull task ends, however it ends.
struct PullFlag(Arc<Gateway>);

impl Drop for PullFlag {
    fn drop(&mut self) {
        self.0.pulling.store(false, Ordering::SeqCst);
    }
}

/// POST /api/pull (admin): pull into the gateway's own Ollama, with an optional digest check.
pub(super) async fn pull(
    g: &Arc<Gateway>,
    ip: &str,
    headers: &HeaderMap,
    body: Body,
) -> Result<Response, ApiErr> {
    let key = g.auth(ip, headers, true)?; // SECURITY: admin only (NIST AC-6)
    let b = read_body(g, body).await?;
    let model = model_field(&b)?;
    let mut digest = String::new();
    if truthy(b.get("digest")) {
        let d = b.get("digest").and_then(|v| v.as_str()).unwrap_or("");
        let hex = d.strip_prefix("sha256:").unwrap_or(d);
        if hex.len() != 64
            || !hex
                .bytes()
                .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
        {
            return Err(bad("digest must be sha256 hex"));
        }
        digest = hex.to_string();
    }
    // SECURITY: under the model catalog only allow-listed models can be pulled, and always with the pinned digest,
    // which is then checked after the pull (CWE-494, CWE-345). A listed name also has an allow-listed registry host
    // (CWE-829), checked when the catalog was loaded.
    if let Some(cat) = &g.reg.model_catalog {
        let Some(entry) = cat.lookup(&model) else {
            return Err(err(
                404,
                "model is not in the gateway catalog",
                "model_not_found",
            ));
        };
        if !digest.is_empty() && digest != entry.digest {
            return Err(bad("digest differs from the gateway catalog"));
        }
        digest = entry.digest.clone();
    }
    let peers = match b.get("peer_ids") {
        Some(Value::Array(l)) => !l.is_empty(),
        v => truthy(v),
    };
    if peers {
        return Err(err(404, "node attachment is off", "not_found")); // no attached nodes in this gateway
    }
    if b.get("local") != Some(&Value::Bool(true)) {
        return Err(bad("no target: give local=true"));
    }
    // SECURITY: one pull at a time (CWE-770)
    if g.pulling
        .compare_exchange(false, true, Ordering::SeqCst, Ordering::SeqCst)
        .is_err()
    {
        return Err(err_retry(
            409,
            "a pull is already running",
            "conflict",
            30.0,
        ));
    }
    let flag = PullFlag(g.clone());
    let (g2, m2, d2, kid) = (g.clone(), model.clone(), digest.clone(), key.id.clone());
    // The pull runs in its own task: if the admin disconnects, the digest check still runs (CWE-494).
    let task = tokio::spawn(async move {
        let _flag = flag;
        // SECURITY: audit log with the key id, never the key (NIST AU-2); names are validated (CWE-117)
        eprintln!("pull: admin key {kid} requested model {m2}, local=true");
        let r = pull_local(&g2, &m2, &d2).await;
        eprintln!("pull: model {m2} on local ok={} error={}", r.0, r.1);
        r
    });
    let (ok, code) = task
        .await
        .unwrap_or_else(|_| (false, "internal".to_string()));
    let mut res = json!({"target": "local", "ok": ok});
    if !code.is_empty() {
        res["error"] = json!(code);
    }
    let out = json!({"status": if ok { "success" } else { "failed" }, "model": model,
        "digest": if digest.is_empty() { Value::Null } else { json!(digest) }, "results": [res]});
    Ok(send_json(if ok { 200 } else { 502 }, &out, &[]))
}

/// Pull model into the gateway's own Ollama and, when digest is set, check the result. Returns (ok, error code).
async fn pull_local(g: &Arc<Gateway>, model: &str, digest: &str) -> (bool, String) {
    let ep = static_endpoint(g, None);
    if ep.is_empty() {
        return (false, "no_local_ollama".into());
    }
    let call = |method: reqwest::Method, p: &str, body: Option<Value>| {
        let mut r = g
            .client
            .request(method, format!("{ep}{p}"))
            .timeout(PULL_TIMEOUT);
        if let Some(b) = body {
            r = r.json(&b);
        }
        r.send()
    };
    let st = match call(
        reqwest::Method::POST,
        "/api/pull",
        Some(json!({"model": model, "stream": false})),
    )
    .await
    {
        Err(_) => return (false, "unreachable".into()),
        Ok(r) if r.status().as_u16() == 200 => json_limited(r, 1 << 20).await,
        Ok(_) => None,
    };
    if st.and_then(|v| v.get("status").and_then(|s| s.as_str()).map(String::from))
        != Some("success".into())
    {
        return (false, "pull_failed".into());
    }
    if !digest.is_empty() {
        let same = |name: &str| model_base(name) == model_base(model);
        let tags = match call(reqwest::Method::GET, "/api/tags", None).await {
            Ok(r) if r.status().as_u16() == 200 => json_limited(r, MAX_TAGS_BYTES).await,
            _ => None,
        };
        let list: Vec<(String, String)> = tags
            .as_ref()
            .and_then(|t| t.get("models"))
            .and_then(|m| m.as_array())
            .map(|l| {
                l.iter()
                    .filter_map(|x| {
                        let name = x.get("name")?.as_str()?.to_string();
                        let d = x.get("digest").and_then(|d| d.as_str()).unwrap_or("");
                        Some((name, d.strip_prefix("sha256:").unwrap_or(d).to_string()))
                    })
                    .collect()
            })
            .unwrap_or_default();
        let matched = list.iter().any(|(n, d)| same(n) && d == digest);
        if !matched {
            // SECURITY: content that does not match the requested digest, or whose digest could not be read, is
            // kept out of routing and removed again (CWE-494, fail closed). The rejection is recorded first, so it
            // stays out of service if the delete fails.
            {
                let mut rej = lock(&g.rejected_local);
                if tags.is_none() {
                    rej.insert(model_base(model).to_string(), ANY_DIGEST.into());
                }
                for (n, d) in list.iter().filter(|(n, _)| same(n)) {
                    rej.insert(n.clone(), d.clone());
                }
            }
            let removed = matches!(
                call(reqwest::Method::DELETE, "/api/delete", Some(json!({"model": model}))).await,
                Ok(r) if r.status().as_u16() == 200
            );
            g.refresh_local().await; // routing drops the rejected model at once
            let code = if tags.is_none() {
                "digest_unverified"
            } else if removed {
                "digest_mismatch"
            } else {
                "digest_mismatch_not_removed"
            };
            if !removed || tags.is_none() {
                eprintln!("pull: SECURITY: model {model} could not be verified or deleted from the local Ollama ({code}); it is not routed, check and remove it by hand");
            }
            return (false, code.into());
        }
    }
    // the admin pulled this name again and it passed (or no digest was asked): route it again
    lock(&g.rejected_local).retain(|n, _| model_base(n) != model_base(model));
    g.refresh_local().await; // the catalog shows the new model at once
    (true, String::new())
}

/// Whether the local Ollama's model name currently has a digest rejected by a pull (a new digest is routed). A
/// name whose pull could not be checked is rejected with every digest until a later pull of it passes.
pub(super) fn is_rejected_local(rej: &HashMap<String, String>, name: &str, digest: &str) -> bool {
    let d = digest.strip_prefix("sha256:").unwrap_or(digest);
    rej.get(name).is_some_and(|r| r == d || r == ANY_DIGEST)
        || rej.get(model_base(name)).is_some_and(|r| r == ANY_DIGEST)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn requirements_param_is_found_in_any_spelling() {
        assert!(has_requirements_param("requirements=%7B%7D"));
        assert!(has_requirements_param("a=1&requirements"));
        assert!(has_requirements_param("%72equirements=x"));
        assert!(
            has_requirements_param("bad%zz=1"),
            "an undecodable name fails closed"
        );
        assert!(!has_requirements_param(""));
        assert!(!has_requirements_param("a=requirements&b=2"));
    }

    #[test]
    fn percent_decoding_is_strict() {
        assert_eq!(
            percent_decode("llama3.2%3A1b").as_deref(),
            Some("llama3.2:1b")
        );
        assert_eq!(percent_decode("a:b").as_deref(), Some("a:b"));
        for bad in ["%", "%4", "%zz", "%ff"] {
            assert_eq!(percent_decode(bad), None, "{bad}");
        }
    }

    #[test]
    fn vectors_are_validated() {
        assert!(valid_vectors(Some(&json!([[0.5, -1], [1, 2]])), 2));
        for (v, want) in [
            (json!([[0.5, -1]]), 2),
            (json!([[0.5], [1, 2]]), 2),
            (json!([["x"]]), 1),
            (json!([[]]), 1),
            (json!([]), 0),
            (json!({"a": 1}), 1),
            (json!([1]), 1),
        ] {
            assert!(!valid_vectors(Some(&v), want), "{v}");
        }
        assert!(!valid_vectors(None, 1));
    }

    #[test]
    fn rejected_local_names() {
        let mut rej = HashMap::new();
        rej.insert("evil:1b".to_string(), "a".repeat(64));
        rej.insert("unknown".to_string(), ANY_DIGEST.to_string());
        assert!(is_rejected_local(
            &rej,
            "evil:1b",
            &format!("sha256:{}", "a".repeat(64))
        ));
        assert!(!is_rejected_local(&rej, "evil:1b", &"b".repeat(64))); // replaced content is routed again
        assert!(is_rejected_local(&rej, "unknown:latest", "x"));
        assert!(is_rejected_local(&rej, "unknown", "x"));
        assert!(!is_rejected_local(&rej, "other:1b", "x"));
    }
}
