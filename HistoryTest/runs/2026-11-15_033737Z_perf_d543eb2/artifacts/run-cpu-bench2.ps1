# TEST HARNESS ONLY. CPU inference benchmark round 2 (thread "Speed up CPU model and test runs").
# Round 1 thread/batch configs failed on PowerShell quoting; this round uses key=value options.
# Part A: Docker (eval image p2p-ai/ollama:dev 0.40.15, same model dae161e27b0e) thread + batch sweep.
# Part B: a SECOND native Windows Ollama server on 127.0.0.1:11600 (the user's own server on 11434
# is not touched), CPU only via num_gpu=0, same model files. About 20 minutes.
# Security: container bench-ollama with cap-drop ALL, no-new-privileges, read-only root, port on
# 127.0.0.1 only; the native server binds 127.0.0.1 and is stopped at the end; no blob pruning.
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\bench
$py = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312\python.exe"
$out = "D:\p2p-ai-ci\bench\cb2-results.jsonl"
$log = "D:\p2p-ai-ci\bench\cb2.log"
Remove-Item $out, $log, D:\p2p-ai-ci\bench\cb2-done.txt -ErrorAction SilentlyContinue
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $log -Append }
function Bench($port, $label, $opts) {
  L "== $label opts=$opts"
  & $py cpu_bench.py --url "http://127.0.0.1:$port" --label $label --options $opts --repeats 1 --gen 128 --out $out *>> $log
  L "rc=$LASTEXITCODE"
}
L "start"
docker rm -f bench-ollama *> $null
docker run -d --name bench-ollama -v bench-ollama-models:/root/.ollama -p 127.0.0.1:11500:11434 --cap-drop ALL --security-opt no-new-privileges:true --read-only --tmpfs /tmp --memory 24g --memory-swap 24g --pids-limit 1024 -e OLLAMA_HOST=0.0.0.0:11434 -e OLLAMA_KEEP_ALIVE=-1 p2p-ai/ollama:dev *>> $log
for ($i = 0; $i -lt 60; $i++) { try { Invoke-RestMethod http://127.0.0.1:11500/api/version -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep 1 } }
Bench 11500 "D0b-default" "{}"
foreach ($t in 6, 8, 10, 12, 16, 20) { Bench 11500 "D1-thr$t" "num_thread=$t" }
Bench 11500 "D2-batch1024" "num_batch=1024"
docker rm -f bench-ollama *>> $log

# Part B: second native server.
$ollama = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Ollama\ollama.exe"
$psi = New-Object System.Diagnostics.ProcessStartInfo $ollama, "serve"
$psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
$psi.EnvironmentVariables["OLLAMA_HOST"] = "127.0.0.1:11600"
$psi.EnvironmentVariables["OLLAMA_KEEP_ALIVE"] = "10m"
$psi.EnvironmentVariables["OLLAMA_NOPRUNE"] = "1"
# Server log goes to the minimized console (not redirected, so a full pipe cannot block it).
$srv = [System.Diagnostics.Process]::Start($psi)
for ($i = 0; $i -lt 60; $i++) { try { $v = Invoke-RestMethod http://127.0.0.1:11600/api/version -TimeoutSec 2; break } catch { Start-Sleep 1 } }
L "native ollama $($v.version) pid=$($srv.Id)"
Bench 11600 "N0-native-cpu" "num_gpu=0"
foreach ($t in 8, 12, 16, 24) { Bench 11600 "N1-native-thr$t" "num_gpu=0,num_thread=$t" }
try { Invoke-RestMethod http://127.0.0.1:11600/api/ps -TimeoutSec 5 | ConvertTo-Json -Depth 4 *>> $log } catch {}
$kids = Get-CimInstance Win32_Process | Where-Object { $_.ParentProcessId -eq $srv.Id }
Stop-Process -Id $srv.Id -Force
$kids | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
L "native server stopped"
L "done"
"done" | Out-File D:\p2p-ai-ci\bench\cb2-done.txt
