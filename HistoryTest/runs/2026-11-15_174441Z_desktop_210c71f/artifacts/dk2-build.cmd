@echo off
rem dk2: build and test the desktop app on the PC in its own folder (D:\p2p-ai-ci\dk2). Installs nothing system-wide;
rem npm and cargo caches are the users own. Removes nothing outside dk2.
setlocal
cd /d D:\p2p-ai-ci
set SRC=dk2-src-210c71fc.tar.gz
(
echo == date %DATE% %TIME%
certutil -hashfile %SRC% SHA256
if not exist dk2 mkdir dk2
tar -xzf %SRC% -C dk2 && echo extracted
rustup toolchain list
rustup target list --installed
cd /d D:\p2p-ai-ci\dk2\P2P-AI-Desktop\app
echo == npm ci
call npm ci --no-fund --no-audit
echo npm-ci-exit %ERRORLEVEL%
echo == check
call npm run check
echo check-exit %ERRORLEVEL%
echo == test
call npm test
echo test-exit %ERRORLEVEL%
echo == build view
call npm run build
echo build-exit %ERRORLEVEL%
cd src-tauri
set CARGO_TARGET_DIR=D:\p2p-ai-ci\dk2\target
echo == cargo fmt
cargo fmt -- --check
echo fmt-exit %ERRORLEVEL%
echo == cargo clippy
cargo clippy --all-targets -- -D warnings
echo clippy-exit %ERRORLEVEL%
echo == cargo test
cargo test
echo cargo-test-exit %ERRORLEVEL%
echo == cargo build release
cargo build --release
echo cargo-build-exit %ERRORLEVEL%
dir D:\p2p-ai-ci\dk2\target\release\p2p-desktop.exe
cd /d D:\p2p-ai-ci\dk2\P2P-AI-Desktop\core
echo == core cargo test
cargo test
echo core-test-exit %ERRORLEVEL%
echo dk2-done
) > logs\dk2.txt 2>&1
