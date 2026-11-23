@echo off
rem bs2: PC check of the bundled setup (docs/features/bundled-setup.md), branch claude/project-thread-owmik4 0d57332b.
rem (1) core cargo test (build.rs embeds the 782 files on Windows); (2) the ignored bundle_live test: extract to an
rem empty folder, run setup.sh --no-start with --windows-auto in Git Bash against Docker Desktop (writes .env, secrets,
rem tls only; builds and starts nothing except the KVM probe), then re-install; (3) Tauri shell fmt/clippy/test and
rem the Windows release build. Nothing outside D:\p2p-ai-ci\bs2 is written. Absolute log paths throughout.
setlocal EnableDelayedExpansion
set W=D:\p2p-ai-ci\bs2
set SRC=%W%\bs2-src-0d57332b.tar.gz
set LOG=D:\p2p-ai-ci\logs
if not exist %LOG% mkdir %LOG%
set CARGO_TARGET_DIR=%W%\target
set RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc
(
echo == date %DATE% %TIME%
certutil -hashfile %SRC% SHA256
if not exist %W%\src mkdir %W%\src
tar -xzf %SRC% -C %W%\src && echo extracted
cd /d %W%\src
git --version
rustc --version
cargo --version
docker version --format "client {{.Client.Version}} server {{.Server.Version}}"
docker info --format "mem {{.MemTotal}} cpus {{.NCPU}} os {{.OperatingSystem}}"
cd /d %W%\src\P2P-AI-Desktop\core
echo == core cargo test
cargo test
echo core-test-exit !ERRORLEVEL!
echo == bundle_live with --windows-auto
if exist %W%\data rmdir /s /q %W%\data
mkdir %W%\data\p2p-ai
set P2P_BUNDLE_LIVE_DIR=%W%\data\p2p-ai
set "P2P_BASH=C:\Program Files\Git\bin\bash.exe"
cargo test --test bundle_live -- --ignored --nocapture
echo live-exit !ERRORLEVEL!
dir /b %W%\data\p2p-ai
dir /b %W%\data\p2p-ai\deploy\volunteer\secrets
findstr /B /C:"P2P_WINDOWS_AUTO" /C:"P2P_ROLE" /C:"P2P_LINUX" /C:"P2P_WEB" /C:"P2P_BROWSER" %W%\data\p2p-ai\deploy\volunteer\.env
echo bs2-core-done
) > %LOG%\bs2-core.txt 2>&1
(
echo == date %DATE% %TIME%
cd /d %W%\src\P2P-AI-Desktop\app
call npm ci --no-fund --no-audit
echo npm-ci-exit !ERRORLEVEL!
call npm test
echo npm-test-exit !ERRORLEVEL!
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
echo bs2-app-done
) > %LOG%\bs2-app.txt 2>&1
echo done > %LOG%\bs2-finished.txt
