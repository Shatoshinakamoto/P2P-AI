// Copied unchanged (apart from this header) from github.com/openai/codex, tag rust-v0.172.0,
// file codex-rs/windows-sandbox-rs/src/bin/setup_main/main.rs. Copyright 2025 OpenAI, Apache-2.0 (vendor/codex/LICENSE, vendor/codex/NOTICE).
// P2P-AI builds it as part of p2p-winbox-codex so the library finds it beside our program.
// Do not edit: refresh from the new tag when Cargo.toml's Codex tag changes (docs/commands/p2p-winbox-codex.md).

#[cfg(target_os = "windows")]
fn main() -> anyhow::Result<()> {
    codex_windows_sandbox::setup_helper_main()
}

#[cfg(not(target_os = "windows"))]
fn main() {
    panic!("codex-windows-sandbox-setup is Windows-only");
}
