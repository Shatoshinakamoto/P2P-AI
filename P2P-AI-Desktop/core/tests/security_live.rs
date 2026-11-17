//! Live check of the Security page's parsers (src/security.rs) on output captured from a real volunteer stack,
//! ignored by default.
//!
//! Purpose: unit tests use hand-written lines; this proves `parse_probe` and `parse_egress` read what the real
//! isolation probes and the real egress proxy print. Capture the files on a machine with a running setup (the
//! commands are the ones the app runs, see the HistoryTest run that used this file), then:
//!
//! ```text
//! P2P_LIVE_SECURITY_DIR=/path/to/captured cargo test --test security_live -- --ignored --nocapture
//! ```
//!
//! The folder holds `probe-<name>.out` (a probe's stdout) with `probe-<name>.exit` (its exit code), and
//! `egress.out` (`docker compose logs --no-color --timestamps --tail 2000 egress`).
//! Security: reads only that folder; prints verdicts, counts, hosts and outcomes, never a secret (the files hold none).

use p2p_desktop_core::security::{parse_egress, parse_probe, PROBES};
use std::path::PathBuf;

#[test]
#[ignore = "needs output captured from a real stack: P2P_LIVE_SECURITY_DIR"]
fn real_probes_and_egress_parse() {
    let Some(dir) = std::env::var("P2P_LIVE_SECURITY_DIR")
        .ok()
        .map(PathBuf::from)
    else {
        eprintln!("P2P_LIVE_SECURITY_DIR is not set; nothing checked");
        return;
    };
    let mut seen = 0;
    for p in PROBES {
        let Ok(out) = std::fs::read_to_string(dir.join(format!("{p}.out"))) else {
            continue;
        };
        let exit = std::fs::read_to_string(dir.join(format!("{p}.exit"))).unwrap_or_default();
        let r = parse_probe(p, &out, exit.trim() == "0");
        println!(
            "{p}: network={} verdict={} checks={} failed={} error={:?}",
            r.network,
            r.verdict,
            r.checks.len(),
            r.failed,
            r.error
        );
        // A real probe prints its checks and a summary: the parse must find them and agree with the exit code.
        assert!(!r.checks.is_empty(), "{p}: no checks read");
        assert!(!r.network.is_empty(), "{p}: no network read");
        assert_eq!(
            r.verdict == "isolated",
            exit.trim() == "0",
            "{p}: verdict and exit code disagree"
        );
        seen += 1;
    }
    assert!(seen > 0, "no probe output in the folder");
    let logs = std::fs::read_to_string(dir.join("egress.out")).expect("egress.out");
    let rows = parse_egress(&logs);
    for r in &rows {
        println!(
            "egress: {} {} {} {} up={} down={} ms={}",
            r.time, r.kind, r.host, r.outcome, r.bytes_up, r.bytes_down, r.ms
        );
    }
    assert!(
        !rows.is_empty(),
        "no request lines read from the egress log"
    );
    assert!(
        rows.iter().all(|r| !r.time.is_empty()),
        "every real line has Docker's timestamp"
    );
    assert!(
        rows.iter().any(|r| r.refused),
        "the private-address request was refused and read as refused"
    );
}
