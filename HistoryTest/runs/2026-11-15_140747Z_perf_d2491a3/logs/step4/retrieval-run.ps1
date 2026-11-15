<#
.SYNOPSIS
  retrieval-run.ps1 -- step 4 of the GPU pass: embedding retrieval check (TEST TOOL ONLY).
.DESCRIPTION
  Starts the bench Ollama on 127.0.0.1:11600 (flash attention on, q8_0 KV, 2 models loaded at once), loads the
  coding model first so the embedding model runs NEXT TO it (the Halo pattern), then runs retrieval_bench.py on the
  code tree of main d2491a3 (D:\p2p-ai-ci\g1, unpacked by the step 2 run) with two embedding models.
  Security: loopback only (SC-7); the server and its children are stopped in finally{}; no file content is written,
  only scores and timings (CWE-532); aborts if the user's Ollama holds a model (shared VRAM, invalid numbers).
#>
param([switch]$Shared)  # -Shared: the owner allowed running beside their busy Ollama; timings are marked shared-GPU
$ErrorActionPreference = 'Stop'
$root = 'D:\p2p-ai-ci\gpu'; $stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMdd_HHmmss')
$out = Join-Path $root "out\$stamp-retrieval"; New-Item -ItemType Directory -Force -Path $out | Out-Null
function Log($m) { "$((Get-Date).ToUniversalTime().ToString('s'))Z $m" | Out-File -Append -Encoding utf8 (Join-Path $out 'run.log') }
try { if ((Invoke-RestMethod -TimeoutSec 3 http://127.0.0.1:11434/api/ps).models.Count -gt 0) { if ($Shared) { Log 'SHARED-GPU: owner Ollama has a model loaded; timings not comparable' } else { Log 'ABORT user Ollama busy'; exit 3 } } } catch {}
$ollama = Join-Path $env:LOCALAPPDATA 'Programs\Ollama\ollama.exe'
$env:OLLAMA_HOST = '127.0.0.1:11600'; $env:OLLAMA_FLASH_ATTENTION = '1'; $env:OLLAMA_KV_CACHE_TYPE = 'q8_0'
$env:OLLAMA_NUM_PARALLEL = '1'; $env:OLLAMA_MAX_LOADED_MODELS = '2'; $env:OLLAMA_KEEP_ALIVE = '10m'
$srv = Start-Process -FilePath $ollama -ArgumentList 'serve' -PassThru -WindowStyle Hidden -RedirectStandardError (Join-Path $out 'serve.log')
try {
  for ($i = 0; $i -lt 30; $i++) { Start-Sleep 1; try { Invoke-RestMethod -TimeoutSec 2 http://127.0.0.1:11600/api/version | Out-Null; break } catch {} }
  # Load the coding model first (16K context), as a volunteer node would have it loaded.
  $body = '{"model":"qwen2.5-coder:7b","prompt":"ok","stream":false,"options":{"num_ctx":16384,"num_predict":1}}'
  Invoke-RestMethod -Method Post -TimeoutSec 120 -ContentType 'application/json' -Body $body http://127.0.0.1:11600/api/generate | Out-Null
  Log 'coder loaded'
  foreach ($m in 'embeddinggemma-2:latest','qwen3-embedding:8b') {
    $safe = $m -replace '[^A-Za-z0-9]','_'
    & python -I (Join-Path $root 'retrieval_bench.py') --root 'D:\p2p-ai-ci\g1' --url http://127.0.0.1:11600 --model $m `
      --queries (Join-Path $root 'retrieval_queries.json') --out (Join-Path $out "result-$safe.json") 2>&1 | Out-File -Append -Encoding utf8 (Join-Path $out 'run.log')
    (Invoke-RestMethod http://127.0.0.1:11600/api/ps | ConvertTo-Json -Depth 5 -Compress) | Out-File -Append -Encoding utf8 (Join-Path $out 'ps.jsonl')
    Log "done $m"
  }
  Log 'DONE'
} finally {
  Get-CimInstance Win32_Process -Filter "ParentProcessId=$($srv.Id)" | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  Stop-Process -Id $srv.Id -Force -ErrorAction SilentlyContinue
}
