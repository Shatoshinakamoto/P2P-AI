# TEST HARNESS ONLY. CPU inference benchmark round 1 (thread "Speed up CPU model and test runs").
# Times qwen2.5-coder:7b (the Autopilot eval model) on CPU in the same Ollama image the eval rounds
# use (p2p-ai/ollama:dev, 0.40.15). Run 1b: answers are a whole-file rewrite (256 tokens), the pull is quiet, with one setting changed per configuration. About 30 minutes.
# Security: own container and volume names (bench-*), port bound to 127.0.0.1 only, cap-drop ALL,
# no-new-privileges, read-only root; removes only what it created. The user's own stack and host
# Ollama are not changed (host Ollama is only measured when nothing is loaded on it, and unloaded after).
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\bench
$py = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312\python.exe"
$out = "D:\p2p-ai-ci\bench\cb1-results.jsonl"
$log = "D:\p2p-ai-ci\bench\cb1.log"
Remove-Item $out, $log -ErrorAction SilentlyContinue
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $log -Append }
L "start"
docker version --format "docker {{.Server.Version}}" *>> $log
docker info --format "ncpu={{.NCPU}} mem={{.MemTotal}}" *>> $log

function Start-Bench($envs) {
  docker rm -f bench-ollama *> $null
  $a = @("run","-d","--name","bench-ollama","-v","bench-ollama-models:/root/.ollama","-p","127.0.0.1:11500:11434",
         "--cap-drop","ALL","--security-opt","no-new-privileges:true","--read-only","--tmpfs","/tmp",
         "--memory","24g","--memory-swap","24g","--pids-limit","1024","-e","OLLAMA_HOST=0.0.0.0:11434","-e","OLLAMA_KEEP_ALIVE=-1")
  foreach ($e in $envs) { $a += @("-e", $e) }
  $a += "p2p-ai/ollama:dev"
  & docker @a *>> $log
  for ($i = 0; $i -lt 60; $i++) { try { Invoke-RestMethod http://127.0.0.1:11500/api/version -TimeoutSec 2 | Out-Null; return } catch { Start-Sleep 1 } }
  L "server did not start"
}
function Bench($label, $opts, $extra) {
  L "== $label opts=$opts"
  $args2 = @("cpu_bench.py","--url","http://127.0.0.1:11500","--label",$label,"--options",$opts,"--out",$out) + $extra
  & $py @args2 *>> $log
  L "rc=$LASTEXITCODE"
}

# 1) Pull the model once into the bench volume (only internet step).
Start-Bench @()
docker exec bench-ollama ollama pull qwen2.5-coder:7b *> $null
docker exec bench-ollama ollama list *>> $log
docker exec bench-ollama sh -c "nproc; grep -c ^processor /proc/cpuinfo; grep -m1 'model name' /proc/cpuinfo" *>> $log

# 2) Baseline = eval-round settings (no options, defaults).
Bench "D0-default" "{}" @("--repeats","2")
docker exec bench-ollama ollama ps *>> $log
# 3) Thread sweep (num_thread per request reloads the runner).
foreach ($t in 8, 12, 16, 20) { Bench "D1-thr$t" "{`"num_thread`": $t}" @("--repeats","1") }
# 4) Batch size for prefill.
Bench "D2-batch1024" "{`"num_batch`": 1024}" @("--repeats","1")
# 5) Flash attention + q8_0 KV cache (server settings).
Start-Bench @("OLLAMA_FLASH_ATTENTION=1","OLLAMA_KV_CACHE_TYPE=q8_0")
Bench "D3-fa-q8kv" "{}" @("--repeats","1")
# 6) Two parallel slots: aggregate decode rate with two calls at once.
Start-Bench @("OLLAMA_NUM_PARALLEL=2")
Bench "D4-par2" "{}" @("--repeats","1","--parallel","2")
docker rm -f bench-ollama *>> $log

# 7) Host-native Windows Ollama, CPU only (num_gpu 0), only if nothing is loaded there.
try {
  $ps = Invoke-RestMethod http://127.0.0.1:11434/api/ps -TimeoutSec 5
  $v = Invoke-RestMethod http://127.0.0.1:11434/api/version -TimeoutSec 5
  L "host ollama $($v.version) loaded=$($ps.models.Count)"
  if ($ps.models.Count -eq 0) {
    & $py cpu_bench.py --url http://127.0.0.1:11434 --label H0-native-cpu --options '{"num_gpu": 0}' --repeats 1 --out $out *>> $log
    & $py cpu_bench.py --url http://127.0.0.1:11434 --label H1-native-cpu-thr12 --options '{"num_gpu": 0, "num_thread": 12}' --repeats 1 --out $out *>> $log
    Invoke-RestMethod http://127.0.0.1:11434/api/generate -Method Post -Body '{"model":"qwen2.5-coder:7b","prompt":"","keep_alive":0}' -ContentType application/json -TimeoutSec 60 | Out-Null
    L "host model unloaded"
  } else { L "host ollama busy, skipped" }
} catch { L "host ollama not reachable, skipped" }
L "done"
"done" | Out-File D:\p2p-ai-ci\bench\cb1-done.txt
