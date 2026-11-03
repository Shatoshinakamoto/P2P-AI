# e2e-matrix.ps1 - real end-to-end matrix: <gateway language> x <node language> through the node bridge to local Ollama.
# Usage: pwsh scripts/e2e-matrix.ps1 [-Gateways go,rust,python,ts] [-Nodes python,ts,go,rust,cpp] [-Model granite4:3b]
# Requires: built toolchains (see scripts/README.md), a running Ollama with $Model installed.
# SECURITY: all secrets below are throw-away, generated per run, and only passed through process environment.
param(
    [string[]]$Gateways = @("python", "go", "rust", "ts"),
    [string[]]$Nodes = @("python", "ts", "go", "rust", "cpp"),
    [string]$Model = "granite4:3b",
    [int]$GatewayPort = 18080, [int]$BridgePort = 18090
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" + [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\.cargo\bin"
$work = Join-Path $env:TEMP ("p2p-e2e-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force $work | Out-Null
function Rand { -join ((48..57 + 97..102) | Get-Random -Count 32 | ForEach-Object { [char]$_ }) }
$admin = "admin-" + (Rand); $enroll = "enroll-" + (Rand); $sign = "sign-" + (Rand)

# keep the model resident so nodes report it as loaded (bridge advertises loaded models)
Invoke-RestMethod http://127.0.0.1:11434/api/generate -Method Post -Body (@{ model = $Model; prompt = ""; keep_alive = -1; stream = $false } | ConvertTo-Json) | Out-Null

function Build-Gateway($lang) {
    switch ($lang) {
        "go" { Push-Location "$root\P2P-AI-Gateways\Go"; go build -o "$work\gw-go.exe" ./cmd/gateway; Pop-Location }
        "rust" { cargo build --release --manifest-path "$root\P2P-AI-Gateways\Rust\Cargo.toml" | Out-Null }
        "ts" { Push-Location "$root\P2P-AI-Gateways\TypeScript"; npm ci --silent | Out-Null; npm run build --silent | Out-Null; Pop-Location }
    }
}
function Build-Node($lang) {
    switch ($lang) {
        "go" { Push-Location "$root\P2P-AI-Nodes\Go"; go build -o "$work\node-go.exe" ./cmd/p2pnode; Pop-Location }
        "rust" { cargo build --release --manifest-path "$root\P2P-AI-Nodes\Rust\Cargo.toml" | Out-Null }
        "ts" { Push-Location "$root\P2P-AI-Nodes\TypeScript"; npm ci --silent | Out-Null; npm run build --silent | Out-Null; Pop-Location }
        "cpp" {
            cmake -S "$root\P2P-AI-Nodes\CPP" -B "$root\P2P-AI-Nodes\CPP\build" -G Ninja | Out-Null
            cmake --build "$root\P2P-AI-Nodes\CPP\build" | Out-Null
        }
    }
}
function Start-Gateway($lang) {
    $env:GATEWAY_LISTEN = "127.0.0.1:$GatewayPort"; $env:GATEWAY_ADMIN_KEY = $admin; $env:GATEWAY_ENROLL_TOKEN = $enroll
    $env:GATEWAY_SIGNING_KEY = $sign; $env:GATEWAY_HEARTBEAT_TIMEOUT_SEC = "30"
    $o = @{ PassThru = $true; WindowStyle = "Hidden"; RedirectStandardError = "$work\gw-$lang.err"; RedirectStandardOutput = "$work\gw-$lang.out" }
    switch ($lang) {
        "python" { Start-Process python -ArgumentList "-m", "p2p_gateway" -WorkingDirectory "$root\P2P-AI-Gateways\Python" @o }
        "go" { Start-Process "$work\gw-go.exe" @o }
        "rust" { Start-Process "$root\P2P-AI-Gateways\Rust\target\release\p2p-gateway.exe" @o }
        "ts" { Start-Process node -ArgumentList "dist/src/main.js" -WorkingDirectory "$root\P2P-AI-Gateways\TypeScript" @o }
    }
}
function Start-Node($lang, $cfg) {
    $o = @{ PassThru = $true; WindowStyle = "Hidden"; RedirectStandardError = "$work\node-$lang.err"; RedirectStandardOutput = "$work\node-$lang.out" }
    switch ($lang) {
        "python" { Start-Process python -ArgumentList "-m", "p2pnode", "--config", $cfg -WorkingDirectory "$root\P2P-AI-Nodes\Python" @o }
        "ts" { Start-Process node -ArgumentList "dist/src/cli.js", "--config", $cfg -WorkingDirectory "$root\P2P-AI-Nodes\TypeScript" @o }
        "go" { Start-Process "$work\node-go.exe" -ArgumentList "--config", $cfg @o }
        "rust" { Start-Process "$root\P2P-AI-Nodes\Rust\target\release\p2pnode.exe" -ArgumentList "--config", $cfg @o }
        "cpp" { Start-Process "$root\P2P-AI-Nodes\CPP\build\p2pnode.exe" -ArgumentList "--config", $cfg @o }
    }
}
function Wait-Http($url) {
    for ($i = 0; $i -lt 40; $i++) { try { Invoke-RestMethod $url -TimeoutSec 2 | Out-Null; return } catch { Start-Sleep -Milliseconds 500 } }
    throw "timeout waiting for $url"
}

$summary = @()
foreach ($gw in $Gateways) {
    Build-Gateway $gw
    foreach ($nd in $Nodes) {
        $procs = @(); $label = "gateway=$gw node=$nd"
        try {
            Remove-Item "$work\bridge.key" -ErrorAction SilentlyContinue
            $env:GATEWAY_ID_UNUSED = ""
            $procs += Start-Gateway $gw
            Wait-Http "http://127.0.0.1:$GatewayPort/health"
            $env:BRIDGE_LISTEN = "127.0.0.1:$BridgePort"; $env:BRIDGE_GATEWAY_URL = "http://127.0.0.1:$GatewayPort"
            $env:BRIDGE_ENROLL_TOKEN = $enroll; $env:BRIDGE_SIGNING_KEY = $sign; $env:BRIDGE_KEY_FILE = "$work\bridge.key"
            $env:BRIDGE_GATEWAY_ID = "p2p-gateway"
            $bp = Start-Process python -ArgumentList "-m", "p2p_nodebridge" -WorkingDirectory "$root\P2P-AI-Gateways\NodeBridge" -PassThru -WindowStyle Hidden `
                -RedirectStandardError "$work\bridge.err" -RedirectStandardOutput "$work\bridge.out"
            $procs += $bp
            Wait-Http "http://127.0.0.1:$BridgePort/health"
            $pub = (Get-Content "$work\bridge.err" | Select-String "gateway_public_key_hex=(\w+)").Matches[0].Groups[1].Value
            Build-Node $nd
            $key = "$work\node-$nd.key"; Remove-Item $key -ErrorAction SilentlyContinue
            $cfg = @{ node_name = "$nd-node"; gateway_url = "http://127.0.0.1:$BridgePort"; gateway_id = "p2p-gateway"; gateway_public_key_hex = $pub
                identity_key_file = $key; allowed_models = @($Model); heartbeat_interval_s = 0.5; status_listen = "127.0.0.1:18101"
                hardware = @{ cpu_cores = 8; ram_gb = 32; gpus = @() } } | ConvertTo-Json -Depth 5
            $cfgPath = "$work\node-$nd.json"; [IO.File]::WriteAllText($cfgPath, $cfg)
            $procs += Start-Node $nd $cfgPath
            Write-Host "=== $label"
            python "$root\scripts\e2e_check.py" --gateway "http://127.0.0.1:$GatewayPort" --admin-key $admin --model $Model
            $summary += "$(if ($LASTEXITCODE -eq 0) { 'PASS' } else { 'FAIL' })  $label"
        } catch { Write-Host "ERROR $label : $_"; $summary += "ERROR $label : $_" }
        finally { foreach ($p in $procs) { if ($p -and -not $p.HasExited) { Stop-Process -Id $p.Id -Force } }; Start-Sleep 1 }
    }
}
Write-Host "`n==== E2E MATRIX SUMMARY (logs: $work) ===="
$summary
if ($summary | Where-Object { $_ -notmatch '^PASS' }) { exit 1 }
