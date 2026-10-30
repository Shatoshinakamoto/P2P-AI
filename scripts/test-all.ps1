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
            Write-Host "==> Go tests: $($_.DirectoryName)"
            Push-Location $_.DirectoryName
            try { go test ./...; if ($LASTEXITCODE -ne 0) { throw "Go tests failed in $($_.DirectoryName)." } }
            finally { Pop-Location }
        }
    Get-ChildItem -Path . -Filter Cargo.toml -Recurse -File |
        Where-Object { $_.FullName -notmatch '[\\/](node_modules|\.git|target)[\\/]' } |
        ForEach-Object {
            Write-Host "==> Rust tests: $($_.FullName)"
            cargo test --manifest-path $_.FullName --all-targets
            if ($LASTEXITCODE -ne 0) { throw "Rust tests failed for $($_.FullName)." }
        }
    if (Test-Path "distributed-ai-model-network\Makefile") {
        $make = Get-Command make -ErrorAction SilentlyContinue
        if (-not $make) { $make = Get-Command mingw32-make -ErrorAction SilentlyContinue }
        if (-not $make) { throw "GNU Make or mingw32-make is required for the C++ runtime." }
        & $make.Source -C distributed-ai-model-network test smoke
        if ($LASTEXITCODE -ne 0) { throw "C++ tests failed." }
    }
    $tests = Get-ChildItem -Path "P2P-AI-Nodes", "P2P-AI-Gateways" -Recurse -File |
        Where-Object { $_.Name -match '^(test_.*|.*_test)\.py$' }
    if ($tests.Count -gt 0) {
        $pytest = Get-Command pytest -ErrorAction SilentlyContinue
        if (-not $pytest) { throw "Python test files exist but pytest is missing." }
        $tests | ForEach-Object { $_.DirectoryName } | Select-Object -Unique | ForEach-Object {
            & $pytest.Source -q $_
            if ($LASTEXITCODE -ne 0) { throw "Python tests failed in $_." }
        }
    } else { Write-Host "No Python unit-test files found; sources are syntax-checked during build." }
    $web = "p2p-ai-model-network\web"
    if (Test-Path "$web\package.json") {
        if (-not (Test-Path "$web\node_modules")) {
            Push-Location $web
            try { npm install --no-package-lock; if ($LASTEXITCODE -ne 0) { throw "npm install failed." } }
            finally { Pop-Location }
        }
        Push-Location $web
        try { npm run typecheck; if ($LASTEXITCODE -ne 0) { throw "Web typecheck failed." } }
        finally { Pop-Location }
    }
    if ($args -contains "--integration") {
        python test_integration.py
        if ($LASTEXITCODE -ne 0) { throw "Integration tests failed." }
    }
    Write-Host "Tests completed for each implemented source manifest."
}
finally { Pop-Location }
