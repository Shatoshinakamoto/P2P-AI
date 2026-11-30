@echo off
rem wb9-setup.cmd - re-runs p2p-winbox-codex --setup (adds P2P-AI's network block; one administrator prompt),
rem then checks what a sandboxed job can reach (wb8_net.py). Run as the normal user; accept the prompt.
rem Output: D:\p2p-ai-ci\winbox\wb9\setup.log and wb9\net.json
setlocal
set ROOT=D:\p2p-ai-ci\winbox\wb9
if not exist "%ROOT%" mkdir "%ROOT%"
set EXE=D:\p2p-ai-ci\winbox\wb1\target\release\p2p-winbox-codex.exe
echo === setup > "%ROOT%\setup.log"
"%EXE%" --setup >> "%ROOT%\setup.log" 2>&1
echo setup exit %ERRORLEVEL% >> "%ROOT%\setup.log"
echo === check >> "%ROOT%\setup.log"
"%EXE%" --check >> "%ROOT%\setup.log" 2>&1
echo === network >> "%ROOT%\setup.log"
"C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python314\python.exe" -I D:\p2p-ai-ci\winbox\wb8_net.py "%EXE%" "%ROOT%\net.json" >> "%ROOT%\setup.log" 2>&1
echo DONE >> "%ROOT%\setup.log"
echo.
echo Finished. You can close this window.
