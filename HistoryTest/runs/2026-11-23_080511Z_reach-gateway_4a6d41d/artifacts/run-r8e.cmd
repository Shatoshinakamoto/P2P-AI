@echo off
rem TEST HARNESS ONLY. r8e: re-run after the Windows TCP path RTT fix, and gateway rank 9c credits and terms version.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python314;%LOCALAPPDATA%\Microsoft\WindowsApps;%USERPROFILE%\.cargo\bin;C:\msys64\mingw64\bin;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r8e-*.* 2>nul
if exist r8e rmdir /s /q r8e
if exist r8e-out rmdir /s /q r8e-out
certutil -hashfile r8e.bundle SHA256 > %L%\r8e-bundle-sha.txt 2>&1
git clone -q -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r8e > %L%\r8e-clone.log 2>&1
if not exist r8e\.git ( echo clone-failed > %L%\r8e-done.txt & exit /b 1 )
git -C r8e fetch -q D:\p2p-ai-ci\r8e.bundle claude/project-thread-2jylpu >> %L%\r8e-clone.log 2>&1
git -C r8e checkout -q FETCH_HEAD >> %L%\r8e-clone.log 2>&1
git -C r8e rev-parse HEAD > %L%\r8e-sha.txt
docker version --format "{{.Server.Version}}" > %L%\r8e-docker.txt 2>&1
cd /d D:\p2p-ai-ci\r8e\P2P-AI-Nodes\Go
go vet ./internal/reach/ ./cmd/p2preach/ > %L%\r8e-go.log 2>&1
echo vet-rc=%ERRORLEVEL% >> %L%\r8e-go.log
go test -count=1 -v ./internal/reach/ ./cmd/p2preach/ >> %L%\r8e-go.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8e-go.log
cd /d D:\p2p-ai-ci\r8e\P2P-AI-Gateways\Go
go test -count=1 ./internal/gateway/ > %L%\r8e-gateway.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8e-gateway.log
go test -count=1 -v -run "Credit|Contributor|EnrollLimiter|OpenEnrollment|NodeApproval|ConfigSchema" ./internal/gateway/ > %L%\r8e-credits.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8e-credits.log
echo done > %L%\r8e-done.txt
