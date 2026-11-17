<#
.SYNOPSIS
    Installs the Windows VM's optional toolkits (Git, Python, Node.js, PowerShell 7), once, during the prepare step.

.DESCRIPTION
    deploy/volunteer/windows/oem/p2p/install-toolkits.ps1 (docs/files/windows-toolkits-lock.md,
    docs/features/volunteer-windows-vm.md). install.bat runs it as the VM's administrator at the end of the automatic
    install, before the runner is set up. It reads C:\OEM\toolkits\toolkits.lock, the lock lines of the toolkits
    chosen in setup (setup.sh --windows-git / --windows-python / --windows-node / --windows-pwsh), checks each
    installer's SHA-256 against its line, and installs it silently for all users:
      git     Git for Windows, Inno Setup silent install to C:\Program Files\Git
      python  python.org installer, all users, to C:\Program Files\Python314, no PATH change, no test suite
      node    Node.js MSI, runtime and npm only, to C:\Program Files\nodejs
      pwsh    PowerShell 7 zip, expanded to C:\Program Files\PowerShell\7
    The runner's job PATH gets only the folders that exist (config.ps1 checks a fixed list at every start), so a
    toolkit that was not chosen or failed to install is simply missing.
    No toolkits chosen: the lock is empty and the script does nothing.

    Trust boundary: runs elevated inside the guest, before any job exists. Reads only C:\OEM\toolkits, which comes
    from the image (built from the reviewed toolkits.lock, every file hash-checked at build time).

    Security controls: every installer's SHA-256 checked again here, so a file changed after the build is refused
    (CWE-494, NIST SI-7); allow-listed names, file names and hashes (CWE-20); installers started with fixed argument
    lists, never through a shell string (CWE-78); no network is used (the VM has only Microsoft's proxy during
    prepare, NIST SC-7); each step logs its exit code to standard output, which install.bat writes to
    C:\OEM\install.log (NIST AU-2).

.OUTPUTS
    Exit code 0 when every chosen toolkit installed, 1 when one failed (the others are still installed; the reason is
    in C:\OEM\install.log). The prepare step goes on either way.

.NOTES
    Dependencies: Windows PowerShell 5.1 (Get-FileHash, Expand-Archive, Start-Process), msiexec.exe. Nothing is
    downloaded.
#>
[CmdletBinding()]
param(
    # The folder with the installers and toolkits.lock (the image's /oem/toolkits, copied into the VM by dockur).
    [string]$Dir = 'C:\OEM\toolkits'
)

Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'

function Step([string]$Text) { Write-Output ("[p2p-toolkits] " + $Text) }

$lock = Join-Path $Dir 'toolkits.lock'
if (-not (Test-Path -LiteralPath $lock -PathType Leaf)) { Step 'no toolkits chosen'; exit 0 }

$failed = 0
$ProgramFiles = $env:ProgramFiles
foreach ($line in (Get-Content -LiteralPath $lock -TotalCount 16)) {
    if ($line -eq '' -or $line.StartsWith('#')) { continue }
    $f = $line.Split(' ')
    # SECURITY: the same shapes fetch-toolkits.sh enforced at build time (CWE-20).
    if ($f.Count -ne 5 -or $f[0] -notmatch '^(git|python|node|pwsh)$' -or $f[2] -notmatch '^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$' -or $f[3] -notmatch '^[0-9a-f]{64}$') {
        Step 'refused a malformed lock line'; $failed++; continue
    }
    $name = $f[0]; $ver = $f[1]; $file = Join-Path $Dir $f[2]; $sum = $f[3]
    try {
        Step "$name $ver"
        # SECURITY: check the installer again inside the VM before it runs (CWE-494, NIST SI-7).
        $got = (Get-FileHash -Algorithm SHA256 -LiteralPath $file).Hash.ToLowerInvariant()
        if ($got -ne $sum) { throw "the installer does not have the pinned SHA-256" }
        $code = 0
        switch ($name) {
            'git' {
                $p = Start-Process -Wait -PassThru -FilePath $file -ArgumentList @(
                    '/VERYSILENT', '/NORESTART', '/NOCANCEL', '/SP-', '/SUPPRESSMSGBOXES', '/NOICONS', '/ALLUSERS')
                $code = $p.ExitCode
            }
            'python' {
                $p = Start-Process -Wait -PassThru -FilePath $file -ArgumentList @(
                    '/quiet', 'InstallAllUsers=1', "TargetDir=$ProgramFiles\Python314", 'PrependPath=0',
                    'Include_test=0', 'Include_launcher=0', 'Shortcuts=0', 'AssociateFiles=0')
                $code = $p.ExitCode
            }
            'node' {
                $p = Start-Process -Wait -PassThru -FilePath "$env:SystemRoot\System32\msiexec.exe" -ArgumentList @(
                    '/i', "`"$file`"", '/qn', '/norestart', 'ADDLOCAL=NodeRuntime,npm')
                $code = $p.ExitCode
            }
            'pwsh' {
                $dest = Join-Path $ProgramFiles 'PowerShell\7'
                New-Item -ItemType Directory -Force -Path $dest | Out-Null
                Expand-Archive -LiteralPath $file -DestinationPath $dest -Force
            }
        }
        Step "exit code $code"
        if ($code -ne 0) { $failed++ }
    } catch {
        Step ("failed: " + $_.Exception.Message)
        $failed++
    }
}
# The installers are not needed after the install; removing them frees about 300 MB of the VM's disk.
Remove-Item -Force -ErrorAction SilentlyContinue -Path (Join-Path $Dir '*.exe'), (Join-Path $Dir '*.msi'), (Join-Path $Dir '*.zip')
if ($failed -gt 0) { exit 1 }
exit 0
