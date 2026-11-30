//! build.rs -- embeds Codex's application manifest into `codex-windows-sandbox-setup.exe`, as
//! Codex's own build does (copied logic from codex-rs/windows-sandbox-rs/build.rs at tag
//! rust-v0.172.0, Apache-2.0). The manifest asks for `asInvoker`: the library elevates the setup
//! program itself with a UAC prompt, so the manifest must not auto-elevate it (CWE-250).
//! Only the setup program gets it; p2p-winbox-codex.exe and the runner keep no manifest.

use std::env;
use std::path::PathBuf;

const SETUP_BIN: &str = "codex-windows-sandbox-setup";
const SETUP_MANIFEST: &str = "vendor/codex/codex-windows-sandbox-setup.manifest";

fn main() -> Result<(), String> {
    println!("cargo:rerun-if-changed={SETUP_MANIFEST}");
    if env::var("CARGO_CFG_TARGET_OS").as_deref() != Ok("windows") {
        return Ok(());
    }
    let dir = env::var_os("CARGO_MANIFEST_DIR").ok_or("CARGO_MANIFEST_DIR is not set")?;
    let manifest = PathBuf::from(dir).join(SETUP_MANIFEST);
    let manifest = manifest.display();
    match (
        env::var("CARGO_CFG_TARGET_ENV").as_deref(),
        env::var("CARGO_CFG_TARGET_ABI").as_deref(),
    ) {
        (Ok("msvc"), _) => {
            println!("cargo:rustc-link-arg-bin={SETUP_BIN}=/MANIFEST:EMBED");
            println!("cargo:rustc-link-arg-bin={SETUP_BIN}=/MANIFESTINPUT:{manifest}");
        }
        (Ok("gnu"), Ok("llvm")) => {
            println!("cargo:rustc-link-arg-bin={SETUP_BIN}=-Wl,-Xlink=/manifest:embed");
            println!("cargo:rustc-link-arg-bin={SETUP_BIN}=-Wl,-Xlink=/manifestinput:{manifest}");
        }
        _ => {}
    }
    Ok(())
}
