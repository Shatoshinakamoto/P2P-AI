param([ValidateSet("up", "down")][string]$Action = "up")
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw "Docker is required; install Docker Desktop or Docker Engine." }
    docker compose version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose v2 is required." }
    if ([string]::IsNullOrWhiteSpace($env:POSTGRES_PASSWORD)) {
        $secretDirectory = Join-Path $env:LOCALAPPDATA "P2P-AI"
        $secretFile = Join-Path $secretDirectory "dev-postgres-password"
        New-Item -ItemType Directory -Path $secretDirectory -Force | Out-Null
        if (-not (Test-Path $secretFile)) {
            $bytes = New-Object byte[] 24
            $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
            try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
            [IO.File]::WriteAllText($secretFile, [BitConverter]::ToString($bytes).Replace("-", "").ToLowerInvariant())
        }
        $env:POSTGRES_PASSWORD = [IO.File]::ReadAllText($secretFile).Trim()
    }
    if ($Action -eq "up") {
        docker compose up --build --wait --remove-orphans
        if ($LASTEXITCODE -ne 0) { throw "Docker Compose failed to start healthy services (exit $LASTEXITCODE)." }
        docker compose --profile init run --rm ollama-model-init
    } else {
        docker compose down --remove-orphans
    }
    if ($LASTEXITCODE -ne 0) { throw "docker compose $Action failed (exit $LASTEXITCODE)." }
}
finally { Pop-Location }
