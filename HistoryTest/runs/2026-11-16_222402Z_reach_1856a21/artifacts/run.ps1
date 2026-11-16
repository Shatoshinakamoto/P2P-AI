# TEST ONLY: ADR-026 setup run. A real volunteer gateway set up with setup.sh --role gateway --relay, reached through a
# relay by name, TLS verified against the gateway's own CA. Throwaway relay certificate from reach1-t.
$ErrorActionPreference = "Continue"
$T = "<ci>\reach2-t"
Set-Location D:\p2p-ai-ci
if (-not (Test-Path reach2)) { git clone -q --depth 1 -b claude/project-thread-vldxj2 https://github.com/Shatoshinakamoto/P2P-AI.git reach2 2>&1 | Out-Null }
Set-Location reach2; git fetch -q origin claude/project-thread-vldxj2; git checkout -q FETCH_HEAD; "commit: $(git rev-parse --short HEAD)"
$bash = "C:\Program Files\Git\bin\bash.exe"
"== test network and relay"
docker network create reachnet 2>&1 | Out-Null
docker rm -f reach-test-relay 2>&1 | Out-Null
docker build -q -f deploy/Dockerfile.egress --target reach -t p2p-ai/reach:dev . 2>&1 | Select-Object -Last 1
docker build -q -f deploy/Dockerfile.egress -t p2p-ai/egress:dev . 2>&1 | Select-Object -Last 1
docker run -d --name reach-test-relay --network reachnet --network-alias relay.test --read-only --cap-drop ALL -v "<ci>/reach1-t:/t:ro" p2p-ai/reach:dev relay --listen :8443 --name relay.test --cert /t/relay.pem --key /t/relay.key | Out-Null
"== setup.sh --role gateway --relay (files only)"
Set-Location deploy\volunteer
& $bash -c "./setup.sh --role gateway --relay https://relay.test:8443 --no-start --no-probe --force 2>&1 | tail -n 4"
"setup exit $LASTEXITCODE"
$envtxt = Get-Content .env
$name = ($envtxt | Select-String '^P2P_REACH_NAME=').Line.Split('=')[1]
$vol = ($envtxt | Select-String '^P2P_REACH_KEY_VOLUME='[REDACTED:secret]'=')[1]
($envtxt | Select-String '^COMPOSE_FILE=|^P2P_REACH_RELAY=|^P2P_PUBLIC_HOST=').Line
"relay name ok: $($name -match '^[0-9a-f]{40}\.reach\.p2p-ai\.invalid$'); volume ok: $($vol -match '^p2p-reach-key-[0-9a-f]{8}$')"
"== certificate names"
docker run --rm -v "${PWD}\tls\server:/c:ro" --entrypoint sh p2p-ai/node:go -c "openssl x509 -in /c/tls.crt -noout -ext subjectAltName 2>/dev/null || head -1 /c/tls.crt" 2>&1 | Select-Object -Last 2
"== key volume (owner and mode inside)"
docker run --rm -v "${vol}:/k:ro" --entrypoint sh p2p-ai/node:go -c "stat -c '%u %a' /k/reach-key" 2>&1
"== start gateway + agent"
Copy-Item "$T\compose.zz-test.yml" .\compose.zz-test.yml -Force; $env:COMPOSE_FILE = (($envtxt | Select-String '^COMPOSE_FILE=').Line.Split('=')[1]) + ":compose.zz-test.yml"
$env:COMPOSE_PATH_SEPARATOR = ":"
docker compose up -d --build gateway reach-agent 2>&1 | Select-Object -Last 4
Start-Sleep -Seconds 15
docker compose ps --format "{{.Service}} {{.State}}" 2>&1
"== egress client on the test network"
docker rm -f reach-test-egress 2>&1 | Out-Null
docker run -d --name reach-test-egress --network reachnet --read-only --cap-drop ALL -p 127.0.0.1:13129:3128 -v "<ci>/reach1-t:/t:ro" -e P2P_EGRESS_MODE=gateway -e "P2P_EGRESS_GATEWAY_TARGETS=${name}:8090" -e P2P_EGRESS_REACH_RELAYS=https://relay.test:8443/ -e P2P_EGRESS_REACH_CA=/t/relay.pem --user 10006:10006 p2p-ai/egress:dev | Out-Null
Start-Sleep -Seconds 3
"== curl to the real gateway node port through egress and relay, verified with gateway/ca.pem"
curl.exe -sv --max-time 20 --ssl-no-revoke --cacert gateway\ca.pem -x http://127.0.0.1:13129 "https://${name}:8090/healthz" 2>&1 | Select-String -Pattern "HTTP/1.1 200 Connection|validated against|SSL/TLS handshake complete|^< HTTP|curl:|Empty reply" | Select-Object -First 8
"curl exit $LASTEXITCODE"
"== logs"
docker logs reach-test-relay 2>&1 | Select-Object -Last 5
docker compose logs --no-color reach-agent 2>&1 | Select-Object -Last 5
docker logs reach-test-egress 2>&1 | Select-Object -Last 3
"== cleanup"
docker rm -f reach-test-egress reach-test-relay 2>&1 | Out-Null
docker compose down -v 2>&1 | Select-Object -Last 2
docker network rm reachnet 2>&1 | Out-Null; Remove-Item .\compose.zz-test.yml -Force

