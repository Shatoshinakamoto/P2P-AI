# e2e-tiers.ps1 - live 3-tier routing + 4th (distributed) cluster + compression + final-synthesis e2e.
# Usage: powershell -File scripts/e2e-tiers.ps1 [-Gateways python,go] [-NodeLangs python,go,python,go] [-Model granite4:3b]
# NodeLangs order = edge, mid, apex, distributed. Needs built toolchains and a running Ollama with $Model.
# SECURITY: throw-away random secrets passed via process environment only; everything binds 127.0.0.1.
param(
    [string[]]$Gateways = @("python", "go"),
    [string[]]$NodeLangs = @("python", "go", "python", "go"),
    [string]$Model = "granite4:3b",
    [switch]$Web,
    [int]$GatewayPort = 18180, [int]$BridgePort = 18190
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" + [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\.cargo\bin"
$work = Join-Path $env:TEMP ("p2p-tiers-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force $work | Out-Null
function Rand { -join ((48..57 + 97..102) | Get-Random -Count 32 | ForEach-Object { [char]$_ }) }
$admin = "admin-" + (Rand); $enroll = "enroll-" + (Rand); $sign = "sign-" + (Rand)
Invoke-RestMethod http://127.0.0.1:11434/api/generate -Method Post -Body (@{ model = $Model; prompt = ""; keep_alive = -1; stream = $false } | ConvertTo-Json) | Out-Null

function Wait-Http($url) {
    for ($i = 0; $i -lt 60; $i++) { try { Invoke-RestMethod $url -TimeoutSec 2 | Out-Null; return } catch { Start-Sleep -Milliseconds 500 } }
    throw "timeout waiting for $url"
}
Push-Location "$root\P2P-AI-Gateways\Go"; go build -o "$work\gw-go.exe" ./cmd/gateway; Pop-Location
Push-Location "$root\P2P-AI-Nodes\Go"; go build -o "$work\node-go.exe" ./cmd/p2pnode; Pop-Location

$roles = @(
    @{ name = "edge-node"; kind = "cpu"; vram = 0 }, @{ name = "mid-node"; kind = "gpu"; vram = 16 },
    @{ name = "apex-node"; kind = "gpu"; vram = 64 }, @{ name = "dist-node"; kind = "distributed"; vram = 0 })
$profiles = @{}; foreach ($r in $roles) { $profiles[$r.name] = @{ kind = $r.kind; vram_gb = $r.vram } }

$summary = @()
foreach ($gw in $Gateways) {
    $procs = @(); $label = "gateway=$gw nodes=$($NodeLangs -join ',')"
    try {
        $env:GATEWAY_LISTEN = "127.0.0.1:$GatewayPort"; $env:GATEWAY_ADMIN_KEY = $admin; $env:GATEWAY_ENROLL_TOKEN = $enroll
        $env:GATEWAY_SIGNING_KEY = $sign; $env:GATEWAY_HEARTBEAT_TIMEOUT_SEC = "30"
        $o = @{ PassThru = $true; WindowStyle = "Hidden"; RedirectStandardError = "$work\gw-$gw.err"; RedirectStandardOutput = "$work\gw-$gw.out" }
        if ($gw -eq "python") { $procs += Start-Process python -ArgumentList "-m", "p2p_gateway" -WorkingDirectory "$root\P2P-AI-Gateways\Python" @o }
        else { $procs += Start-Process "$work\gw-go.exe" @o }
        Wait-Http "http://127.0.0.1:$GatewayPort/health"
        $env:BRIDGE_LISTEN = "127.0.0.1:$BridgePort"; $env:BRIDGE_GATEWAY_URL = "http://127.0.0.1:$GatewayPort"
        $env:BRIDGE_ENROLL_TOKEN = $enroll; $env:BRIDGE_SIGNING_KEY = $sign; $env:BRIDGE_KEY_FILE = "$work\bridge.key"
        $env:BRIDGE_NODE_PROFILES = ($profiles | ConvertTo-Json -Compress)
        Remove-Item "$work\bridge.key" -ErrorAction SilentlyContinue
        $procs += Start-Process python -ArgumentList "-m", "p2p_nodebridge" -WorkingDirectory "$root\P2P-AI-Gateways\NodeBridge" -PassThru -WindowStyle Hidden `
            -RedirectStandardError "$work\bridge.err" -RedirectStandardOutput "$work\bridge.out"
        Wait-Http "http://127.0.0.1:$BridgePort/health"
        $pub = (Get-Content "$work\bridge.err" | Select-String "gateway_public_key_hex=(\w+)").Matches[0].Groups[1].Value
        for ($i = 0; $i -lt 4; $i++) {
            $lang = $NodeLangs[$i]; $role = $roles[$i]
            $key = "$work\$($role.name).key"
            $cfg = @{ node_name = $role.name; gateway_url = "http://127.0.0.1:$BridgePort"; gateway_id = "p2p-gateway"; gateway_public_key_hex = $pub
                identity_key_file = $key; allowed_models = @($Model); heartbeat_interval_s = 0.5; status_listen = "127.0.0.1:$(18300 + $i)"
                hardware = @{ cpu_cores = 8; ram_gb = 32; gpus = @() } } | ConvertTo-Json -Depth 5
            $cfgPath = "$work\$($role.name).json"; [IO.File]::WriteAllText($cfgPath, $cfg)
            $no = @{ PassThru = $true; WindowStyle = "Hidden"; RedirectStandardError = "$work\$($role.name).err"; RedirectStandardOutput = "$work\$($role.name).out" }
            switch ($lang) {
                "python" { $procs += Start-Process python -ArgumentList "-m", "p2pnode", "--config", $cfgPath -WorkingDirectory "$root\P2P-AI-Nodes\Python" @no }
                "go" { $procs += Start-Process "$work\node-go.exe" -ArgumentList "--config", $cfgPath @no }
                "ts" { $procs += Start-Process node -ArgumentList "dist/src/cli.js", "--config", $cfgPath -WorkingDirectory "$root\P2P-AI-Nodes\TypeScript" @no }
                "rust" { $procs += Start-Process "$root\P2P-AI-Nodes\Rust\target\release\p2pnode.exe" -ArgumentList "--config", $cfgPath @no }
                "cpp" { $procs += Start-Process "$root\P2P-AI-Nodes\CPP\build\p2pnode.exe" -ArgumentList "--config", $cfgPath @no }
            }
        }
        Start-Sleep 6
        if ($Web) {
            # Live web stack: the Next.js app in gateway mode (GATEWAY_URL) + Playwright against it.
            $svc = Invoke-RestMethod "http://127.0.0.1:$GatewayPort/v1/admin/keys" -Method Post -Headers @{ Authorization = "Bearer $admin" } `
                -ContentType "application/json" -Body (@{ name = "web-service"; role = "user"; monthly_token_cap = 5000000 } | ConvertTo-Json)
            $env:E2E_GATEWAY_URL = "http://127.0.0.1:$GatewayPort"; $env:E2E_GATEWAY_API_KEY = $svc.key
            $env:E2E_GATEWAY_ADMIN_KEY = $admin; $env:E2E_MODEL = $Model; $env:E2E_ROUTING_MODE = "tiered"
            Write-Host "=== $label (web)"
            Push-Location "$root\p2p-ai-model-network\web"
            npx playwright test tests/live/live.spec.ts
            $code = $LASTEXITCODE; Pop-Location
            $summary += "$(if ($code -eq 0) { 'PASS' } else { 'FAIL' })  web-live $label"
            continue
        }
        Write-Host "=== $label"
        python "$root\scripts\e2e_tiers.py" --gateway "http://127.0.0.1:$GatewayPort" --bridge "http://127.0.0.1:$BridgePort" --admin-key $admin --enroll-token $enroll --model $Model
        $summary += "$(if ($LASTEXITCODE -eq 0) { 'PASS' } else { 'FAIL' })  $label"
    } catch { Write-Host "ERROR $label : $_"; $summary += "ERROR $label : $_" }
    finally { foreach ($p in $procs) { if ($p -and -not $p.HasExited) { Stop-Process -Id $p.Id -Force } }; Start-Sleep 1 }
}
Write-Host "`n==== TIER E2E SUMMARY (logs: $work) ===="
$summary
if ($summary | Where-Object { $_ -notmatch '^PASS' }) { exit 1 }
