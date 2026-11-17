@echo off
cd /d D:\p2p-ai-ci\dk21\src\deploy\volunteer
(docker compose logs --no-color --since 15m gateway p2p-node & docker compose down & echo down-exit %ERRORLEVEL% & docker ps --format "{{.Names}}") > D:\p2p-ai-ci\logs\dk21-down.txt 2>&1
taskkill /im p2p-desktop.exe /f >/dev/null 2>&1
