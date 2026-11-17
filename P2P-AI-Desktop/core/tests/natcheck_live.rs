//! Live test of the Connectivity page's NAT check (src/connectivity.rs) with Docker and the real reach image, ignored
//! by default (ADR-026 phase 5).
//!
//! Purpose: proves what unit tests cannot: the exact `docker run` options the app uses (`--pull never`, non-root,
//! read-only, no capabilities, limits) work with the real `p2p-ai/reach` image, and the app reads the image's real
//! `natcheck --json` answer. A throw-away STUN responder (`p2preach stun-serve`) runs on a throw-away Docker network,
//! so nothing leaves this computer.
//!
//! ```text
//! P2P_LIVE_DOCKER=1 cargo test --test natcheck_live -- --ignored --nocapture
//! ```
//!
//! TEST ONLY additions to the app's arguments: `--network <test network>` (to reach the responder) and
//! `--allow-private-stun --ip 4` (the responder has a private address). The app itself never adds them.
//! Needs: Docker, and `p2p-ai/reach:dev` built (for example by `scripts/punch_nat_e2e.py`). Removes what it made.
//! Security: the responder runs read-only with no capabilities; no address is printed (CWE-532).

use p2p_desktop_core::connectivity::{natcheck_args, parse_natcheck, DEFAULT_REACH_IMAGE};
use std::process::Command;

const NET: &str = "p2p-natcheck-live";
const STUN: &str = "p2p-natcheck-live-stun";

fn docker(args: &[&str]) -> std::process::Output {
    Command::new("docker")
        .args(args)
        .output()
        .expect("docker runs")
}

fn cleanup() {
    let _ = docker(&["rm", "-f", STUN]);
    let _ = docker(&["network", "rm", NET]);
}

#[test]
#[ignore]
fn natcheck_runs_with_the_app_options_and_is_read() {
    if std::env::var("P2P_LIVE_DOCKER").as_deref() != Ok("1") {
        eprintln!("set P2P_LIVE_DOCKER=1 to run");
        return;
    }
    cleanup();
    assert!(
        docker(&["network", "create", NET]).status.success(),
        "network"
    );
    let up = docker(&[
        "run",
        "-d",
        "--rm",
        "--pull",
        "never",
        "--name",
        STUN,
        "--network",
        NET,
        "--read-only",
        "--cap-drop",
        "ALL",
        "--security-opt",
        "no-new-privileges:true",
        DEFAULT_REACH_IMAGE,
        "stun-serve",
        "--listen",
        ":3478",
    ]);
    if !up.status.success() {
        cleanup();
        panic!("responder: {}", String::from_utf8_lossy(&up.stderr));
    }
    std::thread::sleep(std::time::Duration::from_secs(2));

    let mut args =
        natcheck_args(&[format!("{STUN}:3478")], false, DEFAULT_REACH_IMAGE).expect("args");
    // TEST ONLY: join the test network, allow the responder's private address, IPv4 only.
    args.insert(1, NET.into());
    args.insert(1, "--network".into());
    args.extend(["--allow-private-stun", "--ip", "4"].map(String::from));
    let out = Command::new("docker")
        .args(&args)
        .output()
        .expect("docker runs");
    cleanup();
    let text = String::from_utf8_lossy(&out.stdout);
    let r = parse_natcheck(&text)
        .unwrap_or_else(|e| panic!("{e}: {}", String::from_utf8_lossy(&out.stderr)));
    assert_eq!(r.ipv4.servers.len(), 1);
    assert!(
        r.ipv4.servers[0].answered,
        "the responder answered: {:?}",
        r.ipv4.servers[0].error
    );
    // One server on the same network: no translation seen, or too few servers to tell.
    assert!(
        ["open", "unknown"].contains(&r.ipv4.nat.as_str()),
        "nat {}",
        r.ipv4.nat
    );
    println!(
        "natcheck live: nat={} servers=1 answered (address not printed)",
        r.ipv4.nat
    );
}
