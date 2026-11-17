//! Live test of the mission and experimental controls (src/experimental_control.rs) against a real Go gateway, ignored
//! by default.
//!
//! Purpose: proves what unit tests cannot: the routes match the Go gateway, the admin key may act on a mission another
//! key started, the gateway's refusals come back as the plain messages, and the kill switch and the idle-evaluation
//! switch change what the gateway reports. The mission is started beforehand with a user key (the admin key cannot
//! start one, by design); its id comes in `P2P_LIVE_MISSION`.
//!
//! ```text
//! P2P_LIVE_GATEWAY_DIR=/path/setup P2P_LIVE_MISSION=msn_... \
//!   cargo test --test experimental_live -- --ignored --nocapture
//! ```
//!
//! The setup folder holds `.env` (GATEWAY_API_PORT), `secrets/admin_key` and `tls/ca/ca.pem`, like a real setup. The
//! gateway must run with GATEWAY_AUTO_IMPROVE and GATEWAY_SELF_TRAINING on.
//! Security: run only against a throwaway gateway; nothing here prints the admin key (CWE-532).

use p2p_desktop_core::admin::{Admin, AdminError};
use p2p_desktop_core::experimental_control as xc;
use p2p_desktop_core::insight;
use std::path::PathBuf;

fn state(a: &Admin, id: &str) -> String {
    insight::missions(a)
        .expect("missions")
        .missions
        .into_iter()
        .find(|m| m.id == id)
        .map(|m| m.state)
        .unwrap_or_default()
}

#[test]
#[ignore = "needs a live gateway (P2P_LIVE_GATEWAY_DIR, P2P_LIVE_MISSION)"]
fn controls() {
    let dir = PathBuf::from(std::env::var("P2P_LIVE_GATEWAY_DIR").expect("P2P_LIVE_GATEWAY_DIR"));
    let id = std::env::var("P2P_LIVE_MISSION").expect("P2P_LIVE_MISSION");
    let a = Admin::from_setup(&dir).expect("setup folder");
    println!("mission {id} starts {}", state(&a, &id));

    // Refused before sending (CWE-20).
    assert!(matches!(
        xc::mission_action(&a, &id, "delete"),
        Err(AdminError::Invalid(_))
    ));
    assert!(matches!(
        xc::mission_action(&a, "msn_../x", "stop"),
        Err(AdminError::Invalid(_))
    ));
    let e = xc::mission_action(&a, "msn_ffffffffffffffff", "pause").unwrap_err();
    println!("unknown mission: {e}");
    assert!(e.to_string().contains("no such mission"));

    // Pause, a second pause (refused), resume: the admin key acts on a user's mission.
    xc::mission_action(&a, &id, "pause").expect("pause");
    assert_eq!(state(&a, &id), "paused");
    let e = xc::mission_action(&a, &id, "pause").unwrap_err();
    println!("pause twice: {e}");
    assert!(e.to_string().contains("not running"));
    xc::mission_action(&a, &id, "resume").expect("resume");
    assert_eq!(state(&a, &id), "running");
    println!("after pause and resume: {}", state(&a, &id));

    // An improve mission has no dossier.
    let e = xc::dossier(&a, &id).unwrap_err();
    println!("dossier: {e}");
    assert!(e.to_string().contains("no completion dossier"));

    // The kill switch stops it, then resuming is refused; switching on again restarts nothing.
    let s = xc::set_missions_on(&a, false).expect("switch off");
    println!("switch off: {s:?}");
    assert!(s.disabled && s.stopped >= 1.0);
    assert_eq!(state(&a, &id), "stopped");
    assert!(insight::experimental(&a).expect("view").disabled);
    let e = xc::mission_action(&a, &id, "stop").unwrap_err();
    println!("stop an ended mission: {e}");
    assert!(e.to_string().contains("already ended"));
    let s = xc::set_missions_on(&a, true).expect("switch on");
    println!("switch on: {s:?}");
    assert!(!s.disabled && s.stopped == 0.0);
    assert_eq!(state(&a, &id), "stopped");
    assert!(!insight::experimental(&a).expect("view").disabled);

    // Idle evaluations ("auto-train"): pause and resume, read back from the gateway.
    assert!(xc::set_self_training_paused(&a, true).expect("pause evals"));
    let st = insight::experimental(&a)
        .expect("view")
        .self_training
        .expect("self-training on");
    assert!(st.paused);
    assert!(!xc::set_self_training_paused(&a, false).expect("resume evals"));
    let st = insight::experimental(&a)
        .expect("view")
        .self_training
        .expect("self-training on");
    assert!(!st.paused);
    println!("idle evaluations paused and resumed");
    println!("controls done");
}
