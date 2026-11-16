//! current -- read back the choices of an existing setup from its `.env`, so the app's form shows them on Open
//! (docs/features/desktop-app.md section 4, "Open an existing setup").
//!
//! Purpose: a person who set up once and opens the folder again should see what is in use (role, names, models,
//! hardware profile, public host, gateway address) instead of the defaults, change one thing and Set up again with
//! Replace. `setup.sh` writes `.env` with no secrets in it (secrets live in `secrets/`), so `.env` is the one place to
//! read; nothing new is written anywhere.
//!
//! Inputs and trust boundaries: `.env` is a file in the folder the person picked. It is treated as untrusted text:
//! only a fixed list of keys is read, and every value must pass the options list's own allow-list for its option
//! ([`Catalog::value_ok`]) or it is dropped, so an edited `.env` can at most leave the default in place (CWE-20,
//! NIST SI-10). The result is only shown in the form; it reaches `setup.sh` through [`crate::build_args`] like any
//! other choice.
//! Security: no secret is read (the token, keys and certificates stay files); input is size-capped by the caller and
//! lines are length-capped here (CWE-400); values are never echoed in errors (CWE-532).
//! Dependencies: serde_json (values in the options list's shape).

use crate::options::Catalog;
use serde::Serialize;
use serde_json::Value;
use std::collections::BTreeMap;

/// Longest `.env` line read. SECURITY: bounds work on a damaged file (CWE-400).
const MAX_LINE: usize = 4096;

/// `.env` keys read back, the option each one fills, and the roles in which it means that option. The other keys
/// are either derived by setup (paths, group ids, probe lists) or lossy (the web mode), so the form keeps its default
/// for them.
const MAP: [(&str, &str); 7] = [
    ("P2P_NODE_NAME", "name"),
    ("P2P_GATEWAY_ID", "gateway-id"),
    ("P2P_PUBLIC_HOST", "public-host"),
    ("P2P_NODE_MODELS", "models"),
    ("P2P_HARDWARE_PROFILE", "hardware"),
    ("P2P_GATEWAY_NODE_URL", "gateway-url"),
    ("P2P_NODE_TLS_PIN_SHA256", "pin"),
];

/// An existing setup's role and the choices that could be read back.
#[derive(Debug, Clone, PartialEq, Serialize)]
pub struct Current {
    /// `both`, `node` or `gateway`.
    pub role: String,
    /// Option id to value, each one allowed by the options list for that role.
    pub values: BTreeMap<String, Value>,
}

/// The `KEY=value` pairs of a `.env` text; the last line for a key wins, as in Compose.
fn pairs(env: &str) -> BTreeMap<&str, &str> {
    let mut m = BTreeMap::new();
    for line in env.lines() {
        if line.len() > MAX_LINE || line.starts_with('#') {
            continue;
        }
        if let Some((k, v)) = line.split_once('=') {
            m.insert(k.trim(), v.trim());
        }
    }
    m
}

/// The role a setup was made for, from what `setup.sh` writes: a gateway profile with no node is `gateway`, with
/// a node `both`; no gateway profile (the node joins one elsewhere) is `node`.
fn role_of(p: &BTreeMap<&str, &str>) -> Option<&'static str> {
    let profiles = p.get("COMPOSE_PROFILES")?;
    let has_gateway = profiles.split(',').any(|x| x.trim() == "gateway");
    let scale = p.get("P2P_NODE_SCALE").copied().unwrap_or("1");
    Some(match (has_gateway, scale) {
        (true, "0") => "gateway",
        (true, _) => "both",
        (false, _) => "node",
    })
}

/// Reads an existing setup's choices from its `.env` text. None when the text is not a setup's `.env`.
///
/// Only options the role offers are filled, and only with values the options list allows; anything else keeps its
/// default in the form.
pub fn from_env(cat: &Catalog, env: &str) -> Option<Current> {
    let p = pairs(env);
    let role = role_of(&p)?;
    let mut values = BTreeMap::new();
    for (key, id) in MAP {
        let (Some(raw), Some(o)) = (p.get(key), cat.get(id)) else {
            continue;
        };
        if raw.is_empty() || !o.offered_in(role) {
            continue;
        }
        let v = Value::String((*raw).to_string());
        // SECURITY: the options list's own allow-list decides; a value it refuses is dropped (CWE-20).
        if cat.value_ok(o, &v, false) {
            values.insert(id.to_string(), v);
        }
    }
    Some(Current {
        role: role.to_string(),
        values,
    })
}
