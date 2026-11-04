# Runs the real test command of every maintained component (Windows).
# Usage: scripts\test-all.ps1 [-E2e]   (-E2e also runs the gateway x node matrix; needs Ollama + a pulled model)
# SECURITY: no network listeners are opened unless -E2e is given; -E2e binds 127.0.0.1 only.
# The legacy p2p-ai-model-network\gateway is intentionally excluded: it does not compile
# (superseded by P2P-AI-Gateways\Go); see docs\production-readiness.md.
param([switch]$E2e, [switch]$AllGateways)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$venvScripts = Join-Path $root ".venv\Scripts"
if (Test-Path $venvScripts) { $env:Path = "$venvScripts;$env:Path" }
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") +
    ";" + [Environment]::GetEnvironmentVariable("Path", "User") +
    ";$env:USERPROFILE\.cargo\bin"

function Step($name, $dir, [scriptblock]$cmd) {
    Write-Host "==> $name"
    Push-Location (Join-Path $root $dir)
    try { & $cmd; if ($LASTEXITCODE -ne 0) { throw "FAILED: $name" } }
    finally { Pop-Location }
}

Step "Gateway Go"     "P2P-AI-Gateways\Go"     { go vet ./...; if ($LASTEXITCODE -eq 0) { go test ./... } }
Step "Gateway Rust"   "P2P-AI-Gateways\Rust"   { cargo test }
Step "Gateway Python" "P2P-AI-Gateways\Python" { python -m pytest -q }
Step "Gateway TS"     "P2P-AI-Gateways\TypeScript" { npm ci; if ($LASTEXITCODE -eq 0) { npm test } }
Step "NodeBridge"     "P2P-AI-Gateways\NodeBridge" { python -m pytest -q }
# Deterministic node tests: do not probe the host GPU (NVIDIA/AMD/WMI); mocked nvidia-smi/rocm-smi/WMI output is tested.
$env:P2P_NODE_GPU_PROBE = "0"
Step "Node Go"        "P2P-AI-Nodes\Go"        { go test ./... }
Step "Node Rust"      "P2P-AI-Nodes\Rust"      { cargo test }
Step "Node Python"    "P2P-AI-Nodes\Python"    { python -m pytest -q }
Step "Node TS"        "P2P-AI-Nodes\TypeScript" { npm ci; if ($LASTEXITCODE -eq 0) { npm test } }
Step "Node C++"       "P2P-AI-Nodes\CPP"       {
    cmake -S . -B build -G Ninja; if ($LASTEXITCODE -eq 0) { cmake --build build }
    if ($LASTEXITCODE -eq 0) { ctest --test-dir build --output-on-failure } }
# CMake is the supported runtime build on Windows/MinGW (the Makefile needs OpenSSL headers).
Step "Runtime C++"    "distributed-ai-model-network" {
    cmake -S . -B build-ci -G Ninja; if ($LASTEXITCODE -eq 0) { cmake --build build-ci }
    if ($LASTEXITCODE -eq 0) { ctest --test-dir build-ci --output-on-failure } }
Step "Web"            "p2p-ai-model-network\web" {
    npm ci; if ($LASTEXITCODE -eq 0) { npm run typecheck }
    if ($LASTEXITCODE -eq 0) { npm run lint }
    if ($LASTEXITCODE -eq 0) { npm test }
    if ($LASTEXITCODE -eq 0) { npm run build } }
Step "Worker Go"     "p2p-ai-model-network\worker" { go vet ./...; if ($LASTEXITCODE -eq 0) { go test ./... } }

if ($E2e) {
    Write-Host "==> Live Ollama E2E matrix (NodeBridge + real node -> Ollama)"
    $gatewaySet = if ($AllGateways) { "all" } else { "go" }
    & python (Join-Path $PSScriptRoot "e2e-matrix.py") --gateways $gatewaySet --nodes all
    if ($LASTEXITCODE -ne 0) { throw "FAILED: live Ollama E2E matrix" }
}
Write-Host "All component tests passed."
