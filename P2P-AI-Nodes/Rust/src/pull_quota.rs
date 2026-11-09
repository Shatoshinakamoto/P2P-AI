//! Model disk quota for `load_model` pulls (NODE-SPEC section 4.1; shared vectors `pull_quota`).
//!
//! Purpose: with `allow_pull` a signed `load_model` for a model that is not installed makes the provider's Ollama
//! download it. Without a bound, a gateway (or anyone holding its signing key) could fill the provider's disk. Config
//! `max_model_disk_gb` sets how much disk the installed models may use; [`PullQuota`] decides, step by step, whether
//! a pull may start, go on, and be kept.
//!
//! Inputs / trust boundaries: the operator's config (trusted), the node's own Ollama `/api/tags` sizes and
//! `/api/pull` progress objects (the provider's own backend; every field is type-checked before use).
//! Outputs: a verdict (`""` = go on) that `node.rs` maps to a command result with [`result_of`].
//!
//! Security controls:
//! * CWE-400 / CWE-770: no quota refuses every pull (deny by default); a pull is refused when the installed models
//!   already fill the quota, stopped as soon as its announced layer sizes would cross it, and checked again against
//!   `/api/tags` afterwards.
//! * CWE-1284 / CWE-20 / CWE-190: only a string `digest` with a numeric `total >= 0` counts (`serde_json` never
//!   reads a boolean as a number); totals are floored and capped at 2^51 before the `i64` conversion; at most 64
//!   layers; the installed-size sum saturates at 2^62, so no sum here can overflow.
//!
//! Dependencies: `serde_json` only (already used by the node).
use serde_json::Value;
use std::collections::HashMap;

/// Config upper bound for `max_model_disk_gb` (2^50 bytes, far above any disk).
pub const MAX_MODEL_DISK_GB: f64 = 1048576.0;
/// Above every quota; 64 of them plus [`USED_CAP`] still fit in `i64`.
pub const TOTAL_CAP: i64 = 1 << 51;
/// Where [`used_bytes`] stops adding (NODE-SPEC 4.1 allows it; no verdict changes).
pub const USED_CAP: i64 = 1 << 62;
pub const MAX_LAYERS: usize = 64;

pub const UNSET: &str = "disk_quota_unset";
pub const EXCEEDED: &str = "disk_quota_exceeded";
pub const FAILED: &str = "pull_failed";

/// Maps a verdict to the command result `(code, message)` NODE-SPEC section 4.1 lists.
pub fn result_of(verdict: &str) -> (&'static str, &'static str) {
    match verdict {
        UNSET => ("permission_denied", UNSET),
        EXCEEDED => ("resource_exhausted", EXCEEDED),
        _ => ("internal", "pull failed"),
    }
}

/// `floor(max_model_disk_gb * 2^30)` for a validated config value (0..=MAX_MODEL_DISK_GB).
pub fn quota_bytes(gb: f64) -> i64 {
    if !(gb > 0.0) {
        return 0;
    }
    (gb * (1u64 << 30) as f64).floor() as i64
}

/// The size the quota counts for one `/api/tags` `size` value: not a positive number = 0, floored, at most 2^51.
/// SECURITY: capped before the `i64` conversion (CWE-190).
pub fn cap_size(v: &Value) -> i64 {
    match v.as_f64() {
        Some(s) if s > 0.0 => {
            if s > TOTAL_CAP as f64 {
                TOTAL_CAP
            } else {
                s.floor() as i64
            }
        }
        _ => 0,
    }
}

/// Sum of the installed models' sizes (already `cap_size`d by `Ollama::tags`), saturating at 2^62 (CWE-190).
pub fn used_bytes(sizes: impl IntoIterator<Item = i64>) -> i64 {
    let mut total: i64 = 0;
    for s in sizes {
        if s > 0 {
            total = total.saturating_add(s.min(TOTAL_CAP)).min(USED_CAP);
        }
    }
    total
}

/// The quota steps for one pull: `start`, then `feed` per progress object, then `finish` after the stream. Each
/// returns `""` to go on, or [`UNSET`], [`EXCEEDED`] or [`FAILED`].
pub struct PullQuota {
    quota: i64,
    used: i64,
    layers: HashMap<String, i64>,
    success: bool,
}

impl PullQuota {
    /// `quota` in bytes (0 = none set); `used` = bytes the installed models use before the pull.
    pub fn new(quota: i64, used: i64) -> Self {
        PullQuota {
            quota,
            used,
            layers: HashMap::new(),
            success: false,
        }
    }

    pub fn start(&self) -> &'static str {
        // SECURITY: deny by default; a pull needs an explicit quota (CWE-770).
        if self.quota <= 0 {
            return UNSET;
        }
        if self.used >= self.quota {
            return EXCEEDED;
        }
        ""
    }

    pub fn feed(&mut self, ev: &Value) -> &'static str {
        let Some(o) = ev.as_object() else { return "" };
        // "error": null is not an error.
        if o.get("error").is_some_and(|e| !e.is_null()) {
            return FAILED;
        }
        if o.get("status").and_then(|s| s.as_str()) == Some("success") {
            self.success = true;
        }
        let d = o.get("digest").and_then(|d| d.as_str());
        let t = o.get("total").and_then(|t| t.as_f64()); // SECURITY: a JSON bool is never a number (CWE-1287)
        let (Some(d), Some(t)) = (d, t) else {
            return "";
        };
        if !(t >= 0.0) {
            return "";
        }
        let t = if t > TOTAL_CAP as f64 {
            TOTAL_CAP
        } else {
            t.floor() as i64
        };
        if !self.layers.contains_key(d) {
            // SECURITY: a bounded layer table (CWE-770).
            if self.layers.len() >= MAX_LAYERS {
                return FAILED;
            }
            self.layers.insert(d.to_string(), 0);
        }
        let cur = self.layers.get_mut(d).expect("inserted above");
        *cur = (*cur).max(t); // a layer keeps the largest total reported for it
        let sum = self.layers.values().fold(self.used, |a, v| a + v); // at most 2^62 + 64 * 2^51 < 2^63
                                                                      // SECURITY: stop the download before it can cross the quota (CWE-400).
        if sum > self.quota {
            return EXCEEDED;
        }
        ""
    }

    pub fn finish(&self, used_after: i64) -> &'static str {
        if !self.success {
            return FAILED;
        }
        if used_after > self.quota {
            return EXCEEDED;
        }
        ""
    }
}
