@echo off
rem TEST HARNESS ONLY. rl1: Go gateway test suite on the PC with gateway replicas phase 2 (replica relay).
rem Branch claude/project-thread-2jylpu at b5f07f52 plus the unpushed commit 53fa5d8d from rl1-53fa5d8.bundle.
rem No Docker, no secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci
del logs\rl1-*.* 2>nul
if exist rl1 rmdir /s /q rl1
certutil -hashfile rl1-53fa5d8.bundle SHA256 > logs\rl1-bundle-sha.txt 2>&1
git clone -q --depth 1 -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git rl1 > logs\rl1-clone.log 2>&1
if not exist rl1\.git ( echo clone-failed > logs\rl1-done.txt & exit /b 1 )
git -C rl1 fetch -q D:\p2p-ai-ci\rl1-53fa5d8.bundle claude/project-thread-2jylpu >> logs\rl1-clone.log 2>&1
git -C rl1 checkout -q FETCH_HEAD >> logs\rl1-clone.log 2>&1
git -C rl1 rev-parse HEAD > logs\rl1-sha.txt
go version > logs\rl1-env.log 2>&1
git --version >> logs\rl1-env.log 2>&1
cd /d D:\p2p-ai-ci\rl1\P2P-AI-Gateways\Go
go test -count=1 -v -run "ReplicaRelay|SharedNode|SharedApprovals" ./internal/gateway/ > D:\p2p-ai-ci\logs\rl1-go-focus.log 2>&1
echo rc=%ERRORLEVEL% >> D:\p2p-ai-ci\logs\rl1-go-focus.log
go test -count=1 ./... > D:\p2p-ai-ci\logs\rl1-go-test.log 2>&1
echo rc=%ERRORLEVEL% >> D:\p2p-ai-ci\logs\rl1-go-test.log
echo done > D:\p2p-ai-ci\logs\rl1-done.txt
