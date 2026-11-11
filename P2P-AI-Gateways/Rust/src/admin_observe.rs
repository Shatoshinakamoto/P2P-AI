//! Admin audit trail and hourly usage history (the same routes and JSON as the Go gateway's admin_observe.go).
//!
//! Routes (admin only): GET /v1/admin/audit, GET /v1/admin/usage/history?hours=1..168.
//!
//! Trust boundary: every request to an admin path (method, path, client address, key id, status).
//!
//! Security controls:
//! - Every non-GET request to an admin path and every 401/403 on one is recorded (NIST AU-2, AU-3, AU-12; CWE-778).
//!   The trail holds method, path, key id, address and status only: never bodies, key secrets or tokens (CWE-532).
//! - Two bounded rings (500 changes, 200 refusals) so refused requests cannot push out real changes (CWE-770).
//! - Usage history keeps counters only, in memory, 7 days of hourly buckets, 64 keys per bucket (CWE-770).
//!
//! - Admin source allow-list (GATEWAY_ADMIN_ALLOW_CIDRS): admin API paths answer 403 to any other TCP peer address before
//!   the key is checked (NIST AC-3(7), SC-7; CWE-284). It narrows access and never widens it.
//! - Opt-in persistence (GATEWAY_ADMIN_HISTORY_FILE): owner-only file written atomically, read with a size cap, events past
//!   GATEWAY_ADMIN_HISTORY_DAYS dropped, a damaged file ignored (NIST AU-4, AU-11; CWE-732, CWE-770).
//!
//! Limits: per process; without the file, lost on restart. Ship the access log for long-term records.
use crate::core::lock;
use serde_json::{json, Value};
use std::collections::HashMap;
use std::sync::atomic::AtomicBool;
use std::sync::Mutex;
use std::time::{SystemTime, UNIX_EPOCH};

pub const AUDIT_CHANGES_MAX: usize = 500;
pub const AUDIT_DENIED_MAX: usize = 200;
const AUDIT_PATH_MAX: usize = 120; // the path of a refused request is client text
pub const USAGE_HOURS: i64 = 168;
const USAGE_KEYS_PER_HOUR: usize = 64;

fn now_unix() -> i64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64)
}

/// Admin-only API paths, as in the Go gateway's isAdminPath (the toolkit stats route does not exist here).
pub fn is_admin_path(p: &str) -> bool {
    p == "/v1/status" || p == "/v1/admin" || p.starts_with("/v1/admin/") || p == "/api/pull"
}

#[derive(Clone)]
struct Event {
    at: i64,
    kind: &'static str,
    method: String,
    path: String,
    key_id: String,
    ip: String,
    status: u16,
}

#[derive(Default)]
pub struct AuditLog {
    dirty: AtomicBool,
    rings: Mutex<(Vec<Event>, Vec<Event>)>, // (changes, denied)
}

impl AuditLog {
    /// Note the result of one request when it touched an admin path (a change, or a 401/403 refusal).
    pub fn record(&self, method: &str, path: &str, ip: &str, key_id: &str, status: u16) {
        if !is_admin_path(path) {
            return;
        }
        let kind = if status == 401 || status == 403 {
            "denied"
        } else if !matches!(method, "GET" | "HEAD" | "OPTIONS") {
            "change"
        } else {
            return;
        };
        let ev = Event {
            at: now_unix(),
            kind,
            method: method.to_string(),
            path: path.chars().take(AUDIT_PATH_MAX).collect(),
            key_id: key_id.to_string(),
            ip: ip.to_string(),
            status,
        };
        self.dirty.store(true, std::sync::atomic::Ordering::Relaxed);
        let mut g = lock(&self.rings);
        let (ring, max) = if kind == "denied" { (&mut g.1, AUDIT_DENIED_MAX) } else { (&mut g.0, AUDIT_CHANGES_MAX) };
        ring.push(ev);
        if ring.len() > max {
            let cut = ring.len() - max;
            ring.drain(..cut);
        }
    }

    pub fn view(&self, n: usize) -> Value {
        let g = lock(&self.rings);
        let mut all: Vec<Event> = g.0.iter().chain(g.1.iter()).cloned().collect();
        all.sort_by(|a, b| b.at.cmp(&a.at));
        all.truncate(n);
        let events: Vec<Value> = all
            .iter()
            .map(|e| json!({"at": e.at, "kind": e.kind, "method": e.method, "path": e.path, "key_id": e.key_id, "ip": e.ip, "status": e.status}))
            .collect();
        json!({"events": events, "replica_only": true})
    }
}

struct Bucket {
    tokens: i64,
    requests: i64,
    by_key: HashMap<String, i64>,
}

#[derive(Default)]
pub struct UsageHistory {
    dirty: AtomicBool,
    buckets: Mutex<HashMap<i64, Bucket>>,
}

impl UsageHistory {
    pub fn add(&self, key_id: &str, tokens: i64) {
        let hour = now_unix() / 3600 * 3600;
        self.dirty.store(true, std::sync::atomic::Ordering::Relaxed);
        let mut g = lock(&self.buckets);
        if !g.contains_key(&hour) {
            g.retain(|t, _| *t >= hour - USAGE_HOURS * 3600);
            g.insert(hour, Bucket { tokens: 0, requests: 0, by_key: HashMap::new() });
        }
        let b = g.get_mut(&hour).expect("bucket just inserted");
        b.tokens += tokens;
        b.requests += 1;
        let id = if !b.by_key.contains_key(key_id) && b.by_key.len() >= USAGE_KEYS_PER_HOUR { "other" } else { key_id };
        *b.by_key.entry(id.to_string()).or_insert(0) += tokens;
    }

    pub fn view(&self, hours: i64) -> Value {
        let hours = if (1..=USAGE_HOURS).contains(&hours) { hours } else { USAGE_HOURS };
        let now = now_unix() / 3600 * 3600;
        let g = lock(&self.buckets);
        let mut rows = Vec::new();
        let mut per_key: HashMap<String, i64> = HashMap::new();
        for i in (0..hours).rev() {
            let t = now - i * 3600;
            let b = g.get(&t);
            rows.push(json!({"start": t, "tokens": b.map_or(0, |b| b.tokens), "requests": b.map_or(0, |b| b.requests)}));
            if let Some(b) = b {
                for (k, v) in &b.by_key {
                    *per_key.entry(k.clone()).or_insert(0) += v;
                }
            }
        }
        let mut top: Vec<(String, i64)> = per_key.into_iter().collect();
        top.sort_by(|a, b| b.1.cmp(&a.1).then(a.0.cmp(&b.0)));
        top.truncate(10);
        let top: Vec<Value> = top.into_iter().map(|(k, v)| json!({"key_id": k, "tokens": v})).collect();
        json!({"bucket_s": 3600, "buckets": rows, "top_keys": top, "replica_only": true})
    }
}

// ---- admin source allow-list and opt-in persistence

pub const ADMIN_ALLOW_MAX: usize = 32;
const HISTORY_MAX_BYTES: u64 = 8 << 20;

/// One allowed network: an address and a prefix length.
#[derive(Clone, Debug)]
pub struct Net {
    addr: std::net::IpAddr,
    bits: u8,
}

/// GATEWAY_ADMIN_ALLOW_CIDRS entries (CIDR blocks or single addresses) as networks.
pub fn parse_admin_allow(entries: &[String]) -> Result<Vec<Net>, String> {
    const BAD: &str = "GATEWAY_ADMIN_ALLOW_CIDRS must list CIDR blocks or IP addresses";
    if entries.len() > ADMIN_ALLOW_MAX {
        return Err("GATEWAY_ADMIN_ALLOW_CIDRS lists at most 32 entries".into());
    }
    entries
        .iter()
        .map(|e| {
            let (a, b) = match e.split_once('/') {
                Some((a, b)) => (a, Some(b)),
                None => (e.as_str(), None),
            };
            let addr: std::net::IpAddr = a.parse().map_err(|_| BAD.to_string())?; // a zone id ("%eth0") does not parse
            let max = if addr.is_ipv4() { 32u8 } else { 128u8 };
            let bits = match b {
                None => max,
                Some(b) if !b.is_empty() && b.len() <= 3 && b.bytes().all(|c| c.is_ascii_digit()) => {
                    b.parse::<u8>().ok().filter(|n| *n <= max).ok_or_else(|| BAD.to_string())?
                }
                Some(_) => return Err(BAD.to_string()),
            };
            // An IPv4-mapped IPv6 entry (::ffff:a.b.c.d/n) is an IPv4 network with a prefix 96 bits shorter.
            let mapped = addr.is_ipv6() && unmap(addr).is_ipv4();
            Ok(Net { addr: unmap(addr), bits: if mapped { bits.saturating_sub(96) } else { bits } })
        })
        .collect()
}

fn unmap(a: std::net::IpAddr) -> std::net::IpAddr {
    match a {
        std::net::IpAddr::V6(v6) => v6.to_ipv4_mapped().map_or(a, std::net::IpAddr::V4),
        v4 => v4,
    }
}

fn prefix_bits(a: &std::net::IpAddr) -> u128 {
    match a {
        std::net::IpAddr::V4(v) => u128::from(u32::from(*v)),
        std::net::IpAddr::V6(v) => u128::from(*v),
    }
}

/// True when no list is set or ip is in it. An address that does not parse is refused when a list is set.
pub fn admin_source_allowed(nets: &[Net], ip: &str) -> bool {
    if nets.is_empty() {
        return true;
    }
    let Ok(a) = ip.parse::<std::net::IpAddr>() else { return false };
    let a = unmap(a);
    nets.iter().any(|n| {
        if n.addr.is_ipv4() != a.is_ipv4() {
            return false;
        }
        let width: u32 = if a.is_ipv4() { 32 } else { 128 };
        let host = width - u32::from(n.bits);
        let (x, y) = (prefix_bits(&a), prefix_bits(&n.addr));
        host >= 128 || (x >> host) == (y >> host)
    })
}

/// Write the trail and the history atomically and owner-only (only when something changed).
pub fn save_history(path: &str, audit: &AuditLog, usage: &UsageHistory, days: i64) {
    use std::sync::atomic::Ordering::Relaxed;
    if path.is_empty() || !(audit.dirty.load(Relaxed) || usage.dirty.load(Relaxed)) {
        return;
    }
    audit.dirty.store(false, Relaxed);
    usage.dirty.store(false, Relaxed);
    let oldest = now_unix() - days * 86400;
    let ev = |e: &Event| json!({"at": e.at, "kind": e.kind, "method": e.method, "path": e.path, "key_id": e.key_id, "ip": e.ip, "status": e.status});
    let (changes, denied): (Vec<Value>, Vec<Value>) = {
        let g = lock(&audit.rings);
        (g.0.iter().filter(|e| e.at >= oldest).map(ev).collect(), g.1.iter().filter(|e| e.at >= oldest).map(ev).collect())
    };
    let buckets: serde_json::Map<String, Value> = lock(&usage.buckets)
        .iter()
        .map(|(t, b)| (t.to_string(), json!({"tokens": b.tokens, "requests": b.requests, "by_key": b.by_key})))
        .collect();
    let body = serde_json::to_vec(&json!({"version": 1, "changes": changes, "denied": denied, "usage": buckets})).unwrap_or_default();
    let tmp = format!("{path}.tmp");
    let mut opts = std::fs::OpenOptions::new();
    opts.write(true).create(true).truncate(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        opts.mode(0o600); // SECURITY: owner-only (CWE-732)
    }
    let ok = opts
        .open(&tmp)
        .and_then(|mut f| std::io::Write::write_all(&mut f, &body))
        .and_then(|()| std::fs::rename(&tmp, path))
        .is_ok();
    if !ok {
        audit.dirty.store(true, Relaxed); // retry on the next tick
        crate::logging::event("WARN", "saving GATEWAY_ADMIN_HISTORY_FILE failed; retrying");
    }
}

/// Restore the trail and the history; problems are logged and the gateway starts with empty history.
pub fn load_history(path: &str, audit: &AuditLog, usage: &UsageHistory, days: i64) {
    if path.is_empty() || !std::path::Path::new(path).exists() {
        return;
    }
    let parsed = (|| -> Option<Value> {
        if std::fs::metadata(path).ok()?.len() > HISTORY_MAX_BYTES {
            return None;
        }
        let v: Value = serde_json::from_slice(&std::fs::read(path).ok()?).ok()?;
        (v["version"] == 1).then_some(v)
    })();
    let Some(v) = parsed else {
        crate::logging::event("WARN", "GATEWAY_ADMIN_HISTORY_FILE is not valid or too large; starting with empty admin history");
        return;
    };
    let now = now_unix();
    let oldest = now - days * 86400;
    let keep = |l: &Value, kind: &'static str, cap: usize| -> Vec<Event> {
        let mut out: Vec<Event> = l
            .as_array()
            .map(|a| a.iter().filter_map(|e| {
                let at = e["at"].as_i64().filter(|t| *t >= oldest && *t <= now + 60)?;
                let s = |k: &str, n: usize| e[k].as_str().unwrap_or("").chars().take(n).collect::<String>();
                Some(Event { at, kind, method: s("method", 16), path: s("path", AUDIT_PATH_MAX), key_id: s("key_id", 64), ip: s("ip", 64), status: e["status"].as_u64().unwrap_or(0) as u16 })
            }).collect())
            .unwrap_or_default();
        if out.len() > cap {
            out.drain(..out.len() - cap);
        }
        out
    };
    {
        let mut g = lock(&audit.rings);
        g.0 = keep(&v["changes"], "change", AUDIT_CHANGES_MAX);
        g.1 = keep(&v["denied"], "denied", AUDIT_DENIED_MAX);
    }
    let mut b = lock(&usage.buckets);
    if let Some(m) = v["usage"].as_object() {
        for (t, x) in m {
            let Ok(t) = t.parse::<i64>() else { continue };
            let Some(by) = x["by_key"].as_object().filter(|o| o.len() <= USAGE_KEYS_PER_HOUR + 1) else { continue };
            if t % 3600 == 0 && t >= now - USAGE_HOURS * 3600 && t <= now {
                b.insert(t, Bucket {
                    tokens: x["tokens"].as_i64().unwrap_or(0),
                    requests: x["requests"].as_i64().unwrap_or(0),
                    by_key: by.iter().map(|(k, v)| (k.chars().take(64).collect(), v.as_i64().unwrap_or(0))).collect(),
                });
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn v(l: &[&str]) -> Vec<String> {
        l.iter().map(|s| s.to_string()).collect()
    }

    #[test]
    fn allow_list_parsing_and_matching() {
        for bad in [v(&["nonsense"]), v(&["10.0.0.0/33"]), v(&["fe80::1%eth0"]), v(&["10.0.0.0/"]), (0..33).map(|i| format!("10.0.0.{i}")).collect()] {
            assert!(parse_admin_allow(&bad).is_err(), "{bad:?}");
        }
        let nets = parse_admin_allow(&v(&["203.0.113.0/24", "2001:db8::1", "::ffff:10.1.2.3"])).unwrap();
        assert!(admin_source_allowed(&nets, "203.0.113.9"));
        assert!(admin_source_allowed(&nets, "2001:db8::1"));
        assert!(admin_source_allowed(&nets, "10.1.2.3"));
        assert!(!admin_source_allowed(&nets, "198.51.100.1"));
        assert!(!admin_source_allowed(&nets, "garbage"));
        assert!(admin_source_allowed(&[], "anything"));
        let all = parse_admin_allow(&v(&["0.0.0.0/0"])).unwrap();
        assert!(admin_source_allowed(&all, "8.8.8.8") && !admin_source_allowed(&all, "2001:db8::1"));
    }

    #[test]
    fn history_persists_with_retention_and_survives_damage() {
        let dir = std::env::temp_dir().join(format!("hist-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("history.json").to_string_lossy().to_string();
        let (a, u) = (AuditLog::default(), UsageHistory::default());
        a.record("POST", "/v1/admin/rebalance", "127.0.0.1", "admin-root", 200);
        a.record("GET", "/v1/admin/keys", "127.0.0.1", "", 401);
        lock(&a.rings).0.push(Event { at: now_unix() - 10 * 86400, kind: "change", method: "POST".into(), path: "/v1/admin/old".into(), key_id: String::new(), ip: String::new(), status: 200 });
        u.add("k1", 42);
        save_history(&path, &a, &u, 7);
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(std::fs::metadata(&path).unwrap().permissions().mode() & 0o077, 0, "history file is not owner-only");
        }
        let (a2, u2) = (AuditLog::default(), UsageHistory::default());
        load_history(&path, &a2, &u2, 7);
        let text = a2.view(10).to_string();
        assert!(text.contains("rebalance") && text.contains("denied") && !text.contains("/v1/admin/old"), "{text}");
        assert_eq!(u2.view(2)["top_keys"][0]["tokens"], 42);
        std::fs::write(&path, "{not json").unwrap();
        let a3 = AuditLog::default();
        load_history(&path, &a3, &UsageHistory::default(), 7); // a damaged file never panics
        assert_eq!(a3.view(10)["events"].as_array().unwrap().len(), 0);
        let _ = std::fs::remove_dir_all(&dir);
    }
}
