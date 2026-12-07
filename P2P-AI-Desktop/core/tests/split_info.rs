//! tests/split_info.rs -- the split model's description for the Models page (src/split.rs): a setup without one, a
//! good state file, a damaged or foreign one, hostile log text, and the helper's fixed path and arguments.

use p2p_desktop_core::split::{helper, info, log_lines, run_args};
use std::fs;

fn tmp(name: &str) -> std::path::PathBuf {
    let d = std::env::temp_dir().join(format!("p2p-split-test-{}-{name}", std::process::id()));
    let _ = fs::remove_dir_all(&d);
    fs::create_dir_all(d.join("split").join("logs")).unwrap();
    d
}

#[test]
fn no_state_is_not_configured() {
    let d = tmp("none");
    let i = info(&d);
    assert!(!i.configured && !i.helper_found);
}

#[test]
fn reads_state_and_cleans_logs() {
    let d = tmp("good");
    fs::write(
        d.join("split/state.json"),
        r#"{"schema":"p2p-split-local/1","model_name":"qwen2.5-32b:split","arch":"qwen2","layers":64,"split":46,
            "backend":"vulkan","head_gpu":0,"tail_gpu":1,"model_bytes":19851335232}"#,
    )
    .unwrap();
    fs::write(
        d.join("split/logs/tail.log"),
        "a\n\x1b[31mevent=listening\u{7}\n\n",
    )
    .unwrap();
    let i = info(&d);
    assert!(i.configured);
    assert_eq!((i.layers, i.split, i.tail_gpu), (64, 46, 1));
    assert_eq!(i.model_name, "qwen2.5-32b:split");
    assert_eq!(
        i.tail_log,
        vec!["a".to_string(), "[31mevent=listening".to_string()]
    );
    assert!(i.head_log.is_empty());
    // ADR-038 E5: no engine in an older state = auto; no run yet = no last engine.
    assert_eq!((i.engine.as_str(), i.last_engine.as_str()), ("auto", ""));
}

#[test]
fn reads_engine_choice_and_last_run() {
    let d = tmp("engine");
    fs::write(
        d.join("split/state.json"),
        r#"{"schema":"p2p-split-local/1","model_name":"m:split","layers":24,"split":12,"backend":"cpu","engine":"nexus"}"#,
    )
    .unwrap();
    fs::write(
        d.join("split/run.json"),
        r#"{"engine":"nexus","reason":"auto: NEXUS Engine found\u001b[31m"}"#,
    )
    .unwrap();
    let i = info(&d);
    assert_eq!(
        (i.engine.as_str(), i.last_engine.as_str()),
        ("nexus", "nexus")
    );
    assert!(!i.last_engine_reason.contains('\u{1b}'));
    // Unknown or hostile engine words are never shown.
    fs::write(
        d.join("split/run.json"),
        r#"{"engine":"<script>","reason":"x"}"#,
    )
    .unwrap();
    fs::write(
        d.join("split/state.json"),
        r#"{"schema":"p2p-split-local/1","layers":24,"split":12,"engine":"ollama"}"#,
    )
    .unwrap();
    let i = info(&d);
    assert_eq!(
        (
            i.engine.as_str(),
            i.last_engine.as_str(),
            i.last_engine_reason.as_str()
        ),
        ("auto", "", "")
    );
}

#[test]
fn foreign_or_damaged_state_is_ignored() {
    let d = tmp("bad");
    fs::write(
        d.join("split/state.json"),
        r#"{"schema":"other/1","layers":64}"#,
    )
    .unwrap();
    assert!(!info(&d).configured);
    fs::write(d.join("split/state.json"), "{not json").unwrap();
    assert!(!info(&d).configured);
    fs::write(d.join("split/state.json"), vec![b' '; 70 * 1024]).unwrap();
    assert!(!info(&d).configured);
}

#[test]
fn log_lines_keeps_the_end_and_bounds_each_line() {
    let text: String =
        (0..40).map(|i| format!("line {i}\n")).collect::<String>() + &"x".repeat(1000);
    let l = log_lines(&text);
    assert_eq!(l.len(), 12);
    assert_eq!(l[0], "line 29");
    assert_eq!(l[11].len(), 300);
}

#[test]
fn helper_path_and_args_are_fixed() {
    let d = std::path::Path::new("/setup");
    assert!(helper(d).starts_with("/setup/split-bin"));
    let a: Vec<String> = run_args(d)
        .iter()
        .map(|s| s.to_string_lossy().into_owned())
        .collect();
    assert_eq!(a[0], "run");
    assert_eq!(a[1], "--setup");
    assert_eq!(a[2], "/setup");
    assert_eq!(a[3], "--bin");
    assert!(a[4].ends_with("split-bin"));
}
