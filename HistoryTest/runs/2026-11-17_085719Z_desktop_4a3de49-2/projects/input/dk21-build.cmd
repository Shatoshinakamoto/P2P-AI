@echo off
rem dk21: build and test the desktop app at commit 4a3de497 (main after PR 554, sign-ins and keys); the bundle includes deploy\volunteer in its own folder
rem (D:\p2p-ai-ci\dk21\src). Installs nothing system-wide. The release binary comes from npm run release.
setlocal EnableDelayedExpansion
cd /d D:\p2p-ai-ci
set SRC=dk21-src-4a3de497.tar.gz
if not exist logs mkdir logs
(
echo == date %DATE% %TIME%
certutil -hashfile %SRC% SHA256
if not exist dk21\src mkdir dk21\src
tar -xzf %SRC% -C dk21\src && echo extracted
cd /d D:\p2p-ai-ci\dk21\src\P2P-AI-Desktop\app
echo == npm ci
call npm ci --no-fund --no-audit
echo npm-ci-exit !ERRORLEVEL!
call npm run check
echo check-exit !ERRORLEVEL!
call npm test
echo test-exit !ERRORLEVEL!
call npm audit --omit=dev --audit-level=high
echo audit-exit !ERRORLEVEL!
set CARGO_TARGET_DIR=D:\p2p-ai-ci\dk21\target
set RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc
cd /d D:\p2p-ai-ci\dk21\src\P2P-AI-Desktop\core
cargo clippy --all-targets -- -D warnings
echo core-clippy-exit !ERRORLEVEL!
cargo test
echo core-test-exit !ERRORLEVEL!
cd /d D:\p2p-ai-ci\dk21\src\P2P-AI-Desktop\app\src-tauri
cargo clippy --all-targets -- -D warnings
echo clippy-exit !ERRORLEVEL!
cargo test
echo cargo-test-exit !ERRORLEVEL!
cd /d D:\p2p-ai-ci\dk21\src\P2P-AI-Desktop\app
call npm run release
echo release-exit !ERRORLEVEL!
dir D:\p2p-ai-ci\dk21\target\release\p2p-desktop.exe
echo dk21-done
) > D:\p2p-ai-ci\logs\dk21.txt 2>&1
