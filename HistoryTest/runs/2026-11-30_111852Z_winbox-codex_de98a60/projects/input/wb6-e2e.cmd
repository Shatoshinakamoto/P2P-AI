@echo off
rem wb6-e2e.cmd - test-only: unpacks the checkout subset and runs scripts\codex_windows_e2e.py (normal user).
setlocal
set ROOT=D:\p2p-ai-ci\winbox\wb6
if exist "%ROOT%" rmdir /s /q "%ROOT%"
mkdir "%ROOT%"
cd /d "%ROOT%"
tar -xzf ..\wb6-src.tar.gz
"C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python314\python.exe" -I src\scripts\codex_windows_e2e.py --helper D:\p2p-ai-ci\winbox\wb1\target\release\p2p-winbox-codex.exe --keep > "%ROOT%\e2e.log" 2>&1
echo exit %ERRORLEVEL% >> "%ROOT%\e2e.log"
