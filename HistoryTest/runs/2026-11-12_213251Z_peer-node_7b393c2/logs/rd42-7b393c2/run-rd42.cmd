@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY. Round 42 (bundle rd42.bundle, branch tkr42 = PR 460 commit 7b393c2): bash -x scripts/setup-ps1-pc-check.sh --multi-os. START ONLY WHEN NO OTHER DOCKER RUN IS ACTIVE. Normal (non-elevated) user is not available to this harness: it runs as the remote exec account; KILLALL unset; setup-runner.ps1 never run. Logs: logs\rd42-*.
set "PATH=C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Go\bin;C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\Git\bin;C:\Program Files\Git\usr\bin;C:\Users\[REDACTED:username]\AppData\Local\Microsoft\WindowsApps\Microsoft.PowerShell_8wekyb3d8bbwe;C:\Users\[REDACTED:username]\AppData\Local\Microsoft\WindowsApps;C:\Program Files\PowerShell\7;C:\Windows\System32\WindowsPowerShell\v1.0;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci
del logs\rd42-*.* 2>nul
:waitdocker
docker info >nul 2>&1
if errorlevel 1 ( timeout /t 20 /nobreak >nul & goto waitdocker )
docker compose ls > logs\rd42-composels-before.log 2>&1
if exist rd42 rmdir /s /q rd42
git clone -q -b tkr42 rd42.bundle rd42 > logs\rd42-clone.log 2>&1
if not exist rd42\.git ( echo clone-failed > logs\rd42-done.txt & exit /b 1 )
cd rd42
git rev-parse HEAD > ..\logs\rd42-sha.txt
(docker version --format "docker {{.Server.Version}} {{.Server.Os}}" & python --version & powershell -NoProfile -Command "$PSVersionTable.PSVersion.ToString()" & pwsh -NoProfile -Command "$PSVersionTable.PSVersion.ToString()") > ..\logs\rd42-env.log 2>&1
whoami /groups | findstr /c:"Mandatory Label" > ..\logs\rd42-integrity.log 2>&1
copy /y D:\p2p-ai-ci\rd42.sh D:\p2p-ai-ci\rd42-run.sh >nul
"C:\Program Files\Git\bin\bash.exe" /d/p2p-ai-ci/rd42-run.sh > ..\logs\rd42-check.log 2>&1
echo rc=!ERRORLEVEL! >> ..\logs\rd42-check.log
cd /d D:\p2p-ai-ci
docker compose ls > logs\rd42-composels-after.log 2>&1
echo done > logs\rd42-done.txt
