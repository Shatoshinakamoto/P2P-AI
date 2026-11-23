@echo off
rem TEST HARNESS ONLY. r8g: Go reach and p2preach tests after the punch harness binds UDP first (r8f). No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r8g-*.* 2>nul
if exist r8g rmdir /s /q r8g
certutil -hashfile r8g.bundle SHA256 > %L%\r8g-bundle-sha.txt 2>&1
git clone -q -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r8g > %L%\r8g-clone.log 2>&1
if not exist r8g\.git ( echo clone-failed > %L%\r8g-done.txt & exit /b 1 )
git -C r8g fetch -q D:\p2p-ai-ci\r8g.bundle claude/project-thread-2jylpu >> %L%\r8g-clone.log 2>&1
git -C r8g checkout -q FETCH_HEAD >> %L%\r8g-clone.log 2>&1
git -C r8g rev-parse HEAD > %L%\r8g-sha.txt
netsh interface ipv4 show excludedportrange protocol=udp > %L%\r8g-excluded-udp.txt 2>&1
cd /d D:\p2p-ai-ci\r8g\P2P-AI-Nodes\Go
go vet ./internal/reach/ ./cmd/p2preach/ > %L%\r8g-go.log 2>&1
echo vet-rc=%ERRORLEVEL% >> %L%\r8g-go.log
go test -count=1 -v ./internal/reach/ ./cmd/p2preach/ >> %L%\r8g-go.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r8g-go.log
echo done > %L%\r8g-done.txt
