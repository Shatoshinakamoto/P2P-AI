<#
.SYNOPSIS
    Real end-to-end matrix on Windows: the Go gateway x each node language, straight to local Ollama.
.DESCRIPTION
    Thin wrapper around scripts/e2e-matrix.py, which does the work on every OS. Since ADR-031 the Go gateway is the
    only gateway, and nodes attach to its own node port (GATEWAY_NODE_LISTEN); NodeBridge and the Python, TypeScript
    and Rust gateways were removed. Before, this file had its own PowerShell copy of the matrix.
.PARAMETER Nodes
    Node languages to test: any of python, ts, go, rust, cpp (default: all five).
.PARAMETER Model
    Ollama model that must already be pulled (default granite4:3b).
.PARAMETER OllamaUrl
    Local Ollama URL (default http://127.0.0.1:11434).
.EXAMPLE
    powershell -File scripts/e2e-matrix.ps1 -Nodes python,go -Model granite4:3b
.NOTES
    Security: every secret is generated per run by e2e-matrix.py and passed only through process environment or an
    owner-only temp file; everything binds 127.0.0.1. Python is started with -I (isolated mode) so a file in the
    current folder cannot shadow a standard module.
#>
param(
    [string[]]$Nodes = @("python", "ts", "go", "rust", "cpp"),
    [string]$Model = "granite4:3b",
    [string]$OllamaUrl = "http://127.0.0.1:11434"
)
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
# Pick up toolchains installed after this shell started (Go, cargo, cmake, node).
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" + [Environment]::GetEnvironmentVariable("Path", "User") + ";$env:USERPROFILE\.cargo\bin"
# SECURITY: fixed argument list, no Invoke-Expression; node names are validated again by the Python script.
& python -I (Join-Path $root "scripts\e2e-matrix.py") --gateways go --nodes ($Nodes -join ",") --model $Model --ollama-url $OllamaUrl
exit $LASTEXITCODE
