//! Tests of the bounded hardware tool runner (src/models.rs `run_tool_within`, added 2026-11-12).
//!
//! Purpose: the heartbeat and the self-training idle check call vendor tools (nvidia-smi, rocm-smi, PowerShell WMI,
//! vm_stat). A tool that hangs must not stall the node, so each run is limited to 5 s (the Go, Python and TypeScript
//! nodes' limit), its output is bounded, and a failure yields "". These tests start stand-in commands that exist on
//! every runner (sh, sleep and head on Unix; cmd and ping on Windows), never a vendor tool.
//!
//! Security checks pinned here: a slow tool is killed within the limit (CWE-400), output is cut at 1 MiB (CWE-770),
//! a failing or missing tool reports nothing (fail closed). Inputs: fixed argv lists in this file; nothing is sent
//! over a network. Dependencies: the standard library only.
use p2pnode::models::{run_tool, run_tool_within, TOOL_MAX_OUTPUT, TOOL_TIMEOUT};
use std::time::{Duration, Instant};

#[test]
fn tool_limit_matches_the_other_nodes() {
    assert_eq!(TOOL_TIMEOUT, Duration::from_secs(5));
    assert_eq!(TOOL_MAX_OUTPUT, 1 << 20);
}

#[test]
fn a_missing_tool_reports_nothing() {
    assert_eq!(run_tool("p2pnode-no-such-tool-6f1c", &[]), "");
}

#[cfg(unix)]
#[test]
fn a_tool_that_succeeds_returns_its_output() {
    assert_eq!(
        run_tool("sh", &["-c", "echo 'GPU A, 8192, 4096, 7, 40'"]),
        "GPU A, 8192, 4096, 7, 40\n"
    );
}

#[cfg(unix)]
#[test]
fn a_failing_tool_reports_nothing() {
    assert_eq!(run_tool("sh", &["-c", "echo partial; exit 3"]), "");
}

#[cfg(unix)]
#[test]
fn a_slow_tool_is_stopped_at_the_limit() {
    let t0 = Instant::now();
    assert_eq!(
        run_tool_within("sleep", &["30"], Duration::from_millis(300)),
        ""
    );
    let took = t0.elapsed();
    assert!(took < Duration::from_secs(3), "took {took:?}");
}

#[cfg(unix)]
#[test]
fn a_slow_tool_with_output_still_reports_nothing() {
    // Output written before the limit is not trusted: the run did not finish.
    assert_eq!(
        run_tool_within(
            "sh",
            &["-c", "echo early; exec sleep 30"],
            Duration::from_millis(300)
        ),
        ""
    );
}

#[cfg(unix)]
#[test]
fn output_is_bounded() {
    let out = run_tool("sh", &["-c", "head -c 3000000 /dev/zero"]);
    assert_eq!(out.len() as u64, TOOL_MAX_OUTPUT);
}

#[cfg(unix)]
#[test]
fn a_grandchild_holding_the_pipe_does_not_block() {
    // The tool exits at once but leaves a background process with its stdout open.
    let t0 = Instant::now();
    let _ = run_tool("sh", &["-c", "sleep 30 & echo hi"]);
    let took = t0.elapsed();
    assert!(took < Duration::from_secs(4), "took {took:?}");
}

#[cfg(windows)]
#[test]
fn windows_a_tool_that_succeeds_returns_its_output() {
    assert_eq!(run_tool("cmd", &["/d", "/c", "echo gpu"]).trim_end(), "gpu");
}

#[cfg(windows)]
#[test]
fn windows_a_slow_tool_is_stopped_at_the_limit() {
    let t0 = Instant::now();
    assert_eq!(
        run_tool_within(
            "ping",
            &["-n", "30", "127.0.0.1"],
            Duration::from_millis(300)
        ),
        ""
    );
    let took = t0.elapsed();
    assert!(took < Duration::from_secs(3), "took {took:?}");
}
