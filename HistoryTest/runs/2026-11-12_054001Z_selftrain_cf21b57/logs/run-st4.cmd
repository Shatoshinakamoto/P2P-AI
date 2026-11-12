@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY (thread "Design idle-time network self-training"). Self-training batch st4 on branch commit
rem cf21b572 (bundle st4-cf21b572.bundle): the Windows check of the fixes for what batches st1-st3 found:
rem   a running eval did not stop at its deadline or on shutdown (Python, Rust, C++ nodes), the Python node booked
rem   no time for a short eval, and the end to end got no score while someone used the PC (user_input).
rem   Python: pytest (all node tests)   Rust: cargo test --locked   C++: CMake + Ninja Release, p2pnode_tests.exe
rem   then npm ci (TypeScript) and scripts\selftrain_e2e.py --keep for all five nodes; only the three process logs
rem   of each kept work folder are copied, and the folder (it holds throw-away keys) is deleted right after.
rem NO DOCKER, no host ports (everything on 127.0.0.1), no model download, no secrets.
rem Logs: D:\p2p-ai-ci\logs\st4-*. Done flag: logs\st4-done.txt.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python312;%USERPROFILE%\.cargo\bin;C:\Program Files\CMake\bin;C:\msys64\ucrt64\bin;C:\msys64\mingw64\bin;%LOCALAPPDATA%\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\st4-*.* 2>nul
powershell -NoProfile -Command "Get-Date -Format o" > logs\st4-start.txt
certutil -hashfile D:\p2p-ai-ci\st4-cf21b572.bundle SHA256 > logs\st4-hash.txt 2>&1
if exist st4 rmdir /s /q st4
git clone -q -b stmain st4-cf21b572.bundle st4 > logs\st4-clone.log 2>&1
if not exist st4\.git ( echo clone-failed > logs\st4-done.txt & exit /b 1 )
cd /d D:\p2p-ai-ci\st4
git rev-parse HEAD > ..\logs\st4-sha.txt
(go version & node --version & python --version & cargo --version & rustc --version & cmake --version & ninja --version & where g++) > ..\logs\st4-env.log 2>&1

rem ---- Python node: the st1 venv (cryptography + pytest), made again if it is gone
cd /d D:\p2p-ai-ci
if not exist st1venv\Scripts\python.exe (
  python -m venv st1venv > logs\st4-venv.log 2>&1
  st1venv\Scripts\python -m pip install -q -r st4\P2P-AI-Nodes\Python\requirements.txt pytest >> logs\st4-venv.log 2>&1
)
st1venv\Scripts\python -m pip freeze >> logs\st4-venv.log 2>&1
cd /d D:\p2p-ai-ci\st4\P2P-AI-Nodes\Python
D:\p2p-ai-ci\st1venv\Scripts\python -m pytest -q tests > ..\..\..\logs\st4-node-python.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st4-node-python.log

rem ---- Rust node, exact Cargo.lock versions
cd /d D:\p2p-ai-ci\st4\P2P-AI-Nodes\Rust
cargo test --locked > ..\..\..\logs\st4-node-rust.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st4-node-rust.log

rem ---- C++ node: configure (CMake checks each download against its SHA-256 pin), build, all tests
cd /d D:\p2p-ai-ci
if exist st4cpp rmdir /s /q st4cpp
set "CPPOK=0"
cmake -S st4\P2P-AI-Nodes\CPP -B st4cpp -G Ninja -DCMAKE_BUILD_TYPE=Release > logs\st4-node-cpp.log 2>&1
cmake --build st4cpp >> logs\st4-node-cpp.log 2>&1
echo build-rc=!ERRORLEVEL! >> logs\st4-node-cpp.log
if exist st4cpp\p2pnode.exe set "CPPOK=1"
set P2P_NODE_GPU_PROBE=0
if exist st4cpp\p2pnode_tests.exe st4cpp\p2pnode_tests.exe >> logs\st4-node-cpp.log 2>&1
echo rc=!ERRORLEVEL! >> logs\st4-node-cpp.log
set P2P_NODE_GPU_PROBE=

rem ---- TypeScript node: the locked development packages (the compiler the end to end uses)
cd /d D:\p2p-ai-ci\st4\P2P-AI-Nodes\TypeScript
call npm ci --no-audit --no-fund > ..\..\..\logs\st4-ts-ci.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st4-ts-ci.log

rem ---- the end to end per node (about 80-120 s each)
cd /d D:\p2p-ai-ci\st4
for %%N in (go python typescript rust cpp) do (
  set "EXTRA="
  set "RUN=1"
  if "%%N"=="cpp" set "EXTRA=--cpp-bin D:\p2p-ai-ci\st4cpp\p2pnode.exe"
  if "%%N"=="cpp" if not "!CPPOK!"=="1" set "RUN=0"
  if "!RUN!"=="0" (
    echo skipped: no C++ build, see st4-node-cpp.log > ..\logs\st4-e2e-cpp.log
  ) else (
    D:\p2p-ai-ci\st1venv\Scripts\python scripts\selftrain_e2e.py --node %%N --keep !EXTRA! > ..\logs\st4-e2e-%%N.log 2>&1
    echo rc=!ERRORLEVEL! >> ..\logs\st4-e2e-%%N.log
    rem SECURITY: the kept work folder holds this run's throw-away keys: copy only the three process logs, then delete it.
    for /f "tokens=4*" %%W in ('findstr /b /c:"work folder kept: " ..\logs\st4-e2e-%%N.log') do (
      for %%L in (gateway node mock-ollama) do if exist "%%W\%%L.log" copy /y "%%W\%%L.log" ..\logs\st4-e2e-%%N-%%L.log > nul
      rmdir /s /q "%%W"
    )
  )
)
cd /d D:\p2p-ai-ci
powershell -NoProfile -Command "Get-Date -Format o" > logs\st4-done.txt
