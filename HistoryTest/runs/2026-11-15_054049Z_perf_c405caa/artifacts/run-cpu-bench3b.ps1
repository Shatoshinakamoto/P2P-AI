# TEST HARNESS ONLY. CPU benchmark round 3b (thread "Speed up CPU model and test runs"), about 15 minutes. Re-runs only the two draft-model cases of round 3:
# build b11977 removed --draft-max/--draft-min (round 3 log), so they now use --spec-draft-n-max/--spec-draft-n-min.
# Round 3 already measured L0 (no draft) and the host reachability (Part B, reached).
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
$out = "D:\p2p-ai-ci\bench\cb3b-results.jsonl"
$log = "D:\p2p-ai-ci\bench\cb3b.log"
$img = "ghcr.io/ggml-org/llama.cpp:server-b11977@sha256:01c2bc28d51291536df2ccebe5c6af1cdec9ea9b2bd98ac59556408caf96d3f8"
Remove-Item $out, $log, D:\p2p-ai-ci\bench\cb3b-done.txt -ErrorAction SilentlyContinue
function L($m) { "$(Get-Date -Format o) $m" | Tee-Object -FilePath $log -Append }
$sec = @("--cap-drop","ALL","--security-opt","no-new-privileges:true","--read-only","--tmpfs","/tmp","--memory","24g","--memory-swap","24g","--pids-limit","1024")
L "start"

# Blob paths of both models, as round 3 read them with `ollama show --modelfile` (same volume, unchanged).
$big = "/models/models/blobs/sha256-60e05f2100071479f596b964f89f510f057ce397ea22f2833a0cfe029bfc2463"
$small = "/models/models/blobs/sha256-20693aeb02c63304e263a72453b6ab89e1c700a87c6948cac523ac1e6f7cade0"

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
Spec "L1-spec-d16" @("-md",$small,"--spec-type","draft-simple","--spec-draft-n-max","16","--spec-draft-n-min","1")
Spec "L2-spec-d8" @("-md",$small,"--spec-type","draft-simple","--spec-draft-n-max","8","--spec-draft-n-min","1")
L "done"
"done" | Out-File D:\p2p-ai-ci\bench\cb3b-done.txt
