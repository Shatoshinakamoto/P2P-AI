@echo off
cd /d D:\p2p-ai-ci\dk22\src\deploy\volunteer
(docker compose -p p2p-volunteer down & echo down-exit %ERRORLEVEL% & docker ps --format "{{.Names}}") > D:\p2p-ai-ci\logs\dk22-down.txt 2>&1
