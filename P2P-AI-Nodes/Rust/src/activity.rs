//! Activity list of the node (NODE-SPEC section 9.1): the last commands the gateway sent this node and how each ended,
//! for the volunteer's desktop app. Rust port of the Go node's `activity.go`; every language runs the shared cases in
//! `spec/vectors.json` `activity` (see `tests/activity.rs`).
//!
//! What it keeps, per command: arrival time (unix seconds), the command type, and only metadata: the workspace id for
//! `workspace_*` and `archive_*`, the tool and its `path` argument for `workspace_tool`, the model name for
//! `load_model`; then the outcome (`ok`, `refused`, `failed`, `forwarded`), the error code when not ok and the
//! milliseconds to the result. Served read-only by the loopback status server as `GET /activity?limit=N` (1 to 500,
//! default 100), newest first.
//!
//! Inputs / trust boundaries: commands are signed by the trusted gateway, but tool paths and model names were written
//! by a model or a gateway operator, so they are untrusted text.
//!
//! SECURITY controls: metadata only, never a prompt, an answer, file contents, a key, a token, an error message or any
//! other argument (CWE-200, CWE-532); every kept string is cut to a fixed number of code points and stripped of
//! control (Cc) and format (Cf) characters (CWE-117); a ring of 500 entries and at most 256 commands waiting for a
//! result (CWE-400, CWE-770); one mutex, no I/O under it (CWE-362).
//!
//! Dependencies: `serde_json` (already used by the node) and the standard library. The Cf set is a fixed table of the
//! Unicode format characters, so no Unicode-data crate is added.

use serde_json::{json, Map, Value};
use std::collections::{HashMap, VecDeque};
use std::sync::Mutex;
use std::time::{Instant, SystemTime, UNIX_EPOCH};

/// Entries kept; `GET /activity` never returns more.
pub const CAP: usize = 500;
/// Commands waiting for their result at once.
pub const WAIT: usize = 256;
/// `limit` used when the query has none or an unusable one.
pub const DEFAULT_LIMIT: usize = 100;
const PATH_CAP: usize = 256;

/// True for Unicode format characters (general category Cf, Unicode 15.1/16.0). Fixed ranges, so the check needs no
/// external table; it covers the soft hyphen, bidi controls (U+202A..U+202E, U+2066..U+2069), zero-width characters,
/// the BOM, interlinear annotations and the tag characters.
fn is_format(c: char) -> bool {
    matches!(c as u32,
        0x00AD | 0x0600..=0x0605 | 0x061C | 0x06DD | 0x070F | 0x0890..=0x0891 | 0x08E2 | 0x180E
        | 0x200B..=0x200F | 0x202A..=0x202E | 0x2060..=0x2064 | 0x2066..=0x206F | 0xFEFF | 0xFFF9..=0xFFFB
        | 0x110BD | 0x110CD | 0x13430..=0x1343F | 0x1BCA0..=0x1BCA3 | 0x1D173..=0x1D17A | 0xE0001
        | 0xE0020..=0xE007F)
}

/// At most `n` code points of `s` without control (Cc) or format (Cf) characters; removed ones do not count.
///
/// Security: CWE-117 (no line breaks, escapes or bidi controls reach a viewer or a log), CWE-400 (bounded length).
pub fn clean_text(s: &str, n: usize) -> String {
    // SECURITY: char::is_control is exactly general category Cc; is_format covers Cf (CWE-117).
    s.chars()
        .filter(|c| !c.is_control() && !is_format(*c))
        .take(n)
        .collect()
}

/// Sorts a result into (outcome, kept code): `ok`; `failed` for internal, unavailable and deadline_exceeded (the node
/// tried); `refused` for any other code (policy, limits, bad input). The code is cleaned and cut to 40 code points.
pub fn outcome_of(ok: bool, code: &str) -> (&'static str, String) {
    if ok {
        return ("ok", String::new());
    }
    let c = clean_text(code, 40);
    let o = match c.as_str() {
        "internal" | "unavailable" | "deadline_exceeded" => "failed",
        _ => "refused",
    };
    (o, c)
}

fn st<'a>(v: &'a Value, k: &str) -> &'a str {
    v.get(k).and_then(Value::as_str).unwrap_or("")
}

/// The metadata kept for a command of type `typ` with body `body` (NODE-SPEC 9.1). SECURITY: metadata only (CWE-200).
fn entry_of(typ: &str, body: &Value) -> Map<String, Value> {
    let mut e = Map::new();
    e.insert("command".into(), json!(clean_text(typ, 40)));
    let mut put = |k: &str, v: String| {
        if !v.is_empty() {
            e.insert(k.into(), json!(v));
        }
    };
    if typ.starts_with("workspace_") || typ.starts_with("archive_") {
        put("workspace", clean_text(st(body, "workspace_id"), 80));
    }
    match typ {
        "workspace_tool" => {
            put("tool", clean_text(st(body, "tool"), 64));
            // SECURITY: only the path argument, never contents or any other argument (CWE-200).
            put(
                "path",
                clean_text(
                    st(body.get("arguments").unwrap_or(&Value::Null), "path"),
                    PATH_CAP,
                ),
            );
        }
        "load_model" => put(
            "model",
            clean_text(st(body.get("model").unwrap_or(&Value::Null), "name"), 120),
        ),
        _ => {}
    }
    e
}

struct Pending {
    e: Map<String, Value>,
    start: Instant,
    seq: u64,
}

#[derive(Default)]
struct Inner {
    ring: VecDeque<Value>,
    total: u64,
    seq: u64,
    pending: HashMap<String, Pending>,
}

/// Fixed-size ring of command entries; thread-safe. `begin` on arrival, `end` on the result, `settle` when a runner
/// answers itself, `refused` for an envelope that failed verification, `list` for the route.
#[derive(Default)]
pub struct Activity {
    inner: Mutex<Inner>,
}

fn unix_now() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs() as i64)
        .unwrap_or(0)
}

impl Inner {
    fn add(&mut self, e: Map<String, Value>) {
        self.ring.push_back(Value::Object(e));
        if self.ring.len() > CAP {
            self.ring.pop_front(); // SECURITY: bounded ring (CWE-400)
        }
        self.total += 1;
    }
}

impl Activity {
    pub fn new() -> Self {
        Self::default()
    }

    /// Records that command `cid` of type `typ` arrived; ignored without an id.
    pub fn begin(&self, cid: &str, typ: &str, body: &Value) {
        let cid = clean_text(cid, 128); // SECURITY: bounded key (CWE-400)
        if cid.is_empty() {
            return;
        }
        let mut e = entry_of(typ, body);
        e.insert("time".into(), json!(unix_now()));
        let mut g = self.inner.lock().unwrap_or_else(|p| p.into_inner());
        if g.pending.len() >= WAIT {
            // The oldest waiting command never got a result here (forwarded or lost): record it as such.
            if let Some(k) = g
                .pending
                .iter()
                .min_by_key(|(_, p)| p.seq)
                .map(|(k, _)| k.clone())
            {
                if let Some(mut p) = g.pending.remove(&k) {
                    p.e.insert("outcome".into(), json!("forwarded"));
                    p.e.insert("ms".into(), json!(0));
                    g.add(p.e);
                }
            }
        }
        g.seq += 1;
        let seq = g.seq;
        g.pending.insert(
            cid,
            Pending {
                e,
                start: Instant::now(),
                seq,
            },
        );
    }

    fn finish(&self, cid: &str, outcome: Option<(bool, &str)>) {
        let cid = clean_text(cid, 128);
        let mut g = self.inner.lock().unwrap_or_else(|p| p.into_inner());
        let Some(mut p) = g.pending.remove(&cid) else {
            return;
        };
        p.e.insert("ms".into(), json!(p.start.elapsed().as_millis() as u64));
        match outcome {
            Some((ok, code)) => {
                let (o, c) = outcome_of(ok, code);
                p.e.insert("outcome".into(), json!(o));
                if !c.is_empty() {
                    p.e.insert("code".into(), json!(c));
                }
            }
            None => {
                p.e.insert("outcome".into(), json!("forwarded"));
            }
        }
        g.add(p.e);
    }

    /// Records the result of command `cid`; a result for a command `begin` never saw is ignored.
    pub fn end(&self, cid: &str, ok: bool, code: &str) {
        self.finish(cid, Some((ok, code)));
    }

    /// Records command `cid` as `forwarded` if it is still waiting (a runner sends its result itself).
    pub fn settle(&self, cid: &str) {
        self.finish(cid, None);
    }

    /// Records a command that ended before any handler, such as an envelope that failed verification.
    pub fn refused(&self, typ: &str, code: &str) {
        let mut e = Map::new();
        e.insert("time".into(), json!(unix_now()));
        e.insert("command".into(), json!(clean_text(typ, 40)));
        e.insert("outcome".into(), json!("refused"));
        e.insert("ms".into(), json!(0));
        let c = clean_text(code, 40);
        if !c.is_empty() {
            e.insert("code".into(), json!(c));
        }
        self.inner.lock().unwrap_or_else(|p| p.into_inner()).add(e);
    }

    /// At most `limit` entries newest first and the count since start; a limit outside 1..=500 means 100.
    pub fn list(&self, limit: i64) -> (Vec<Value>, u64) {
        let limit = if (1..=CAP as i64).contains(&limit) {
            limit as usize
        } else {
            DEFAULT_LIMIT
        };
        let g = self.inner.lock().unwrap_or_else(|p| p.into_inner());
        (g.ring.iter().rev().take(limit).cloned().collect(), g.total)
    }
}

/// The `limit` of a `GET /activity` query string (`limit=10`), parsed like the Go node's `strconv.Atoi`: an optional
/// sign and ASCII digits, nothing else; anything unusable means the default. Percent-escapes and `+` (a space) are
/// decoded first, as a URL query parser would. SECURITY: parsed as base 10, never evaluated; at most 18 digits
/// (CWE-20, CWE-400).
pub fn parse_limit(query: &str) -> i64 {
    let Some(raw) = query
        .split('&')
        .find_map(|kv| kv.strip_prefix("limit="))
        .or_else(|| query.split('&').any(|kv| kv == "limit").then_some(""))
    else {
        return DEFAULT_LIMIT as i64;
    };
    let v = percent_decode(raw);
    let digits = v.strip_prefix(['+', '-']).unwrap_or(&v);
    if digits.is_empty() || digits.len() > 18 || !digits.bytes().all(|b| b.is_ascii_digit()) {
        return DEFAULT_LIMIT as i64;
    }
    v.parse::<i64>().unwrap_or(DEFAULT_LIMIT as i64)
}

/// Decodes `%XX` escapes and `+` of one query value; an invalid escape is kept as text (it then fails the digit check).
fn percent_decode(s: &str) -> String {
    let b = s.as_bytes();
    let mut out = Vec::with_capacity(b.len());
    let mut i = 0;
    while i < b.len() {
        match b[i] {
            b'+' => out.push(b' '),
            b'%' if i + 2 < b.len() => {
                match u8::from_str_radix(std::str::from_utf8(&b[i + 1..i + 3]).unwrap_or("zz"), 16)
                {
                    Ok(x) => {
                        out.push(x);
                        i += 3;
                        continue;
                    }
                    Err(_) => out.push(b'%'),
                }
            }
            c => out.push(c),
        }
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}
