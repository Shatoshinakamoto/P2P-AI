@echo off
rem TEST HARNESS ONLY. r8f: Go reach and p2preach tests after the harness port retry (r8e) and the TCP path RTT fix (r8d). No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r8f-*.* 2>nul
if exist r8f rmdir /s /q r8f
certutil -hashfile r8f.bundle SHA256 > %L%\r8f-bundle-sha.txt 2>&1
git clone -q -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r8f > %L%\r8f-clone.log 2>&1
if not exist r8f\.git ( echo clone-failed > %L%\r8f-done.txt & exit /b 1 )
git -C r8f fetch -q D:\p2p-ai-ci\r8f.bundle claude/project-thread-2jylpu >> %L%\r8f-clone.log 2>&1
git -C r8f checkout -q FETCH_HEAD >> %L%\r8f-clone.log 2>&1
git -C r8f rev-parse HEAD > %L%\r8f-sha.txt
netsh interface ipv4 show excludedportrange protocol=udp > %L%\r8f-excluded-udp.txt 2>&1
cd /d D:\p2p-ai-ci\r8f\P2P-AI-Nodes\Go
go vet ./internal/reach/ ./cmd/p2preach/ > %L%\r8f-go.log 2>&1
echo vet-rc=%ERRORLEVEL% >> %L%\r8f-go.log
go test -count=1 -v ./internal/reach/ ./cmd/p2preach/ >> %L%\r8f-go.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8f-go.log
echo done > %L%\r8f-done.txt
