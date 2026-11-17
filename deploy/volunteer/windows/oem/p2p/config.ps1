<#
.SYNOPSIS
    Boot-time configuration of the P2P-AI Windows sandbox runner; starts the runner.

.DESCRIPTION
    deploy/volunteer/windows/oem/p2p/config.ps1, copied to C:\p2p\bin by setup-runner.ps1 (docs/files/windows-vm-oem.md).
    The scheduled task "P2P-AI config" runs it as SYSTEM at every start of the VM. It:
      0. disables and stops the scheduled task "P2P-AI runner" and removes the last start's runner.env and
         gateway.pub, so no runner keeps running with old settings (a rotated gateway key, for example) and none
         starts until this script has checked the new ones;
      1. turns the firewall settings of setup-runner.ps1 on again (every profile blocks both ways, no outbound allow
         rule but the DHCP client's), in case anything changed them; the runner checks them again itself;
      2. waits for the read-only configuration CD (a CD-ROM drive with the volume label P2PCONFIG) that the
         container's entry wrapper builds at every start from the stack's settings, and for the VM's IPv4 address
         from the container's DHCP (passt);
      3. checks the gateway id and the gateway's public key on the CD against allow-lists (the same patterns the
         runner uses) and writes C:\p2p\config\gateway.pub and C:\p2p\config\runner.env;
      4. enables and starts the scheduled task "P2P-AI runner".
    Fails closed: on any error the runner task stays disabled and the reason goes to C:\p2p\config\config.log.

    SECURITY: this script runs as SYSTEM, so it writes only below C:\p2p\config, which the runner account can read
    but not change. It never writes into C:\p2p\log or C:\p2p\work, where the runner account could put a link or a
    junction and turn a SYSTEM write into a write anywhere (CWE-59, NIST AC-6).

    Trust boundary: the CD comes from the container's entry wrapper (the stack's operator settings). Only CD-ROM
    drives are read (a job cannot make one); every value is checked before use (CWE-20).

.PARAMETER ConfigDir
    Where gateway.pub, runner.env and this script's config.log are written. Default C:\p2p\config (read-only to the
    runner account).

.PARAMETER SourceDir
    Read the configuration from this folder instead of the CD. For tests only.

.PARAMETER ListenAddress
    Use this IPv4 address instead of the VM's DHCP address. For tests only.

.PARAMETER NoSystem
    Do not change the firewall and do not disable, stop, enable or start the runner task. For tests only (no
    administrator needed).

.PARAMETER WaitSeconds
    How long to wait for the CD and the address, 1-600 seconds. Default 120.

.OUTPUTS
    Exit code 0: configured and the runner started (or, with -NoSystem, configured); 2: a value on the CD is invalid;
    3: no CD or no address within WaitSeconds; 1: any other failure. Every exit but 0 leaves no runner.env in
    ConfigDir and, without -NoSystem, the runner task disabled.

.EXAMPLE
    # Test on any Windows machine, without administrator rights (as the PC batch does):
    powershell -NoProfile -File config.ps1 -SourceDir C:\temp\cd -ConfigDir C:\temp\out -ListenAddress 10.0.0.5 -NoSystem

.NOTES
    Dependencies: Windows PowerShell 5.1, the in-box NetSecurity, NetTCPIP, CimCmdlets and ScheduledTasks modules.
#>
[CmdletBinding()]
param(
    [string]$ConfigDir = 'C:\p2p\config',
    [string]$SourceDir = '',
    [string]$ListenAddress = '',
    [switch]$NoSystem,
    [ValidateRange(1, 600)][int]$WaitSeconds = 120
)

Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'

$Port = 7400
$RunnerTask = 'P2P-AI runner'
# SECURITY: the log sits in ConfigDir (read-only to the runner account), never in the runner's own log folder.
$LogFile = Join-Path $ConfigDir 'config.log'

# Log writes one line with a UTC time stamp. Values from the CD are never logged (CWE-117): only what was checked.
function Log([string]$Text) {
    $line = (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ') + ' ' + $Text
    Add-Content -Encoding ASCII -Path $LogFile -Value $line
    Write-Output $line
}

# ReadSmall returns the first line of a small text file (at most 256 bytes), without surrounding spaces, or an empty
# string when the file is missing, is a folder or is larger. SECURITY: only the first line is used, so a second line
# can never add a setting to runner.env; bytes outside ASCII become '?' and fail the allow-lists below (CWE-20).
function ReadSmall([string]$Path) {
    $item = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($null -eq $item -or $item.PSIsContainer -or $item.Length -gt 256) { return '' }
    $text = [System.IO.File]::ReadAllText($item.FullName, [System.Text.Encoding]::ASCII)
    return ($text -split "`r?`n")[0].Trim()
}

try {
    New-Item -ItemType Directory -Force -Path $ConfigDir | Out-Null
    $pubFile = Join-Path $ConfigDir 'gateway.pub'
    $envFile = Join-Path $ConfigDir 'runner.env'

    # --- 0. No runner with old settings ---------------------------------------------------------------------
    if (-not $NoSystem) {
        # SECURITY: the runner task's every-minute trigger may have started it before this script ran, with the
        # last start's settings. Disable it first (so the trigger cannot start it again), then stop it; it is
        # enabled again only after every new value has been checked (fail closed).
        Disable-ScheduledTask -TaskName $RunnerTask | Out-Null
        Stop-ScheduledTask -TaskName $RunnerTask
        Log 'runner task disabled and stopped until the new settings are checked'
    }
    # SECURITY: the old files go too, so a failed start leaves nothing a runner could start with.
    Remove-Item -Force -LiteralPath $envFile, $pubFile, "$envFile.tmp", "$pubFile.tmp" -ErrorAction SilentlyContinue

    # --- 1. Firewall again ------------------------------------------------------------------------------------
    if (-not $NoSystem) {
        # SECURITY: deny by default both ways, every boot (NIST SC-7); the runner refuses to start otherwise.
        Set-NetFirewallProfile -All -Enabled True -DefaultInboundAction Block -DefaultOutboundAction Block
        Get-NetFirewallRule -Direction Outbound -Action Allow -Enabled True -ErrorAction SilentlyContinue |
            Where-Object { $_.Name -ne 'CoreNet-DHCP-Out' } | Disable-NetFirewallRule
        Log 'firewall: on, blocking in and out'
    }

    # --- 2. The configuration CD and the address ----------------------------------------------------------------
    $deadline = (Get-Date).AddSeconds($WaitSeconds)
    $src = $SourceDir
    while (-not $src) {
        # SECURITY: CD-ROM drives only (DriveType 5), with the exact label: a job cannot make a CD-ROM drive.
        $cd = @(Get-CimInstance -ClassName Win32_LogicalDisk -Filter "DriveType=5 AND VolumeName='P2PCONFIG'")
        if ($cd.Count -eq 1) { $src = $cd[0].DeviceID + '\' ; break }
        if ($cd.Count -gt 1) { Log 'refused: more than one configuration CD'; exit 2 }
        if ((Get-Date) -gt $deadline) { Log 'no configuration CD (label P2PCONFIG) appeared; the runner is not started'; exit 3 }
        Start-Sleep -Seconds 2
    }
    $ip = $ListenAddress
    while (-not $ip) {
        $addrs = @(Get-NetIPAddress -AddressFamily IPv4 -PrefixOrigin Dhcp -ErrorAction SilentlyContinue |
            Where-Object { $_.AddressState -eq 'Preferred' })
        if ($addrs.Count -eq 1) { $ip = $addrs[0].IPAddress; break }
        if ($addrs.Count -gt 1) { Log 'refused: more than one DHCP address'; exit 2 }
        if ((Get-Date) -gt $deadline) { Log 'no DHCP address appeared; the runner is not started'; exit 3 }
        Start-Sleep -Seconds 2
    }

    # --- 3. Check and write ---------------------------------------------------------------------------------------
    # SECURITY: allow-lists, the same as the runner's (cmd/p2psandbox/config.go, main_windows.go): CWE-20.
    $gid = ReadSmall (Join-Path $src 'gateway.id')
    if ($gid -cnotmatch '^[A-Za-z0-9._-]{1,64}$') { Log 'refused: gateway.id on the CD is not a gateway id'; exit 2 }
    $pub = ReadSmall (Join-Path $src 'gateway.pub')
    if ($pub -cnotmatch '^[0-9a-fA-F]{64}$') { Log 'refused: gateway.pub on the CD is not 64 hex characters'; exit 2 }
    $parsed = $null
    if (-not [System.Net.IPAddress]::TryParse($ip, [ref]$parsed) -or
        $parsed.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork -or
        $ip -cnotmatch '^[0-9]{1,3}(\.[0-9]{1,3}){3}$') {
        Log 'refused: the listen address is not an IPv4 address'; exit 2
    }

    $logPath = if ($NoSystem) { Join-Path $ConfigDir 'runner.log' } else { 'C:\p2p\log\runner.log' }
    $workDir = if ($NoSystem) { Join-Path $ConfigDir 'work' } else { 'C:\p2p\work' }
    # The jobs' PATH: the runner's default system folders, plus each toolkit folder that exists
    # (oem\p2p\install-toolkits.ps1). SECURITY: a fixed list of absolute folders under Program Files, which only
    # administrators can change; nothing is read from the CD or any file for it (CWE-426, CWE-20).
    $jobPath = @('C:\Windows\System32', 'C:\Windows', 'C:\Windows\System32\WindowsPowerShell\v1.0')
    foreach ($t in 'Git\cmd', 'Python314', 'Python314\Scripts', 'nodejs', 'PowerShell\7') {
        $full = Join-Path $env:ProgramFiles $t
        if (Test-Path -LiteralPath $full -PathType Container) { $jobPath += $full }
    }
    # The runner's settings (p2psandbox.exe --env-file; docs/commands/p2psandbox.md section "Windows").
    $lines = @(
        '# Written by config.ps1 at every start of the VM. Do not edit: the next start replaces it.',
        "P2P_SANDBOX_GATEWAY_ID=$gid",
        "P2P_SANDBOX_GATEWAY_PUBKEY_FILE=$pubFile",
        "P2P_SANDBOX_LISTEN=${ip}:$Port",
        "P2P_SANDBOX_WORK_DIR=$workDir",
        'P2P_SANDBOX_KILL_ALL=1',
        "P2P_SANDBOX_LOG_FILE=$logPath",
        'P2P_SANDBOX_PLATFORM=auto',
        ('P2P_SANDBOX_PATH=' + ($jobPath -join ';'))
    )
    # Write to a temporary name, then replace, so the runner never reads half a file.
    Set-Content -Encoding ASCII -Path "$pubFile.tmp" -Value $pub
    Move-Item -Force -Path "$pubFile.tmp" -Destination $pubFile
    Set-Content -Encoding ASCII -Path "$envFile.tmp" -Value $lines
    Move-Item -Force -Path "$envFile.tmp" -Destination $envFile
    Log "configured: gateway id and key checked, listening on port $Port"

    # --- 4. Start the runner --------------------------------------------------------------------------------------
    if (-not $NoSystem) {
        Enable-ScheduledTask -TaskName $RunnerTask | Out-Null
        Start-ScheduledTask -TaskName $RunnerTask
        Log 'runner task enabled and started'
    }
    exit 0
} catch {
    try { Log ('failed: ' + $_.Exception.Message) } catch { Write-Output ('failed: ' + $_.Exception.Message) }
    exit 1
}
