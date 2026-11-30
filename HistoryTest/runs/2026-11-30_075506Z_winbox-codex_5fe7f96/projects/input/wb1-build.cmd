@echo off
rem wb1-build.cmd - builds p2p-winbox-codex on the PC (release, locked lockfile) and runs its unit tests.
rem Runs as the normal (non-admin) user. Output: D:\p2p-ai-ci\winbox\wb1\build.log
setlocal
set ROOT=D:\p2p-ai-ci\winbox\wb1
set PATH=C:\Users\[REDACTED:username]\.cargo\bin;%PATH%
if not exist "%ROOT%" mkdir "%ROOT%"
cd /d "%ROOT%"
rem Keep build output outside the source folder so a fresh source copy rebuilds incrementally.
set CARGO_TARGET_DIR=%ROOT%\target
if exist winbox-codex rmdir /s /q winbox-codex
tar -xzf ..\wb1-src.tar.gz > "%ROOT%\build.log" 2>&1
cd winbox-codex
echo === cargo test (contract) >> "%ROOT%\build.log"
cargo test --locked --release >> "%ROOT%\build.log" 2>&1
echo test exit %ERRORLEVEL% >> "%ROOT%\build.log"
echo === cargo build >> "%ROOT%\build.log"
cargo build --locked --release --bins >> "%ROOT%\build.log" 2>&1
echo build exit %ERRORLEVEL% >> "%ROOT%\build.log"
dir %CARGO_TARGET_DIR%\release\*.exe >> "%ROOT%\build.log" 2>&1
echo DONE >> "%ROOT%\build.log"
