# TEST HARNESS ONLY. Autopilot QUICK TIER with all CPU speed-ups (thread "Speed up CPU model and test runs").
# Same model as rounds 4 to 8 (qwen2.5-coder:7b, ID dae161e27b0e), same tasks (calc, two_files, inventory),
# SMOKE_MAX_CYCLES=3, SMOKE_AP_TIMEOUT_S=1200, as quick1; each task runs twice in phase 1. Changes vs quick1, one per plan rank:
#   1 RAM profile (owner's BIOS change; RAM speed and a decode benchmark are logged first)
#   2 GATEWAY_AUTOPILOT_TERSE=true   3 GATEWAY_AUTOPILOT_AUTO_TEST=true (ranks 2/3 as built by the Autopilot thread)
#   4 two tasks at once on 2 Ollama slots   7 native Windows Ollama, CPU only (num_gpu 0), 24 threads, via ollama-guard
#   6 record/replay proxy: phase 1 records, phase 2 re-runs the same tasks in hybrid mode (replayed answers)
#   5 speculative decoding is benchmark-only (bench round 3), not in this stack.
# Usage: powershell -File run-autopilot-final1.ps1 [-Mode host|docker]  (docker = bundled Ollama with 2 slots)
# START ONLY WHEN NO OTHER DOCKER RUN IS ACTIVE. About 45 to 70 minutes. Logs: D:\p2p-ai-ci\logs\f1-*.
# Security: throw-away stack (Auto-approve on), own compose project, no host ports (noports.yml); the second native
# Ollama binds 127.0.0.1:11600 only and is stopped at the end; the user's own Ollama (11434) and stack are not touched.
# Recordings (prompts and answers of the test projects) stay in D:\p2p-ai-ci\replay, outside the repo.
param([ValidateSet("host","docker")][string]$Mode = "host")
$ErrorActionPreference = "Continue"
$env:PATH = "C:\Program Files\Go\bin;C:\Program Files\nodejs;C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312;C:\Program Files\Docker\Docker\resources\bin;C:\Users\[REDACTED:username]\AppData\Local\GitHubDesktop\app-3.6.10\resources\app\git\cmd;$env:PATH"
$root = "D:\p2p-ai-ci"; $logs = "$root\logs"; $bundle = "$root\final1.bundle"
New-Item -ItemType Directory -Force $logs | Out-Null
Remove-Item "$logs\f1-*" -ErrorAction SilentlyContinue
$sum = "$logs\f1-summary.txt"
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $sum -Append }
L "start mode=$Mode"
Get-CimInstance Win32_PhysicalMemory | % { "RAM $($_.BankLabel) $([math]::Round($_.Capacity/1GB))GB configured=$($_.ConfiguredClockSpeed) rated-part=$($_.PartNumber)" } | Tee-Object -FilePath $sum -Append

Set-Location $root
if (Test-Path "$root\f1") { Remove-Item -Recurse -Force "$root\f1" }
git clone -q -b final1 $bundle f1 *> "$logs\f1-clone.log"
if (-not (Test-Path "$root\f1\.git")) { L "clone-failed"; exit 1 }
Set-Location "$root\f1"
L "sha=$(git rev-parse HEAD)"
python deploy\generate_env.py *> "$logs\f1-env.log"

# Stack settings (same as quick1 unless named above).
$env:NODE_LANG = "go"; $env:GATEWAY_NODE_REQUIRE_APPROVAL = "false"; $env:GATEWAY_EXEC = "all"
$env:GATEWAY_WORKSPACE_SYNC = "true"; $env:GATEWAY_WORKSPACE_TOOLS = "true"; $env:GATEWAY_AGENT_RUNS = "true"
$env:GATEWAY_AUTO_IMPROVE = "true"; $env:GATEWAY_AUTOPILOT = "true"
$env:GATEWAY_AUTOPILOT_AUTO_APPROVE = "true"   # EXPERIMENTAL: throw-away stack only
$env:GATEWAY_AUTOPILOT_TERSE = "true"; $env:GATEWAY_AUTOPILOT_AUTO_TEST = "true"
$env:P2P_NODE_MCP_NODE_PATH = "/usr/local/bin/node"; $env:P2P_NODE_SANDBOX_SOCKET = "/run/p2p-sandbox/sandbox.sock"
$env:SANDBOX_TOOLKIT = "dev-core-debian12"; $env:P2P_MODEL = "qwen2.5-coder:7b"; $env:P2P_NODE_RAM_GB = "48"
$env:SMOKE_REQUIRE_REAL = "1"; $env:SMOKE_AUTO_APPROVE = "1"; $env:SMOKE_AP_TIMEOUT_S = "1200"
$env:SMOKE_MAX_CYCLES = "3"; $env:SMOKE_SKIP_IMPROVE = "1"
Remove-Item Env:P2P_NODE_MODELS -ErrorAction SilentlyContinue
$ts = Get-Date -Format "yyyyMMdd-HHmmss"
$env:P2P_REPLAY_DIR = "$root\replay\final1-$ts"
New-Item -ItemType Directory -Force $env:P2P_REPLAY_DIR | Out-Null

$srv = $null
if ($Mode -eq "host") {
  # Second native Ollama on loopback:11600, 2 slots, CPU placement forced by the guard.
  $ollama = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Ollama\ollama.exe"
  $id = (& $ollama list | Select-String '^qwen2.5-coder:7b\s').Line
  L "host model: $id"
  if ($id -notmatch 'dae161e27b0e') { L "host qwen2.5-coder:7b is not ID dae161e27b0e; stop (not comparable)"; exit 1 }
  $psi = New-Object System.Diagnostics.ProcessStartInfo $ollama, "serve"
  $psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
  $psi.EnvironmentVariables["OLLAMA_HOST"] = "127.0.0.1:11600"; $psi.EnvironmentVariables["OLLAMA_NUM_PARALLEL"] = "2"
  $psi.EnvironmentVariables["OLLAMA_KEEP_ALIVE"] = "-1"; $psi.EnvironmentVariables["OLLAMA_NOPRUNE"] = "1"
  $srv = [System.Diagnostics.Process]::Start($psi)
  for ($i = 0; $i -lt 60; $i++) { try { Invoke-RestMethod http://127.0.0.1:11600/api/version -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep 1 } }
  python scripts\cpu_bench.py --url http://127.0.0.1:11600 --label F0-native-after-ram --options num_gpu=0,num_thread=24 --repeats 1 --gen 128 --out "$logs\f1-bench.jsonl" *>> $sum
  $env:P2P_HOST_OLLAMA_URL = "http://host.docker.internal:11600"; $env:P2P_HOST_OLLAMA_NUM_GPU = "0"
  $env:P2P_HOST_OLLAMA_NUM_THREAD = "24"; $env:P2P_HOST_OLLAMA_MODELS = "qwen2.5-coder:7b"
  $env:P2P_REPLAY_UPSTREAM = "http://ollama-guard:11434"
  $files = @("-f","deploy\compose.yml","-f","deploy\compose.host-ollama.yml","-f","deploy\compose.replay.yml","-f","$root\noports.yml")
} else {
  $env:P2P_OLLAMA_MEM_GB = "24"; $env:P2P_OLLAMA_NUM_PARALLEL = "2"
  $files = @("-f","deploy\compose.yml","-f","deploy\compose.ollama.yml","-f","deploy\compose.replay.yml","-f","$root\noports.yml")
}
$dc = @("compose","-p","ap-f1") + $files + @("--env-file","deploy\.env","--profile","sandbox")

# Setup time is logged on its own (quick1: 17 of 41 min were setup). Images are built once (phase 1);
# phase 2 reuses them, and the model pull is skipped when the model is already in the volume.
function Up($replayMode, [bool]$build) {
  $u0 = Get-Date
  $env:P2P_REPLAY_MODE = $replayMode
  & docker @dc config *> "$logs\f1-config-$replayMode.log"
  $b = @(); if ($build) { $b = @("--build") }
  if ($Mode -eq "docker") {
    & docker @dc up -d @b --wait ollama *>> "$logs\f1-up.log"
    $have = & docker @dc exec -T ollama ollama list 2>$null | Select-String '^qwen2.5-coder:7b\s'
    if ($have) { L "model already in volume; pull skipped" } else { & docker @dc --profile init run --rm ollama-pull *>> "$logs\f1-up.log" }
  }
  & docker @dc up @b --force-recreate --remove-orphans --wait --wait-timeout 300 *>> "$logs\f1-up.log"
  L "up($replayMode)=$LASTEXITCODE"
  if ($build) { & docker @dc --profile autopilot build autopilot-e2e *>> "$logs\f1-up.log" }
  L "setup($replayMode) wall=$([math]::Round(((Get-Date) - $u0).TotalMinutes,1)) min"
}
function Task($t, $tag) {
  $a = $dc + @("--profile","autopilot","run","--rm","-e","SMOKE_FIXTURE=$t","-e","SMOKE_SKIP_IMPROVE=1","-e","SMOKE_MAX_CYCLES=3","autopilot-e2e")
  return Start-Process docker -ArgumentList $a -NoNewWindow -PassThru -RedirectStandardOutput "$logs\f1-$tag-$t.log" -RedirectStandardError "$logs\f1-$tag-$t.err"
}
function Report($t, $tag, $p) {
  L "$tag $t rc=$($p.ExitCode) wall=$([math]::Round(($p.ExitTime - $p.StartTime).TotalSeconds))s"
  Select-String -Path "$logs\f1-$tag-$t.log" -Pattern '"passed": (true|false)','"cycles"','"seconds"','"tokens"','^FAIL' | Select-Object -First 8 | % { "   " + $_.Line.Trim() } | Tee-Object -FilePath $sum -Append
}

# Phase 1: record. Each task twice (two samples per task, so a pass-rate change is not one coin flip),
# always two runs at once on the 2 Ollama slots (rank 4).
$t0 = Get-Date
Up "record" $true
foreach ($pair in @(@("two_files","inventory"), @("calc","two_files"), @("inventory","calc"))) {
  $n = (Get-Date -Format "HHmmss")
  $pa = Task $pair[0] "rec$n-a"; Start-Sleep 20; $pb = Task $pair[1] "rec$n-b"
  $pa.WaitForExit(); $pb.WaitForExit()
  Report $pair[0] "rec$n-a" $pa; Report $pair[1] "rec$n-b" $pb
}
L "phase1 wall=$([math]::Round(((Get-Date) - $t0).TotalMinutes,1)) min"
& docker @dc logs ollama-replay *> "$logs\f1-replay-record.log"
& docker @dc logs gateway node *> "$logs\f1-stack-record.log"
# Fresh gateway/node state for phase 2, but keep this project's model volume (docker mode) so it is not pulled again.
& docker @dc --profile autopilot down --remove-orphans *>> "$logs\f1-up.log"
docker volume ls -q --filter "label=com.docker.compose.project=ap-f1" | Where-Object { $_ -notmatch 'ollama_models$' } | % { docker volume rm $_ *>> "$logs\f1-up.log" }

# Phase 2: hybrid replay of the same tasks, one at a time, fresh stack.
$t1 = Get-Date
Up "hybrid" $false
foreach ($t in "calc","two_files","inventory") { $p = Task $t "rep"; $p.WaitForExit(); Report $t "rep" $p }
L "phase2 wall=$([math]::Round(((Get-Date) - $t1).TotalMinutes,1)) min"
& docker @dc logs ollama-replay *> "$logs\f1-replay-hybrid.log"
$last = Select-String -Path "$logs\f1-replay-hybrid.log" -Pattern 'hit=' | Select-Object -Last 1
L "replay counters: $($last.Line)"
& docker @dc --profile autopilot down --volumes --remove-orphans *>> "$logs\f1-up.log"

if ($srv) {
  $kids = Get-CimInstance Win32_Process | Where-Object { $_.ParentProcessId -eq $srv.Id }
  Stop-Process -Id $srv.Id -Force; $kids | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  L "native Ollama 11600 stopped"
}
L "done total=$([math]::Round(((Get-Date) - $t0).TotalMinutes,1)) min"
"done" | Out-File "$logs\f1-done.txt"
