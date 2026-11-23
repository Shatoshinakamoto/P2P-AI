@echo off
rem TEST HARNESS ONLY. r8h: Go reach and p2preach tests after both harnesses pick ports free on TCP and UDP (r8g). No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r8h-*.* 2>nul
if exist r8h rmdir /s /q r8h
certutil -hashfile r8h.bundle SHA256 > %L%\r8h-bundle-sha.txt 2>&1
git clone -q -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r8h > %L%\r8h-clone.log 2>&1
if not exist r8h\.git ( echo clone-failed > %L%\r8h-done.txt & exit /b 1 )
git -C r8h fetch -q D:\p2p-ai-ci\r8h.bundle claude/project-thread-2jylpu >> %L%\r8h-clone.log 2>&1
git -C r8h checkout -q FETCH_HEAD >> %L%\r8h-clone.log 2>&1
git -C r8h rev-parse HEAD > %L%\r8h-sha.txt
netsh interface ipv4 show excludedportrange protocol=udp > %L%\r8h-excluded-udp.txt 2>&1
cd /d D:\p2p-ai-ci\r8h\P2P-AI-Nodes\Go
go vet ./internal/reach/ ./cmd/p2preach/ > %L%\r8h-go.log 2>&1
echo vet-rc=%ERRORLEVEL% >> %L%\r8h-go.log
go test -count=1 -v ./internal/reach/ ./cmd/p2preach/ >> %L%\r8h-go.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8h-go.log
echo done > %L%\r8h-done.txt
