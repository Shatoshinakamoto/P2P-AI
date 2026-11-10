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
//! Limits: per process, in memory, lost on restart. Ship the access log for long-term records.
use crate::core::lock;
use serde_json::{json, Value};
use std::collections::HashMap;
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
    buckets: Mutex<HashMap<i64, Bucket>>,
}

impl UsageHistory {
    pub fn add(&self, key_id: &str, tokens: i64) {
        let hour = now_unix() / 3600 * 3600;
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
