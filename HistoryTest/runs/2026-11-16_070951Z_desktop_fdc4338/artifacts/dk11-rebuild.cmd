@echo off
rem dk11 rebuild after the setup.ps1 path fix: only src-tauri/src/main.rs changed (copied in beforehand).
setlocal EnableDelayedExpansion
cd /d D:\p2p-ai-ci\dk11\P2P-AI-Desktop\app
(
echo == date %DATE% %TIME%
certutil -hashfile src-tauri\src\main.rs SHA256
set RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc
set CARGO_TARGET_DIR=D:\p2p-ai-ci\dk4\target
cd src-tauri
cargo clippy --all-targets -- -D warnings
echo clippy-exit !ERRORLEVEL!
cargo test
echo cargo-test-exit !ERRORLEVEL!
cd ..
call npm run release
echo release-exit !ERRORLEVEL!
echo dk11-rebuild-done
) > D:\p2p-ai-ci\logs\dk11-rebuild.txt 2>&1
