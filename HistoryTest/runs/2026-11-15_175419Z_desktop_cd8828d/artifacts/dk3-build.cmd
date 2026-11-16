@echo off
rem dk3: build and test the desktop app on the PC in its own folder (D:\p2p-ai-ci\dk3). Installs nothing system-wide;
rem npm and cargo caches are the users own. Removes nothing outside dk3.
setlocal EnableDelayedExpansion
cd /d D:\p2p-ai-ci
set SRC=dk3-src-cd8828d5.tar.gz
(
echo == date %DATE% %TIME%
certutil -hashfile %SRC% SHA256
if not exist dk3 mkdir dk3
tar -xzf %SRC% -C dk3 && echo extracted
rustup toolchain list
rustup target list --installed
cd /d D:\p2p-ai-ci\dk3\P2P-AI-Desktop\app
echo == npm ci
call npm ci --no-fund --no-audit
echo npm-ci-exit !ERRORLEVEL!
echo == check
call npm run check
echo check-exit !ERRORLEVEL!
echo == test
call npm test
echo test-exit !ERRORLEVEL!
echo == build view
call npm run build
echo build-exit !ERRORLEVEL!
cd src-tauri
set CARGO_TARGET_DIR=D:\p2p-ai-ci\dk3\target
echo == cargo fmt
cargo +stable-x86_64-pc-windows-msvc fmt -- --check
echo fmt-exit !ERRORLEVEL!
echo == cargo clippy
cargo +stable-x86_64-pc-windows-msvc clippy --all-targets -- -D warnings
echo clippy-exit !ERRORLEVEL!
echo == cargo test
cargo +stable-x86_64-pc-windows-msvc test
echo cargo-test-exit !ERRORLEVEL!
echo == cargo build release
cargo +stable-x86_64-pc-windows-msvc build --release
echo cargo-build-exit !ERRORLEVEL!
dir D:\p2p-ai-ci\dk3\target\release\p2p-desktop.exe
cd /d D:\p2p-ai-ci\dk3\P2P-AI-Desktop\core
echo == core cargo test
cargo +stable-x86_64-pc-windows-msvc test
echo core-test-exit !ERRORLEVEL!
echo dk3-done
) > logs\dk3.txt 2>&1
