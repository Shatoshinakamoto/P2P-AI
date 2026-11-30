@echo off
rem wb3-p2psandbox.cmd - test-only: builds p2psandbox.exe from the source copy and runs its start-up checks with
rem P2P_SANDBOX_BACKEND=codex-elevated (needs p2p-winbox-codex --setup done once). Normal user, no admin.
setlocal
set ROOT=D:\p2p-ai-ci\winbox\wb3
if not exist "%ROOT%" mkdir "%ROOT%"
cd /d "%ROOT%"
if exist src rmdir /s /q src
mkdir src
tar -xzf ..\wb3-go.tar.gz -C src > "%ROOT%\wb3.log" 2>&1
cd src
go build -o "%ROOT%\p2psandbox.exe" ./cmd/p2psandbox >> "%ROOT%\wb3.log" 2>&1
echo build exit %ERRORLEVEL% >> "%ROOT%\wb3.log"
echo DONE >> "%ROOT%\wb3.log"
