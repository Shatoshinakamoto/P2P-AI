//! logging.rs: log format and the per-request access log line of the Rust gateway
//! (docs/features/gateway-structured-logs.md). Same field names as the Go, Python and TypeScript gateways.
//!
//! Inputs: GATEWAY_LOG_FORMAT (text|json) and GATEWAY_ACCESS_LOG from Config. Output: lines on stdout/stderr.
//! Trust boundary: log fields come from the gateway itself and from request metadata (method, path without the
//! query string, the TCP peer, a validated client id). Bodies, credentials, query strings and tokens never reach
//! this file.
//! SECURITY: CWE-117 log injection (serde_json escapes control characters; a client id must match the allow-list
//! in `client_request_id`; text values are quoted unless made of safe characters), CWE-532 secrets in logs (the
//! key id, never the key), CWE-779 probe flooding (successful /health and /metrics are not logged), NIST AU-2,
//! AU-3, AU-12.
//! Dependencies: serde_json (already used by the gateway) and the standard library; no new crate.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{SystemTime, UNIX_EPOCH};

use serde_json::{Map, Value};

use crate::core::{lock, rand_hex};

/// Longest path, in bytes, written to the access log (CWE-400).
pub const MAX_LOG_PATH_BYTES: usize = 128;

/// Process-wide switch for the free-text messages (`event`); set once by `setup_logging`.
static JSON_EVENTS: AtomicBool = AtomicBool::new(false);

/// Gateway-generated request id: `req-` plus 16 hex characters from the OS CSPRNG, never taken from the client.
pub fn new_request_id() -> String {
    format!("req-{}", rand_hex(8))
}

/// Returns the client's own request id when it is safe to log, otherwise "".
///
/// `v` is the raw header value (untrusted).
/// SECURITY: only 1..=64 characters of `[A-Za-z0-9._:-]` are kept, so a client cannot inject line breaks or fake
/// fields (CWE-117). The value is only logged; it never replaces the gateway's id and never reaches a node (CWE-113).
pub fn client_request_id(v: Option<&str>) -> String {
    match v {
        Some(s)
            if (1..=64).contains(&s.len())
                && s.bytes()
                    .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b':' | b'-')) =>
        {
            s.to_string()
        }
        _ => String::new(),
    }
}

/// Cuts a request path to MAX_LOG_PATH_BYTES bytes without splitting a UTF-8 sequence. The path has no query string.
pub fn log_path(p: &str) -> &str {
    if p.len() <= MAX_LOG_PATH_BYTES {
        return p;
    }
    let mut end = MAX_LOG_PATH_BYTES;
    while !p.is_char_boundary(end) {
        end -= 1;
    }
    &p[..end]
}

/// One access log record. Empty strings and a zero `node_attempts` are left out of the line.
#[derive(Default, Clone, Debug)]
pub struct AccessFields {
    pub request_id: String,
    pub client_request_id: String,
    pub method: String,
    pub route: String,
    pub path: String,
    pub status: u16,
    pub duration_ms: u64,
    pub client_ip: String,
    pub key_id: String,
    pub error_code: String,
    pub job_id: String,
    pub model: String,
    pub node: String,
    pub tier: String,
    pub node_attempts: u32,
}

/// INFO below 400, WARN for 4xx (access denials are audit events, NIST AU-2), ERROR for 5xx.
pub fn level_for(status: u16) -> &'static str {
    match status {
        500.. => "ERROR",
        400..=499 => "WARN",
        _ => "INFO",
    }
}

/// Current UTC time as RFC 3339 with seconds (`2026-11-11T09:00:00Z`), computed without a date crate.
pub fn stamp() -> String {
    let secs = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0) as i64;
    let (days, rem) = (secs.div_euclid(86_400), secs.rem_euclid(86_400));
    // Civil date from days since 1970-01-01 (Howard Hinnant's algorithm); integer arithmetic only.
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = z.rem_euclid(146_097);
    let yoe = (doe - doe / 1_460 + doe / 36_524 - doe / 146_096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = doy - (153 * mp + 2) / 5 + 1;
    let m = if mp < 10 { mp + 3 } else { mp - 9 };
    let y = yoe + era * 400 + i64::from(m <= 2);
    format!(
        "{y:04}-{m:02}-{d:02}T{:02}:{:02}:{:02}Z",
        rem / 3600,
        rem % 3600 / 60,
        rem % 60
    )
}

/// Quotes a text-format value unless it is made of safe characters only.
/// SECURITY: no raw spaces, quotes or control characters reach a text line (CWE-117).
fn text_value(s: &str) -> String {
    let safe = !s.is_empty()
        && s.bytes().all(|b| {
            b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b':' | b'/' | b'@' | b'+' | b'-')
        });
    if safe {
        s.to_string()
    } else {
        Value::String(s.to_string()).to_string()
    }
}

/// Formats one access line: one JSON object when `json`, else `time LEVEL request k=v ...`.
/// Returns the line without a trailing newline.
pub fn format_access(json: bool, f: &AccessFields) -> String {
    let level = level_for(f.status);
    let mut kept: Vec<(&str, Value)> = vec![("request_id", f.request_id.clone().into())];
    let mut s = |k: &'static str, v: &str| {
        if !v.is_empty() {
            kept.push((k, v.into()));
        }
    };
    s("client_request_id", &f.client_request_id);
    s("method", &f.method);
    s("route", &f.route);
    s("path", &f.path);
    kept.push(("status", f.status.into()));
    kept.push(("duration_ms", f.duration_ms.into()));
    let mut s = |k: &'static str, v: &str| {
        if !v.is_empty() {
            kept.push((k, v.into()));
        }
    };
    s("client_ip", &f.client_ip);
    s("key_id", &f.key_id);
    s("error_code", &f.error_code);
    s("job_id", &f.job_id);
    s("model", &f.model);
    s("node", &f.node);
    s("tier", &f.tier);
    if f.node_attempts > 0 {
        kept.push(("node_attempts", f.node_attempts.into()));
    }
    if json {
        // SECURITY: serde_json escapes quotes, backslashes and control characters, so no value can break the line
        // (CWE-117). Field order is kept (time, level, msg first) by building the text by hand from escaped parts.
        let mut out = format!(
            "{{\"time\":{},\"level\":\"{level}\",\"msg\":\"request\"",
            Value::String(stamp())
        );
        for (k, v) in &kept {
            out.push_str(&format!(",\"{k}\":{v}"));
        }
        out.push('}');
        return out;
    }
    let mut out = format!("{} {level} request", stamp());
    for (k, v) in &kept {
        let t = match v {
            Value::String(x) => text_value(x),
            other => other.to_string(),
        };
        out.push_str(&format!(" {k}={t}"));
    }
    out
}

/// Where a gateway writes its access lines: stdout, or a buffer that tests read back.
#[derive(Default)]
pub struct AccessLog {
    capture: Mutex<Option<Arc<Mutex<Vec<String>>>>>,
}

impl AccessLog {
    /// Redirects the lines of this gateway into a buffer and returns it (tests only; nothing is printed then).
    pub fn capture(&self) -> Arc<Mutex<Vec<String>>> {
        let buf = Arc::new(Mutex::new(Vec::new()));
        *lock(&self.capture) = Some(buf.clone());
        buf
    }

    /// Writes one access line. Returns false when the line is skipped.
    /// SECURITY: successful probes of /health and /metrics are not logged (CWE-779); every refusal is.
    pub fn write(&self, json: bool, f: &AccessFields) -> bool {
        if f.status < 400 && (f.route == "health" || f.route == "metrics") {
            return false;
        }
        let line = format_access(json, f);
        match &*lock(&self.capture) {
            Some(buf) => lock(buf).push(line),
            None => println!("{line}"),
        }
        true
    }
}

/// Configures the free-text messages of the process: with `json` each becomes `{"time","level","msg"}`.
pub fn setup_logging(json: bool) {
    JSON_EVENTS.store(json, Ordering::Relaxed);
}

/// Formats one free-text message (see `event`).
pub fn format_event(json: bool, level: &str, msg: &str) -> String {
    if json {
        let mut m = Map::new();
        m.insert("time".into(), stamp().into());
        m.insert("level".into(), level.into());
        m.insert("msg".into(), msg.into());
        // serde_json's default map is sorted (level, msg, time); every value is escaped (CWE-117).
        Value::Object(m).to_string()
    } else {
        msg.to_string()
    }
}

/// Writes a free-text gateway message to stderr, as a JSON object under GATEWAY_LOG_FORMAT=json.
/// `level` is INFO, WARN or ERROR. Callers pass gateway-made text only, never request bodies or secrets.
pub fn event(level: &str, msg: &str) {
    eprintln!("{}", format_event(JSON_EVENTS.load(Ordering::Relaxed), level, msg));
}
