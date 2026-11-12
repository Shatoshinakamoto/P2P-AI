<#
.SYNOPSIS
    Installs the P2P-AI Windows sandbox runner in the VM, once, during the prepare step.

.DESCRIPTION
    deploy/volunteer/windows/oem/p2p/setup-runner.ps1 (docs/files/windows-vm-oem.md, docs/features/sandbox-runner.md
    section "Windows runner"). install.bat runs it as the VM's administrator at the end of the automatic install,
    before the VM shuts down. It:
      1. copies p2psandbox.exe and config.ps1 from C:\OEM\p2p to C:\p2p\bin;
      2. creates the runner account "p2prunner": a standard local account (member of Users only) with a random
         32-character password that is never written anywhere, so nobody can log on with it;
      3. sets the folders' access: C:\p2p is SYSTEM and Administrators full, the runner account read and run only;
         the runner account may change C:\p2p\work (its workspaces) and C:\p2p\log (its log) and nothing else;
      4. turns Windows Firewall on in every profile with inbound and outbound connections blocked, turns off every
         outbound allow rule except the DHCP client's, and adds one inbound rule: TCP port 7400, the runner's
         program only, from the VM's own subnet only (the Docker network win_internal);
      5. registers two scheduled tasks: "P2P-AI config" (SYSTEM, at every start: config.ps1 reads the read-only
         configuration CD, then enables and starts the runner) and "P2P-AI runner" (the runner account, S4U logon
         with no stored password, restarted within a minute if it stops), registered disabled so that it never runs
         before config.ps1 has checked its settings.
    Every step writes one line to standard output (install.bat sends it to C:\OEM\install.log).

    Trust boundary: runs elevated inside the guest, before any job exists; reads only C:\OEM\p2p.

    Security controls: least privilege (a standard account, no stored password, S4U logon: NIST AC-6, IA-5, CWE-250,
    CWE-798); deny by default on the network (NIST SC-7, CM-7; the runner checks it again at every start); access
    lists that let the runner account change only its work and log folders (NIST AC-3, CWE-732).

.OUTPUTS
    Exit code 0 when every step worked, 1 when one failed (the runner is then not usable; setup.sh --windows reports
    the prepare step as finished; the reason is in C:\OEM\install.log, and a health check through the bridge to
    the node, in the next part, reports a missing runner).

.NOTES
    Dependencies: Windows PowerShell 5.1 and the in-box modules Microsoft.PowerShell.LocalAccounts, NetSecurity and
    ScheduledTasks. Nothing is downloaded.
#>
[CmdletBinding()]
param()

Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'

$Bin = 'C:\p2p\bin'
$Account = 'p2prunner'
$Port = 7400

function Step([string]$Text) { Write-Output ("[p2p-runner] " + $Text) }

try {
    # --- 1. Files ---------------------------------------------------------------------------------------------
    Step '1. runner files to C:\p2p\bin'
    foreach ($d in 'C:\p2p', $Bin, 'C:\p2p\config', 'C:\p2p\work', 'C:\p2p\log') {
        New-Item -ItemType Directory -Force -Path $d | Out-Null
    }
    Copy-Item -Force -Path 'C:\OEM\p2p\p2psandbox.exe', 'C:\OEM\p2p\config.ps1' -Destination $Bin

    # --- 2. The runner account --------------------------------------------------------------------------------
    Step '2. runner account (standard user, random password never stored)'
    # SECURITY: 32 characters from a CSPRNG (System.Security.Cryptography.RandomNumberGenerator); the password exists
    # only in this process's memory and is dropped at once. The tasks use S4U, which needs no password (CWE-798).
    $alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!#%+-=?@'
    $bytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($bytes)
    $rng.Dispose()
    $secure = New-Object System.Security.SecureString
    foreach ($b in $bytes) { $secure.AppendChar($alphabet[$b % $alphabet.Length]) }
    [Array]::Clear($bytes, 0, $bytes.Length)
    if (Get-LocalUser -Name $Account -ErrorAction SilentlyContinue) {
        Set-LocalUser -Name $Account -Password $secure
    } else {
        New-LocalUser -Name $Account -Password $secure -PasswordNeverExpires -UserMayNotChangePassword `
            -AccountNeverExpires -Description 'P2P-AI sandbox runner (no interactive use)' | Out-Null
    }
    $secure.Dispose()
    # Users (S-1-5-32-545) only: never Administrators. Named by SID, so it works in every display language.
    $users = Get-LocalGroup -SID 'S-1-5-32-545'
    if (-not (Get-LocalGroupMember -Group $users -ErrorAction SilentlyContinue | Where-Object { $_.Name -like "*\$Account" })) {
        Add-LocalGroupMember -Group $users -Member $Account
    }
    $admins = Get-LocalGroup -SID 'S-1-5-32-544'
    if (Get-LocalGroupMember -Group $admins | Where-Object { $_.Name -like "*\$Account" }) {
        throw 'the runner account must not be an administrator'
    }
    $sid = (Get-LocalUser -Name $Account).SID.Value

    # S4U tasks need "Log on as a batch job". secedit sets the listed right to exactly the listed holders, so the
    # Windows defaults (Administrators, Backup Operators, Performance Log Users) are listed with the runner account.
    $inf = Join-Path $env:windir 'Temp\p2p-batch-logon.inf'
    $db = Join-Path $env:windir 'Temp\p2p-batch-logon.sdb'
    @(
        '[Unicode]', 'Unicode=yes', '[Version]', 'signature="$CHICAGO$"', 'Revision=1', '[Privilege Rights]',
        "SeBatchLogonRight = *S-1-5-32-544,*S-1-5-32-551,*S-1-5-32-559,*$sid"
    ) | Set-Content -Encoding Unicode -Path $inf
    & "$env:windir\System32\secedit.exe" /configure /db $db /cfg $inf /areas USER_RIGHTS /quiet
    if ($LASTEXITCODE -ne 0) { throw "secedit exit code $LASTEXITCODE" }
    Remove-Item -Force $inf, $db -ErrorAction SilentlyContinue

    # --- 3. Access lists ----------------------------------------------------------------------------------------
    Step '3. folder access (the runner account changes only C:\p2p\work and C:\p2p\log)'
    $icacls = "$env:windir\System32\icacls.exe"
    # SECURITY: no inherited entries (no Users, no Authenticated Users); SYSTEM and Administrators full; the runner
    # account may read and run. Then the two folders it must write (CWE-732, NIST AC-3). config.ps1 (SYSTEM) writes
    # only to C:\p2p\config, never to these two, so a link the runner account puts there cannot redirect a SYSTEM
    # write (CWE-59).
    & $icacls 'C:\p2p' /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' "*${sid}:(OI)(CI)RX" /T /C /Q
    if ($LASTEXITCODE -ne 0) { throw "icacls C:\p2p exit code $LASTEXITCODE" }
    # Full control of the work root: the runner labels each workspace low (needs WRITE_OWNER) and deletes it.
    & $icacls 'C:\p2p\work' /grant:r "*${sid}:(OI)(CI)F" /C /Q
    if ($LASTEXITCODE -ne 0) { throw "icacls C:\p2p\work exit code $LASTEXITCODE" }
    & $icacls 'C:\p2p\log' /grant:r "*${sid}:(OI)(CI)M" /C /Q
    if ($LASTEXITCODE -ne 0) { throw "icacls C:\p2p\log exit code $LASTEXITCODE" }

    # --- 4. Firewall ----------------------------------------------------------------------------------------------
    Step '4. firewall: block in and out, no outbound allow rule but DHCP, one inbound rule for the runner'
    # SECURITY: deny by default both ways (NIST SC-7). Windows ships enabled outbound allow rules by program (a
    # browser's, for example), and a job could start such a program, so every one is turned off except the DHCP
    # client's, which matches the DHCP service only. The runner refuses to start if this ever changes.
    Set-NetFirewallProfile -All -Enabled True -DefaultInboundAction Block -DefaultOutboundAction Block
    Get-NetFirewallRule -Direction Outbound -Action Allow -Enabled True -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -ne 'CoreNet-DHCP-Out' } | Disable-NetFirewallRule
    Get-NetFirewallRule -Name 'P2P-AI-Runner-In' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    # SECURITY: one port, the runner's program, the VM's own subnet only. A rule by program also covers a copy of
    # p2psandbox.exe that a job starts, so the port and the subnet are named too: the runner holds the port, and
    # only the containers of win_internal (the bridge) are on that subnet.
    New-NetFirewallRule -Name 'P2P-AI-Runner-In' -DisplayName 'P2P-AI sandbox runner' -Direction Inbound `
        -Action Allow -Protocol TCP -LocalPort $Port -RemoteAddress LocalSubnet -Program "$Bin\p2psandbox.exe" `
        -Profile Any | Out-Null

    # --- 5. Scheduled tasks ---------------------------------------------------------------------------------------
    Step '5. scheduled tasks: P2P-AI config (SYSTEM, at start) and P2P-AI runner (runner account, S4U)'
    $ps = "$env:windir\System32\WindowsPowerShell\v1.0\powershell.exe"
    $cfgAction = New-ScheduledTaskAction -Execute $ps `
        -Argument "-NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $Bin\config.ps1"
    $cfgPrincipal = New-ScheduledTaskPrincipal -UserId 'S-1-5-18' -LogonType ServiceAccount -RunLevel Highest
    $cfgSettings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit (New-TimeSpan -Minutes 10) -AllowStartIfOnBatteries `
        -DontStopIfGoingOnBatteries
    Register-ScheduledTask -Force -TaskName 'P2P-AI config' -Action $cfgAction -Principal $cfgPrincipal `
        -Settings $cfgSettings -Trigger (New-ScheduledTaskTrigger -AtStartup) | Out-Null

    # The runner: no console, no environment, so its settings come from the file config.ps1 writes (--env-file).
    $runAction = New-ScheduledTaskAction -Execute "$Bin\p2psandbox.exe" -Argument '--env-file C:\p2p\config\runner.env'
    # SECURITY: S4U logon: the task runs as the runner account without a stored password, with a limited token
    # (never elevated) and no network credentials (NIST IA-5, AC-6).
    $runPrincipal = New-ScheduledTaskPrincipal -UserId $Account -LogonType S4U -RunLevel Limited
    # No time limit; one instance; a trigger every minute starts it again if it stopped (a second start while it
    # runs is ignored).
    $runSettings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew `
        -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable
    $again = New-ScheduledTaskTrigger -Once -At (Get-Date).Date -RepetitionInterval (New-TimeSpan -Minutes 1)
    Register-ScheduledTask -Force -TaskName 'P2P-AI runner' -Action $runAction -Principal $runPrincipal `
        -Settings $runSettings -Trigger $again | Out-Null
    # SECURITY: disabled until config.ps1 has checked this start's settings (fail closed); config.ps1 disables it
    # again at the beginning of every start.
    Disable-ScheduledTask -TaskName 'P2P-AI runner' | Out-Null

    Step 'done'
    exit 0
} catch {
    # The message names the step's command, never a secret (the password is gone before any step that can fail).
    Write-Output ("[p2p-runner] FAILED: " + $_.Exception.Message)
    exit 1
}
