[CmdletBinding()]
param(
    [string[]]$Gateways = @("go"),
    [string[]]$Nodes = @("python", "ts", "go", "rust", "cpp"),
    [string]$Model = "granite4:3b",
    [string]$OllamaUrl = "http://127.0.0.1:11434",
    [int]$Timeout = 300
)
$ErrorActionPreference = "Stop"
$venvPython = Join-Path (Split-Path -Parent $PSScriptRoot) ".venv\Scripts\python.exe"
if (Test-Path $venvPython) {
    $python = $venvPython
} else {
    $pythonCommand = Get-Command python -ErrorAction SilentlyContinue
    if (-not $pythonCommand) { throw "Python 3 is required. Run scripts\p2p.py setup." }
    $python = $pythonCommand.Source
}
$runnerArgs = @(
    (Join-Path $PSScriptRoot "e2e-matrix.py"),
    "--gateways", ($Gateways -join ","),
    "--nodes", ($Nodes -join ","),
    "--model", $Model,
    "--ollama-url", $OllamaUrl,
    "--timeout", "$Timeout"
)
& $python @runnerArgs
exit $LASTEXITCODE
