@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY (thread "Design idle-time network self-training"). Batch st3 on main e8686af (bundle st3-e8686af.bundle):
rem the Windows run of the hardware tool time limit (#347) in the Rust and C++ nodes, which the cloud can only compile.
rem   Rust: cargo test --locked (all tests, tests\tools.rs has the Windows cases: cmd echo, ping stopped at the limit)
rem   C++: CMake + Ninja Release (the four SHA-256-pinned downloads), then p2pnode_tests.exe (tests\tool.cpp Windows cases)
rem NO DOCKER, no host ports, no model download, no secrets. It waits for batch st2 (logs\st2-done.txt) for up to
rem 11 hours, so the batches never overlap. Logs: D:\p2p-ai-ci\logs\st3-*. Done flag: logs\st3-done.txt.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python312;%USERPROFILE%\.cargo\bin;C:\Program Files\CMake\bin;C:\msys64\ucrt64\bin;C:\msys64\mingw64\bin;%LOCALAPPDATA%\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\st3-*.* 2>nul
powershell -NoProfile -Command "Get-Date -Format o" > logs\st3-queued.txt
set /a waited=0
:wait
if exist D:\p2p-ai-ci\logs\st2-done.txt goto go
if !waited! geq 660 goto go
timeout /t 60 /nobreak > nul
set /a waited+=1
goto wait
:go
echo waited !waited! min > logs\st3-start.txt
powershell -NoProfile -Command "Get-Date -Format o" >> logs\st3-start.txt
certutil -hashfile D:\p2p-ai-ci\st3-e8686af.bundle SHA256 > logs\st3-hash.txt 2>&1
if exist st3 rmdir /s /q st3
git clone -q -b stmain st3-e8686af.bundle st3 > logs\st3-clone.log 2>&1
if not exist st3\.git ( echo clone-failed > logs\st3-done.txt & exit /b 1 )
cd /d D:\p2p-ai-ci\st3
git rev-parse HEAD > ..\logs\st3-sha.txt
(cargo --version & rustc --version & cmake --version & ninja --version & where g++) > ..\logs\st3-env.log 2>&1

rem ---- Rust node, exact Cargo.lock versions
cd /d D:\p2p-ai-ci\st3\P2P-AI-Nodes\Rust
cargo test --locked > ..\..\..\logs\st3-node-rust.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st3-node-rust.log

rem ---- C++ node: configure (CMake checks each download against its SHA-256 pin), build, all tests
cd /d D:\p2p-ai-ci
if exist st3cpp rmdir /s /q st3cpp
cmake -S st3\P2P-AI-Nodes\CPP -B st3cpp -G Ninja -DCMAKE_BUILD_TYPE=Release > logs\st3-node-cpp.log 2>&1
cmake --build st3cpp >> logs\st3-node-cpp.log 2>&1
echo build-rc=!ERRORLEVEL! >> logs\st3-node-cpp.log
set P2P_NODE_GPU_PROBE=0
if exist st3cpp\p2pnode_tests.exe st3cpp\p2pnode_tests.exe >> logs\st3-node-cpp.log 2>&1
echo rc=!ERRORLEVEL! >> logs\st3-node-cpp.log
set P2P_NODE_GPU_PROBE=
powershell -NoProfile -Command "Get-Date -Format o" > logs\st3-done.txt
