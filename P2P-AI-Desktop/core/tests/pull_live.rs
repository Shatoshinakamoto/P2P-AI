//! Live test of the "Load a model" call (src/control.rs `pull_model`) against a real gateway, ignored by default.
//!
//! Purpose: proves the parts unit tests cannot: the per-request long timeout of `Admin::post_long` (a pull that
//! takes longer than the usual 10 s still returns), the 502 answer with per-target results, and the 409 message
//! while another pull runs. Run it only against a throwaway gateway:
//!
//! ```text
//! P2P_LIVE_GATEWAY_DIR=/path/to/setup P2P_LIVE_MODEL=m:1b P2P_LIVE_DIGEST=<64 hex> \
//!   cargo test --test pull_live -- --ignored --nocapture --test-threads=1
//! ```
//!
//! The setup folder holds `.env` (GATEWAY_API_PORT), `secrets/admin_key` and `tls/ca/ca.pem`, as a real setup does.
//! The gateway's GATEWAY_OLLAMA_URL should point at a fake Ollama whose /api/pull answers after more than 10 s
//! (scripts in the HistoryTest run that used this file).
//! Security: nothing here prints the admin key (CWE-532); only the test's own throwaway values are used.

use p2p_desktop_core::admin::{Admin, AdminError};
use p2p_desktop_core::control::pull_model;
use std::path::PathBuf;
use std::time::Instant;

fn setup() -> Option<(Admin, String, String)> {
    let dir = PathBuf::from(std::env::var("P2P_LIVE_GATEWAY_DIR").ok()?);
    let model = std::env::var("P2P_LIVE_MODEL").unwrap_or_else(|_| "live-test:1b".into());
    let digest = std::env::var("P2P_LIVE_DIGEST").unwrap_or_default();
    Some((
        Admin::from_setup(&dir).expect("setup folder"),
        model,
        digest,
    ))
}

#[test]
#[ignore = "needs a live gateway (P2P_LIVE_GATEWAY_DIR)"]
fn slow_local_pull_outlasts_the_short_timeout() {
    let Some((a, model, digest)) = setup() else {
        return;
    };
    let t = Instant::now();
    let p = pull_model(&a, &model, &digest, &[], true).expect("pull answer");
    let secs = t.elapsed().as_secs_f64();
    println!(
        "status={} results={:?} after {secs:.1} s",
        p.status, p.results
    );
    assert_eq!(p.status, "success");
    assert!(secs > 10.0, "the fake Ollama answers after more than 10 s");
}

#[test]
#[ignore = "needs a live gateway (P2P_LIVE_GATEWAY_DIR)"]
fn failed_pull_returns_each_target() {
    let Some((a, _, digest)) = setup() else {
        return;
    };
    // The fake Ollama refuses this name, so every target fails and the gateway answers 502 with the results.
    let p = pull_model(&a, "refuse-me:1b", &digest, &[], true).expect("502 still carries results");
    println!("status={} results={:?}", p.status, p.results);
    assert_eq!(p.status, "failed");
    assert_eq!(p.results.len(), 1);
    assert!(!p.results[0].ok && p.results[0].target == "local" && !p.results[0].error.is_empty());
}

#[test]
#[ignore = "needs a live gateway (P2P_LIVE_GATEWAY_DIR)"]
fn second_pull_while_one_runs_gets_a_plain_message() {
    let Some((a, model, digest)) = setup() else {
        return;
    };
    let dir = PathBuf::from(std::env::var("P2P_LIVE_GATEWAY_DIR").unwrap());
    let (m2, d2) = (model.clone(), digest.clone());
    let first = std::thread::spawn(move || {
        let a2 = Admin::from_setup(&dir).unwrap();
        pull_model(&a2, &m2, &d2, &[], true)
    });
    std::thread::sleep(std::time::Duration::from_secs(2));
    let e = pull_model(&a, &model, &digest, &[], true).unwrap_err();
    println!("second pull: {e}");
    assert!(matches!(e, AdminError::Invalid(m) if m.contains("another pull")));
    assert_eq!(first.join().unwrap().expect("first pull").status, "success");
}
