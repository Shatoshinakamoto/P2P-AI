@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY (thread "Design idle-time network self-training"). Self-training batch st1 on main a0f953a
rem (bundle st1-a0f953a.bundle): the Windows side of ADR-023 slice S2b, which the cloud cannot run.
rem   A) unit tests on Windows: Go node + Go gateway, Python node, TypeScript node, Rust node, C++ node (the C++ build
rem      also downloads its four SHA-256-pinned dependencies, which the cloud cannot)
rem   B) native end to end, real Go gateway + each of the five real nodes + the test-only mock Ollama, all on 127.0.0.1
rem      (scripts\selftrain_e2e.py; the Windows power-source and user-input readings are live here)
rem NO DOCKER, no host ports, no model download, no secrets (the e2e makes throw-away keys in a temp folder).
rem It waits for chain 7 (logs\chain7-done.txt, Autopilot evals6) for up to 6 hours (relaunched 03:35Z with the longer wait) so it does not slow that run.
rem The e2e needs 60 s without keyboard or mouse input on this PC before the node reports idle (that is the rule
rem under test); a run while someone types may end "no score": see logs\st1-e2e-*.log.
rem Logs: D:\p2p-ai-ci\logs\st1-*. Done flag: logs\st1-done.txt.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python312;%USERPROFILE%\.cargo\bin;C:\Program Files\CMake\bin;C:\msys64\ucrt64\bin;C:\msys64\mingw64\bin;%LOCALAPPDATA%\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\st1-*.* 2>nul
set /a waited=0
:wait
if exist D:\p2p-ai-ci\logs\chain7-done.txt goto go
if !waited! geq 360 goto go
timeout /t 60 /nobreak > nul
set /a waited+=1
goto wait
:go
echo waited !waited! min > logs\st1-start.txt
powershell -NoProfile -Command "Get-Date -Format o" >> logs\st1-start.txt
certutil -hashfile D:\p2p-ai-ci\st1-a0f953a.bundle SHA256 > logs\st1-hash.txt 2>&1
if exist st1 rmdir /s /q st1
git clone -q -b stmain st1-a0f953a.bundle st1 > logs\st1-clone.log 2>&1
if not exist st1\.git ( echo clone-failed > logs\st1-done.txt & exit /b 1 )
cd /d D:\p2p-ai-ci\st1
git rev-parse HEAD > ..\logs\st1-sha.txt
(go version & node --version & python --version & cargo --version & rustc --version & cmake --version & ninja --version & where g++) > ..\logs\st1-env.log 2>&1

rem ---- A1) Go node and Go gateway (vet, whole suites, then the self-training tests by name with -v)
cd /d D:\p2p-ai-ci\st1\P2P-AI-Nodes\Go
go vet ./... > ..\..\..\logs\st1-node-go.log 2>&1
go test ./... -count=1 >> ..\..\..\logs\st1-node-go.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-node-go.log
go test ./internal/node -count=1 -v -run "SelfTraining|Idle|Eval|Vectors" > ..\..\..\logs\st1-node-go-st.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-node-go-st.log
cd /d D:\p2p-ai-ci\st1\P2P-AI-Gateways\Go
go test ./internal/gateway -count=1 -run "SelfTraining|Experience|ParseSharedRecord" > ..\..\..\logs\st1-gw-go.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-gw-go.log

rem ---- A2) Python node in its own venv (cryptography + pytest from PyPI, as requirements.txt names them)
cd /d D:\p2p-ai-ci
if exist st1venv rmdir /s /q st1venv
python -m venv st1venv > logs\st1-venv.log 2>&1
st1venv\Scripts\python -m pip install -q -r st1\P2P-AI-Nodes\Python\requirements.txt >> logs\st1-venv.log 2>&1
st1venv\Scripts\python -m pip freeze >> logs\st1-venv.log 2>&1
cd /d D:\p2p-ai-ci\st1\P2P-AI-Nodes\Python
D:\p2p-ai-ci\st1venv\Scripts\python -m pytest -q tests > ..\..\..\logs\st1-node-python.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-node-python.log

rem ---- A3) TypeScript node (npm ci: the two locked development packages)
cd /d D:\p2p-ai-ci\st1\P2P-AI-Nodes\TypeScript
call npm ci --no-audit --no-fund > ..\..\..\logs\st1-node-ts.log 2>&1
call npm test >> ..\..\..\logs\st1-node-ts.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-node-ts.log

rem ---- A4) Rust node (exact Cargo.lock versions)
cd /d D:\p2p-ai-ci\st1\P2P-AI-Nodes\Rust
cargo test --locked > ..\..\..\logs\st1-node-rust.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st1-node-rust.log

rem ---- A5) C++ node: configure (downloads the four pinned tarballs, CMake checks each SHA-256), build, test
cd /d D:\p2p-ai-ci
if exist st1cpp rmdir /s /q st1cpp
set "CPPOK=0"
where g++ > nul 2>&1
if errorlevel 1 ( echo skipped: no g++ on PATH > logs\st1-node-cpp.log & goto e2e )
cmake -S st1\P2P-AI-Nodes\CPP -B st1cpp -G Ninja -DCMAKE_BUILD_TYPE=Release > logs\st1-node-cpp.log 2>&1
cmake --build st1cpp >> logs\st1-node-cpp.log 2>&1
echo build-rc=!ERRORLEVEL! >> logs\st1-node-cpp.log
set P2P_NODE_GPU_PROBE=0
st1cpp\p2pnode_tests.exe >> logs\st1-node-cpp.log 2>&1
echo rc=!ERRORLEVEL! >> logs\st1-node-cpp.log
set P2P_NODE_GPU_PROBE=
if exist st1cpp\p2pnode.exe set "CPPOK=1"

:e2e
rem ---- B) native end to end with each node (about 80-120 s each); the venv interpreter has cryptography
cd /d D:\p2p-ai-ci\st1
for %%N in (go python typescript rust) do (
  D:\p2p-ai-ci\st1venv\Scripts\python scripts\selftrain_e2e.py --node %%N > ..\logs\st1-e2e-%%N.log 2>&1
  echo rc=!ERRORLEVEL! >> ..\logs\st1-e2e-%%N.log
)
if "!CPPOK!"=="1" (
  D:\p2p-ai-ci\st1venv\Scripts\python scripts\selftrain_e2e.py --node cpp --cpp-bin D:\p2p-ai-ci\st1cpp\p2pnode.exe > ..\logs\st1-e2e-cpp.log 2>&1
  echo rc=!ERRORLEVEL! >> ..\logs\st1-e2e-cpp.log
) else (
  echo skipped: no C++ build > ..\logs\st1-e2e-cpp.log
)
cd /d D:\p2p-ai-ci
powershell -NoProfile -Command "Get-Date -Format o" > logs\st1-done.txt
