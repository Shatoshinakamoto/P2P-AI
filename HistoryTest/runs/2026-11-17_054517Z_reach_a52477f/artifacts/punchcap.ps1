# TEST ONLY: ADR-026 phase 2 two-NAT test, cone scenario with router packet capture (diagnostics).
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\reach2
git fetch -q origin claude/project-thread-vldxj2; git checkout -q FETCH_HEAD; "commit: $(git rev-parse --short HEAD)"
$out = "D:\p2p-ai-ci\reachjoin\punchcap-out"
if (Test-Path $out) { Remove-Item -Recurse -Force $out }
python scripts/punch_nat_e2e.py --scenario cone --capture --out $out 2>&1
"exit $LASTEXITCODE"
