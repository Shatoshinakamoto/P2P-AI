@echo off
rem TEST HARNESS ONLY. r8d: reach 4b + IPv6 + 5b per-link stats, and gateway rank 9a reputation. Go reach and
rem p2preach tests, the whole Go gateway package (with reputation_test.go and format_check with python3 and rustfmt),
rem the desktop connectivity parser tests, the desktop view tests, and punch_nat_e2e.py --scenario all (9 scenarios)
rem on Docker Desktop. No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python314;%LOCALAPPDATA%\Microsoft\WindowsApps;%USERPROFILE%\.cargo\bin;C:\msys64\mingw64\bin;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r8d-*.* 2>nul
if exist r8d rmdir /s /q r8d
if exist r8d-out rmdir /s /q r8d-out
certutil -hashfile r8d.bundle SHA256 > %L%\r8d-bundle-sha.txt 2>&1
git clone -q -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r8d > %L%\r8d-clone.log 2>&1
if not exist r8d\.git ( echo clone-failed > %L%\r8d-done.txt & exit /b 1 )
git -C r8d fetch -q D:\p2p-ai-ci\r8d.bundle claude/project-thread-2jylpu >> %L%\r8d-clone.log 2>&1
git -C r8d checkout -q FETCH_HEAD >> %L%\r8d-clone.log 2>&1
git -C r8d rev-parse HEAD > %L%\r8d-sha.txt
docker version --format "{{.Server.Version}}" > %L%\r8d-docker.txt 2>&1
cd /d D:\p2p-ai-ci\r8d\P2P-AI-Nodes\Go
go vet ./internal/reach/ ./cmd/p2preach/ > %L%\r8d-go.log 2>&1
echo vet-rc=%ERRORLEVEL% >> %L%\r8d-go.log
go test -count=1 -v ./internal/reach/ ./cmd/p2preach/ >> %L%\r8d-go.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8d-go.log
cd /d D:\p2p-ai-ci\r8d\P2P-AI-Gateways\Go
go test -count=1 ./internal/gateway/ > %L%\r8d-gateway.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8d-gateway.log
go test -count=1 -v -run "Reputation" ./internal/gateway/ > %L%\r8d-reputation.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8d-reputation.log
cd /d D:\p2p-ai-ci\r8d\P2P-AI-Desktop\core
cargo test --lib connectivity > %L%\r8d-desktop.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8d-desktop.log
cd /d D:\p2p-ai-ci\r8d
python scripts\punch_nat_e2e.py --scenario all --out D:\p2p-ai-ci\r8d-out > %L%\r8d-punch.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8d-punch.log
echo done > %L%\r8d-done.txt
