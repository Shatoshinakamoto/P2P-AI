@echo off
rem bs3: the app half of bs2 again, after adding the NOTICE file the Tauri bundle lists (left out of the bs2 test tarball).
rem Same source (0d57332b) and target folder as bs2. Nothing outside D:\p2p-ai-ci\bs2 is written.
setlocal EnableDelayedExpansion
set W=D:\p2p-ai-ci\bs2
set LOG=D:\p2p-ai-ci\logs
set CARGO_TARGET_DIR=%W%\target
set RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc
(
echo == date %DATE% %TIME%
certutil -hashfile %W%\bs3-notice-0d57332b.tar.gz SHA256
tar -xzf %W%\bs3-notice-0d57332b.tar.gz -C %W%\src && echo notice-extracted
cd /d %W%\src\P2P-AI-Desktop\app\src-tauri
cargo fmt -- --check
echo fmt-exit !ERRORLEVEL!
cargo clippy --all-targets -- -D warnings
echo clippy-exit !ERRORLEVEL!
cargo test
echo tauri-test-exit !ERRORLEVEL!
cd /d %W%\src\P2P-AI-Desktop\app
call npm run release
echo release-exit !ERRORLEVEL!
dir %W%\target\release\p2p-desktop.exe
echo bs3-app-done
) > %LOG%\bs3-app.txt 2>&1
echo done > %LOG%\bs3-finished.txt
