$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$env:Path += ";" + [Environment]::GetEnvironmentVariable("Path", "Machine") +
    ";" + [Environment]::GetEnvironmentVariable("Path", "User") +
    ";$env:USERPROFILE\.cargo\bin"
Push-Location $root
try {
    Get-ChildItem -Path . -Filter go.mod -Recurse -File |
        Where-Object { $_.FullName -notmatch '[\\/](node_modules|\.git|\.venv)[\\/]' } |
        ForEach-Object {
            Push-Location $_.DirectoryName
            try {
                $unformatted = gofmt -l .
                if ($LASTEXITCODE -ne 0) { throw "gofmt failed in $($_.DirectoryName)." }
                if ($unformatted) { throw "gofmt reports unformatted files in $($_.DirectoryName): $unformatted" }
                go vet ./...
                if ($LASTEXITCODE -ne 0) { throw "go vet failed in $($_.DirectoryName)." }
            } finally { Pop-Location }
        }
    Get-ChildItem -Path . -Filter Cargo.toml -Recurse -File |
        Where-Object { $_.FullName -notmatch '[\\/](node_modules|\.git|target)[\\/]' } |
        ForEach-Object {
            cargo fmt --manifest-path $_.FullName --all -- --check
            if ($LASTEXITCODE -ne 0) { throw "cargo fmt failed for $($_.FullName)." }
            cargo clippy --manifest-path $_.FullName --all-targets -- -D warnings
            if ($LASTEXITCODE -ne 0) { throw "cargo clippy failed for $($_.FullName)." }
        }
    if (Test-Path "P2P-AI-Distributed\CPP\Makefile") {
        $make = Get-Command make -ErrorAction SilentlyContinue
        if (-not $make) { $make = Get-Command mingw32-make -ErrorAction SilentlyContinue }
        if (-not $make) { throw "GNU Make or mingw32-make is required for the C++ runtime." }
        & $make.Source -C P2P-AI-Distributed\CPP all
        if ($LASTEXITCODE -ne 0) { throw "C++ warning-as-error build failed." }
    }
    foreach ($project in @("P2P-AI-Nodes\Python", "P2P-AI-Gateways\Python")) {
        if (Test-Path $project) {
            python -m compileall -q $project
            if ($LASTEXITCODE -ne 0) { throw "Python syntax check failed in $project." }
        }
    }
    $web = "P2P-AI-Web\TypeScript"
    if (Test-Path "$web\package.json") {
        if (-not (Test-Path "$web\node_modules")) {
            Push-Location $web
            try { npm install --no-package-lock; if ($LASTEXITCODE -ne 0) { throw "npm install failed." } }
            finally { Pop-Location }
        }
        Push-Location $web
        try {
            npm run lint
            if ($LASTEXITCODE -ne 0) { throw "Web lint failed." }
            npm run typecheck
            if ($LASTEXITCODE -ne 0) { throw "Web typecheck failed." }
        } finally { Pop-Location }
    }
    # Control-plane schema: buf build + buf lint with the pinned CLI. SECURITY: npm ci installs only the locked,
    # integrity-checked packages and --ignore-scripts skips install scripts (supply chain, NIST SP 800-161).
    $proto = "protocol\control"  # moved from p2p-ai-model-network\protocol on 2026-11-12
    if (Test-Path "$proto\package.json") {
        Push-Location $proto
        try {
            npm ci --ignore-scripts --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw "npm ci failed in $proto." }
            npm run lint
            if ($LASTEXITCODE -ne 0) { throw "Protocol lint failed." }
        } finally { Pop-Location }
    }
    Write-Host "Lint checks completed for each implemented source manifest."
}
finally { Pop-Location }
