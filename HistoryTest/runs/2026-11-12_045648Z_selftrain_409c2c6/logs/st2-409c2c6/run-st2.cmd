@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY (thread "Design idle-time network self-training"). Self-training batch st2 on main 409c2c6
rem (bundle st2-409c2c6.bundle): the native end to end of ADR-023 slice S2b on Windows with the script's Windows
rem fix (child environment with SYSTEMROOT, .exe names, SKIP for the POSIX mode check), for all five nodes.
rem Batch st1 (main a0f953a) already ran the unit tests; this one only builds what the end to end needs:
rem   npm ci for the TypeScript node, the C++ node binary (CMake + Ninja; the four SHA-256-pinned downloads),
rem   then scripts\selftrain_e2e.py --keep per node; the node, gateway and mock logs are copied into logs\ and the
rem   kept work folder (it holds the run's throw-away keys) is deleted right after.
rem NO DOCKER, no host ports (everything on 127.0.0.1), no model download, no secrets.
rem It waits for batch st1 (logs\st1-done.txt) for up to 10 hours, so the two never run at the same time.
rem The node reports idle only after 60 s without keyboard or mouse input on this PC (the rule under test).
rem Logs: D:\p2p-ai-ci\logs\st2-*. Done flag: logs\st2-done.txt.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;%LOCALAPPDATA%\Programs\Python\Python312;%USERPROFILE%\.cargo\bin;C:\Program Files\CMake\bin;C:\msys64\ucrt64\bin;C:\msys64\mingw64\bin;%LOCALAPPDATA%\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\st2-*.* 2>nul
powershell -NoProfile -Command "Get-Date -Format o" > logs\st2-queued.txt
set /a waited=0
:wait
if exist D:\p2p-ai-ci\logs\st1-done.txt goto go
if !waited! geq 600 goto go
timeout /t 60 /nobreak > nul
set /a waited+=1
goto wait
:go
echo waited !waited! min > logs\st2-start.txt
powershell -NoProfile -Command "Get-Date -Format o" >> logs\st2-start.txt
certutil -hashfile D:\p2p-ai-ci\st2-409c2c6.bundle SHA256 > logs\st2-hash.txt 2>&1
if exist st2 rmdir /s /q st2
git clone -q -b stmain st2-409c2c6.bundle st2 > logs\st2-clone.log 2>&1
if not exist st2\.git ( echo clone-failed > logs\st2-done.txt & exit /b 1 )
cd /d D:\p2p-ai-ci\st2
git rev-parse HEAD > ..\logs\st2-sha.txt
(go version & node --version & python --version & cargo --version & cmake --version & ninja --version & where g++) > ..\logs\st2-env.log 2>&1

rem ---- the venv from st1 (cryptography for the Python node); made again if st1 did not leave one
cd /d D:\p2p-ai-ci
if not exist st1venv\Scripts\python.exe (
  python -m venv st1venv > logs\st2-venv.log 2>&1
  st1venv\Scripts\python -m pip install -q -r st2\P2P-AI-Nodes\Python\requirements.txt >> logs\st2-venv.log 2>&1
)
st1venv\Scripts\python -m pip freeze >> logs\st2-venv.log 2>&1

rem ---- TypeScript node: the two locked development packages (the compiler the end to end uses)
cd /d D:\p2p-ai-ci\st2\P2P-AI-Nodes\TypeScript
call npm ci --no-audit --no-fund > ..\..\..\logs\st2-ts-ci.log 2>&1
echo rc=!ERRORLEVEL! >> ..\..\..\logs\st2-ts-ci.log

rem ---- C++ node binary from this commit (CMake checks each downloaded archive against its SHA-256 pin)
cd /d D:\p2p-ai-ci
if exist st2cpp rmdir /s /q st2cpp
set "CPPOK=0"
cmake -S st2\P2P-AI-Nodes\CPP -B st2cpp -G Ninja -DCMAKE_BUILD_TYPE=Release > logs\st2-cpp-build.log 2>&1
cmake --build st2cpp --target p2pnode >> logs\st2-cpp-build.log 2>&1
echo build-rc=!ERRORLEVEL! >> logs\st2-cpp-build.log
if exist st2cpp\p2pnode.exe set "CPPOK=1"

rem ---- the end to end per node (about 80-120 s each)
cd /d D:\p2p-ai-ci\st2
for %%N in (go python typescript rust cpp) do (
  set "EXTRA="
  set "RUN=1"
  if "%%N"=="cpp" set "EXTRA=--cpp-bin D:\p2p-ai-ci\st2cpp\p2pnode.exe"
  if "%%N"=="cpp" if not "!CPPOK!"=="1" set "RUN=0"
  if "!RUN!"=="0" (
    echo skipped: no C++ build, see st2-cpp-build.log > ..\logs\st2-e2e-cpp.log
  ) else (
    D:\p2p-ai-ci\st1venv\Scripts\python scripts\selftrain_e2e.py --node %%N --keep !EXTRA! > ..\logs\st2-e2e-%%N.log 2>&1
    echo rc=!ERRORLEVEL! >> ..\logs\st2-e2e-%%N.log
    rem SECURITY: the kept work folder holds this run's throw-away keys: copy only the three process logs, then delete it.
    for /f "tokens=4*" %%W in ('findstr /b /c:"work folder kept: " ..\logs\st2-e2e-%%N.log') do (
      for %%L in (gateway node mock-ollama) do if exist "%%W\%%L.log" copy /y "%%W\%%L.log" ..\logs\st2-e2e-%%N-%%L.log > nul
      rmdir /s /q "%%W"
    )
  )
)
cd /d D:\p2p-ai-ci
powershell -NoProfile -Command "Get-Date -Format o" > logs\st2-done.txt
