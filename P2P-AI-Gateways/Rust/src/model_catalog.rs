//! model_catalog.rs: the operator's model allow-list, model identity by SHA-256 digest (port of the Go gateway's
//! models_catalog.go; the Python and TypeScript gateways have the same port).
//!
//! Purpose: a model tag ("llama3.2:1b") is only a display name. Whoever controls a node, or a registry account, can
//! put other weights behind the same tag. With GATEWAY_MODEL_CATALOG_FILE the operator lists every model this
//! gateway may serve, pins each to one content digest, and names the registry hosts models may come from. Then:
//!   - a model that is not in the catalog answers 404 model_not_found on every route (chat, completions,
//!     embeddings, the model lists, /api/show, /api/pull);
//!   - a catalog model is routed only to a node that proves it holds exactly the pinned digest. In this gateway
//!     that is the operator's own local Ollama (GATEWAY_OLLAMA_URL), whose /api/tags reports digests.
//!     HTTP-registered nodes report names only and distributed workers get no signed execution plan here, so under
//!     a catalog they serve no catalog model (deny by default);
//!   - the admin /api/pull pulls only catalog models and always checks the pinned digest.
//!
//! GATEWAY_MODEL_AUTO_PROVISION needs attached NODE-SPEC nodes (Go gateway only), so config.rs refuses it.
//!
//! File format (JSON, docs/files/model-catalog.md), the same file the Go gateway reads:
//!   {"version": 1, "allowed_sources": ["registry.ollama.ai", "hf.co"],
//!    "models": [{"name": "llama3.2:1b", "digest": "sha256:<64 hex>", "vram_gb": 1.6, "auto_provision": true}]}
//! "auto_provision" is accepted (one file serves every gateway) and shown on the admin route; it has no effect here.
//!
//! Inputs / trust boundaries: the catalog file is operator configuration, trusted once its integrity checks pass;
//! node digest reports (the local Ollama's /api/tags) are only compared with it, never trusted on their own.
//!
//! Security controls:
//!   - CWE-494 / CWE-345 / ADR-005: identity is the digest; a node serving other content under a catalog tag gets
//!     no work (tag-swap defence).
//!   - CWE-829 / CWE-918: models may come only from allow-listed registry hosts (default registry.ollama.ai only);
//!     a name cannot carry a URL scheme, port, IP literal or credentials (patterns below).
//!   - CWE-732 / CWE-367: the file must be a regular file not writable by group or others, checked on the open
//!     handle, so the file checked is the file read; at most 1 MiB, 32 sources and 1024 models (CWE-770). The path
//!     is also checked to be a regular file before it is opened, so a FIFO there cannot block start-up (CWE-400).
//!     Swapping in a FIFO between that check and the open needs write access to the directory, which already
//!     allows replacing the catalog itself; the check on the open handle still refuses it.
//!   - CWE-20 / CWE-636: serde with deny_unknown_fields refuses unknown and repeated keys and wrong types (1.0 or
//!     true is not version 1); bad entries stop start-up (fail closed). Error messages give only line and column,
//!     or the entry's index and its already validated name, never other file content (CWE-117).
//!
//! Dependencies: serde, serde_json and regex, all already used by the gateway; std otherwise.

use std::collections::{BTreeSet, HashMap};
use std::io::Read;
use std::sync::OnceLock;

use regex::Regex;
use serde::Deserialize;
use serde_json::{json, Value};

pub const MAX_CATALOG_FILE_BYTES: u64 = 1 << 20;
pub const MAX_CATALOG_MODELS: usize = 1024;
const MAX_CATALOG_SOURCES: usize = 32;
const DEFAULT_MODEL_SOURCE: &str = "registry.ollama.ai";

/// The same patterns as the Go gateway (catalogNameRe, sourceHostRe, catalogDigestRe). Rust regex `$` without the
/// m flag matches only at the end of the input, so a trailing newline cannot slip through.
fn name_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    R.get_or_init(|| {
        Regex::new(r"^[a-z0-9][a-z0-9._-]{0,99}(/[a-z0-9][a-z0-9._-]{0,99}){0,2}(:[A-Za-z0-9][A-Za-z0-9._-]{0,127})?$")
            .expect("catalog name pattern")
    })
}
fn host_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    R.get_or_init(|| {
        Regex::new(r"^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$")
            .expect("source host pattern")
    })
}
fn digest_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    R.get_or_init(|| Regex::new(r"^(sha256:)?[0-9a-f]{64}$").expect("digest pattern"))
}

/// "m" and "m:latest" are one model, as Ollama treats them (the same rule as core::model_base).
pub fn model_key(name: &str) -> &str {
    name.strip_suffix(":latest").unwrap_or(name)
}

/// Digests are compared as 64 lower-case hex characters without the "sha256:" prefix.
pub fn norm_digest(d: &str) -> String {
    let l = d.to_ascii_lowercase();
    l.strip_prefix("sha256:").map(str::to_string).unwrap_or(l)
}

/// The registry host a model reference points at: its first path segment when that has a dot, else Ollama's.
pub fn model_source(name: &str) -> &str {
    match name.split_once('/') {
        Some((first, rest)) if first.contains('.') && !rest.is_empty() => first,
        _ => DEFAULT_MODEL_SOURCE,
    }
}

/// One allow-listed model. `digest` is normalised (64 hex); `source` is derived from the name, never read.
#[derive(Clone, Debug, PartialEq)]
pub struct CatalogModel {
    pub name: String,
    pub digest: String,
    pub vram_gb: f64,
    pub auto_provision: bool,
    pub source: String,
}

/// The loaded, validated allow-list. Read-only after load.
#[derive(Clone, Debug)]
pub struct ModelCatalog {
    by_key: HashMap<String, CatalogModel>,
    /// Sorted.
    pub sources: Vec<String>,
}

impl ModelCatalog {
    /// The entry for a model name ("m" and "m:latest" alike), or None when the catalog does not list it.
    pub fn lookup(&self, name: &str) -> Option<&CatalogModel> {
        self.by_key.get(model_key(name))
    }

    /// name -> vram_gb for entries that give a size (the estimate unless GATEWAY_MODEL_VRAM_GB has one).
    pub fn sizes(&self) -> HashMap<String, f64> {
        self.by_key
            .values()
            .filter(|m| m.vram_gb > 0.0)
            .map(|m| (m.name.clone(), m.vram_gb))
            .collect()
    }

    /// The admin view, sorted by name; the same fields as the Go gateway's GET /v1/admin/models/catalog.
    pub fn public(&self) -> Vec<Value> {
        let mut ms: Vec<&CatalogModel> = self.by_key.values().collect();
        ms.sort_by(|a, b| a.name.cmp(&b.name));
        ms.into_iter()
            .map(|m| {
                let mut e = json!({"name": m.name, "digest": format!("sha256:{}", m.digest), "source": m.source,
                    "auto_provision": m.auto_provision});
                if m.vram_gb > 0.0 {
                    e["vram_gb"] = json!(m.vram_gb);
                }
                e
            })
            .collect()
    }
}

/// The on-disk format. SECURITY: unknown and repeated keys and wrong types are refused (CWE-20).
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CatalogFile {
    version: i64,
    #[serde(default)]
    allowed_sources: Option<Vec<String>>,
    models: Vec<FileModel>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct FileModel {
    name: String,
    digest: String,
    #[serde(default)]
    vram_gb: f64,
    #[serde(default)]
    auto_provision: bool,
}

/// Reads and validates the catalog file. An empty path means no catalog (Ok(None)). Any problem is an Err, and the
/// gateway must not start (fail closed, CWE-636).
pub fn load_model_catalog(path: &str) -> Result<Option<ModelCatalog>, String> {
    if path.is_empty() {
        return Ok(None);
    }
    // SECURITY: refuse a FIFO, device or directory before opening it, so opening cannot block (CWE-400).
    let pre = std::fs::metadata(path)
        .map_err(|e| format!("cannot open the model catalog: {}", e.kind()))?;
    if !pre.is_file() {
        return Err("the model catalog is not a regular file".into());
    }
    let f = std::fs::File::open(path)
        .map_err(|e| format!("cannot open the model catalog: {}", e.kind()))?;
    // SECURITY: the checks below run on the open handle, so the file checked is the file read (CWE-367).
    let st = f
        .metadata()
        .map_err(|e| format!("cannot read the model catalog: {}", e.kind()))?;
    if !st.is_file() {
        return Err("the model catalog is not a regular file".into());
    }
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        // SECURITY: an allow-list others can change is no allow-list (CWE-732). On Windows, use an ACL.
        if st.permissions().mode() & 0o022 != 0 {
            return Err(
                "the model catalog must not be writable by group or others (chmod 644 or 600)"
                    .into(),
            );
        }
    }
    let mut data = Vec::new();
    f.take(MAX_CATALOG_FILE_BYTES + 1)
        .read_to_end(&mut data)
        .map_err(|e| format!("cannot read the model catalog: {}", e.kind()))?;
    if data.len() as u64 > MAX_CATALOG_FILE_BYTES {
        return Err(format!(
            "the model catalog is larger than {MAX_CATALOG_FILE_BYTES} bytes"
        ));
    }
    parse_model_catalog(&data).map(Some)
}

/// Validates a catalog document (see load_model_catalog); the Err names the first problem.
pub fn parse_model_catalog(data: &[u8]) -> Result<ModelCatalog, String> {
    let d: CatalogFile = serde_json::from_slice(data).map_err(|e| {
        // SECURITY: serde's message can quote keys from the file; only the position is reported (CWE-117).
        format!(
            "the model catalog is not valid (bad JSON, a wrong type, or an unknown or repeated key) at line {} column {}",
            e.line(),
            e.column()
        )
    })?;
    if d.version != 1 {
        return Err("model catalog version must be 1".into());
    }
    let sources = match d.allowed_sources {
        Some(s) if !s.is_empty() => s,
        _ => vec![DEFAULT_MODEL_SOURCE.to_string()], // deny by default: only Ollama's registry
    };
    if sources.len() > MAX_CATALOG_SOURCES {
        return Err(format!(
            "the model catalog allows more than {MAX_CATALOG_SOURCES} sources"
        ));
    }
    for (i, s) in sources.iter().enumerate() {
        if s.len() > 253 || !host_re().is_match(s) {
            return Err(format!("allowed_sources entry {i} is not a host name"));
        }
    }
    let allowed: BTreeSet<String> = sources.into_iter().collect();
    if d.models.is_empty() || d.models.len() > MAX_CATALOG_MODELS {
        return Err(format!(
            "the model catalog must list 1 to {MAX_CATALOG_MODELS} models"
        ));
    }
    let mut by_key: HashMap<String, CatalogModel> = HashMap::new();
    for (i, m) in d.models.into_iter().enumerate() {
        if !name_re().is_match(&m.name) || m.name.contains("..") {
            return Err(format!("model catalog entry {i}: invalid name"));
        }
        let name = m.name;
        if !digest_re().is_match(&m.digest) {
            return Err(format!(
                "model catalog entry {i} ({name}): digest must be sha256 hex"
            ));
        }
        if !m.vram_gb.is_finite() || !(0.0..=4096.0).contains(&m.vram_gb) {
            return Err(format!(
                "model catalog entry {i} ({name}): vram_gb must be 0..4096"
            ));
        }
        let source = model_source(&name).to_string();
        // SECURITY: only allow-listed registries (CWE-829, CWE-918).
        if !allowed.contains(&source) {
            return Err(format!(
                "model catalog entry {i} ({name}): source {source} is not in allowed_sources"
            ));
        }
        let k = model_key(&name).to_string();
        if by_key.contains_key(&k) {
            return Err(format!("the model catalog lists {name} twice"));
        }
        by_key.insert(
            k,
            CatalogModel {
                digest: norm_digest(&m.digest),
                vram_gb: m.vram_gb,
                auto_provision: m.auto_provision,
                source,
                name,
            },
        );
    }
    Ok(ModelCatalog {
        by_key,
        sources: allowed.into_iter().collect(),
    })
}
