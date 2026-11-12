<#
.SYNOPSIS
    Scratch checks of the Windows VM's runner scripts in PowerShell 7 on Linux (a container), for HistoryTest.
.DESCRIPTION
    1. Both scripts parse without errors and are ASCII only (Windows PowerShell 5.1 reads a file without a BOM in the
       system code page, so a non-ASCII character could change meaning).
    2. config.ps1 -NoSystem with -SourceDir and -ListenAddress: a good CD gives exit 0 and the expected runner.env and
       gateway.pub; every bad value gives exit 2 and leaves no runner.env (an old one is removed); a second line in
       gateway.id cannot add a setting; values from the CD never appear in config.log.
    Limits: PowerShell 7 on Linux, not Windows PowerShell 5.1; -NoSystem skips the firewall, the scheduled tasks and
    the CD and DHCP lookups (those need the VM).
#>
param([string]$Scripts = '/scripts', [string]$Work = '/work')
Set-StrictMode -Version 3.0
$ErrorActionPreference = 'Stop'
$PSStyle.OutputRendering = 'PlainText'
$script:pass = 0; $script:fail = 0
function Check([string]$Name, [bool]$Ok, [string]$Detail = '') {
    # Write-Host, not Write-Output: a check inside RunConfig must not end up in the function's return value.
    if ($Ok) { $script:pass++; Write-Host "PASS $Name" } else { $script:fail++; Write-Host "FAIL $Name $Detail" }
}

# --- 1. Parse and ASCII ---------------------------------------------------------------------------------------
foreach ($f in 'setup-runner.ps1', 'config.ps1') {
    $path = Join-Path $Scripts $f
    $tokens = $null; $errors = $null
    [System.Management.Automation.Language.Parser]::ParseFile($path, [ref]$tokens, [ref]$errors) | Out-Null
    Check "$f parses" ($errors.Count -eq 0) (($errors | ForEach-Object { "line $($_.Extent.StartLineNumber): $($_.Message)" }) -join '; ')
    $bytes = [System.IO.File]::ReadAllBytes($path)
    Check "$f is ASCII only" (-not ($bytes | Where-Object { $_ -gt 127 })) ''
}

# --- 2. config.ps1 -NoSystem ----------------------------------------------------------------------------------
$cfg = Join-Path $Scripts 'config.ps1'
$Key = '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'
$case = 0
function RunConfig([string]$Name, [int]$Want, $Id, $Pub, [string]$Ip = '[REDACTED:private-ip]', [switch]$OldEnv) {
    $script:case++
    $cd = Join-Path $Work "cd$script:case"; $out = Join-Path $Work "out$script:case"
    New-Item -ItemType Directory -Force -Path $cd, $out | Out-Null
    # Files are written as bytes, CRLF like the container's wrapper, so the test controls every byte.
    if ($null -ne $Id) { [System.IO.File]::WriteAllBytes((Join-Path $cd 'gateway.id'), [byte[]][System.Text.Encoding]::UTF8.GetBytes($Id)) }
    if ($null -ne $Pub) { [System.IO.File]::WriteAllBytes((Join-Path $cd 'gateway.pub'), [byte[]][System.Text.Encoding]::UTF8.GetBytes($Pub)) }
    if ($OldEnv) { Set-Content -Path (Join-Path $out 'runner.env') -Value 'P2P_SANDBOX_GATEWAY_ID=old' }
    & pwsh -NoProfile -NonInteractive -File $cfg -SourceDir $cd -ConfigDir $out -ListenAddress $Ip -NoSystem -WaitSeconds 1 | Out-Null
    $code = $LASTEXITCODE
    Check "$Name (exit $code)" ($code -eq $Want) "want $Want"
    return $out
}

$out = RunConfig 'good CD' 0 "gw-test`r`n" "$Key`r`n"
$lines = Get-Content -LiteralPath (Join-Path $out 'runner.env')
$want = @(
    '# Written by config.ps1 at every start of the VM. Do not edit: the next start replaces it.',
    'P2P_SANDBOX_GATEWAY_ID=gw-test',
    "P2P_SANDBOX_GATEWAY_PUBKEY_FILE=$(Join-Path $out 'gateway.pub')",
    'P2P_SANDBOX_LISTEN=[REDACTED:private-ip]:7400',
    "P2P_SANDBOX_WORK_DIR=$(Join-Path $out 'work')",
    'P2P_SANDBOX_KILL_ALL=1',
    "P2P_SANDBOX_LOG_FILE=$(Join-Path $out 'runner.log')",
    'P2P_SANDBOX_PLATFORM=auto')
Check 'good CD: runner.env lines' ((Compare-Object $lines $want -SyncWindow 0 | Measure-Object).Count -eq 0) ($lines -join ' | ')
Check 'good CD: gateway.pub' ((Get-Content -LiteralPath (Join-Path $out 'gateway.pub')) -ceq $Key) ''
Check 'good CD: no temporary files left' (-not (Test-Path (Join-Path $out '*.tmp'))) ''
$log = Get-Content -Raw -LiteralPath (Join-Path $out 'config.log')
Check 'good CD: log has the outcome' ($log -match 'configured: gateway id and key checked, listening on port 7400') $log
Check 'good CD: log has no value from the CD' (-not ($log -match 'gw-test' -or $log -match $Key -or $log -match '10\.0\.0\.5')) $log
Copy-Item -LiteralPath (Join-Path $out 'runner.env') -Destination (Join-Path $Work 'sample-runner.env')

$out = RunConfig 'second line cannot add a setting' 0 "gw-test`r`nP2P_SANDBOX_KILL_ALL=0`r`n" "$Key`r`n"
$lines = Get-Content -LiteralPath (Join-Path $out 'runner.env')
Check 'second line: KILL_ALL stays 1, once' ((@($lines | Where-Object { $_ -like 'P2P_SANDBOX_KILL_ALL=*' }) -join ',') -eq 'P2P_SANDBOX_KILL_ALL=1') ($lines -join ' | ')
$out = RunConfig 'spaces around values are trimmed' 0 "  gw-test  `n" "  $Key  `n"
Check 'trimmed id' ((Get-Content -LiteralPath (Join-Path $out 'runner.env'))[1] -ceq 'P2P_SANDBOX_GATEWAY_ID=gw-test') ''

$out = RunConfig 'gateway id with shell characters' 2 "gw;`$(id)`r`n" "$Key`r`n" -OldEnv
Check 'bad id: old runner.env removed' (-not (Test-Path (Join-Path $out 'runner.env'))) ''
Check 'bad id: no gateway.pub' (-not (Test-Path (Join-Path $out 'gateway.pub'))) ''
$log = Get-Content -Raw -LiteralPath (Join-Path $out 'config.log')
Check 'bad id: log names the file, not the value' ($log -match 'refused: gateway.id on the CD is not a gateway id' -and $log -notmatch 'id\)') $log
RunConfig 'gateway id of 65 characters' 2 (('g' * 65) + "`r`n") "$Key`r`n" | Out-Null
RunConfig 'gateway id empty' 2 "`r`n" "$Key`r`n" | Out-Null
RunConfig 'gateway id not ASCII' 2 "gw-t`u{00e9}st`r`n" "$Key`r`n" | Out-Null
RunConfig 'gateway.id missing' 2 $null "$Key`r`n" | Out-Null
RunConfig 'gateway.id larger than 256 bytes' 2 ("gw-test`r`n" + ('#' * 300)) "$Key`r`n" | Out-Null
RunConfig 'key of 63 hex characters' 2 "gw-test`r`n" ($Key.Substring(1) + "`r`n") | Out-Null
RunConfig 'key not hex' 2 "gw-test`r`n" ($Key.Substring(1) + "g`r`n") | Out-Null
RunConfig 'key missing' 2 "gw-test`r`n" $null -OldEnv | Out-Null
RunConfig 'listen address [REDACTED:private-ip]' 2 "gw-test`r`n" "$Key`r`n" '[REDACTED:private-ip]' | Out-Null
RunConfig 'listen address 1.2.3 (short form)' 2 "gw-test`r`n" "$Key`r`n" '1.2.3' | Out-Null
RunConfig 'listen address IPv6' 2 "gw-test`r`n" "$Key`r`n" '::1' | Out-Null
RunConfig 'listen address with a port' 2 "gw-test`r`n" "$Key`r`n" '[REDACTED:private-ip]:80' | Out-Null
# A bad parameter: Windows PowerShell and PowerShell both refuse it before the script body runs.
& pwsh -NoProfile -NonInteractive -File $cfg -SourceDir (Join-Path $Work 'cd1') -ConfigDir (Join-Path $Work 'outw') -ListenAddress [REDACTED:private-ip] -NoSystem -WaitSeconds 0 2>$null | Out-Null
Check "WaitSeconds 0 refused (exit $LASTEXITCODE)" ($LASTEXITCODE -ne 0 -and -not (Test-Path (Join-Path $Work 'outw/runner.env'))) ''

Write-Output "powershell checks: $script:pass passed, $script:fail failed"
if ($script:fail -ne 0) { exit 1 }
