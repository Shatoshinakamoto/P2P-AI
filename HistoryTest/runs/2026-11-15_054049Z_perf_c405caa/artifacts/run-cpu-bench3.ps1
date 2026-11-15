# TEST HARNESS ONLY. CPU benchmark round 3 (thread "Speed up CPU model and test runs"), about 30 minutes.
# Part A: speculative decoding. llama.cpp server (ghcr.io/ggml-org/llama.cpp:server-b11977, pinned by digest,
# created 2026-10-29) on the SAME GGUF file as the eval model (Ollama blob of qwen2.5-coder:7b, ID dae161e27b0e),
# first alone, then with qwen2.5-coder:0.5b as draft model. Same prompts, temperature 0: the answers' SHA-256
# must match between runs (speculative decoding must not change the answer).
# Part B: can a container reach a second native Ollama bound to 127.0.0.1:11600 via host.docker.internal
# (needed for the CPU-only host-Ollama eval option)? The user's own Ollama on 11434 is not touched.
# Security: containers with cap-drop ALL, no-new-privileges, read-only root, model volume mounted read-only,
# ports bound to 127.0.0.1 only; llama-server runs as nobody (65534) since its image has no USER; everything this script starts is removed at the end.
$ErrorActionPreference = "Continue"
Set-Location D:\p2p-ai-ci\bench
$py = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Python\Python312\python.exe"
$out = "D:\p2p-ai-ci\bench\cb3-results.jsonl"
$log = "D:\p2p-ai-ci\bench\cb3.log"
$img = "ghcr.io/ggml-org/llama.cpp:server-b11977@sha256:01c2bc28d51291536df2ccebe5c6af1cdec9ea9b2bd98ac59556408caf96d3f8"
Remove-Item $out, $log, D:\p2p-ai-ci\bench\cb3-done.txt -ErrorAction SilentlyContinue
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $log -Append }
$sec = @("--cap-drop","ALL","--security-opt","no-new-privileges:true","--read-only","--tmpfs","/tmp","--memory","24g","--memory-swap","24g","--pids-limit","1024")
L "start"

# 1) Draft model into the bench volume, and the blob paths of both models.
docker rm -f bench-ollama *> $null
docker run -d --name bench-ollama -v bench-ollama-models:/root/.ollama @sec -e OLLAMA_HOST=127.0.0.1:11434 p2p-ai/ollama:dev *>> $log
Start-Sleep 5
docker exec bench-ollama ollama pull qwen2.5-coder:0.5b *> $null
docker exec bench-ollama ollama list *>> $log
$big = (docker exec bench-ollama ollama show --modelfile qwen2.5-coder:7b | Select-String '^FROM ').Line.Substring(5).Trim()
$small = (docker exec bench-ollama ollama show --modelfile qwen2.5-coder:0.5b | Select-String '^FROM ').Line.Substring(5).Trim()
L "7b blob=$big 0.5b blob=$small"
docker rm -f bench-ollama *>> $log
$big = $big -replace '^/root/.ollama', '/models'
$small = $small -replace '^/root/.ollama', '/models'
docker pull $img *> $null
docker run --rm $img --version *>> $log
docker run --rm $img --help 2>&1 | Select-String -Pattern 'draft' | Out-File -Append $log

function Spec($label, $extra) {
  docker rm -f bench-llama *> $null
  $a = @("run","-d","--name","bench-llama","-v","bench-ollama-models:/models:ro","-p","127.0.0.1:11700:8080","--user","65534:65534") + $sec + @($img,
         "-m",$big,"--host","0.0.0.0","--port","8080","--ctx-size","8192","--parallel","1","--threads","12") + $extra
  & docker @a *>> $log
  for ($i = 0; $i -lt 120; $i++) { try { $h = Invoke-RestMethod http://127.0.0.1:11700/health -TimeoutSec 2; if ($h.status -eq "ok") { break } } catch { }; Start-Sleep 1 }
  L "== $label extra=$($extra -join ' ')"
  & $py cpu_bench.py --api llamacpp --url http://127.0.0.1:11700 --label $label --repeats 2 --gen 256 --out $out *>> $log
  L "rc=$LASTEXITCODE"
  docker logs --tail 15 bench-llama *>> $log
  docker rm -f bench-llama *>> $log
}
Spec "L0-llamacpp" @()
Spec "L1-spec-d16" @("-md",$small,"--draft-max","16","--draft-min","1")
Spec "L2-spec-d8" @("-md",$small,"--draft-max","8","--draft-min","1")

# 2) Host reachability for a native Ollama on loopback port 11600.
$ollama = "C:\Users\[REDACTED:username]\AppData\Local\Programs\Ollama\ollama.exe"
$psi = New-Object System.Diagnostics.ProcessStartInfo $ollama, "serve"
$psi.UseShellExecute = $false; $psi.CreateNoWindow = $true
$psi.EnvironmentVariables["OLLAMA_HOST"] = "127.0.0.1:11600"
$psi.EnvironmentVariables["OLLAMA_NOPRUNE"] = "1"
$srv = [System.Diagnostics.Process]::Start($psi)
Start-Sleep 5
docker run --rm --cap-drop ALL --security-opt no-new-privileges:true --read-only p2p-ai/ollama-guard:dev python -c "import urllib.request as u; print('host.docker.internal:11600 ->', u.urlopen('http://host.docker.internal:11600/api/version', timeout=5).read())" *>> $log
L "reach rc=$LASTEXITCODE"
$kids = Get-CimInstance Win32_Process | Where-Object { $_.ParentProcessId -eq $srv.Id }
Stop-Process -Id $srv.Id -Force
$kids | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
L "done"
"done" | Out-File D:\p2p-ai-ci\bench\cb3-done.txt
