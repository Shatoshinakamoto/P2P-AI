# pwsh_checks.ps1 - PowerShell 7 checks of the gateway's seven Windows tool scripts (scratch harness, archived in
# HistoryTest): every script parses without an error; event_log_tail's script refuses bad settings from the
# environment with "error: bad log or count" and exit 2 before it reads anything (the log name compared without
# case, as Windows does), and with good settings reaches its
# catch block on Linux (no Get-WinEvent there) and prints one "error:" line with exit 0 instead of a stack trace.
# Windows PowerShell 5.1 itself runs the scripts on the PC (sys_windows_test.go TestGatewayOSToolScripts).
$ErrorActionPreference = 'Stop'
$fails = 0
foreach ($f in Get-ChildItem /s/*.ps1) {
  $tokens = $null; $errs = $null
  [void][System.Management.Automation.Language.Parser]::ParseFile($f.FullName, [ref]$tokens, [ref]$errs)
  if ($errs.Count -eq 0) { "PASS parse $($f.Name)" } else { "FAIL parse $($f.Name): $($errs[0].Message)"; $fails++ }
}
function Ev($log, $count, $wantExit, $wantText) {
  $env:P2P_TOOL_LOG = $log; $env:P2P_TOOL_COUNT = $count
  $out = & pwsh -NoLogo -NoProfile -NonInteractive -File /s/windowsEventLogScript.ps1 2>&1 | Out-String
  $code = $LASTEXITCODE
  if ($code -ne $wantExit -or -not $out.Contains($wantText)) { "FAIL event log '$log' '$count': exit $code, output $out"; $script:fails++; return }
  "PASS event log '$log' '$count': exit $code, $($out.Trim())"
}
Ev 'Security' '5' 2 'error: bad log or count'
# Log names are case-insensitive in Windows and -notcontains ignores case, so 'system' passes the script's own check
# (the gateway's allow-list is exact and refuses it first): the script goes on to read the log.
Ev 'system' '5' 0 'error: '
Ev 'System; Get-Process' '5' 2 'error: bad log or count'
Ev '' '5' 2 'error: bad log or count'
Ev 'System' '0' 2 'error: bad log or count'
Ev 'System' '51' 2 'error: bad log or count'
Ev 'System' '5x' 2 'error: bad log or count'
Ev 'System' '' 2 'error: bad log or count'
Ev 'System' '5' 0 'error: '
Ev 'Application' '50' 0 'error: '
"RESULT: $fails failed"
exit $fails
