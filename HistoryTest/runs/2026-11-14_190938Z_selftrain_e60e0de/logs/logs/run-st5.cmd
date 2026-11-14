@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY (thread "Design idle-time network self-training"). Self-training batch st5 on branch commit
rem e60e0dea (bundle st5-e60e0dea.bundle). NO DOCKER, everything on 127.0.0.1, no model download, no secrets.
rem   1. control: scripts\selftrain_e2e.py --node go (mock Ollama; proves the mock fix on Windows)
rem   2. --node typescript --expect-blocked battery_unknown (the TS node has no battery reading on Windows)
rem   3. --node go and --node python --expect-blocked user_input while st5-input.ps1 makes zero-pixel mouse input
rem   4. real model: --node go and --node python --ollama-url http://127.0.0.1:11434 --model qwen2.5:3b
rem      (the script refuses when another model is loaded, loads qwen2.5:3b and unloads it at the end)
rem Logs: D:\p2p-ai-ci\logs\st5-*. Done flag: logs\st5-done.txt.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python312;%LOCALAPPDATA%\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\st5-*.* 2>nul
powershell -NoProfile -Command "Get-Date -Format o" > logs\st5-start.txt
certutil -hashfile D:\p2p-ai-ci\st5-e60e0dea.bundle SHA256 > logs\st5-hash.txt 2>&1
if exist st5 rmdir /s /q st5
git clone -q -b stmain st5-e60e0dea.bundle st5 > logs\st5-clone.log 2>&1
if not exist st5\.git ( echo clone-failed > logs\st5-done.txt & exit /b 1 )
cd /d D:\p2p-ai-ci\st5
git rev-parse HEAD > ..\logs\st5-sha.txt
(go version & node --version & D:\p2p-ai-ci\st1venv\Scripts\python --version) > ..\logs\st5-env.log 2>&1
cd /d D:\p2p-ai-ci\st5\P2P-AI-Nodes\TypeScript
call npm ci --no-audit --no-fund > ..\..\..\logs\st5-ts-ci.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st5-ts-ci.log
cd /d D:\p2p-ai-ci\st5
D:\p2p-ai-ci\st1venv\Scripts\python scripts\test_mock_ollama.py > ..\logs\st5-mock.log 2>&1
echo rc=!ERRORLEVEL! >> ..\logs\st5-mock.log

call :e2e control-go "--node go"
call :e2e blocked-battery-typescript "--node typescript --expect-blocked battery_unknown"
start "st5-input" /min powershell -NoProfile -ExecutionPolicy Bypass -File D:\p2p-ai-ci\st5-input.ps1 -Seconds 240
call :e2e blocked-input-go "--node go --expect-blocked user_input"
start "st5-input" /min powershell -NoProfile -ExecutionPolicy Bypass -File D:\p2p-ai-ci\st5-input.ps1 -Seconds 240
call :e2e blocked-input-python "--node python --expect-blocked user_input"
call :e2e real-go "--node go --ollama-url http://127.0.0.1:11434 --model qwen2.5:3b --timeout 600"
call :e2e real-python "--node python --ollama-url http://127.0.0.1:11434 --model qwen2.5:3b --timeout 600"
powershell -NoProfile -Command "try { (Invoke-WebRequest -UseBasicParsing -TimeoutSec 10 http://127.0.0.1:11434/api/ps).Content } catch { 'ps failed' }" > ..\logs\st5-ollama-ps-after.txt 2>&1
cd /d D:\p2p-ai-ci
powershell -NoProfile -Command "Get-Date -Format o" > logs\st5-done.txt
exit /b 0

:e2e
rem %1 = log name, %2 = flags (quoted)
cd /d D:\p2p-ai-ci\st5
D:\p2p-ai-ci\st1venv\Scripts\python scripts\selftrain_e2e.py --keep %~2 > ..\logs\st5-e2e-%1.log 2>&1
echo rc=!ERRORLEVEL! >> ..\logs\st5-e2e-%1.log
rem SECURITY: the kept work folder holds this run's throw-away keys: copy only the process logs, then delete it.
for /f "tokens=4*" %%W in ('findstr /b /c:"work folder kept: " ..\logs\st5-e2e-%1.log') do (
  for %%L in (gateway node mock-ollama) do if exist "%%W\%%L.log" copy /y "%%W\%%L.log" ..\logs\st5-e2e-%1-%%L.log > nul
  rmdir /s /q "%%W"
)
exit /b 0
