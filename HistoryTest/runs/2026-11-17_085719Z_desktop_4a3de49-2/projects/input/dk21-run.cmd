@echo off
rem dk21: live check of the desktop app (Models, Activity, Sign-ins and keys) against a real volunteer stack set up
rem from main 4a3de497 (D:\p2p-ai-ci\dk21\src\deploy\volunteer). Role both, one small model, the website with a placeholder admin e-mail.
setlocal EnableDelayedExpansion
cd /d D:\p2p-ai-ci
(
echo == date %DATE% %TIME%
certutil -hashfile dk21-src-4a3de497.tar.gz SHA256
if not exist dk21\src mkdir dk21\src
tar -xzf dk21-src-4a3de497.tar.gz -C dk21\src && echo extracted
cd /d D:\p2p-ai-ci\dk21\src\deploy\volunteer
"C:\Program Files\Git\bin\bash.exe" setup.sh --role both --models llama3.2:1b --website --website-admin-email [REDACTED:email]
echo setup-exit !ERRORLEVEL!
docker compose ps --format "{{.Service}} {{.State}} {{.Status}}"
echo dk21-setup-done
) > D:\p2p-ai-ci\logs\dk21-setup.txt 2>&1
call D:\p2p-ai-ci\dk21-build.cmd
