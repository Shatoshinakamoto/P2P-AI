@echo off
rem TEST HARNESS ONLY. r7b: re-run after r7a. The test that failed in r7a (fixed test check) with the federation and
rem tracing tests around it; tracing_e2e.py after its Windows fixes; and the C++ test binary that r7a built with TLS,
rem run directly so its own output (TLS test names) is kept. No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python314;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r7b-*.* 2>nul
if exist r7b rmdir /s /q r7b
certutil -hashfile r7b.bundle SHA256 > %L%\r7b-bundle-sha.txt 2>&1
git clone -q --depth 1 -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r7b > %L%\r7b-clone.log 2>&1
if not exist r7b\.git ( echo clone-failed > %L%\r7b-done.txt & exit /b 1 )
git -C r7b fetch -q D:\p2p-ai-ci\r7b.bundle claude/project-thread-2jylpu >> %L%\r7b-clone.log 2>&1
git -C r7b checkout -q FETCH_HEAD >> %L%\r7b-clone.log 2>&1
git -C r7b rev-parse HEAD > %L%\r7b-sha.txt
cd /d D:\p2p-ai-ci\r7b\P2P-AI-Gateways\Go
go test -count=1 -v -run "FederationTrace|FedInferTraceparent|StartLinked|Tracing|ParseTraceparent|FederationHub|FederationMember|FederationNested" ./internal/gateway/ > %L%\r7b-go-trace.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7b-go-trace.log
cd /d D:\p2p-ai-ci\r7b
python scripts\tracing_e2e.py > %L%\r7b-tracing-e2e.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7b-tracing-e2e.log
setlocal
set "PATH=C:\msys64\mingw64\bin;%PATH%"
cd /d D:\p2p-ai-ci\r7a-cpp
p2pnode_tests.exe > %L%\r7b-cpp-tests.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7b-cpp-tests.log
C:\msys64\usr\bin\bash.exe -lc "/mingw64/bin/objdump -p /d/p2p-ai-ci/r7a-cpp/p2pnode.exe | grep 'DLL Name'" > %L%\r7b-cpp-dlls.log 2>&1
endlocal
echo done > %L%\r7b-done.txt
