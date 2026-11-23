@echo off
rem TEST HARNESS ONLY. r7a: rank 7 security leftovers on the PC. Branch claude/project-thread-2jylpu at b5f07f52 plus
rem the unpushed commits in r7a.bundle. Steps: Go gateway (new trace tests, then the full module); web unit tests;
rem C++ node built with static MSYS2 OpenSSL and its tests; tracing_e2e.py against the pinned Jaeger with the
rem overlay's config; ci-install-scanners.sh in a throwaway Linux container. No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Program Files\Docker\Docker\resources\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python314;C:\Windows\System32;C:\Windows;C:\Windows\System32\WindowsPowerShell\v1.0"
set "L=D:\p2p-ai-ci\logs"
cd /d D:\p2p-ai-ci
del %L%\r7a-*.* 2>nul
if exist r7a rmdir /s /q r7a
if exist r7a-cpp rmdir /s /q r7a-cpp
certutil -hashfile r7a.bundle SHA256 > %L%\r7a-bundle-sha.txt 2>&1
git clone -q --depth 1 -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git r7a > %L%\r7a-clone.log 2>&1
if not exist r7a\.git ( echo clone-failed > %L%\r7a-done.txt & exit /b 1 )
git -C r7a fetch -q D:\p2p-ai-ci\r7a.bundle claude/project-thread-2jylpu >> %L%\r7a-clone.log 2>&1
git -C r7a checkout -q FETCH_HEAD >> %L%\r7a-clone.log 2>&1
git -C r7a rev-parse HEAD > %L%\r7a-sha.txt
go version > %L%\r7a-env.log 2>&1
node --version >> %L%\r7a-env.log 2>&1
python --version >> %L%\r7a-env.log 2>&1
docker version --format "{{.Server.Version}}" >> %L%\r7a-env.log 2>&1
C:\msys64\mingw64\bin\g++.exe --version >> %L%\r7a-env.log 2>&1
findstr /c:"define OPENSSL_VERSION_TEXT" C:\msys64\mingw64\include\openssl\opensslv.h >> %L%\r7a-env.log 2>&1

rem 1. Go gateway: the new and touched tests verbosely, then the whole module.
cd /d D:\p2p-ai-ci\r7a\P2P-AI-Gateways\Go
go test -count=1 -v -run "FederationTrace|FedInferTraceparent|StartLinked|Tracing|ParseTraceparent|FederationHub|FederationMember|FederationNested" ./internal/gateway/ > %L%\r7a-go-trace.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-go-trace.log
go test -count=1 ./... > %L%\r7a-go-all.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-go-all.log

rem 2. Web unit tests (vitest).
cd /d D:\p2p-ai-ci\r7a\P2P-AI-Web\TypeScript
call npm ci --no-audit --no-fund > %L%\r7a-web-npm.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-web-npm.log
call npx vitest run tests/unit > %L%\r7a-web-unit.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-web-unit.log
call npx tsc --noEmit -p . > %L%\r7a-web-tsc.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-web-tsc.log

rem 3. C++ node with TLS on Windows (static MSYS2 OpenSSL).
setlocal
set "PATH=C:\msys64\mingw64\bin;%PATH%"
cmake -S D:\p2p-ai-ci\r7a\P2P-AI-Nodes\CPP -B D:\p2p-ai-ci\r7a-cpp -G Ninja -DCMAKE_BUILD_TYPE=Release > %L%\r7a-cpp-configure.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-cpp-configure.log
cmake --build D:\p2p-ai-ci\r7a-cpp > %L%\r7a-cpp-build.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-cpp-build.log
ctest --test-dir D:\p2p-ai-ci\r7a-cpp --output-on-failure > %L%\r7a-cpp-test.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-cpp-test.log
D:\p2p-ai-ci\r7a-cpp\p2pnode_tests.exe --list > %L%\r7a-cpp-list.log 2>&1
powershell -NoProfile -Command "(Get-Item D:\p2p-ai-ci\r7a-cpp\p2pnode.exe).Length; & 'C:\msys64\usr\bin\bash.exe' -lc 'objdump -p /d/p2p-ai-ci/r7a-cpp/p2pnode.exe | grep -i \"DLL Name\"'" > %L%\r7a-cpp-dlls.log 2>&1
endlocal

rem 4. Tracing end to end against the pinned Jaeger with the overlay's config.
cd /d D:\p2p-ai-ci\r7a
python scripts\tracing_e2e.py > %L%\r7a-tracing-e2e.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-tracing-e2e.log

rem 5. Scanner install script in a throwaway Linux container (good run and a wrong signer that must fail).
docker run --rm -v D:\p2p-ai-ci\r7a\scripts:/s:ro -v D:\p2p-ai-ci\r7a-scanners.sh:/t/r7a-scanners.sh:ro buildpack-deps:trixie-curl@sha256:9e486725325568707dbd794ca9b53cffb7ddee2b8ac1b94941ca4d3d8c6e9df9 bash /t/r7a-scanners.sh > %L%\r7a-scanners.log 2>&1
echo rc=%ERRORLEVEL% >> %L%\r7a-scanners.log
echo done > %L%\r7a-done.txt
