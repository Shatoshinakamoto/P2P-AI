@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY. rd45 follow-up: rerun tests\test_manager_control.py 5 times (one failure in the full run; the PC runs Autopilot evals at the same time). No Docker.
set "PATH=C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Git\bin;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci\rd45\P2P-AI-Nodes\Python
del D:\p2p-ai-ci\logs\rd45b-*.* 2>nul
for %%i in (1 2 3 4 5) do (
  python -m pytest -q tests\test_manager_control.py > D:\p2p-ai-ci\logs\rd45b-run%%i.log 2>&1
  echo rc=!ERRORLEVEL! >> D:\p2p-ai-ci\logs\rd45b-run%%i.log
)
echo done > D:\p2p-ai-ci\logs\rd45b-done.txt
