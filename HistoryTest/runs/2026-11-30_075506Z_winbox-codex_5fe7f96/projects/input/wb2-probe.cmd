@echo off
rem wb2-probe.cmd - runs wb_probe.py against the PC build of p2p-winbox-codex (normal user, no admin).
rem Arg 1 (optional): --elevated, after p2p-winbox-codex.exe --setup was accepted once.
setlocal
set BIN=D:\p2p-ai-ci\winbox\wb1\target\release
set OUT=D:\p2p-ai-ci\winbox\wb2-out%1
"C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python314\python.exe" -I D:\p2p-ai-ci\winbox\wb_probe.py %BIN% %OUT% %1 > D:\p2p-ai-ci\winbox\wb2%1.log 2>&1
echo exit %ERRORLEVEL% >> D:\p2p-ai-ci\winbox\wb2%1.log
