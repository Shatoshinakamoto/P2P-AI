param([switch]$VerifyOnly)

$ErrorActionPreference = "Stop"

function Refresh-Path {
    $env:Path = $env:Path + ";" +
        [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" +
        [Environment]::GetEnvironmentVariable("Path", "User") +
        ";$env:USERPROFILE\.cargo\bin"
}

function Require-Command([string]$Name) {
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "Required command '$Name' is missing. Run scripts\setup-toolchains.ps1 without -VerifyOnly."
    }
}

if (-not $VerifyOnly) {
    Require-Command "winget"
    Refresh-Path
    $packages = @(
        @{ Id = "GoLang.Go"; Command = "go" },
        @{ Id = "Rustlang.Rustup"; Command = "rustup" },
        @{ Id = "Kitware.CMake"; Command = "cmake" },
        @{ Id = "Ninja-build.Ninja"; Command = "ninja" },
        @{ Id = "BrechtSanders.WinLibs.POSIX.UCRT"; Command = "g++" },
        @{ Id = "NodeJS.LTS"; Command = "node" },
        @{ Id = "Python.Python.3.12"; Command = "python" }
    )
    foreach ($package in $packages) {
        if (Get-Command $package.Command -ErrorAction SilentlyContinue) { continue }
        & winget install --id $package.Id --exact --silent --accept-package-agreements --accept-source-agreements
        if ($LASTEXITCODE -ne 0) { throw "winget failed to install $($package.Id) (exit $LASTEXITCODE)." }
        Refresh-Path
        Require-Command $package.Command
    }
    Refresh-Path
    Require-Command "rustup"
    & rustup toolchain install stable-x86_64-pc-windows-gnu --profile minimal
    if ($LASTEXITCODE -ne 0) { throw "rustup stable GNU installation failed." }
    & rustup default stable-x86_64-pc-windows-gnu
    if ($LASTEXITCODE -ne 0) { throw "rustup default selection failed." }
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $cargoBin = "$env:USERPROFILE\.cargo\bin"
    if (($userPath -split ";") -notcontains $cargoBin) {
        $userPath = if ($userPath) { "$userPath;$cargoBin" } else { $cargoBin }
        [Environment]::SetEnvironmentVariable("Path", $userPath, "User")
    }

    $vcpkgRoot = Join-Path $env:USERPROFILE "vcpkg"
    if (-not (Test-Path (Join-Path $vcpkgRoot "vcpkg.exe"))) {
        Require-Command "git"
        & git clone --depth 1 https://github.com/microsoft/vcpkg.git $vcpkgRoot
        if ($LASTEXITCODE -ne 0) { throw "Could not clone the official vcpkg repository." }
    }
    & (Join-Path $vcpkgRoot "bootstrap-vcpkg.bat") -disableMetrics
    if ($LASTEXITCODE -ne 0) { throw "vcpkg bootstrap failed (exit $LASTEXITCODE)." }

    Refresh-Path
    & (Join-Path $vcpkgRoot "vcpkg.exe") install openssl zstd lz4 libsodium --triplet x64-windows
    if ($LASTEXITCODE -ne 0) { throw "vcpkg could not install OpenSSL, zstd, lz4, and libsodium for MSVC (exit $LASTEXITCODE)." }
}

Refresh-Path
$checks = @(
    @{ Name = "go"; Args = @("version") },
    @{ Name = "rustc"; Args = @("--version") },
    @{ Name = "cargo"; Args = @("--version") },
    @{ Name = "gcc"; Args = @("--version") },
    @{ Name = "g++"; Args = @("--version") },
    @{ Name = "cmake"; Args = @("--version") },
    @{ Name = "ninja"; Args = @("--version") },
    @{ Name = "mingw32-make"; Args = @("--version") },
    @{ Name = "node"; Args = @("--version") },
    @{ Name = "npm"; Args = @("--version") },
    @{ Name = "python"; Args = @("--version") }
)
foreach ($check in $checks) {
    Require-Command $check.Name
    $command = Get-Command $check.Name
    Write-Host "`n$($check.Name): $($command.Source)"
    $output = & $check.Name @($check.Args)
    $exitCode = $LASTEXITCODE
    $output | Select-Object -First 2
    if ($exitCode -ne 0) { throw "Verification failed for $($check.Name) (exit $exitCode)." }
}
Require-Command "pkgconf"
& pkgconf --version
if ($LASTEXITCODE -ne 0) { throw "pkgconf version check failed." }
$vcpkg = Join-Path $env:USERPROFILE "vcpkg\vcpkg.exe"
if (Test-Path $vcpkg) {
    $installedPackages = & $vcpkg list
    if ($LASTEXITCODE -ne 0) { throw "vcpkg package inventory failed." }
    foreach ($port in @("openssl", "zstd", "lz4", "libsodium")) {
        if (-not ($installedPackages | Select-String -Quiet "^${port}:x64-windows ")) {
            if ($VerifyOnly) { throw "vcpkg library '${port}:x64-windows' is not installed." }
            Write-Warning "vcpkg library '${port}:x64-windows' is not installed."
        }
    }
} elseif ($VerifyOnly) {
    throw "vcpkg is not installed; native libraries cannot be verified."
}
Write-Host "`nToolchain checks passed. Open a new terminal before building."
