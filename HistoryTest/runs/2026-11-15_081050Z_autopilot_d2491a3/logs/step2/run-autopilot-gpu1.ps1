<#
.SYNOPSIS
  run-autopilot-gpu1.ps1 -- TEST HARNESS ONLY. Autopilot quick tier on the GPU ("Optimize GPU model and test runs").
.DESCRIPTION
  Same as the CPU final batch phase 1 (run-autopilot-final1.ps1, HistoryTest 2026-11-15_064806Z_autopilot_86b6177):
  same model qwen2.5-coder:7b (ID dae161e27b0e), same tasks (two_files, inventory, calc, each twice, two at once),
  SMOKE_MAX_CYCLES=3, SMOKE_AP_TIMEOUT_S=1200, TERSE=true, AUTO_TEST=true, PROTECT_TESTS=true, record proxy in path.
  Only difference: the second native Ollama keeps the model on the GPU (no num_gpu=0) with the settings from the
  GPU bench (-Fa, -Kv, -Np). The replay phase 2 is left out (engine-only, unrelated to the GPU).
  Code: git archive of main d2491a3 (tarball, SHA-256 checked before extract). Images are rebuilt from it with --build,
  so the shared tags no longer carry the unmerged load-test build.
  Security: throw-away stack (Auto-approve on), own compose project ap-g1, no host ports (noports.yml); the bench Ollama
  binds 127.0.0.1:11600 only and is stopped at the end with its llama-server children; the user's Ollama (11434) and
  stack are not touched; aborts if the user's Ollama holds a model (shared VRAM would skew results).
  Logs: D:\p2p-ai-ci\logs\g1-*.
#>
param([string]$Fa = "1", [ValidateSet("f16","q8_0")][string]$Kv = "q8_0", [ValidateRange(1,8)][int]$Np = 2)
$ErrorActionPreference = "Continue"
$env:PATH = "C:\Program Files\Go\bin;C:\Program Files\nodejs;C:\Program Files\Docker\Docker\resources\bin;$env:PATH"
$root = "D:\p2p-ai-ci"; $logs = "$root\logs"; $tgz = "$root\gpu\gpu1-d2491a3.tar.gz"
$wantSha = "4531b115110083aab6ead71a42087762e09429afce88d79f1397b84bfdef7bbd"
New-Item -ItemType Directory -Force $logs | Out-Null
Remove-Item "$logs\g1-*" -ErrorAction SilentlyContinue
$sum = "$logs\g1-summary.txt"
function L($m) { "$((Get-Date).ToUniversalTime().ToString('o')) $m" | Tee-Object -FilePath $sum -Append }
L "start fa=$Fa kv=$Kv np=$Np commit=d2491a3"

# SECURITY: integrity check of the code under test before it is unpacked (NIST SI-7).
$got = (Get-FileHash -Algorithm SHA256 $tgz).Hash.ToLower()
if ($got -ne $wantSha) { L "tarball hash mismatch $got"; exit 1 }
try { if ((Invoke-RestMethod -TimeoutSec 3 http://127.0.0.1:11434/api/ps).models.Count -gt 0) { L "ABORT user Ollama has a model loaded"; exit 3 } } catch {}

Set-Location $root
if (Test-Path "$root\g1") { Remove-Item -Recurse -Force "$root\g1" }
New-Item -ItemType Directory "$root\g1" | Out-Null
tar -xzf $tgz -C "$root\g1" *> "$logs\g1-extract.log"
Set-Location "$root\g1"
python deploy\generate_env.py *> "$logs\g1-env.log"

$env:NODE_LANG = "go"; $env:GATEWAY_NODE_REQUIRE_APPROVAL = "false"; $env:GATEWAY_EXEC = "all"
$env:GATEWAY_WORKSPACE_SYNC = "true"; $env:GATEWAY_WORKSPACE_TOOLS = "true"; $env:GATEWAY_AGENT_RUNS = "true"
$env:GATEWAY_AUTO_IMPROVE = "true"; $env:GATEWAY_AUTOPILOT = "true"
$env:GATEWAY_AUTOPILOT_AUTO_APPROVE = "true"   # EXPERIMENTAL: throw-away stack only
$env:GATEWAY_AUTOPILOT_TERSE = "true"; $env:GATEWAY_AUTOPILOT_AUTO_TEST = "true"; $env:GATEWAY_AUTOPILOT_PROTECT_TESTS = "true"
$env:P2P_NODE_MCP_NODE_PATH = "/usr/local/bin/node"; $env:P2P_NODE_SANDBOX_SOCKET = "/run/p2p-sandbox/sandbox.sock"
$env:SANDBOX_TOOLKIT = "dev-core-debian12"; $env:P2P_MODEL = "qwen2.5-coder:7b"; $env:P2P_NODE_RAM_GB = "48"
$env:SMOKE_REQUIRE_REAL = "1"; $env:SMOKE_AUTO_APPROVE = "1"; $env:SMOKE_AP_TIMEOUT_S = "1200"
$env:SMOKE_MAX_CYCLES = "3"; $env:SMOKE_SKIP_IMPROVE = "1"
Remove-Item Env:P2P_NODE_MODELS -ErrorAction SilentlyContinue
$ts = (Get-Date).ToUniversalTime().ToString("yyyyMMdd-HHmmss")
$env:P2P_REPLAY_DIR = "$root\replay\gpu1-$ts"; $env:P2P_REPLAY_MODE = "record"
New-Item -ItemType Directory -Force $env:P2P_REPLAY_DIR | Out-Null

$ollama = Join-Path $env:LOCALAPPDATA "Programs\Ollama\ollama.exe"
$id = (& $ollama list | Select-String '^qwen2.5-coder:7b\s').Line
L "host model: $id"
if ($id -notmatch 'dae161e27b0e') { L "model is not ID dae161e27b0e; stop (not comparable)"; exit 1 }
$psi = New-Object System.Diagnostics.ProcessStartInfo $ollama, "serve"
$psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
$psi.EnvironmentVariables["OLLAMA_HOST"] = "127.0.0.1:11600"     # SECURITY: loopback only
$psi.EnvironmentVariables["OLLAMA_NUM_PARALLEL"] = "$Np"
$psi.EnvironmentVariables["OLLAMA_FLASH_ATTENTION"] = $Fa
$psi.EnvironmentVariables["OLLAMA_KV_CACHE_TYPE"] = $Kv
$psi.EnvironmentVariables["OLLAMA_MAX_LOADED_MODELS"] = "1"
$psi.EnvironmentVariables["OLLAMA_KEEP_ALIVE"] = "-1"; $psi.EnvironmentVariables["OLLAMA_NOPRUNE"] = "1"
$srv = [System.Diagnostics.Process]::Start($psi)
try {
  for ($i = 0; $i -lt 60; $i++) { try { Invoke-RestMethod http://127.0.0.1:11600/api/version -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep 1 } }
  $env:P2P_HOST_OLLAMA_URL = "http://host.docker.internal:11600"; $env:P2P_HOST_OLLAMA_MODELS = "qwen2.5-coder:7b"
  Remove-Item Env:P2P_HOST_OLLAMA_NUM_GPU, Env:P2P_HOST_OLLAMA_NUM_THREAD -ErrorAction SilentlyContinue  # GPU placement
  $env:P2P_REPLAY_UPSTREAM = "http://ollama-guard:11434"
  $files = @("-f","deploy\compose.yml","-f","deploy\compose.host-ollama.yml","-f","deploy\compose.replay.yml","-f","$root\noports.yml")
  $dc = @("compose","-p","ap-g1") + $files + @("--env-file","deploy\.env","--profile","sandbox")

  $u0 = Get-Date
  & docker @dc config *> "$logs\g1-config.log"
  & docker @dc up --build --force-recreate --remove-orphans --wait --wait-timeout 300 *>> "$logs\g1-up.log"
  L "up=$LASTEXITCODE"
  & docker @dc --profile autopilot build autopilot-e2e *>> "$logs\g1-up.log"
  L "setup wall=$([math]::Round(((Get-Date) - $u0).TotalMinutes,1)) min"

  function Task($t, $tag) {
    $a = $dc + @("--profile","autopilot","run","--rm","-e","SMOKE_FIXTURE=$t","-e","SMOKE_SKIP_IMPROVE=1","-e","SMOKE_MAX_CYCLES=3","autopilot-e2e")
    return Start-Process docker -ArgumentList $a -NoNewWindow -PassThru -RedirectStandardOutput "$logs\g1-$tag-$t.log" -RedirectStandardError "$logs\g1-$tag-$t.err"
  }
  function Report($t, $tag, $p) {
    L "$tag $t rc=$($p.ExitCode) wall=$([math]::Round(($p.ExitTime - $p.StartTime).TotalSeconds))s"
    Select-String -Path "$logs\g1-$tag-$t.log" -Pattern '"passed": (true|false)','"cycles"','"seconds"','"tokens"','^FAIL' | Select-Object -First 8 | % { "   " + $_.Line.Trim() } | Tee-Object -FilePath $sum -Append
  }
  $t0 = Get-Date
  foreach ($pair in @(@("two_files","inventory"), @("calc","two_files"), @("inventory","calc"))) {
    $n = (Get-Date -Format "HHmmss")
    $pa = Task $pair[0] "run$n-a"; Start-Sleep 20; $pb = Task $pair[1] "run$n-b"
    $pa.WaitForExit(); $pb.WaitForExit()
    Report $pair[0] "run$n-a" $pa; Report $pair[1] "run$n-b" $pb
  }
  L "tasks wall=$([math]::Round(((Get-Date) - $t0).TotalMinutes,1)) min"
  try { (Invoke-RestMethod http://127.0.0.1:11600/api/ps | ConvertTo-Json -Depth 5 -Compress) | Out-File "$logs\g1-ps.json" } catch {}
  & docker @dc logs gateway node *> "$logs\g1-stack.log"
  & docker @dc --profile autopilot down --volumes --remove-orphans *>> "$logs\g1-up.log"
} finally {
  # SECURITY: stop the bench Ollama and its llama-server children so nothing keeps VRAM or a port.
  Get-CimInstance Win32_Process -Filter "ParentProcessId=$($srv.Id)" | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  Stop-Process -Id $srv.Id -Force -ErrorAction SilentlyContinue
  L "bench Ollama 11600 stopped"
}
L "done total=$([math]::Round(((Get-Date) - $u0).TotalMinutes,1)) min"
"done" | Out-File "$logs\g1-done.txt"
