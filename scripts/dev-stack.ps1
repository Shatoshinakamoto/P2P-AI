param([ValidateSet("up", "down")][string]$Action = "up")
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { throw "Docker is required; install Docker Desktop or Docker Engine." }
    docker compose version | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "Docker Compose v2 is required." }
    # Load-DevSecret: use the env var if set, otherwise a per-user file holding a
    # CSPRNG value created once. SECURITY: secrets never live in the repo or the
    # compose file (CWE-798); RandomNumberGenerator is a CSPRNG; 48 hex chars
    # meets the gateway's 16-char minimum.
    function Load-DevSecret([string]$Name, [string]$FileName) {
        if (-not [string]::IsNullOrWhiteSpace([Environment]::GetEnvironmentVariable($Name))) { return }
        $secretDirectory = Join-Path $env:LOCALAPPDATA "P2P-AI"
        $secretFile = Join-Path $secretDirectory $FileName
        New-Item -ItemType Directory -Path $secretDirectory -Force | Out-Null
        if (-not (Test-Path $secretFile)) {
            $bytes = New-Object byte[] 24
            $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
            try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
            [IO.File]::WriteAllText($secretFile, [BitConverter]::ToString($bytes).Replace("-", "").ToLowerInvariant())
        }
        [Environment]::SetEnvironmentVariable($Name, [IO.File]::ReadAllText($secretFile).Trim(), "Process")
    }
    Load-DevSecret "GATEWAY_ADMIN_KEY" "dev-gateway-admin-key"
    Load-DevSecret "GATEWAY_ENROLL_TOKEN" "dev-gateway-enroll-token"
    Load-DevSecret "GATEWAY_SIGNING_KEY" "dev-gateway-signing-key"
    if ($Action -eq "up") {
        docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up --build --wait --remove-orphans
        if ($LASTEXITCODE -ne 0) { throw "Docker Compose failed to start healthy services (exit $LASTEXITCODE)." }
        docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama --profile init run --rm ollama-model-init
    } else {
        docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama down --remove-orphans
    }
    if ($LASTEXITCODE -ne 0) { throw "docker compose $Action failed (exit $LASTEXITCODE)." }
}
finally { Pop-Location }
