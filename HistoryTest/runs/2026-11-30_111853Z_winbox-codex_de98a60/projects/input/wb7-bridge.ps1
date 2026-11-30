# wb7-bridge.ps1 - TEST ONLY (normal user, no admin): checks the compose.windows-host.yml bridge path on Docker Desktop.
# A codex-elevated runner listens on 127.0.0.1 only; the p2pegress bridge container (socket mode, as in the overlay)
# carries a Unix socket to host.docker.internal:<port>; a client container with NO network and the node's group reads
# /v1/sandbox/info through the socket. Negative checks: a client with another group is refused by the socket's
# permissions, and the runner is not listening on any non-loopback address. Everything is removed at the end.
# Security: placeholder gateway key (random hex, not a real key), no secrets, fixed argument lists.
# Continue: docker writes progress to stderr, which PowerShell would turn into a terminating error.
$ErrorActionPreference = 'Continue'
$root = 'D:\p2p-ai-ci\winbox\wb7'
if (Test-Path $root) { Remove-Item -Recurse -Force $root }
New-Item -ItemType Directory $root | Out-Null
$log = "$root\bridge.log"
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $log -Append }
$port = 7411
$src = 'D:\p2p-ai-ci\winbox\wb6\src'
$results = @()
function Check($ok, $name) { $script:results += [pscustomobject]@{ok = [bool]$ok; name = $name }; L ("{0} {1}" -f $(if ($ok) { 'PASS' } else { 'FAIL' }), $name) }
$sb = $null
try {
  L 'build p2psandbox.exe'
  Push-Location "$src\P2P-AI-Nodes\Go"; go build -o "$root\p2psandbox.exe" ./cmd/p2psandbox 2>&1 | Out-File -Append $log; Pop-Location
  L 'build egress image'
  Copy-Item D:\p2p-ai-ci\winbox\Dockerfile.egress "$src\Dockerfile.egress.wb7"
  docker build -q -t p2p-ai/egress:wb7-test -f "$src\Dockerfile.egress.wb7" $src 2>&1 | Out-File -Append $log
  Check ($LASTEXITCODE -eq 0) 'egress image builds from deploy/Dockerfile.egress'

  # Runner: placeholder gateway key, user-only work root under LOCALAPPDATA.
  $work = Join-Path $env:LOCALAPPDATA ("P2P-AI\codex-bridge-" + [guid]::NewGuid().ToString('N').Substring(0, 8))
  New-Item -ItemType Directory $work | Out-Null
  $pub = "$root\gateway_public_key_hex"
  -join ((1..32) | ForEach-Object { '{0:x2}' -f (Get-Random -Max 256) }) | Set-Content -NoNewline $pub
  $env:P2P_SANDBOX_GATEWAY_ID = 'bridge-check'; $env:P2P_SANDBOX_GATEWAY_PUBKEY_FILE = $pub
  $env:P2P_SANDBOX_BACKEND = 'codex-elevated'; $env:P2P_SANDBOX_CODEX_HELPER = 'D:\p2p-ai-ci\winbox\wb1\target\release\p2p-winbox-codex.exe'
  $env:P2P_SANDBOX_WORK_DIR = $work; $env:P2P_SANDBOX_LISTEN = "127.0.0.1:$port"
  $sb = Start-Process -PassThru -WindowStyle Hidden "$root\p2psandbox.exe" -RedirectStandardError "$root\runner.err" -RedirectStandardOutput "$root\runner.out"
  $info = $null
  for ($i = 0; $i -lt 90 -and -not $info; $i++) { Start-Sleep 2; try { $info = Invoke-RestMethod "http://127.0.0.1:$port/v1/sandbox/info" -TimeoutSec 3 } catch {} }
  Check ($info -and $info.backend -eq 'codex-elevated') "runner up on 127.0.0.1:$port ($($info.isolation)/$($info.backend))"
  $listen = Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue
  Check (($listen | Where-Object { $_.LocalAddress -ne '127.0.0.1' }).Count -eq 0 -and $listen) 'runner listens on loopback only (nothing on the LAN)'

  # Bridge as in compose.windows-host.yml.
  docker volume create --driver local --opt type=tmpfs --opt device=tmpfs --opt "o=size=1m,uid=10008,gid=10001,mode=0750" wb7_sock | Out-Null
  docker network create wb7_out | Out-Null
  docker run -d --name wb7-bridge --user 10008:10001 --network wb7_out --cap-drop ALL --security-opt no-new-privileges:true --read-only `
    -e P2P_EGRESS_MODE=socket -e P2P_EGRESS_SOCKET=/run/p2p-windows-host/sandbox.sock -e "P2P_EGRESS_SOCKET_TARGET=host.docker.internal:$port" `
    -e P2P_EGRESS_MAX_CONNS=8 -e P2P_EGRESS_RATE_PER_MIN=120 -e P2P_EGRESS_IDLE_S=3900 -v wb7_sock:/run/p2p-windows-host p2p-ai/egress:wb7-test 2>&1 | Out-File -Append $log
  Start-Sleep 5
  docker logs wb7-bridge 2>&1 | Out-File -Append $log
  $state = docker inspect -f '{{.State.Running}}' wb7-bridge
  Check ($state -eq 'true') 'bridge container runs (target host.docker.internal accepted)'

  docker pull -q curlimages/curl:8.11.1 2>&1 | Out-File -Append $log
  # Node-like client: no network at all, the node's group, socket folder read-only.
  $out = docker run --rm --network none --user 10001:10001 --cap-drop ALL --read-only -v wb7_sock:/run/p2p-windows-host:ro curlimages/curl:8.11.1 `
    -sS --max-time 20 --unix-socket /run/p2p-windows-host/sandbox.sock http://runner/v1/sandbox/info 2>&1
  $out | Out-File -Append $log
  # Only the JSON line (docker may add pull progress on stderr).
  $j = $null; try { $j = (($out | ForEach-Object { "$_" }) -join '' -replace '^[^{]*', '') | ConvertFrom-Json } catch {}
  Check ($j -and $j.backend -eq 'codex-elevated' -and $j.isolation -eq 'host-os') 'no-network client reaches the host runner through the socket'

  $bad = docker run --rm --network none --user 10002:10002 --cap-drop ALL --read-only -v wb7_sock:/run/p2p-windows-host:ro curlimages/curl:8.11.1 `
    -sS --max-time 10 --unix-socket /run/p2p-windows-host/sandbox.sock http://runner/v1/sandbox/info 2>&1
  $bad | Out-File -Append $log
  Check ($LASTEXITCODE -ne 0) 'a client outside the node group is refused by the socket permissions'
} catch {
  L "ERROR $($_.Exception.Message)"
} finally {
  docker rm -f wb7-bridge 2>&1 | Out-Null; docker network rm wb7_out 2>&1 | Out-Null; docker volume rm wb7_sock 2>&1 | Out-Null
  if ($sb) { Stop-Process -Id $sb.Id -Force -ErrorAction SilentlyContinue }
  $results | ConvertTo-Json | Set-Content "$root\results.json"
  L ("SUMMARY {0}/{1} passed" -f ($results | Where-Object ok).Count, $results.Count)
  L 'DONE'
}
