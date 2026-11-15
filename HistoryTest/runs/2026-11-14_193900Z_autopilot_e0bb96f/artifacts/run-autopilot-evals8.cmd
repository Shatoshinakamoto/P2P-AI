@echo off
setlocal EnableDelayedExpansion
rem TEST HARNESS ONLY. Autopilot EVAL ROUND 8 on main e0bb96f: EXPERIENCE-HINTS A/B (B arm; round 7 on 13f8b01 is the A arm with hints off). GATEWAY_EXPERIENCE and GATEWAY_EXPERIENCE_HINTS on. Seed: calc off_by_one two_bugs lru_cache intervals once (fills the store); then two_files slugify inventory csv_line config_merge twice each, as in round 7. Results: logs\ev8-<task>-r<n>.log and logs\ev8-summary.txt; INFO run lines count experience_hint.
rem Real Ollama in docker (compose.ollama.yml), real node + sandbox, real agent run. SMOKE_AUTO_APPROVE=1 approves changes without a person (throw-away stack).
rem START ONLY WHEN NO OTHER DOCKER RUN IS ACTIVE. Optional: run-autopilot-e2e.cmd <model> (default qwen2.5-coder:7b). CPU-only: up to 1 hour per task, 5 tasks. Logs in logs\ap-*. No secrets.
set "PATH=C:\Program Files\Go\bin;C:\Program Files\nodejs;C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Docker\Docker\resources\bin;C:\Users\[REDACTED:username]\AppData\Local\GitHubDesktop\app-3.6.10\resources\app\git\cmd;%PATH%"
set "AP_MODEL=%~1"
if "%AP_MODEL%"=="" set "AP_MODEL=qwen2.5-coder:7b"
cd /d D:\p2p-ai-ci
if not exist logs mkdir logs
del logs\ap-*.* 2>nul
del logs\ev8-*.* 2>nul
if exist ap rmdir /s /q ap
git clone -q -b apev8 apev8-e0bb96f.bundle ap > logs\ap-clone.log 2>&1
if not exist ap\.git ( echo clone-failed > logs\ap-done.txt & exit /b 1 )
cd ap
git rev-parse HEAD > ..\logs\ap-sha.txt
python deploy\generate_env.py > ..\logs\ap-env.log 2>&1
set NODE_LANG=go
set GATEWAY_NODE_REQUIRE_APPROVAL=false
set GATEWAY_EXEC=all
set GATEWAY_WORKSPACE_SYNC=true
set GATEWAY_WORKSPACE_TOOLS=true
set GATEWAY_AGENT_RUNS=true
set GATEWAY_AUTO_IMPROVE=true
set GATEWAY_AUTOPILOT=true
rem EXPERIMENTAL Auto-approve: the test stack has no web UI, so the gateway approves the mission's writes (throw-away stack only).
set GATEWAY_AUTOPILOT_AUTO_APPROVE=true
rem Workspace file tools on the Go node (read_file/write_file); without it they fail with tools_unsupported.
set P2P_NODE_MCP_NODE_PATH=/usr/local/bin/node
set P2P_NODE_SANDBOX_SOCKET=/run/p2p-sandbox/sandbox.sock
set SANDBOX_TOOLKIT=dev-core-debian12
set P2P_OLLAMA_MEM_GB=24
set P2P_MODEL=%AP_MODEL%
set P2P_NODE_RAM_GB=48
set SMOKE_REQUIRE_REAL=1
rem Evidence for the node model: the effective compose config and any leftover ap-e2e containers (logs\ap-config.log).
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox config > ..\logs\ap-config.log 2>&1
findstr /i "P2P_NODE_MODELS P2P_MODEL SMOKE_MODEL" ..\logs\ap-config.log > ..\logs\ap-models.log
docker ps -a --filter "name=ap-e2e" --format "{{.Names}} {{.Status}}" >> ..\logs\ap-models.log 2>&1
set "P2P_NODE_MODELS="
rem Bundled Ollama: start it, pull the model with the one-shot job (only step with internet), warm it with a 32k context.
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env up -d --build --wait ollama > ..\logs\ap-ollama.log 2>&1
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile init run --rm ollama-pull > ..\logs\ap-pull.log 2>&1
echo pull=%ERRORLEVEL% >> ..\logs\ap-pull.log
rem Warm-up is BOUNDED (900 s): CPU-only inference of a 7b model is slow (minutes per answer), and an unbounded call hung for an hour.
rem On timeout the call is killed and the run goes on; the node loads the model on the first agent call. Expect a long run (1-3 h on CPU).
powershell -NoProfile -Command "$p = Start-Process -FilePath docker -ArgumentList 'compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env exec -T ollama ollama run --keepalive 2h %AP_MODEL% hi' -NoNewWindow -PassThru -RedirectStandardOutput ..\logs\ap-warm.log -RedirectStandardError ..\logs\ap-warm.err; if (-not $p.WaitForExit(900000)) { $p.Kill(); 'WARM-UP TIMED OUT after 900 s (CPU inference is slow); continuing, the first agent call loads the model' | Out-File -Append ..\logs\ap-warm.log; exit 124 }; exit $p.ExitCode"
echo warm=%ERRORLEVEL% >> ..\logs\ap-warm.log
set SMOKE_AUTO_APPROVE=1
rem CPU-only inference is slow: allow the mission 2 hours (default 30 min).
set SMOKE_AP_TIMEOUT_S=3600
set SMOKE_SKIP_IMPROVE=1
rem B arm of the A/B: experience store and hints on (both default off).
set GATEWAY_EXPERIENCE=true
set GATEWAY_EXPERIENCE_HINTS=true
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox up --build --force-recreate --remove-orphans --wait --wait-timeout 300 > ..\logs\ap-up.log 2>&1
echo up=%ERRORLEVEL% >> ..\logs\ap-up.log
rem Seed phase (r0): the tasks that usually pass, so the store holds recipes with at least 2 passes.
for %%t in (calc off_by_one two_bugs lru_cache intervals) do (
    docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox --profile autopilot run --rm --build -e SMOKE_FIXTURE=%%t -e SMOKE_SKIP_IMPROVE=1 autopilot-e2e > ..\logs\ev8-%%t-r0.log 2>&1
    echo %%t r0 rc=!ERRORLEVEL! >> ..\logs\ev8-summary.txt
    findstr /c:"\"passed\"" /c:"\"cycles\"" /c:"\"seconds\"" /c:"INFO plans" /c:"INFO rollback" /c:"INFO environment" /c:"INFO run" /c:"FAIL" ..\logs\ev8-%%t-r0.log >> ..\logs\ev8-summary.txt
)
rem Measured phase: the five weak tasks twice each, as in round 7.
for %%r in (1 2) do (
  for %%t in (two_files slugify inventory csv_line config_merge) do (
    docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox --profile autopilot run --rm --build -e SMOKE_FIXTURE=%%t -e SMOKE_SKIP_IMPROVE=1 autopilot-e2e > ..\logs\ev8-%%t-r%%r.log 2>&1
    echo %%t r%%r rc=!ERRORLEVEL! >> ..\logs\ev8-summary.txt
    findstr /c:"\"passed\"" /c:"\"cycles\"" /c:"\"seconds\"" /c:"INFO plans" /c:"INFO rollback" /c:"INFO environment" /c:"INFO run" /c:"FAIL" ..\logs\ev8-%%t-r%%r.log >> ..\logs\ev8-summary.txt
  )
)
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox logs gateway node > ..\logs\ap-stack.log 2>&1
docker compose -p ap-e2e -f deploy\compose.yml -f deploy\compose.ollama.yml -f D:\p2p-ai-ci\noports.yml --env-file deploy\.env --profile sandbox --profile autopilot down --volumes --remove-orphans >> ..\logs\ap-stack.log 2>&1
echo done > ..\logs\ap-done.txt
