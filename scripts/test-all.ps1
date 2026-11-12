# Runs the real test command of every maintained component (Windows).
# Usage: scripts\test-all.ps1 [-E2e]   (-E2e also runs the gateway x node matrix; needs Ollama + a pulled model)
# SECURITY: no network listeners are opened unless -E2e is given; -E2e binds 127.0.0.1 only.
# The legacy p2p-ai-model-network gateway (never compiled) was removed on 2026-11-08;
# P2P-AI-Gateways\Go replaces it.
param([switch]$E2e)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$winLibBin = Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe\mingw64\bin"
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") +
    ";" + [Environment]::GetEnvironmentVariable("Path", "User") +
    ";$env:USERPROFILE\.cargo\bin"
if (Test-Path $winLibBin) { $env:Path += ";$winLibBin" }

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
# Same requests against all four gateways on 127.0.0.1 with a mock node (docs/commands/gateway-conformance.md).
Step "Gateway conformance" "P2P-AI-Gateways\conformance" { python -m unittest test_run.py; if ($LASTEXITCODE -eq 0) { python run.py } }
Step "NodeBridge"     "P2P-AI-Gateways\NodeBridge" { python -m pytest -q }
# Deterministic node tests: do not probe the host GPU (NVIDIA/AMD/WMI); mocked nvidia-smi/rocm-smi/WMI output is tested.
$env:P2P_NODE_GPU_PROBE = "0"
Step "Node Go"        "P2P-AI-Nodes\Go"        { go test ./... }
# Go client library and the p2pai CLI (docs/features/client-sdk-go.md); fake gateways on 127.0.0.1 only.
Step "Clients Go"     "P2P-AI-Clients\Go"      { go vet ./...; if ($LASTEXITCODE -eq 0) { go test ./... } }
Step "Clients TS"     "P2P-AI-Clients\TypeScript" { npm ci; if ($LASTEXITCODE -eq 0) { npm test } }
Step "Clients Python" "P2P-AI-Clients\Python"  { python -m unittest discover -s tests }
Step "Node Rust"      "P2P-AI-Nodes\Rust"      { cargo test }
Step "Node Python"    "P2P-AI-Nodes\Python"    { python -m pytest -q }
Step "Node TS"        "P2P-AI-Nodes\TypeScript" { npm ci; if ($LASTEXITCODE -eq 0) { npm test } }
Step "Node C++"       "P2P-AI-Nodes\CPP"       {
    cmake -S . -B build -G Ninja; if ($LASTEXITCODE -eq 0) { cmake --build build }
    if ($LASTEXITCODE -eq 0) { ctest --test-dir build --output-on-failure } }
# CMake is the supported runtime build on Windows/MinGW (the Makefile needs OpenSSL headers).
Step "Runtime C++"    "P2P-AI-Distributed\CPP" {
    cmake -S . -B build-ci -G Ninja; if ($LASTEXITCODE -eq 0) { cmake --build build-ci }
    if ($LASTEXITCODE -eq 0) { ctest --test-dir build-ci --output-on-failure } }
Step "Web"            "P2P-AI-Web\TypeScript" {
    npm ci; if ($LASTEXITCODE -eq 0) { npm run typecheck }
    if ($LASTEXITCODE -eq 0) { npm run lint }
    if ($LASTEXITCODE -eq 0) { npm test }
    if ($LASTEXITCODE -eq 0) { npm run build } }

if ($E2e) {
    Write-Host "==> E2E matrix"
    & powershell -NoProfile -File (Join-Path $PSScriptRoot "e2e-matrix.ps1")
    if ($LASTEXITCODE -ne 0) { throw "FAILED: e2e matrix" }
    Write-Host "==> E2E tiers + web live (Playwright)"
    & powershell -NoProfile -File (Join-Path $PSScriptRoot "e2e-tiers.ps1") -Gateways python,go -Web
    if ($LASTEXITCODE -ne 0) { throw "FAILED: e2e tiers/web" }
}
Write-Host "All component tests passed."
