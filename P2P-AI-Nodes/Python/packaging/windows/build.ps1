<#
.SYNOPSIS
    Builds the P2P-AI Node for Windows: tests, freezes, optionally signs, and packages the installer.

.DESCRIPTION
    Steps (each stops the build on failure):
      1. Creates a fresh virtual environment under build\node-windows\venv and installs requirements-build.txt in
         hash-checking, binary-only mode (no other package and no source build can get in).
      2. Runs the Python node + Node Manager test suite.
      3. Freezes p2p-node-manager.exe and p2pnode.exe with PyInstaller (p2p-node.spec, one-folder build), then
         smoke-tests the frozen programs against a mock gateway on 127.0.0.1 (smoke_frozen.py).
      4. Signs both executables with signtool when -SignThumbprint is given (Authenticode, SHA-256, RFC 3161
         timestamp); otherwise they stay unsigned and the script says so.
      5. Writes THIRD-PARTY-NOTICES.txt and a CycloneDX SBOM (collect_notices.py).
      6. Builds the installer with Inno Setup (installer.iss) and a portable .zip, signs the installer when asked.
      7. Writes SHA-256 checksums of the outputs.

    Output layout matches the release process (docs/features/release-process.md):
      dist\<version>\windows\P2P-AI-Node-Setup-<version>.exe
      dist\<version>\windows\P2P-AI-Node-portable-<version>.zip
      dist\<version>\sbom\node-windows.cdx.json
    `scripts/release.py sign` later writes dist\<version>\SHA256SUMS over everything and signs it with cosign.
    For a stand-alone build this script also writes build\node-windows\SHA256SUMS.txt (outside dist\, so the
    release checksums do not list it twice).

    Security:
    - Runs as a normal user; it never needs or asks for administrator rights (NIST AC-6).
    - Supply chain: exact versions with SHA-256 hashes, --only-binary, a fresh venv per build, Python run with -I
      where scripts read build data (SLSA build integrity, NIST SP 800-161, CWE-494, CWE-427).
    - Signing secrets never appear here: the certificate is selected by thumbprint from the user's certificate
      store (or a hardware token), so no private key or password is passed on the command line (CWE-798, CWE-214).
    - Every external tool is called with an argument array, never through a string passed to a shell (CWE-78).

.PARAMETER Version
    Release version with a leading v, e.g. v0.1.0 or v1.0.0-rc.1. Default: v + p2pmanager.VERSION.
.PARAMETER Python
    Python 3.11+ interpreter used to create the build venv. Default: the "py -3" launcher, else python.exe on PATH.
.PARAMETER SignThumbprint
    SHA-1 thumbprint of an Authenticode code-signing certificate in the CurrentUser or LocalMachine "My" store.
    Default: $env:P2P_SIGN_CERT_SHA1. Empty = unsigned build.
.PARAMETER TimestampUrl
    RFC 3161 timestamp server for signing. Required with -SignThumbprint. Default: $env:P2P_SIGN_TIMESTAMP_URL.
.PARAMETER SignTool
    Path to signtool.exe. Default: newest x64 signtool in the Windows 10/11 SDK.
.PARAMETER Iscc
    Path to Inno Setup's ISCC.exe. Default: the usual Inno Setup 6 install folders.
.PARAMETER NoInstaller
    Skip Inno Setup and produce only the portable .zip.
.PARAMETER SkipTests
    Skip the test suite and the frozen-build smoke test (not for release builds).

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File P2P-AI-Nodes\Python\packaging\windows\build.ps1
    Unsigned build with tests, installer and zip.
.EXAMPLE
    $env:P2P_SIGN_CERT_SHA1 = "<thumbprint>"; $env:P2P_SIGN_TIMESTAMP_URL = "<RFC 3161 URL from your CA>"
    .\build.ps1 -Version v1.0.0
    Signed release build.

.NOTES
    Exit codes: 0 success; 1 any failed step (the message says which).
#>
[CmdletBinding()]
param(
    [string]$Version = "",
    [string]$Python = "",
    [string]$SignThumbprint = $env:P2P_SIGN_CERT_SHA1,
    [string]$TimestampUrl = $env:P2P_SIGN_TIMESTAMP_URL,
    [string]$SignTool = "",
    [string]$Iscc = "",
    [switch]$NoInstaller,
    [switch]$SkipTests
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$here = $PSScriptRoot                                           # ...\P2P-AI-Nodes\Python\packaging\windows
$src = (Resolve-Path (Join-Path $here "..\..")).Path            # ...\P2P-AI-Nodes\Python
$repo = (Resolve-Path (Join-Path $src "..\..")).Path            # repository root
$work = Join-Path $repo "build\node-windows"                    # git-ignored scratch area

function Step([string]$name) { Write-Host "==> $name" -ForegroundColor Cyan }

function Invoke-Checked([string]$exe, [string[]]$arguments) {
    <#
    .SYNOPSIS
        Runs an external program with an argument array and stops the build if it exits non-zero.
    .NOTES
        SECURITY: argument array, never a shell string (CWE-78). The exit code is the only success signal: pip and
        PyInstaller write progress to stderr, which Windows PowerShell 5.1 turns into a terminating error under
        "Stop" when its output is redirected (for example when a remote session runs the build), so "Continue" is
        used only for the duration of the call. Failure still fails closed through $LASTEXITCODE.
    #>
    $saved = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try { & $exe @arguments } finally { $ErrorActionPreference = $saved }
    if ($LASTEXITCODE -ne 0) { throw "failed (exit $LASTEXITCODE): $exe $($arguments -join ' ')" }
}

function Get-Output([string]$exe, [string[]]$arguments) {
    <#
    .SYNOPSIS
        Runs an external program like Invoke-Checked and returns its standard output as one trimmed string.
    #>
    $saved = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try { $text = (& $exe @arguments | Out-String).Trim() } finally { $ErrorActionPreference = $saved }
    if ($LASTEXITCODE -ne 0) { throw "failed (exit $LASTEXITCODE): $exe $($arguments -join ' ')" }
    return $text
}

# ---- 0. Inputs ----
if ($Version -and $Version -notmatch '^v\d+\.\d+\.\d+(-[A-Za-z0-9.]+)?$') {
    throw "-Version must look like v1.2.3 or v1.2.3-rc.1"
}
if ($SignThumbprint) {
    if ($SignThumbprint -notmatch '^[0-9A-Fa-f]{40}$') { throw "-SignThumbprint must be 40 hex characters" }
    if (-not $TimestampUrl -or $TimestampUrl -notmatch '^https?://[^\s"]+$') {
        throw "signing needs -TimestampUrl (or P2P_SIGN_TIMESTAMP_URL): your CA's RFC 3161 server"
    }
}

# ---- 1. Fresh build venv with hash-checked packages ----
Step "Build environment"
if (Test-Path $work) { Remove-Item -Recurse -Force $work }
New-Item -ItemType Directory -Force -Path $work | Out-Null
if ($Python) { $py = $Python; $pyArgs = @() }
elseif (Get-Command py -ErrorAction SilentlyContinue) { $py = "py"; $pyArgs = @("-3") }
else { $py = "python"; $pyArgs = @() }
Invoke-Checked $py ($pyArgs + @("-c", "import sys; assert sys.version_info >= (3, 11), 'Python 3.11+ required'"))
$venv = Join-Path $work "venv"
Invoke-Checked $py ($pyArgs + @("-m", "venv", $venv))
$vpy = Join-Path $venv "Scripts\python.exe"
Invoke-Checked $vpy @("-m", "pip", "install", "--disable-pip-version-check", "--no-input",
    "--require-hashes", "--only-binary", ":all:", "-r", (Join-Path $here "requirements-build.txt"))

$appVersion = Get-Output $vpy @("-I", "-c",
    "import sys; sys.path.insert(0, sys.argv[1]); import p2pmanager; print(p2pmanager.VERSION)", $src)
if ($appVersion -notmatch '^\d+\.\d+\.\d+$') { throw "cannot read p2pmanager.VERSION" }
if (-not $Version) { $Version = "v$appVersion" }
$numeric = ($Version.TrimStart("v") -split "-")[0]
$out = Join-Path $repo "dist\$Version"
$outWin = Join-Path $out "windows"
$outSbom = Join-Path $out "sbom"
New-Item -ItemType Directory -Force -Path $outWin, $outSbom | Out-Null
Write-Host "version $Version (file version $numeric), output $out"

# ---- 2. Tests ----
if ($SkipTests) {
    Write-Warning "tests skipped (-SkipTests): do not publish this build"
} else {
    Step "Tests"
    Push-Location $src
    try {
        $env:P2P_NODE_GPU_PROBE = "0"   # deterministic: do not probe this PC's GPU during tests
        Invoke-Checked $vpy @("-m", "pytest", "-q", "-p", "no:cacheprovider", "tests")
    } finally { Pop-Location; Remove-Item Env:\P2P_NODE_GPU_PROBE -ErrorAction SilentlyContinue }
}

# ---- 3. Icon + PyInstaller ----
Step "Freeze (PyInstaller)"
$ico = Join-Path $work "p2p-node.ico"
# The Python code is built in its own variable first: inside @(...) the comma binds tighter than "+", so a
# concatenation written in the array would be split into separate arguments.
$iconCode = "import sys; sys.path.insert(0, sys.argv[1]); from p2pmanager.tray import make_icon_image; " +
    "make_icon_image('online', 256).save(sys.argv[2], sizes=[(16,16),(24,24),(32,32),(48,48),(64,64),(256,256)])"
Invoke-Checked $vpy @("-I", "-c", $iconCode, $src, $ico)
$env:P2P_BUILD_VERSION = $numeric
$env:P2P_BUILD_ICON = $ico
try {
    Invoke-Checked $vpy @("-m", "PyInstaller", "--noconfirm", "--clean",
        "--distpath", (Join-Path $work "dist"), "--workpath", (Join-Path $work "pyi"), (Join-Path $here "p2p-node.spec"))
} finally {
    Remove-Item Env:\P2P_BUILD_VERSION, Env:\P2P_BUILD_ICON -ErrorAction SilentlyContinue
}
$app = Join-Path $work "dist\P2P-AI-Node"
$exes = @((Join-Path $app "p2p-node-manager.exe"), (Join-Path $app "p2pnode.exe"))
foreach ($e in $exes) { if (-not (Test-Path $e)) { throw "missing build output $e" } }
# Smoke test: the console node must start and report its version.
$nodeVersion = Get-Output (Join-Path $app "p2pnode.exe") @("--version")
if ($nodeVersion -notmatch '^p2pnode-python \d') { throw "p2pnode.exe --version failed" }
Write-Host "smoke: $nodeVersion"
if (-not $SkipTests) {
    # End-to-end check of the frozen programs (not the source tree): the manager starts the sibling p2pnode.exe,
    # which must register with a mock gateway on 127.0.0.1; sign-in, page, log and Stop are checked too. Catches a
    # module or data file PyInstaller did not collect before anything is signed or packaged.
    Step "Smoke test (frozen build)"
    Invoke-Checked $vpy @("-I", (Join-Path $here "smoke_frozen.py"), $app, $src)
}

# ---- 4. Authenticode signing (optional) ----
function Find-SignTool {
    if ($SignTool) { return $SignTool }
    $kits = Join-Path ${env:ProgramFiles(x86)} "Windows Kits\10\bin"
    $found = Get-ChildItem -Path $kits -Filter signtool.exe -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.FullName -match '\\x64\\' } | Sort-Object FullName -Descending | Select-Object -First 1
    if (-not $found) { throw "signtool.exe not found; install the Windows SDK or pass -SignTool" }
    return $found.FullName
}
function Sign-Files([string[]]$files) {
    if (-not $SignThumbprint) { return }
    $tool = Find-SignTool
    # SECURITY: SHA-256 file digest and timestamp digest; certificate picked by thumbprint, no key file or password.
    Invoke-Checked $tool (@("sign", "/sha1", $SignThumbprint, "/fd", "SHA256", "/tr", $TimestampUrl, "/td", "SHA256",
        "/d", "P2P-AI Node") + $files)
    foreach ($f in $files) {
        $sig = Get-AuthenticodeSignature -FilePath $f
        if ($sig.Status -ne "Valid") { throw "signature check failed for $f ($($sig.Status))" }
    }
}
if ($SignThumbprint) { Step "Sign executables"; Sign-Files $exes }
else { Write-Warning "unsigned build (no -SignThumbprint): Windows SmartScreen will warn; users must check SHA-256" }

# ---- 5. Notices + SBOM ----
Step "Notices and SBOM"
$notices = Join-Path $work "THIRD-PARTY-NOTICES.txt"
$sbom = Join-Path $outSbom "node-windows.cdx.json"
Invoke-Checked $vpy @("-I", (Join-Path $here "collect_notices.py"), "--version", $Version.TrimStart("v"),
    "--notices", $notices, "--sbom", $sbom, "--file", $exes[0], "--file", $exes[1])
Copy-Item $notices (Join-Path $app "THIRD-PARTY-NOTICES.txt") -Force
Copy-Item (Join-Path $repo "LICENSE") (Join-Path $app "LICENSE.txt") -Force

# ---- 6. Portable zip + installer ----
Step "Package"
$zip = Join-Path $outWin "P2P-AI-Node-portable-$Version.zip"
if (Test-Path $zip) { Remove-Item -Force $zip }
Compress-Archive -Path (Join-Path $app "*") -DestinationPath $zip
$outputs = @($zip)

if ($NoInstaller) {
    Write-Warning "installer skipped (-NoInstaller)"
} else {
    if (-not $Iscc) {
        $candidates = @((Join-Path ${env:ProgramFiles(x86)} "Inno Setup 6\ISCC.exe"),
                        (Join-Path $env:ProgramFiles "Inno Setup 6\ISCC.exe"),
                        (Join-Path $env:LOCALAPPDATA "Programs\Inno Setup 6\ISCC.exe"))
        $Iscc = $candidates | Where-Object { Test-Path $_ } | Select-Object -First 1
    }
    if (-not $Iscc) { throw "Inno Setup 6 (ISCC.exe) not found: install it or pass -Iscc, or use -NoInstaller" }
    $setupName = "P2P-AI-Node-Setup-$Version"
    Invoke-Checked $Iscc @("/Q", "/DAppVersion=$numeric", "/DDistDir=$app", "/DNotices=$notices",
        "/DLicenseFile=$(Join-Path $repo 'LICENSE')", "/DOutputName=$setupName", "/O$outWin",
        (Join-Path $here "installer.iss"))
    $setup = Join-Path $outWin "$setupName.exe"
    if (-not (Test-Path $setup)) { throw "installer not produced" }
    if ($SignThumbprint) { Step "Sign installer"; Sign-Files @($setup) }
    $outputs = @($setup) + $outputs
}

# ---- 7. Checksums (stand-alone builds; release.py writes the release SHA256SUMS) ----
Step "Checksums"
$sums = Join-Path $work "SHA256SUMS.txt"
$lines = foreach ($f in ($outputs + @($sbom))) {
    $h = (Get-FileHash -Algorithm SHA256 -Path $f).Hash.ToLowerInvariant()
    "$h  $([IO.Path]::GetFileName($f))"
}
# sha256sum format with LF endings so `sha256sum -c` works too.
[IO.File]::WriteAllText($sums, (($lines -join "`n") + "`n"), (New-Object Text.UTF8Encoding($false)))
Get-Content $sums | ForEach-Object { Write-Host "  $_" }

Write-Host ""
Write-Host "Done. Outputs:" -ForegroundColor Green
$outputs + @($sbom, $sums) | ForEach-Object { Write-Host "  $_" }
if (-not $SignThumbprint) { Write-Host "  (unsigned)" }
exit 0
