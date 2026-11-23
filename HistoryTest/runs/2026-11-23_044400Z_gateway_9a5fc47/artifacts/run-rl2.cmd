@echo off
rem TEST HARNESS ONLY. rl2: Go gateway suite on the PC, branch claude/project-thread-2jylpu at b5f07f52 plus the
rem unpushed commits in rl2.bundle (replica relay + config schema fix). Then the real-Redis tests against a
rem throwaway Redis container bound to 127.0.0.1 only (removed afterwards). No secrets, no GitHub Actions.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\Git\cmd;C:\Program Files\Docker\Docker\resources\bin;C:\Windows\System32;C:\Windows"
cd /d D:\p2p-ai-ci
del logs\rl2-*.* 2>nul
if exist rl2 rmdir /s /q rl2
certutil -hashfile rl2.bundle SHA256 > logs\rl2-bundle-sha.txt 2>&1
git clone -q --depth 1 -b claude/project-thread-2jylpu https://github.com/Shatoshinakamoto/P2P-AI.git rl2 > logs\rl2-clone.log 2>&1
if not exist rl2\.git ( echo clone-failed > logs\rl2-done.txt & exit /b 1 )
git -C rl2 fetch -q D:\p2p-ai-ci\rl2.bundle claude/project-thread-2jylpu >> logs\rl2-clone.log 2>&1
git -C rl2 checkout -q FETCH_HEAD >> logs\rl2-clone.log 2>&1
git -C rl2 rev-parse HEAD > logs\rl2-sha.txt
go version > logs\rl2-env.log 2>&1
git --version >> logs\rl2-env.log 2>&1
cd /d D:\p2p-ai-ci\rl2\P2P-AI-Gateways\Go
go test -count=1 ./... > D:\p2p-ai-ci\logs\rl2-go-test.log 2>&1
echo rc=%ERRORLEVEL% >> D:\p2p-ai-ci\logs\rl2-go-test.log
docker version --format "{{.Server.Version}}" >> D:\p2p-ai-ci\logs\rl2-env.log 2>&1
docker rm -f rl2-redis > nul 2>&1
docker run -d --rm --name rl2-redis -p 127.0.0.1:6391:6379 redis:7.4-alpine redis-server --save "" --appendonly no > D:\p2p-ai-ci\logs\rl2-redis.log 2>&1
docker image inspect redis:7.4-alpine --format "{{index .RepoDigests 0}}" >> D:\p2p-ai-ci\logs\rl2-redis.log 2>&1
ping -n 4 127.0.0.1 > nul
set "P2P_TEST_REDIS_URL=redis://127.0.0.1:6391/0"
go test -count=1 -v -run "RealRedis" ./internal/gateway/ > D:\p2p-ai-ci\logs\rl2-go-realredis.log 2>&1
echo rc=%ERRORLEVEL% >> D:\p2p-ai-ci\logs\rl2-go-realredis.log
docker rm -f rl2-redis >> D:\p2p-ai-ci\logs\rl2-redis.log 2>&1
echo done > D:\p2p-ai-ci\logs\rl2-done.txt
