@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY. Round 46 (bundle rd46.bundle, branch tkr46 = PR 474 e449bea5): test_manager_control.py x10 and the full Python node suite on Windows. No Docker. Runs while Autopilot evals use the CPU (same conditions as rd45).
set "PATH=C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Git\bin;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci
del logs\rd46-*.* 2>nul
if exist rd46 rmdir /s /q rd46
git clone -q -b tkr46 rd46.bundle rd46 > logs\rd46-clone.log 2>&1
if not exist rd46\.git ( echo clone-failed > logs\rd46-done.txt & exit /b 1 )
git -C rd46 rev-parse HEAD > logs\rd46-sha.txt
python --version > logs\rd46-env.log 2>&1
cd /d D:\p2p-ai-ci\rd46\P2P-AI-Nodes\Python
python -m pip install --quiet pytest cryptography > D:\p2p-ai-ci\logs\rd46-pip.log 2>&1
for %%i in (1 2 3 4 5 6 7 8 9 10) do (
  python -m pytest -q tests\test_manager_control.py > D:\p2p-ai-ci\logs\rd46-mc-run%%i.log 2>&1
  echo rc=!ERRORLEVEL! >> D:\p2p-ai-ci\logs\rd46-mc-run%%i.log
)
python -m pytest -q tests > D:\p2p-ai-ci\logs\rd46-python.log 2>&1
echo rc=!ERRORLEVEL! >> D:\p2p-ai-ci\logs\rd46-python.log
echo done > D:\p2p-ai-ci\logs\rd46-done.txt
