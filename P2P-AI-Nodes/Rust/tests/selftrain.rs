//! Idle-time self-training in the Rust node (ADR-023 slice S2b): the pure parts of src/selftrain.rs and
//! src/selftrain_eval.rs, and the stoppable HTTP client of src/abortable.rs.
//!
//! What is covered:
//! - the shared cross-language cases in spec/vectors.json `self_training` (the Go, Python and TypeScript nodes run
//!   the same ones): the config block, time windows, every blocking condition of the idle detector and their order,
//!   the settling period and the daily budget, eval_job body validation, the answer cap, why a running eval stops, the
//!   probe interval and the Linux power-supply reading;
//! - details the vectors leave open (null keys, integral floats, the monotonic clock, the calendar fallback);
//! - the abortable client against canned raw HTTP answers: chunked and length framing, bounds, status errors, the
//!   address policy, and abort before, during and after a request.
//!
//! The node itself (gate, heartbeat, eval_job end to end against the mock gateway and mock Ollama) is tested in
//! tests/integration.rs, which holds those mocks.
//! Inputs: loopback sockets and temporary directories only; nothing leaves the machine.
//! SECURITY: these tests pin the fail-closed behaviour: unknown power is not idle, a disabled block allows nothing,
//! malformed config and job bodies are refused, and a malformed or oversized answer is an error (CWE-20, CWE-400,
//! CWE-636).
use p2pnode::abortable::{post_ndjson, AbortHandle};
use p2pnode::config;
use p2pnode::http::HttpErr;
use p2pnode::selftrain::{self, IdleConfig, IdleProbe, IdleTracker, SelfTraining};
use p2pnode::selftrain_eval::{self as ev};
use serde_json::{json, Value};
use std::io::{Read, Write};
use std::net::TcpListener;
use std::time::{Duration, Instant};

fn vectors() -> Value {
    let p = format!("{}/../spec/vectors.json", env!("CARGO_MANIFEST_DIR"));
    serde_json::from_str::<Value>(&std::fs::read_to_string(p).unwrap()).unwrap()["self_training"]
        .clone()
}

const BASE: &str = r#"{"node_name":"n","gateway_url":"http://x","gateway_id":"g","gateway_public_key_hex":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa""#;

fn parse_with(block: &str) -> Result<config::Config, String> {
    config::parse(&format!("{BASE},\"self_training\":{block}}}"))
}

/// The block as the shared cases write it.
fn block_json(s: &SelfTraining) -> Value {
    json!({"enabled": s.enabled, "kinds": s.kinds, "idle_after_s": s.idle_after_s, "windows": s.windows,
        "max_minutes_per_day": s.max_minutes_per_day, "max_disk_gb": s.max_disk_gb, "max_gpu_util_pct": s.max_gpu_util_pct,
        "allow_gpu_with_loaded_models": s.allow_gpu_with_loaded_models, "require_no_user_input": s.require_no_user_input,
        "never_on_battery": s.never_on_battery, "preempt_s": s.preempt_s})
}

/// Compares two blocks as JSON numbers (20 and 20.0 are the same number).
fn same(a: &Value, b: &Value) -> bool {
    match (a, b) {
        (Value::Number(x), Value::Number(y)) => x.as_f64() == y.as_f64(),
        (Value::Object(x), Value::Object(y)) => {
            x.len() == y.len() && x.iter().all(|(k, v)| y.get(k).is_some_and(|w| same(v, w)))
        }
        (Value::Array(x), Value::Array(y)) => {
            x.len() == y.len() && x.iter().zip(y).all(|(v, w)| same(v, w))
        }
        _ => a == b,
    }
}

/// A block from the shared cases (every key present, already valid).
fn block(v: &Value) -> SelfTraining {
    selftrain::parse_block(Some(v)).unwrap()
}

#[test]
fn defaults_match_vectors() {
    let v = vectors();
    assert!(same(&block_json(&SelfTraining::default()), &v["defaults"]));
    let c = config::parse(&format!("{BASE}}}")).unwrap();
    assert_eq!(c.self_training, SelfTraining::default());
    assert!(!c.self_training.enabled);
    // Enabling with only the switch keeps every default cap.
    let c = parse_with(r#"{"enabled":true}"#).unwrap();
    assert_eq!(
        c.self_training,
        SelfTraining {
            enabled: true,
            ..SelfTraining::default()
        }
    );
}

/// spec/node.example.json documents the block; it must show exactly the defaults and stay opted out.
#[test]
fn example_config_shows_the_defaults() {
    let p = format!("{}/../spec/node.example.json", env!("CARGO_MANIFEST_DIR"));
    let ex: Value = serde_json::from_str(&std::fs::read_to_string(p).unwrap()).unwrap();
    assert_eq!(block(&ex["self_training"]), SelfTraining::default());
}

#[test]
fn config_vectors() {
    let v = vectors();
    let cases = v["config"].as_array().unwrap();
    assert!(cases.len() >= 50);
    for c in cases {
        let r = parse_with(c["json"].as_str().unwrap());
        assert_eq!(
            r.is_ok(),
            c["ok"].as_bool().unwrap(),
            "{}: {:?}",
            c["name"],
            r.err()
        );
    }
}

/// Behaviour the shared vectors leave open, pinned for the Rust node.
#[test]
fn config_details_of_this_node() {
    let d = SelfTraining::default();
    assert_eq!(parse_with("null").unwrap().self_training, d); // null block = absent
    let s = parse_with(r#"{"idle_after_s":null,"kinds":null,"windows":null}"#)
        .unwrap()
        .self_training;
    assert_eq!(
        (s.idle_after_s, s.kinds.len(), s.windows.len()),
        (600, 0, 0)
    ); // as the Go decoder does
    assert!(parse_with(r#"{"enabled":true,"kinds":null}"#).is_err());
    // 600.0 is the same JSON number as 600.
    let s = parse_with(r#"{"idle_after_s":600.0,"preempt_s":5.0}"#)
        .unwrap()
        .self_training;
    assert_eq!((s.idle_after_s, s.preempt_s), (600, 5));
    // A number too large for any float is not JSON this node reads at all.
    assert!(parse_with(r#"{"max_disk_gb":1e400}"#).is_err());
    // The error names the key and never echoes the value.
    let e = parse_with(r#"{"preempt_s":0}"#).unwrap_err();
    assert!(e.contains("self_training.preempt_s"), "{e}");
    let e = parse_with(r#"{"windows":["SECRET-ish"]}"#).unwrap_err();
    assert!(
        e.starts_with("self_training.windows") && !e.contains("SECRET"),
        "{e}"
    );
}

#[test]
fn window_vectors() {
    for c in vectors()["windows"].as_array().unwrap() {
        let w: Vec<String> = serde_json::from_value(c["windows"].clone()).unwrap();
        let got = selftrain::in_windows(&w, c["minute"].as_u64().unwrap() as u32);
        assert_eq!(got, c["expect"].as_bool().unwrap(), "{}", c["name"]);
    }
}

fn probe_of(p: &Value) -> IdleProbe {
    let f = |k: &str| p[k].as_f64().unwrap_or(0.0);
    let b = |k: &str| p[k].as_bool().unwrap_or(false);
    IdleProbe {
        active_jobs: f("active_jobs") as usize,
        sandbox_busy: b("sandbox_busy"),
        auto_load_busy: b("auto_load_busy"),
        idle_work_busy: b("idle_work_busy"),
        cpu_util_pct: f("cpu_util_pct"),
        ram_util_pct: f("ram_util_pct"),
        gpu_util_pct: f("gpu_util_pct"),
        gpu_known: b("gpu_known"),
        loaded_models: f("loaded_models") as usize,
        temp_c: f("temp_c"),
        on_battery: match p["on_battery"].as_str() {
            Some("yes") => selftrain::BATTERY_YES,
            Some("no") => selftrain::BATTERY_NO,
            _ => selftrain::BATTERY_UNKNOWN,
        },
        user_input_age_s: f("user_input_age_s"),
        user_input_known: b("user_input_known"),
        minutes_used: f("minutes_used"),
        disk_used_gb: f("disk_used_gb"),
        minute: f("minute") as u32,
        ..IdleProbe::default()
    }
}

#[test]
fn blocker_vectors() {
    let v = vectors();
    let cases = v["blockers"].as_array().unwrap();
    assert!(cases.len() >= 30);
    for c in cases {
        let st = block(&c["self_training"]);
        let n = &c["node"];
        let cfg = IdleConfig {
            st: &st,
            max_cpu_util_pct: n["max_cpu_util_pct"].as_f64().unwrap(),
            max_ram_util_pct: n["max_ram_util_pct"].as_f64().unwrap(),
            max_temp_c: n["max_temp_c"].as_f64().unwrap(),
        };
        let want: Vec<String> = serde_json::from_value(c["expect"].clone()).unwrap();
        assert_eq!(
            selftrain::idle_blockers(&cfg, &probe_of(&c["probe"])),
            want,
            "{}",
            c["name"]
        );
    }
}

/// Days since 1970-01-01 of a proleptic Gregorian date (the inverse of `utc_parts`).
fn days_from_civil(y: i64, m: i64, d: i64) -> i64 {
    let y = if m <= 2 { y - 1 } else { y };
    let era = y.div_euclid(400);
    let yoe = y - era * 400;
    let mp = (m + 9) % 12;
    let doy = (153 * mp + 2) / 5 + d - 1;
    let doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
    era * 146_097 + doe - 719_468
}

/// "YYYY-MM-DDTHH:MM:SS" as seconds on a calendar without time zones.
fn naive_secs(s: &str) -> i64 {
    let n = |a: usize, b: usize| s[a..b].parse::<i64>().unwrap();
    days_from_civil(n(0, 4), n(5, 7), n(8, 10)) * 86400
        + n(11, 13) * 3600
        + n(14, 16) * 60
        + n(17, 19)
}

const QUIET: (f64, f64, f64) = (95.0, 95.0, 85.0);

fn cfg_of(st: &SelfTraining) -> IdleConfig<'_> {
    IdleConfig {
        st,
        max_cpu_util_pct: QUIET.0,
        max_ram_util_pct: QUIET.1,
        max_temp_c: QUIET.2,
    }
}

#[test]
fn tracker_vectors() {
    for c in vectors()["tracker"].as_array().unwrap() {
        let st = block(&c["self_training"]);
        let start = naive_secs(c["start"].as_str().unwrap());
        let tr = IdleTracker::new();
        for (i, step) in c["steps"].as_array().unwrap().iter().enumerate() {
            let at = step["at_s"].as_f64().unwrap();
            let (minute, day) = selftrain::clock_of(selftrain::utc_parts(start + at as i64));
            if let Some(m) = step["spend_min"].as_f64() {
                tr.spend(&day, m);
            }
            let mut p = IdleProbe {
                active_jobs: step["active_jobs"].as_u64().unwrap() as usize,
                gpu_known: true,
                on_battery: selftrain::BATTERY_NO,
                user_input_age_s: 10000.0,
                user_input_known: true,
                minute,
                day,
                mono: at,
                ..IdleProbe::default()
            };
            let (ready, blocked) = tr.observe(&cfg_of(&st), &mut p);
            let want: Vec<String> = serde_json::from_value(step["blocked_by"].clone()).unwrap();
            assert_eq!(
                (ready, &blocked),
                (
                    step["ready"].as_bool().unwrap(),
                    &want.iter().map(|s| s.as_str()).collect::<Vec<_>>()
                ),
                "{} step {i}",
                c["name"]
            );
            let (r2, b2, minutes) = tr.snapshot();
            assert_eq!((r2, b2), (ready, blocked), "{} step {i}", c["name"]);
            assert!(
                (minutes - step["minutes_used"].as_f64().unwrap()).abs() < 1e-9,
                "{} step {i}",
                c["name"]
            );
        }
    }
}

/// A wall clock that jumps forward (daylight saving, a time sync) must not make the node ready early.
#[test]
fn tracker_uses_the_monotonic_clock_for_settling() {
    let st = SelfTraining {
        enabled: true,
        ..SelfTraining::default()
    };
    let tr = IdleTracker::new();
    let quiet = |minute: u32, mono: f64| IdleProbe {
        gpu_known: true,
        on_battery: selftrain::BATTERY_NO,
        minute,
        day: "2026-03-29".into(),
        mono,
        ..IdleProbe::default()
    };
    assert_eq!(
        tr.observe(&cfg_of(&st), &mut quiet(119, 100.0)),
        (false, vec!["settling"])
    );
    // The wall clock says an hour passed; one second did.
    assert_eq!(
        tr.observe(&cfg_of(&st), &mut quiet(180, 101.0)),
        (false, vec!["settling"])
    );
    assert_eq!(
        tr.observe(&cfg_of(&st), &mut quiet(180, 700.0)),
        (true, vec![])
    );
}

#[test]
fn calendar_fallback_and_local_clock() {
    assert_eq!(selftrain::utc_parts(0), (1970, 1, 1, 0, 0));
    assert_eq!(selftrain::utc_parts(951_782_400), (2000, 2, 29, 0, 0)); // a leap day
    assert_eq!(selftrain::utc_parts(1_794_366_000), (2026, 11, 11, 3, 0));
    assert_eq!(selftrain::utc_parts(-1), (1969, 12, 31, 23, 59));
    for s in [0, 951_782_400, 1_794_366_000, 4_102_444_800] {
        let (y, m, d, h, mi) = selftrain::utc_parts(s);
        assert_eq!(
            days_from_civil(y, m as i64, d as i64) * 86400 + h as i64 * 3600 + mi as i64 * 60,
            s
        );
    }
    let (minute, day) = selftrain::local_clock();
    assert!(minute < 1440);
    let b = day.as_bytes();
    assert!(b.len() == 10 && b[4] == b'-' && b[7] == b'-', "{day}");
    assert_eq!(selftrain::local_day().len(), 10);
}

#[test]
fn eval_job_vectors() {
    let v = vectors();
    let cases = v["eval_job"].as_array().unwrap();
    assert!(cases.len() >= 40);
    for c in cases {
        let got = ev::parse_eval_job(&c["body"]);
        assert_eq!(got.is_some(), c["ok"].as_bool().unwrap(), "{}", c["name"]);
        if let Some(j) = got {
            assert_eq!(j.digest, c["body"]["model_digest"].as_str().unwrap());
            assert_eq!(j.tasks.len(), c["body"]["tasks"].as_array().unwrap().len());
            assert_eq!(
                j.max_tokens as f64,
                c["body"]["max_tokens"].as_f64().unwrap()
            );
        }
    }
}

#[test]
fn eval_job_bodies_that_are_not_objects() {
    for body in [Value::Null, json!([]), json!("x"), json!(5), json!(true)] {
        assert!(ev::parse_eval_job(&body).is_none());
    }
    // A JSON text with an unpaired surrogate never becomes a command here: serde_json refuses to decode it.
    assert!(serde_json::from_str::<Value>(r#"{"prompt":"x\ud800"}"#).is_err());
}

#[test]
fn eval_limits_match_vectors() {
    let l = &vectors()["eval_limits"];
    assert_eq!(l["max_tasks"], ev::EVAL_MAX_TASKS);
    assert_eq!(l["max_prompt_bytes"], ev::EVAL_MAX_PROMPT_BYTES);
    assert_eq!(l["max_tokens"], ev::EVAL_MAX_TOKENS);
    assert_eq!(l["max_answer_bytes"], ev::EVAL_MAX_ANSWER_BYTES);
    assert_eq!(l["task_timeout_s"], ev::EVAL_TASK_TIMEOUT_S);
    assert_eq!(l["preempt_poll_ms"], ev::EVAL_PREEMPT_POLL_MS);
}

#[test]
fn eval_answer_vectors() {
    for c in vectors()["eval_answer"].as_array().unwrap() {
        assert_eq!(
            ev::cap_answer(c["text"].as_str().unwrap()),
            c["expect"].as_str().unwrap(),
            "{}",
            c["name"]
        );
    }
}

#[test]
fn eval_stop_vectors() {
    for c in vectors()["eval_stop"].as_array().unwrap() {
        let b: Vec<String> = serde_json::from_value(c["blockers"].clone()).unwrap();
        let b: Vec<&str> = b.iter().map(|s| s.as_str()).collect();
        assert_eq!(
            ev::stop_reason(&b),
            c["expect"].as_str().unwrap(),
            "{:?}",
            c["name"]
        );
    }
}

#[test]
fn eval_probe_vectors() {
    for c in vectors()["eval_probe"].as_array().unwrap() {
        let got = ev::probe_every_s(c["preempt_s"].as_f64().unwrap());
        assert_eq!(
            (got * 1000.0).round(),
            c["every_ms"].as_f64().unwrap(),
            "{c}"
        );
    }
}

#[test]
fn power_supply_vectors() {
    let v = vectors();
    for (i, c) in v["power_supply"].as_array().unwrap().iter().enumerate() {
        let dir = std::env::temp_dir().join(format!("p2pnode-rust-ps-{}-{i}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        let root = dir.join("power_supply");
        if let Some(sup) = c["supplies"].as_object() {
            std::fs::create_dir_all(&root).unwrap();
            for (name, files) in sup {
                match files.as_object() {
                    None => std::fs::write(root.join(name), "not a supply\n").unwrap(),
                    Some(files) => {
                        std::fs::create_dir(root.join(name)).unwrap();
                        for (f, content) in files {
                            std::fs::write(root.join(name).join(f), content.as_str().unwrap())
                                .unwrap();
                        }
                    }
                }
            }
        }
        assert_eq!(
            selftrain::linux_on_battery(&root),
            c["expect"].as_str().unwrap(),
            "{}",
            c["name"]
        );
        let _ = std::fs::remove_dir_all(&dir);
    }
}

/// Whatever the host, the reading is one of the three power states and a non-negative input age.
#[test]
fn host_idle_readings_shape() {
    let (on_battery, age, known) = selftrain::host_idle_readings();
    assert!([
        selftrain::BATTERY_YES,
        selftrain::BATTERY_NO,
        selftrain::BATTERY_UNKNOWN
    ]
    .contains(&on_battery));
    assert!(age >= 0.0);
    if cfg!(target_os = "linux") {
        assert!(!known); // Linux cannot report user input, so that rule does not apply there
    }
    if cfg!(windows) {
        // Checked on the PC batch: Windows reports the time since the last input.
        assert!(known && age < 60.0 * 60.0 * 24.0 * 60.0);
    }
}

#[test]
fn gate_and_caps_are_pure() {
    let off = SelfTraining::default();
    let on = SelfTraining {
        enabled: true,
        ..SelfTraining::default()
    };
    let both = SelfTraining {
        enabled: true,
        kinds: vec!["eval".into(), "train".into()],
        windows: vec!["22:00-07:00".into()],
        ..SelfTraining::default()
    };
    assert_eq!(
        selftrain::idle_work_allowed(&off, "eval_job"),
        (true, false)
    );
    assert_eq!(
        selftrain::idle_work_allowed(&off, "train_job"),
        (true, false)
    );
    assert_eq!(
        selftrain::idle_work_allowed(&off, "run_inference"),
        (false, true)
    );
    assert_eq!(selftrain::idle_work_allowed(&off, ""), (false, true));
    assert_eq!(
        selftrain::idle_work_allowed(&off, "EVAL_JOB"),
        (false, true)
    ); // types are exact
    assert_eq!(selftrain::idle_work_allowed(&on, "eval_job"), (true, true));
    assert_eq!(
        selftrain::idle_work_allowed(&on, "train_job"),
        (true, false)
    );
    assert_eq!(
        selftrain::idle_work_allowed(&both, "train_job"),
        (true, true)
    );
    // A node that did not opt in reveals nothing but the switch.
    assert_eq!(selftrain::caps(&off), json!({"enabled": false}));
    assert_eq!(
        selftrain::caps(&both),
        json!({"enabled": true, "kinds": ["eval", "train"], "windows": ["22:00-07:00"], "max_minutes_per_day": 180,
            "max_gpu_util_pct": 10, "preempt_s": 10})
    );
    let frac = SelfTraining {
        enabled: true,
        max_gpu_util_pct: 12.5,
        ..SelfTraining::default()
    };
    assert_eq!(selftrain::caps(&frac)["max_gpu_util_pct"], json!(12.5));
}

// ---------------------------------------------------------------------------------------------------------------
// The abortable client against canned raw answers
// ---------------------------------------------------------------------------------------------------------------

/// Serves one connection: reads the request head and body, then writes `parts` with `gap` between them (and `hang`
/// before the first). Returns the URL and a handle that yields the request text.
fn raw_server(
    parts: Vec<Vec<u8>>,
    hang: Duration,
    gap: Duration,
) -> (String, std::thread::JoinHandle<String>) {
    let ln = TcpListener::bind("127.0.0.1:0").unwrap();
    let url = format!("http://{}", ln.local_addr().unwrap());
    let h = std::thread::spawn(move || {
        let (mut s, _) = ln.accept().unwrap();
        s.set_read_timeout(Some(Duration::from_secs(5))).unwrap();
        let mut req = Vec::new();
        let mut buf = [0u8; 4096];
        // Read the head, then the Content-Length body.
        loop {
            let n = s.read(&mut buf).unwrap_or(0);
            if n == 0 {
                break;
            }
            req.extend_from_slice(&buf[..n]);
            if let Some(i) = req.windows(4).position(|w| w == b"\r\n\r\n") {
                let head = String::from_utf8_lossy(&req[..i]).to_lowercase();
                let len: usize = head
                    .lines()
                    .find_map(|l| {
                        l.strip_prefix("content-length:")
                            .map(|v| v.trim().parse().unwrap())
                    })
                    .unwrap_or(0);
                if req.len() >= i + 4 + len {
                    break;
                }
            }
        }
        std::thread::sleep(hang);
        for p in parts {
            if s.write_all(&p).and_then(|_| s.flush()).is_err() {
                break;
            }
            std::thread::sleep(gap);
        }
        String::from_utf8_lossy(&req).into_owned()
    });
    (url, h)
}

fn open(url: &str, abort: &AbortHandle) -> Result<p2pnode::abortable::NdjsonStream, HttpErr> {
    post_ndjson(
        url,
        false,
        "/api/generate",
        &json!({"model": "m", "prompt": "p"}),
        Duration::from_secs(10),
        abort,
    )
}

fn all(url: &str) -> Result<Vec<Value>, HttpErr> {
    let mut s = open(url, &AbortHandle::new())?;
    let mut out = vec![];
    while let Some(v) = s.next_value()? {
        out.push(v);
    }
    Ok(out)
}

fn b(s: &str) -> Vec<u8> {
    s.as_bytes().to_vec()
}

#[test]
fn abortable_chunked_with_extensions_and_trailers() {
    let body = "{\"response\":\"a\",\"done\":false}\n\n{\"response\":\"b\",\"done\":true}\n";
    let (first, second) = body.split_at(10);
    let (url, h) = raw_server(
        vec![
            b("HTTP/1.1 200 OK\r\nContent-Type: application/x-ndjson\r\nTransfer-Encoding: chunked\r\n\r\n"),
            b(&format!("{:x};ext=1\r\n{first}\r\n", first.len())),
            b(&format!("{:X}\r\n{second}\r\n", second.len())),
            b("0\r\nX-Trailer: 1\r\n\r\n"),
        ],
        Duration::ZERO,
        Duration::from_millis(20),
    );
    let got = all(&url).unwrap();
    assert_eq!(
        got,
        vec![
            json!({"response": "a", "done": false}),
            json!({"response": "b", "done": true})
        ]
    );
    let req = h.join().unwrap();
    // The request the backend saw: a plain POST with a JSON body and nothing from outside in the head.
    assert!(req.starts_with("POST /api/generate HTTP/1.1\r\n"), "{req}");
    assert!(
        req.contains("\r\nConnection: close\r\n")
            && req.contains("\r\nContent-Type: application/json\r\n")
    );
    assert!(req.ends_with(r#"{"model":"m","prompt":"p"}"#), "{req}");
}

#[test]
fn abortable_content_length_and_until_close() {
    let body = "{\"response\":\"x\"}\n{\"done\":true}";
    let (url, _) = raw_server(
        vec![b(&format!(
            "HTTP/1.1 200 OK\r\nContent-Length: {}\r\n\r\n{body}",
            body.len()
        ))],
        Duration::ZERO,
        Duration::ZERO,
    );
    assert_eq!(all(&url).unwrap().len(), 2); // the last line needs no newline
    let (url, _) = raw_server(
        vec![b("HTTP/1.0 200 OK\r\n\r\n{\"a\":1}\n")],
        Duration::ZERO,
        Duration::ZERO,
    );
    assert_eq!(all(&url).unwrap(), vec![json!({"a": 1})]);
}

#[test]
fn abortable_refuses_malformed_answers() {
    let bad: Vec<(&str, Vec<Vec<u8>>)> = vec![
        ("not http", vec![b("SSH-2.0-x\r\n\r\n")]),
        ("bad status code", vec![b("HTTP/1.1 2000 OK\r\n\r\n")]),
        (
            "header without colon",
            vec![b("HTTP/1.1 200 OK\r\nbroken\r\n\r\n")],
        ),
        (
            "chunk size not hex",
            vec![b(
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n",
            )],
        ),
        (
            "chunk size too long",
            vec![b(
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n00000000000000001\r\n",
            )],
        ),
        (
            "bad chunk end",
            vec![b(
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\n{}XX0\r\n\r\n",
            )],
        ),
        (
            "chunk cut off",
            vec![b(
                "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n10\r\n{}",
            )],
        ),
        (
            "unknown coding",
            vec![b("HTTP/1.1 200 OK\r\nTransfer-Encoding: gzip\r\n\r\n")],
        ),
        (
            "two lengths",
            vec![b(
                "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nContent-Length: 3\r\n\r\n{}\n",
            )],
        ),
        (
            "signed length",
            vec![b("HTTP/1.1 200 OK\r\nContent-Length: +2\r\n\r\n{}")],
        ),
        (
            "body cut off",
            vec![b(
                "HTTP/1.1 200 OK\r\nContent-Length: 50\r\n\r\n{\"a\":1}\n",
            )],
        ),
        (
            "line not json",
            vec![b("HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhello")],
        ),
        (
            "head too large",
            vec![b(&format!(
                "HTTP/1.1 200 OK\r\nX: {}\r\n\r\n",
                "a".repeat(17 * 1024)
            ))],
        ),
        (
            "line too long",
            vec![
                b("HTTP/1.1 200 OK\r\n\r\n"),
                b(&format!("\"{}\"\n", "a".repeat((1 << 20) + 8))),
            ],
        ),
    ];
    for (name, parts) in bad {
        let (url, _) = raw_server(parts, Duration::ZERO, Duration::ZERO);
        assert!(all(&url).is_err(), "{name}");
    }
    // A status other than 2xx is HttpErr::Status, and a redirect is never followed.
    for code in [301, 404, 500] {
        let (url, _) = raw_server(
            vec![b(&format!("HTTP/1.1 {code} X\r\nLocation: http://169.254.169.254/\r\nContent-Length: 0\r\n\r\n"))],
            Duration::ZERO,
            Duration::ZERO,
        );
        assert!(
            matches!(all(&url), Err(HttpErr::Status(c)) if c == code),
            "{code}"
        );
    }
}

/// SECURITY: the same NODE-SPEC 10.1 policy as every other Ollama call (CWE-918).
#[test]
fn abortable_applies_the_address_policy() {
    let a = AbortHandle::new();
    let body = json!({});
    for (url, remote) in [
        ("http://169.254.169.254", true),
        ("http://metadata.google.internal", true),
        ("http://8.8.8.8:11434", false),
        ("http://8.8.8.8:11434", true), // remote needs https
        ("http://127.1:11434", false),
        ("ftp://127.0.0.1", false),
    ] {
        assert!(
            post_ndjson(
                url,
                remote,
                "/api/generate",
                &body,
                Duration::from_secs(1),
                &a
            )
            .is_err(),
            "{url}"
        );
    }
}

#[test]
fn abortable_abort_before_start_sends_nothing() {
    let ln = TcpListener::bind("127.0.0.1:0").unwrap();
    ln.set_nonblocking(true).unwrap();
    let url = format!("http://{}", ln.local_addr().unwrap());
    let a = AbortHandle::new();
    a.abort();
    a.abort(); // more than once is harmless
    assert!(matches!(open(&url, &a), Err(HttpErr::Other(m)) if m == "aborted"));
    assert!(ln.accept().is_err(), "no connection was made");
}

#[test]
fn abortable_abort_while_the_backend_is_silent() {
    let (url, _) = raw_server(
        vec![b("HTTP/1.1 200 OK\r\n\r\n{}\n")],
        Duration::from_secs(5),
        Duration::ZERO,
    );
    let a = AbortHandle::new();
    let a2 = a.clone();
    let t0 = Instant::now();
    let h = std::thread::spawn(move || open(&url, &a2).map(|_| ()));
    std::thread::sleep(Duration::from_millis(200));
    let aborted_at = Instant::now();
    a.abort();
    let r = h.join().unwrap();
    assert!(
        matches!(r, Err(HttpErr::Other(ref m)) if m == "aborted"),
        "{r:?}"
    );
    assert!(
        aborted_at.elapsed() < Duration::from_secs(1),
        "abort must not wait for the backend"
    );
    assert!(t0.elapsed() < Duration::from_secs(2));
}

#[test]
fn abortable_abort_between_lines_and_after_the_end() {
    let lines: Vec<Vec<u8>> = (0..20).map(|i| b(&format!("{{\"n\":{i}}}\n"))).collect();
    let mut parts = vec![b("HTTP/1.1 200 OK\r\n\r\n")];
    parts.extend(lines);
    let (url, _) = raw_server(parts, Duration::ZERO, Duration::from_millis(100));
    let a = AbortHandle::new();
    let mut s = open(&url, &a).unwrap();
    assert_eq!(s.next_value().unwrap(), Some(json!({"n": 0})));
    a.abort();
    // After abort every read is an error, so an aborted request never looks like one that ended normally.
    assert!(matches!(s.next_value(), Err(HttpErr::Other(m)) if m == "aborted"));
    assert!(s.next_value().is_err());
    // Abort after a normal end changes nothing.
    let (url, _) = raw_server(
        vec![b("HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\n{}\n")],
        Duration::ZERO,
        Duration::ZERO,
    );
    let a = AbortHandle::new();
    let mut s = open(&url, &a).unwrap();
    assert_eq!(s.next_value().unwrap(), Some(json!({})));
    assert_eq!(s.next_value().unwrap(), None);
    a.abort();
}

/// A backend that sends nothing for longer than the idle limit fails instead of holding the reader.
#[test]
fn abortable_idle_limit() {
    let (url, _) = raw_server(
        vec![b("HTTP/1.1 200 OK\r\n\r\n")],
        Duration::ZERO,
        Duration::from_secs(3),
    );
    let a = AbortHandle::new();
    let mut s = post_ndjson(
        &url,
        false,
        "/x",
        &json!({}),
        Duration::from_millis(300),
        &a,
    )
    .unwrap();
    let t0 = Instant::now();
    assert!(s.next_value().is_err());
    assert!(t0.elapsed() < Duration::from_secs(2));
}
