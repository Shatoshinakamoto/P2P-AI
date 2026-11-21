<#
.SYNOPSIS
    Windows launcher for deploy/volunteer/setup.sh: finds Git Bash and runs setup.sh with the same options.

.DESCRIPTION
    deploy/volunteer/setup.ps1 lets a Windows volunteer start the all-in-one volunteer setup from PowerShell.
    It does not reimplement setup: it finds Git for Windows' bash.exe and runs deploy/volunteer/setup.sh in it
    with exactly the options it was given, so every check, default and message stays in one place
    (restructure step 2, docs/restructure/docker-consolidation.md; "less is more", ADR-025). The options are
    those of setup.sh, documented in docs/commands/volunteer-setup.md and generated into
    docs/run-without-the-app.md from deploy/volunteer/options.json.

    Inputs and trust boundaries:
      - The command-line options: operator input, passed on unchanged as separate arguments (never joined
        into a shell string, CWE-78); setup.sh validates every value with allow-lists (CWE-20).
      - P2P_BASH (optional environment variable): the full path of a bash.exe to use instead of the search.
        It must be an existing file named bash.exe and must not be the WSL launcher.
    Outputs: whatever setup.sh writes (.env, secrets\, tls\, gateway\) and its exit code.

    Security:
      - Never runs C:\Windows\System32\bash.exe: that is the WSL launcher, which would run setup.sh inside a
        Linux distribution with other paths and another Docker context (CWE-427, untrusted search path).
        Bash is looked up only in fixed install folders of Git for Windows, not on PATH.
      - Refuses --token and --enroll-token before starting bash (the token would be in the process list and
        PowerShell history, CWE-214) and --token-stdin (PowerShell would re-encode piped text); use
        --token-file.
      - Runs as the current user; never needs Administrator. No module is installed, nothing is downloaded.
    Dependencies: Windows PowerShell 5.1 or PowerShell 7, Git for Windows (Git Bash), Docker Desktop or Podman
    Desktop (setup.sh --engine, P2P_CONTAINER_ENGINE; docs/features/container-engines.md).

.EXAMPLE
    .\setup.ps1 --models llama3.2:1b
    Own gateway and node, the host's Ollama when it answers on this PC.

.EXAMPLE
    .\setup.ps1 --role gateway --public-host gw.example.org
    A gateway only, for other machines' nodes.

.EXAMPLE
    .\setup.ps1 --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway --pubkey-file .\gw.pub --token-file .\enroll_token
    Lend this PC's node to someone else's gateway.

.NOTES
    Exit codes: those of setup.sh; 2 for a refused option here; 3 when Git Bash is not found.
#>
# SECURITY: no param() block on purpose. Every argument goes to setup.sh unchanged, so PowerShell never
# re-parses or binds "--flag value" pairs (CWE-88 argument injection is avoided by passing an array).
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# SECURITY: refuse ways of passing the enrollment token that would expose or mangle it (CWE-214).
foreach ($a in $args) {
    $s = [string]$a
    if ($s -eq '--token' -or $s -eq '--enroll-token' -or $s.StartsWith('--token=') -or $s.StartsWith('--enroll-token=')) {
        # SECURITY: name the option only; "--token=value" must never be echoed (CWE-532, CWE-117).
        $name = $s.Split('=')[0]
        [Console]::Error.WriteLine("setup.ps1: $name is not accepted: the token would show in the process list and history. Use --token-file FILE.")
        exit 2
    }
    if ($s -eq '--token-stdin') {
        [Console]::Error.WriteLine('setup.ps1: --token-stdin is not supported from PowerShell (piped text is re-encoded). Use --token-file FILE.')
        exit 2
    }
}

function Test-GitBash([string]$Path) {
    <# Returns $true when $Path is an existing bash.exe that is not the WSL launcher in the Windows folder.
       SECURITY: the WSL launcher check compares against the real Windows folder, not a fixed drive letter. #>
    if (-not $Path) { return $false }
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return $false }
    if ((Split-Path -Leaf $Path) -ne 'bash.exe') { return $false }
    $full = [System.IO.Path]::GetFullPath($Path)
    $win = [System.IO.Path]::GetFullPath($env:SystemRoot)
    return -not $full.StartsWith($win + [System.IO.Path]::DirectorySeparatorChar, [System.StringComparison]::OrdinalIgnoreCase)
}

# Fixed install folders of Git for Windows: machine-wide (64- and 32-bit) and per-user installs.
$candidates = @()
if ($env:P2P_BASH) { $candidates += $env:P2P_BASH }
if ($env:ProgramFiles) { $candidates += (Join-Path $env:ProgramFiles 'Git\bin\bash.exe') }
if (${env:ProgramFiles(x86)}) { $candidates += (Join-Path ${env:ProgramFiles(x86)} 'Git\bin\bash.exe') }
if ($env:LOCALAPPDATA) { $candidates += (Join-Path $env:LOCALAPPDATA 'Programs\Git\bin\bash.exe') }

$bash = $null
foreach ($c in $candidates) { if (Test-GitBash $c) { $bash = $c; break } }
if ($env:P2P_BASH -and $bash -ne $env:P2P_BASH) {
    [Console]::Error.WriteLine('setup.ps1: P2P_BASH must be the full path of an existing Git Bash bash.exe outside the Windows folder.')
    exit 3
}
if (-not $bash) {
    [Console]::Error.WriteLine('setup.ps1: Git Bash was not found. Install Git for Windows (winget install --id Git.Git -e), then run this again.')
    exit 3
}

# setup.sh next to this file, as a forward-slash Windows path, which Git Bash accepts.
$script = (Join-Path $PSScriptRoot 'setup.sh') -replace '\\', '/'
if (-not (Test-Path -LiteralPath $script -PathType Leaf)) {
    [Console]::Error.WriteLine('setup.ps1: setup.sh is missing next to this script.')
    exit 3
}

# Windows PowerShell 5.1 turns a native program's stderr into error records when output is redirected (for example
# by the desktop app or `*> log`); with 'Stop' the first progress line on stderr would end this script while bash
# keeps running. setup.sh's own exit code is the result, so stderr lines must not count as errors here.
$ErrorActionPreference = 'Continue'
# SECURITY: the call operator with an argument array; each option stays one argument (CWE-78, CWE-88).
& $bash $script @args
exit $LASTEXITCODE
