# pwsh_checks.ps1 - PowerShell 7 checks of the gateway's Windows OS-tool scripts (scratch harness, archived in
# HistoryTest): every script parses without an error; the scripts that also work on Linux (disk_usage, processes,
# toolchains) run and print their markers; packages_list runs with and without a filter (no registry on Linux, so no
# output). Windows PowerShell 5.1 itself is checked on the PC (sys_windows_test.go TestGatewayOSToolScripts).
$ErrorActionPreference = 'Stop'
$fails = 0
foreach ($f in Get-ChildItem /s/*.ps1) {
  $tokens = $null; $errs = $null
  [void][System.Management.Automation.Language.Parser]::ParseFile($f.FullName, [ref]$tokens, [ref]$errs)
  if ($errs.Count -eq 0) { "PASS parse $($f.Name)" } else { "FAIL parse $($f.Name): $($errs[0].Message)"; $fails++ }
}
function Run($name, $marker) {
  $out = & pwsh -NoLogo -NoProfile -NonInteractive -File "/s/$name.ps1" 2>&1 | Out-String
  if ($LASTEXITCODE -ne 0) { "FAIL run ${name}: exit $LASTEXITCODE $out"; $script:fails++; return }
  if ($marker -and -not $out.Contains($marker)) { "FAIL run ${name}: no '$marker' in: $out"; $script:fails++; return }
  "PASS run ${name}: $($out.Trim().Split([Environment]::NewLine)[0])"
}
Run 'windowsDiskUsageScript' 'MB free of'
Run 'windowsProcessesScript' 'pwsh'
Run 'windowsToolchainsScript' 'go: '
Run 'windowsProgramsScript' ''
$env:P2P_TOOL_FILTER = 'zz-none-zz'
Run 'windowsProgramsScript' ''
"RESULT: $fails failed"
exit $fails
