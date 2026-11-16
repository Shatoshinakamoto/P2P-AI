@echo off
rem dk7: build the desktop app with the Gateway view's join file writer.
rem Own folder D:\p2p-ai-ci\dk7; reuses dk4's cargo target dir for speed.
rem Installs nothing system-wide; removes nothing outside dk7.
setlocal EnableDelayedExpansion
cd /d D:\p2p-ai-ci
set SRC=dk7-src-5a1cb4bd.tar.gz
(
echo == date %DATE% %TIME%
certutil -hashfile %SRC% SHA256
if not exist dk7 mkdir dk7
tar -xzf %SRC% -C dk7 && echo extracted
cd /d D:\p2p-ai-ci\dk7\P2P-AI-Desktop\app
echo == npm ci
call npm ci --no-fund --no-audit
echo npm-ci-exit !ERRORLEVEL!
call npm run check
echo check-exit !ERRORLEVEL!
call npm test
echo test-exit !ERRORLEVEL!
set RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc
set CARGO_TARGET_DIR=D:\p2p-ai-ci\dk4\target
cd src-tauri
echo == clippy
cargo clippy --all-targets -- -D warnings
echo clippy-exit !ERRORLEVEL!
echo == cargo test
cargo test
echo cargo-test-exit !ERRORLEVEL!
echo == plain cargo build --release must now fail
cargo build --release
echo plain-release-exit !ERRORLEVEL!
cd ..
echo == npm run release
call npm run release
echo release-exit !ERRORLEVEL!
dir D:\p2p-ai-ci\dk4\target\release\p2p-desktop.exe
copy /y D:\p2p-ai-ci\dk4\target\release\p2p-desktop.exe D:\p2p-ai-ci\dk7\p2p-desktop.exe
certutil -hashfile D:\p2p-ai-ci\dk7\p2p-desktop.exe SHA256
echo dk7-done
) > logs\dk7.txt 2>&1
