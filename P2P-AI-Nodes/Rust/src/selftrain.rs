//! Node side of idle-time self-training: the `self_training` config block, the idle detector and the refusal gate.
//!
//! Purpose: lets an operator opt this node in to background work while it has nothing else to do (ADR-023 slice S2b,
//! docs/features/network-self-training.md). This module decides *when the node is idle*; the work itself is in
//! `selftrain_eval.rs`. It is the Rust port of the Go node's `selftrain.go`, the Python node's `selftrain.py` and the
//! TypeScript node's `selftrain.ts`, and behaves the same: all four run the shared cases in `spec/vectors.json`
//! (`self_training`).
//!
//! Inputs and trust boundaries:
//! - the operator's `node.json` block (trusted, but typos are refused at start-up);
//! - the node's own readings: jobs in flight, CPU, RAM, GPU, temperature, power source, last user input, the clock.
//!   Nothing here comes from the gateway (ADR-006, NODE-SPEC section 4).
//!
//! Outputs: `idle_ready` and `idle_blocked_by` for the heartbeat and the loopback status page, the `self_training`
//! summary of the capabilities message, and the yes/no of the refusal gate for `eval_job` and `train_job`.
//!
//! Security controls:
//! - opt-in, off by default, fails closed (NIST SP 800-53 AC-6, CM-7; CWE-636): a node that did not enable the block
//!   never reports idle and refuses every idle-work command before any handler;
//! - every range is checked at start-up whether or not the block is enabled, and a value outside it is a config
//!   error, never clamped, so a typo cannot lift a cap (CWE-1287, CWE-770). Types are strict: `"false"` is not
//!   `false` and `true` is not `1` (CWE-20);
//! - an unknown power source counts as on battery (fail closed);
//! - the reasons a node is not idle are fixed tokens, never text from outside (CWE-117);
//! - host readings open fixed sysfs paths with a 64-byte cap (CWE-400) or call fixed kernel32/user32 functions on
//!   Windows; no program is run (CWE-78).
//!
//! Dependencies: std, serde_json (already used for the config), libc on Unix for `localtime_r` (already a
//! dependency of this crate).
use serde_json::{json, Value};
use std::path::Path;
use std::sync::{Mutex, OnceLock};
use std::time::Instant;

/// Idle job kinds the node may accept: "eval" (scorecard prompts) and "train" (adapters, not built).
pub const KINDS: [&str; 2] = ["eval", "train"];
/// At most this many time windows.
pub const MAX_WINDOWS: usize = 8;

/// The `self_training` block of node.json (NODE-SPEC section 10), every key present.
#[derive(Clone, Debug, PartialEq)]
pub struct SelfTraining {
    /// The operator's opt-in.
    pub enabled: bool,
    /// Idle job kinds the node accepts (a subset of [`KINDS`], no repeats).
    pub kinds: Vec<String>,
    /// How long every idle condition must hold before idle_ready turns true (60-86400 s).
    pub idle_after_s: u64,
    /// Local-time ranges "HH:MM-HH:MM", at most 8, may wrap midnight; empty = always.
    pub windows: Vec<String>,
    /// Idle work per local day (1-1440 minutes).
    pub max_minutes_per_day: u64,
    /// Idle-work files on disk (0-1048576 GB; 0 = none).
    pub max_disk_gb: f64,
    /// GPU utilisation above which the node is not idle (0-100).
    pub max_gpu_util_pct: f64,
    /// Without a GPU figure, idle only while no model is loaded unless true.
    pub allow_gpu_with_loaded_models: bool,
    /// A person using the machine blocks idle work (on hosts that report it: Windows).
    pub require_no_user_input: bool,
    /// On battery, or power source unknown, is never idle.
    pub never_on_battery: bool,
    /// How long an idle job may take to stop when real work arrives (1-120 s).
    pub preempt_s: u64,
}

impl Default for SelfTraining {
    /// The block with every default applied; `enabled` stays false.
    fn default() -> Self {
        SelfTraining {
            enabled: false,
            kinds: vec!["eval".into()],
            idle_after_s: 600,
            windows: vec![],
            max_minutes_per_day: 180,
            max_disk_gb: 20.0,
            max_gpu_util_pct: 10.0,
            allow_gpu_with_loaded_models: false,
            require_no_user_input: true,
            never_on_battery: true,
            preempt_s: 10,
        }
    }
}

/// Turns `"HH:MM-HH:MM"` into `(start, end)` minutes after local midnight.
///
/// Errors when the text is not two `HH:MM` times (two ASCII digits each, 00-23 and 00-59) joined by one `-`, or
/// start equals end (an empty and a whole-day range would look the same; an empty list already means "always").
/// SECURITY: only ASCII digits are accepted, so a sign, a space or another script's digits cannot silently become a
/// different time (CWE-20).
pub fn parse_window(w: &str) -> Result<(u32, u32), String> {
    let b = w.as_bytes();
    // Exactly "DD:DD-DD:DD": 11 bytes, fixed separators, digits everywhere else.
    let shape = b.len() == 11
        && b[2] == b':'
        && b[5] == b'-'
        && b[8] == b':'
        && [0, 1, 3, 4, 6, 7, 9, 10]
            .iter()
            .all(|&i| b[i].is_ascii_digit());
    if !shape {
        return Err("a window is not HH:MM-HH:MM".into());
    }
    let two = |i: usize| ((b[i] - b'0') * 10 + (b[i + 1] - b'0')) as u32;
    let (h1, m1, h2, m2) = (two(0), two(3), two(6), two(9));
    if h1 > 23 || h2 > 23 || m1 > 59 || m2 > 59 {
        return Err("a window is not HH:MM-HH:MM".into());
    }
    let (start, end) = (h1 * 60 + m1, h2 * 60 + m2);
    if start == end {
        return Err("a window has the same start and end".into());
    }
    Ok((start, end))
}

/// Whether local minute-of-day `minute` (0-1439) falls inside any configured range. A range whose end is before its
/// start wraps midnight (`22:00-07:00`). The start is inside, the end is not. An empty list means always.
pub fn in_windows(windows: &[String], minute: u32) -> bool {
    if windows.is_empty() {
        return true;
    }
    windows.iter().any(|w| match parse_window(w) {
        Ok((s, e)) => {
            (s < e && minute >= s && minute < e) || (s > e && (minute >= s || minute < e))
        }
        Err(_) => false, // validated at start-up; never reached
    })
}

/// A whole number in `lo..=hi` (an integral float such as `600.0` counts).
/// SECURITY: strings, booleans, fractions and out-of-range values are refused, never coerced (CWE-1287).
fn whole(v: &Value, key: &str, lo: u64, hi: u64) -> Result<u64, String> {
    match v.as_f64() {
        Some(n) if n.is_finite() && n.fract() == 0.0 && n >= lo as f64 && n <= hi as f64 => {
            Ok(n as u64)
        }
        _ => Err(format!(
            "self_training.{key} must be a whole number from {lo} to {hi}"
        )),
    }
}

/// A JSON number in `0..=hi`.
fn number(v: &Value, key: &str, hi: f64) -> Result<f64, String> {
    match v.as_f64() {
        Some(n) if n.is_finite() && (0.0..=hi).contains(&n) => Ok(n),
        _ => Err(format!(
            "self_training.{key} must be a number from 0 to {hi}"
        )),
    }
}

/// A strict JSON boolean.
fn boolean(v: &Value, key: &str) -> Result<bool, String> {
    // SECURITY: strict type, so the string "false" or the number 0 cannot switch a rule on or off (CWE-20).
    v.as_bool()
        .ok_or_else(|| format!("self_training.{key} must be true or false"))
}

/// A JSON list of strings (`null` = empty list, as the Go decoder does).
fn strings(v: &Value, key: &str) -> Result<Vec<String>, String> {
    match v {
        Value::Null => Ok(vec![]),
        Value::Array(a) => a
            .iter()
            .map(|x| {
                x.as_str()
                    .map(String::from)
                    .ok_or_else(|| format!("self_training.{key} must list strings"))
            })
            .collect(),
        _ => Err(format!("self_training.{key} must be a list")),
    }
}

/// Reads and checks the `self_training` block of node.json.
///
/// `raw` is the block's value, or `None` when the key is absent or `null` (every default applies). Unknown keys are
/// ignored (as everywhere in node.json). A key set to `null` keeps its default, except that a `null` list is an empty
/// list; this matches what the Go node's decoder does with the same file. The block is checked whether or not it is
/// enabled, so turning it on later never meets a surprise.
///
/// Errors (a config error that stops the node at start-up) name the key and never echo a value.
/// SECURITY: every range is closed at both ends and a value outside it is refused, never clamped (CWE-1287,
/// CWE-770); enabled with no kind is refused (an opt-in that allows nothing is a mistake, not a setting).
pub fn parse_block(raw: Option<&Value>) -> Result<SelfTraining, String> {
    let mut s = SelfTraining::default();
    let Some(raw) = raw else { return Ok(s) };
    let Some(m) = raw.as_object() else {
        return Err("self_training must be an object".into());
    };
    // A present but null key keeps its default (lists become empty, see `strings`).
    let get = |k: &str| m.get(k);
    let set = |k: &str| get(k).filter(|v| !v.is_null());
    if let Some(v) = set("enabled") {
        s.enabled = boolean(v, "enabled")?;
    }
    for (k, slot) in [
        (
            "allow_gpu_with_loaded_models",
            &mut s.allow_gpu_with_loaded_models,
        ),
        ("require_no_user_input", &mut s.require_no_user_input),
        ("never_on_battery", &mut s.never_on_battery),
    ] {
        if let Some(v) = set(k) {
            *slot = boolean(v, k)?;
        }
    }
    if let Some(v) = get("kinds") {
        s.kinds = strings(v, "kinds")
            .map_err(|_| "self_training.kinds must be a list of eval or train".to_string())?;
    }
    let mut seen: Vec<&str> = vec![];
    for k in &s.kinds {
        if !KINDS.contains(&k.as_str()) || seen.contains(&k.as_str()) {
            return Err("self_training.kinds: unknown or repeated kind (eval, train)".into());
        }
        seen.push(k);
    }
    if s.enabled && s.kinds.is_empty() {
        return Err("self_training.kinds must list eval or train when enabled".into());
    }
    if let Some(v) = set("idle_after_s") {
        s.idle_after_s = whole(v, "idle_after_s", 60, 86400)?;
    }
    if let Some(v) = set("max_minutes_per_day") {
        s.max_minutes_per_day = whole(v, "max_minutes_per_day", 1, 1440)?;
    }
    if let Some(v) = set("preempt_s") {
        s.preempt_s = whole(v, "preempt_s", 1, 120)?;
    }
    if let Some(v) = get("windows") {
        s.windows = strings(v, "windows")
            .map_err(|_| "self_training.windows must be a list of HH:MM-HH:MM".to_string())?;
    }
    if s.windows.len() > MAX_WINDOWS {
        return Err(format!(
            "self_training.windows: at most {MAX_WINDOWS} ranges"
        ));
    }
    for w in &s.windows {
        parse_window(w).map_err(|e| format!("self_training.windows: {e}"))?;
    }
    if let Some(v) = set("max_disk_gb") {
        s.max_disk_gb = number(v, "max_disk_gb", crate::pull_quota::MAX_MODEL_DISK_GB)?;
    }
    if let Some(v) = set("max_gpu_util_pct") {
        s.max_gpu_util_pct = number(v, "max_gpu_util_pct", 100.0)?;
    }
    Ok(s)
}

/// Whether the machine runs on battery: one of `"yes"`, `"no"`, `"unknown"`.
pub const BATTERY_YES: &str = "yes";
pub const BATTERY_NO: &str = "no";
pub const BATTERY_UNKNOWN: &str = "unknown";

/// One set of readings the idle detector judges. Every value is the node's own measurement.
#[derive(Clone, Debug)]
pub struct IdleProbe {
    pub active_jobs: usize,
    pub sandbox_busy: bool,
    pub auto_load_busy: bool,
    /// An idle job runs right now: its own load must not look like idleness.
    pub idle_work_busy: bool,
    pub cpu_util_pct: f64,
    /// 0 when unknown.
    pub ram_util_pct: f64,
    pub gpu_util_pct: f64,
    /// False when no GPU figure is available (CPU node, or the vendor tool is missing).
    pub gpu_known: bool,
    pub loaded_models: usize,
    /// 0 when unknown.
    pub temp_c: f64,
    /// [`BATTERY_YES`], [`BATTERY_NO`] or [`BATTERY_UNKNOWN`].
    pub on_battery: &'static str,
    /// Seconds since the last keyboard or mouse input.
    pub user_input_age_s: f64,
    /// False when the host cannot report user input.
    pub user_input_known: bool,
    /// Idle work already spent today, in minutes.
    pub minutes_used: f64,
    /// Idle-work files on disk.
    pub disk_used_gb: f64,
    /// Local minutes after midnight (time windows).
    pub minute: u32,
    /// Local date YYYY-MM-DD (daily budget).
    pub day: String,
    /// Monotonic seconds (settling period; immune to clock changes and daylight saving).
    pub mono: f64,
}

impl Default for IdleProbe {
    /// Nothing running and every reading unknown; callers overwrite what they measured.
    fn default() -> Self {
        IdleProbe {
            active_jobs: 0,
            sandbox_busy: false,
            auto_load_busy: false,
            idle_work_busy: false,
            cpu_util_pct: 0.0,
            ram_util_pct: 0.0,
            gpu_util_pct: 0.0,
            gpu_known: false,
            loaded_models: 0,
            temp_c: 0.0,
            on_battery: BATTERY_UNKNOWN,
            user_input_age_s: 0.0,
            user_input_known: false,
            minutes_used: 0.0,
            disk_used_gb: 0.0,
            minute: 0,
            day: String::new(),
            mono: 0.0,
        }
    }
}

/// The part of the node config the idle detector reads.
#[derive(Clone, Copy, Debug)]
pub struct IdleConfig<'a> {
    pub st: &'a SelfTraining,
    pub max_cpu_util_pct: f64,
    pub max_ram_util_pct: f64,
    pub max_temp_c: f64,
}

impl<'a> IdleConfig<'a> {
    /// The idle detector's view of a node config.
    pub fn of(c: &'a crate::config::Config) -> Self {
        IdleConfig {
            st: &c.self_training,
            max_cpu_util_pct: c.max_cpu_util_pct,
            max_ram_util_pct: c.max_ram_util_pct,
            max_temp_c: c.max_temp_c,
        }
    }
}

/// Why the node is not idle under `cfg` given probe `p`; an empty list means every idle condition holds now.
///
/// Returns fixed tokens in a fixed order (shown to the operator and sent in the heartbeat).
/// SECURITY: fails closed on an unknown power state; the tokens are constants, never text from outside (CWE-117).
pub fn idle_blockers(cfg: &IdleConfig, p: &IdleProbe) -> Vec<&'static str> {
    let s = cfg.st;
    let mut out = vec![];
    if !s.enabled {
        out.push("disabled");
    }
    if p.active_jobs > 0 {
        out.push("active_jobs");
    }
    if p.sandbox_busy {
        out.push("sandbox_busy");
    }
    if p.auto_load_busy {
        out.push("auto_load");
    }
    // One idle job at a time; it also restarts the settling period, which spaces idle jobs by idle_after_s.
    if p.idle_work_busy {
        out.push("idle_work");
    }
    if p.cpu_util_pct >= cfg.max_cpu_util_pct {
        out.push("cpu_util");
    }
    // 100 turns the RAM check off, as for the admission policy (NODE-SPEC section 4).
    if cfg.max_ram_util_pct < 100.0 && p.ram_util_pct >= cfg.max_ram_util_pct {
        out.push("ram_util");
    }
    if p.gpu_known {
        if p.gpu_util_pct > s.max_gpu_util_pct {
            out.push("gpu_util");
        }
    } else if p.loaded_models > 0 && !s.allow_gpu_with_loaded_models {
        out.push("gpu_unknown_model_loaded");
    }
    if p.temp_c > 0.0 && cfg.max_temp_c > 0.0 && p.temp_c >= cfg.max_temp_c {
        out.push("temperature");
    }
    if !in_windows(&s.windows, p.minute) {
        out.push("outside_windows");
    }
    if s.never_on_battery {
        if p.on_battery == BATTERY_YES {
            out.push("on_battery");
        } else if p.on_battery != BATTERY_NO {
            // SECURITY: fail closed; a machine whose power source cannot be read is treated as unplugged.
            out.push("battery_unknown");
        }
    }
    if s.require_no_user_input && p.user_input_known && p.user_input_age_s < s.idle_after_s as f64 {
        out.push("user_input");
    }
    if p.minutes_used >= s.max_minutes_per_day as f64 {
        out.push("minutes_budget");
    }
    if (s.max_disk_gb > 0.0 && p.disk_used_gb >= s.max_disk_gb)
        || (s.max_disk_gb == 0.0 && p.disk_used_gb > 0.0)
    {
        out.push("disk_budget");
    }
    out
}

#[derive(Default)]
struct TrackerState {
    quiet_since: Option<f64>, // monotonic seconds; None while some condition blocks
    day: String,              // local date of `minutes`
    minutes: f64,
    ready: bool,
    blockers: Vec<&'static str>,
}

impl TrackerState {
    fn roll_day(&mut self, day: &str) {
        if day != self.day {
            self.day = day.to_string();
            self.minutes = 0.0;
        }
    }
}

/// Remembers since when every condition has held, and the minutes of idle work spent today. Shared by the
/// heartbeat loop and the eval worker thread, so the state sits behind a mutex.
#[derive(Default)]
pub struct IdleTracker {
    st: Mutex<TrackerState>,
}

impl IdleTracker {
    pub fn new() -> Self {
        Self::default()
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, TrackerState> {
        // A panic elsewhere while the lock was held leaves plain numbers behind; keep using them.
        self.st.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// Judges one probe. Returns `(ready, blockers)`; ready is true when no condition blocks and that has been so for
    /// `idle_after_s`. While the conditions hold but not long enough, blockers is `["settling"]`. Sets
    /// `p.minutes_used` from the tracker before judging.
    pub fn observe(&self, cfg: &IdleConfig, p: &mut IdleProbe) -> (bool, Vec<&'static str>) {
        let mut t = self.lock();
        t.roll_day(&p.day);
        p.minutes_used = t.minutes;
        let mut blockers = idle_blockers(cfg, p);
        let mut ready = false;
        if !blockers.is_empty() {
            t.quiet_since = None;
        } else {
            let since = *t.quiet_since.get_or_insert(p.mono);
            ready = p.mono - since >= cfg.st.idle_after_s as f64;
            if !ready {
                blockers = vec!["settling"];
            }
        }
        t.ready = ready;
        t.blockers = blockers.clone();
        (ready, blockers)
    }

    /// Books idle work done on local date `day` against the daily budget.
    pub fn spend(&self, day: &str, minutes: f64) {
        let mut t = self.lock();
        t.roll_day(day);
        t.minutes += minutes;
    }

    /// Minutes of idle work booked for the tracker's current day.
    pub fn minutes(&self) -> f64 {
        self.lock().minutes
    }

    /// The operator-facing state of the last observation: `(ready, blockers, minutes used today)`.
    pub fn snapshot(&self) -> (bool, Vec<&'static str>, f64) {
        let t = self.lock();
        (t.ready, t.blockers.clone(), t.minutes)
    }
}

/// Monotonic seconds since the first call in this process: unaffected by a wall clock that is set or shifts for
/// daylight saving.
pub fn mono_seconds() -> f64 {
    static START: OnceLock<Instant> = OnceLock::new();
    START.get_or_init(Instant::now).elapsed().as_secs_f64()
}

/// `(year, month, day, hour, minute)` of the Unix time `secs` in UTC (proleptic Gregorian calendar).
pub fn utc_parts(secs: i64) -> (i64, u32, u32, u32, u32) {
    let days = secs.div_euclid(86400);
    let rem = secs.rem_euclid(86400);
    // Howard Hinnant's days-to-civil algorithm.
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = z.rem_euclid(146_097);
    let yoe = (doe - doe / 1460 + doe / 36524 - doe / 146_096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let m = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    let y = yoe + era * 400 + if m <= 2 { 1 } else { 0 };
    (y, m, d, (rem / 3600) as u32, ((rem % 3600) / 60) as u32)
}

/// Local `(year, month, day, hour, minute)` from the operating system, or None when it cannot say.
#[cfg(unix)]
fn local_parts() -> Option<(i64, u32, u32, u32, u32)> {
    let now = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .ok()?
        .as_secs() as libc::time_t;
    // SAFETY: an all-zero `tm` is a valid value (integers and a null zone pointer); localtime_r is the thread-safe
    // variant and writes only into `tm`.
    let mut tm: libc::tm = unsafe { std::mem::zeroed() };
    if unsafe { libc::localtime_r(&now, &mut tm) }.is_null() {
        return None;
    }
    Some((
        tm.tm_year as i64 + 1900,
        u32::try_from(tm.tm_mon + 1).ok()?,
        u32::try_from(tm.tm_mday).ok()?,
        u32::try_from(tm.tm_hour).ok()?,
        u32::try_from(tm.tm_min).ok()?,
    ))
}

/// Local `(year, month, day, hour, minute)` from `GetLocalTime`.
#[cfg(windows)]
fn local_parts() -> Option<(i64, u32, u32, u32, u32)> {
    #[repr(C)]
    #[derive(Default)]
    struct SystemTime16 {
        year: u16,
        month: u16,
        day_of_week: u16,
        day: u16,
        hour: u16,
        minute: u16,
        second: u16,
        millis: u16,
    }
    #[link(name = "kernel32")]
    extern "system" {
        fn GetLocalTime(t: *mut SystemTime16);
    }
    let mut t = SystemTime16::default();
    // SAFETY: `t` is a correctly sized, initialised SYSTEMTIME; the call only writes into it.
    unsafe { GetLocalTime(&mut t) };
    Some((
        t.year as i64,
        t.month as u32,
        t.day as u32,
        t.hour as u32,
        t.minute as u32,
    ))
}

#[cfg(not(any(unix, windows)))]
fn local_parts() -> Option<(i64, u32, u32, u32, u32)> {
    None
}

/// `(minute of the local day, local date "YYYY-MM-DD")` for the time windows and the daily budget. Falls back to UTC
/// when the operating system gives no plausible local time.
pub fn local_clock() -> (u32, String) {
    let parts = local_parts()
        .filter(|&(_, mo, d, h, mi)| {
            (1..=12).contains(&mo) && (1..=31).contains(&d) && h < 24 && mi < 60
        })
        .unwrap_or_else(|| {
            let now = std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map(|d| d.as_secs() as i64)
                .unwrap_or(0);
            utc_parts(now)
        });
    clock_of(parts)
}

/// `(minute of day, "YYYY-MM-DD")` of calendar parts (tests build them from the shared cases).
pub fn clock_of((y, mo, d, h, mi): (i64, u32, u32, u32, u32)) -> (u32, String) {
    (h * 60 + mi, format!("{y:04}-{mo:02}-{d:02}"))
}

/// The local date "YYYY-MM-DD" of now (the day idle minutes are booked on).
pub fn local_day() -> String {
    local_clock().1
}

/// A JSON number that prints as an integer when it is whole (10 rather than 10.0, as the other nodes send it).
fn num(x: f64) -> Value {
    if x.fract() == 0.0 && x.abs() < (1u64 << 53) as f64 {
        json!(x as i64)
    } else {
        json!(x)
    }
}

/// The `self_training` summary of the capabilities message. The gateway sends idle work only to a node that reports
/// `enabled: true` and lists the kind (the same shape of promise as `serve_public_network`). A node that did not opt
/// in reveals nothing but `enabled: false`.
pub fn caps(s: &SelfTraining) -> Value {
    if !s.enabled {
        return json!({"enabled": false});
    }
    json!({"enabled": true, "kinds": s.kinds, "windows": s.windows, "max_minutes_per_day": s.max_minutes_per_day,
        "max_gpu_util_pct": num(s.max_gpu_util_pct), "preempt_s": s.preempt_s})
}

/// The kind the operator must have listed for an idle-work command type, or None for any other type.
pub fn idle_work_kind(typ: &str) -> Option<&'static str> {
    match typ {
        "eval_job" => Some("eval"),
        "train_job" => Some("train"),
        _ => None,
    }
}

/// The refusal gate for idle-work commands. Returns `(is_idle_work, allowed)`.
///
/// `typ` must be the same command type string the node dispatches on.
/// SECURITY: `allowed` is false unless the operator enabled `self_training` and listed the command's kind. The node
/// calls this before any handler, so the opt-in cannot be bypassed by a gateway that ignores the capabilities report
/// (CWE-636, NIST AC-6).
pub fn idle_work_allowed(s: &SelfTraining, typ: &str) -> (bool, bool) {
    match idle_work_kind(typ) {
        None => (false, true),
        Some(kind) => (true, s.enabled && s.kinds.iter().any(|k| k == kind)),
    }
}

// ---- host readings ----

/// The sysfs power directory; tests point [`linux_on_battery`] at a fixture instead.
pub const POWER_SUPPLY_ROOT: &str = "/sys/class/power_supply";
const SMALL: u64 = 64; // bytes read from one sysfs attribute

/// The first 64 bytes of a small text file, trimmed; "" when it cannot be read (CWE-400: bounded read).
fn read_small(p: &Path) -> String {
    use std::io::Read;
    let mut buf = Vec::new();
    match std::fs::File::open(p).and_then(|f| f.take(SMALL).read_to_end(&mut buf)) {
        Ok(_) => String::from_utf8_lossy(&buf).trim().to_string(),
        Err(_) => String::new(),
    }
}

/// Whether a Linux machine runs on battery: [`BATTERY_YES`], [`BATTERY_NO`] or [`BATTERY_UNKNOWN`].
///
/// A supply of type `Battery` that is `Discharging` means on battery. A `Mains` or `USB` supply that is online, or no
/// battery at all (desktop, server, container), means not on battery. A battery that powers a peripheral (`scope` =
/// `Device`: a wireless mouse or keyboard) is not the machine's battery and is ignored. A directory that cannot be
/// read is unknown, which the detector treats as on battery (fail closed, CWE-636).
pub fn linux_on_battery(root: &Path) -> &'static str {
    let Ok(entries) = std::fs::read_dir(root) else {
        return BATTERY_UNKNOWN;
    };
    let (mut has_battery, mut discharging, mut mains_online) = (false, false, false);
    for e in entries.flatten() {
        let d = e.path();
        match read_small(&d.join("type")).as_str() {
            "Battery" => {
                if read_small(&d.join("scope")) == "Device" {
                    continue;
                }
                has_battery = true;
                if read_small(&d.join("status")) == "Discharging" {
                    discharging = true;
                }
            }
            "Mains" | "USB" if read_small(&d.join("online")) == "1" => mains_online = true,
            _ => {}
        }
    }
    if !has_battery || (mains_online && !discharging) {
        return BATTERY_NO;
    }
    if discharging {
        return BATTERY_YES;
    }
    // A battery that is Charging, Full or Not charging while no supply reports online: treat as plugged in.
    BATTERY_NO
}

/// `(on_battery, user_input_age_s, user_input_known)` for this host.
///
/// Linux: the sysfs power supplies; user input age is not available, so the user-input rule does not apply there.
/// Windows: `GetSystemPowerStatus` and `GetLastInputInfo` (see the Windows variant). Other systems (macOS): unknown,
/// so with the default `never_on_battery: true` the node is never idle there (fail closed); no tool is run.
#[cfg(not(windows))]
pub fn host_idle_readings() -> (&'static str, f64, bool) {
    if cfg!(target_os = "linux") {
        return (linux_on_battery(Path::new(POWER_SUPPLY_ROOT)), 0.0, false);
    }
    (BATTERY_UNKNOWN, 0.0, false)
}

/// `(on_battery, user_input_age_s, user_input_known)` on Windows: `GetSystemPowerStatus` for the power source and
/// `GetLastInputInfo` for the time since the last keyboard or mouse input in this session.
/// SECURITY: fixed kernel32/user32 calls, no program is run (CWE-78); a failed call is reported as unknown and the
/// detector fails closed on it.
#[cfg(windows)]
pub fn host_idle_readings() -> (&'static str, f64, bool) {
    #[repr(C)]
    #[derive(Default)]
    struct PowerStatus {
        ac_line_status: u8,
        battery_flag: u8,
        battery_life_percent: u8,
        system_status_flag: u8,
        battery_life_time: u32,
        battery_full_life_time: u32,
    }
    #[repr(C)]
    struct LastInputInfo {
        size: u32,
        time: u32,
    }
    #[link(name = "kernel32")]
    extern "system" {
        fn GetSystemPowerStatus(s: *mut PowerStatus) -> i32;
        fn GetTickCount64() -> u64;
    }
    #[link(name = "user32")]
    extern "system" {
        fn GetLastInputInfo(i: *mut LastInputInfo) -> i32;
    }
    let mut ps = PowerStatus::default();
    // SAFETY: `ps` is a correctly sized, initialised SYSTEM_POWER_STATUS; the call only writes into it.
    let on_battery = if unsafe { GetSystemPowerStatus(&mut ps) } != 0 {
        match ps.ac_line_status {
            0 => BATTERY_YES,
            1 => BATTERY_NO,
            _ => BATTERY_UNKNOWN,
        }
    } else {
        BATTERY_UNKNOWN
    };
    let mut li = LastInputInfo {
        size: std::mem::size_of::<LastInputInfo>() as u32,
        time: 0,
    };
    // SAFETY: `li` is a LASTINPUTINFO whose size field is set as the API requires; the call only writes into it.
    if unsafe { GetLastInputInfo(&mut li) } != 0 {
        // GetLastInputInfo is a 32-bit tick; compare against the low 32 bits of GetTickCount64 so the difference
        // survives the 49-day wrap (wrapping subtraction).
        // SAFETY: GetTickCount64 takes no arguments and cannot fail.
        let ticks = unsafe { GetTickCount64() } as u32;
        let age = ticks.wrapping_sub(li.time);
        return (on_battery, age as f64 / 1000.0, true);
    }
    (on_battery, 0.0, false)
}
