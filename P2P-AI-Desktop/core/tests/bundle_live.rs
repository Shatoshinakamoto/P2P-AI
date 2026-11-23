//! Live check of the embedded setup files (src/bundle.rs, docs/features/bundled-setup.md): write them to an empty
//! folder, run the real `deploy/volunteer/setup.sh` from there with `--no-start` (it writes `.env`, `secrets/` and
//! `tls/` but builds and starts nothing), then write the files again as an app update would and check that setup's
//! keys and settings are untouched.
//!
//! Ignored by default because it needs bash and a container engine (setup checks for one). Run with
//! `P2P_BUNDLE_LIVE_DIR=<empty folder> cargo test --test bundle_live -- --ignored --nocapture`; the folder is kept for
//! inspection. Trust boundary: the folder is the test's own; nothing outside it is written.

use p2p_desktop_core::bundle;
use std::path::PathBuf;
use std::process::Command;

#[test]
#[ignore = "needs bash and Docker or Podman; set P2P_BUNDLE_LIVE_DIR"]
fn extracted_setup_runs_and_updates_keep_its_keys() {
    let root = PathBuf::from(std::env::var("P2P_BUNDLE_LIVE_DIR").expect("P2P_BUNDLE_LIVE_DIR"));
    let first = bundle::install(&root).expect("install");
    println!("installed: {first:?}");
    assert!(first.first_run);
    let setup = PathBuf::from(&first.setup_dir);
    assert!(setup.join("setup.sh").is_file() && setup.join("options.json").is_file());

    let bash = if cfg!(windows) {
        std::env::var("P2P_BASH").unwrap_or_else(|_| "bash".into())
    } else {
        "bash".into()
    };
    // P2P_BUNDLE_LIVE_NO_WINDOWS=1 leaves out --windows-auto, whose KVM check builds a probe image (the cloud
    // cannot pull its base image from Docker Hub: 429).
    let windows = std::env::var("P2P_BUNDLE_LIVE_NO_WINDOWS").as_deref() != Ok("1");
    let mut args = vec![
        "--role",
        "both",
        "--no-start",
        "--models",
        "llama3.2:1b",
        "--browser",
        "--web",
        "docs",
    ];
    if windows {
        args.push("--windows-auto");
    }
    let out = Command::new(&bash)
        .arg("setup.sh")
        .args(&args)
        .current_dir(&setup)
        .output()
        .expect("run setup.sh");
    let text = format!(
        "{}{}",
        String::from_utf8_lossy(&out.stdout),
        String::from_utf8_lossy(&out.stderr)
    );
    println!("setup.sh exit {:?}\n{text}", out.status.code());
    assert_eq!(
        out.status.code(),
        Some(0),
        "setup.sh --no-start from the extracted folder"
    );
    let env = std::fs::read(setup.join(".env")).expect(".env written");
    let key = std::fs::read(setup.join("secrets/admin_key")).expect("admin key written");
    let want = if windows {
        "P2P_WINDOWS_AUTO=1"
    } else {
        "P2P_WINDOWS_AUTO=0"
    };
    assert!(String::from_utf8_lossy(&env).contains(want));

    // An app update: the same files again (and any changed ones) must leave setup's own output alone.
    let again = bundle::install(&root).expect("install again");
    println!("again: {again:?}");
    assert!(!again.first_run);
    assert_eq!(again.written, 0, "nothing changed in the bundle");
    assert_eq!(std::fs::read(setup.join(".env")).unwrap(), env);
    assert_eq!(std::fs::read(setup.join("secrets/admin_key")).unwrap(), key);
}
