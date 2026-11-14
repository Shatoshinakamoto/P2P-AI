@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY. Round 45 (bundle rd45.bundle, branch tkr45 = PR 472 665c19cf): Python node suite on Windows. No Docker.
set "PATH=C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Git\bin;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci
del logs\rd45-*.* 2>nul
if exist rd45 rmdir /s /q rd45
git clone -q -b tkr45 rd45.bundle rd45 > logs\rd45-clone.log 2>&1
if not exist rd45\.git ( echo clone-failed > logs\rd45-done.txt & exit /b 1 )
git -C rd45 rev-parse HEAD > logs\rd45-sha.txt
python --version > logs\rd45-env.log 2>&1
cd /d D:\p2p-ai-ci\rd45\P2P-AI-Nodes\Python
python -m pip install --quiet pytest cryptography > D:\p2p-ai-ci\logs\rd45-pip.log 2>&1
python tests\test_packaging_entry.py -v > D:\p2p-ai-ci\logs\rd45-packaging.log 2>&1
echo rc=!ERRORLEVEL! >> D:\p2p-ai-ci\logs\rd45-packaging.log
python -m pytest -q tests > D:\p2p-ai-ci\logs\rd45-python.log 2>&1
echo rc=!ERRORLEVEL! >> D:\p2p-ai-ci\logs\rd45-python.log
echo done > D:\p2p-ai-ci\logs\rd45-done.txt
