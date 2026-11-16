# TEST ONLY: ADR-026 phase 1 container test (deploy/compose.reach-test.yml). Throwaway keys in this folder.
$ErrorActionPreference = "Continue"
$env:REACH_TEST_DIR = "<ci>\reach1-t"
$env:REACH_TEST_ID = "d0bf708ab5d908e1eb9de655d69abcd954a8395d"
Set-Location <ci>\reach1
"== build"; docker compose -p reachtest -f deploy/compose.reach-test.yml build 2>&1 | Select-Object -Last 4
"== up"; docker compose -p reachtest -f deploy/compose.reach-test.yml up -d 2>&1 | Select-Object -Last 6
Start-Sleep -Seconds 6
"== images"; docker image inspect p2p-ai/reach:dev --format "reach user={{.Config.User}} size={{.Size}}"
"== version"; docker run --rm p2p-ai/reach:dev version
"== curl through egress, relay and tunnel (verified TLS to the relay name)"
curl.exe -sv --max-time 15 --cacert <ci>\reach1-t\relay.pem -x http://127.0.0.1:13128 "https://$($env:REACH_TEST_ID).reach.p2p-ai.invalid:8090/" 2>&1 | Select-String -Pattern "CONNECT|HTTP/1.1 200|SSL connection|certificate verif|subjectAltName|Empty reply|curl:|issuer|schannel"
"== negative: another relay name through egress (must be refused)"
curl.exe -s -o NUL -w "%{http_code}`n" --max-time 10 -x http://127.0.0.1:13128 "https://0123456789abcdef0123456789abcdef01234567.reach.p2p-ai.invalid:8090/" 2>&1
"== negative: wrong CA (must fail TLS)"
curl.exe -s -o NUL --max-time 10 -x http://127.0.0.1:13128 "https://$($env:REACH_TEST_ID).reach.p2p-ai.invalid:8090/" 2>&1; "curl exit $LASTEXITCODE"
"== logs"; docker compose -p reachtest -f deploy/compose.reach-test.yml logs --no-color relay gw-agent egress 2>&1 | Select-Object -Last 30
"== down"; docker compose -p reachtest -f deploy/compose.reach-test.yml down -v 2>&1 | Select-Object -Last 2
