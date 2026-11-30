# wb4-p2psandbox-check.ps1 -- test-only: p2psandbox --check in codex-elevated mode with (A) a user-only work folder
# under %LOCALAPPDATA% (must pass) and (B) a work folder under D:\p2p-ai-ci, which grants Everyone full control
# (must be refused by the sibling-write probe). Dummy gateway key (public data, not a secret). Normal user.
$base = "$env:LOCALAPPDATA\P2P-AI\p2psandbox-test"
New-Item -ItemType Directory -Force $base | Out-Null
[IO.File]::WriteAllText("$base\gw.pub", ('ab' * 32))
$env:P2P_SANDBOX_GATEWAY_ID = 'gw-test'
$env:P2P_SANDBOX_GATEWAY_PUBKEY_FILE = "$base\gw.pub"
$env:P2P_SANDBOX_BACKEND = 'codex-elevated'
$env:P2P_SANDBOX_CODEX_HELPER = 'D:\p2p-ai-ci\winbox\wb1\target\release\p2p-winbox-codex.exe'
$out = 'D:\p2p-ai-ci\winbox\wb4.log'
"=== A: work dir under LOCALAPPDATA (expect exit 0)" | Set-Content $out
$env:P2P_SANDBOX_WORK_DIR = "$base\work"
cmd /c "D:\p2p-ai-ci\winbox\wb3\p2psandbox.exe --check 2>&1" | ForEach-Object { $_ -replace [regex]::Escape($env:USERNAME), '<user>' } | Add-Content $out
"exit $LASTEXITCODE" | Add-Content $out
"=== B: work dir under D:\p2p-ai-ci (Everyone:F, expect refusal exit 2)" | Add-Content $out
New-Item -ItemType Directory -Force 'D:\p2p-ai-ci\winbox\wb4-everyone-work' | Out-Null
$env:P2P_SANDBOX_WORK_DIR = 'D:\p2p-ai-ci\winbox\wb4-everyone-work'
cmd /c "D:\p2p-ai-ci\winbox\wb3\p2psandbox.exe --check 2>&1" | ForEach-Object { $_ -replace [regex]::Escape($env:USERNAME), '<user>' } | Add-Content $out
"exit $LASTEXITCODE" | Add-Content $out
Get-Content $out
