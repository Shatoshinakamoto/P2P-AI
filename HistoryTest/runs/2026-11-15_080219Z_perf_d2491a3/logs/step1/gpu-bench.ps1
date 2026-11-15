<#
.SYNOPSIS
  gpu-bench.ps1 -- GPU settings bench for the "Optimize GPU model and test runs" pass (test tool only).
.DESCRIPTION
  Starts a SECOND Ollama server on 127.0.0.1:11600 with its own settings (flash attention, KV cache
  type, parallel slots), reusing the user's model files, and times it with cpu_bench.py (PR 487).
  The user's own Ollama on :11434 and its machine-wide settings are never changed.
  Inputs: -Step (settings|moe). Outputs: JSON lines + log under D:\p2p-ai-ci\gpu\out\<stamp>\.
  Security: loopback bind only (NIST SC-7, CWE-668); the bench server is stopped in finally{} so it
  never outlives the run; no secrets read or written; prompts are fixed synthetic text, answers are
  stored only as SHA-256 by cpu_bench.py (CWE-532). Aborts (fails closed) if the user's Ollama has a
  model loaded, because shared VRAM would make the numbers invalid.
  Dependencies: Windows PowerShell 5.1+, Python 3.9+ (stdlib), Ollama 0.40.16 already installed.
#>
param([ValidateSet('settings','moe')][string]$Step = 'settings')
$ErrorActionPreference = 'Stop'
$root  = 'D:\p2p-ai-ci\gpu'
$stamp = (Get-Date).ToUniversalTime().ToString('yyyyMMdd_HHmmss')
$out   = Join-Path $root "out\$stamp-$Step"
New-Item -ItemType Directory -Force -Path $out | Out-Null
$log   = Join-Path $out 'bench.log'
function Log($m) { "$((Get-Date).ToUniversalTime().ToString('s'))Z $m" | Tee-Object -FilePath $log -Append }

$ollama = Join-Path $env:LOCALAPPDATA 'Programs\Ollama\ollama.exe'
$bench  = Join-Path $root 'cpu_bench.py'
$url    = 'http://127.0.0.1:11600'

# Each set: label, flash attention, KV cache type, parallel slots.
if ($Step -eq 'settings') {
  $model = 'qwen2.5-coder:7b'   # same model as every earlier round (ID dae161e27b0e)
  $sets = @(
    @{l='default';    fa='';  kv='f16';  np=1},
    @{l='fa-on';      fa='1'; kv='f16';  np=1},
    @{l='fa-on-q8';   fa='1'; kv='q8_0'; np=1},
    @{l='fa-on-q8-p4';fa='1'; kv='q8_0'; np=4}
  )
  # Prompt sizes ~4K, ~16K, ~32K tokens (about 3.5 chars per token for this text).
  $sizes = @(@{c=14000; ctx=8192}, @{c=56000; ctx=20480}, @{c=110000; ctx=36864})
} else {
  $model = 'qwen3-coder:30b'    # EXPERIMENT: MoE 30B-A3B, labeled separately from eval rounds
  $sets  = @(@{l='moe-fa-q8'; fa='1'; kv='q8_0'; np=1}, @{l='moe-default'; fa=''; kv='f16'; np=1})
  $sizes = @(@{c=28000; ctx=10240}, @{c=56000; ctx=20480})
}

function UserOllamaBusy {
  # SECURITY/VALIDITY: refuse to run while the user's Ollama holds a model in VRAM.
  try { $ps = Invoke-RestMethod -TimeoutSec 3 'http://127.0.0.1:11434/api/ps'; return ($ps.models.Count -gt 0) } catch { return $false }
}

function Stop-Bench($p) {
  # Ollama starts llama-server children; stop them first so no runner keeps VRAM after the bench.
  Get-CimInstance Win32_Process -Filter "ParentProcessId=$($p.Id)" | % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
}

$proc = $null
try {
  foreach ($s in $sets) {
    if (UserOllamaBusy) { Log "ABORT: user's Ollama on 11434 has a model loaded; results would be invalid"; exit 3 }
    # Settings apply only to this child process, never machine-wide.
    $env:OLLAMA_HOST = '127.0.0.1:11600'   # SECURITY: loopback only
    $env:OLLAMA_FLASH_ATTENTION = $s.fa
    $env:OLLAMA_KV_CACHE_TYPE   = $s.kv
    $env:OLLAMA_NUM_PARALLEL    = "$($s.np)"
    $env:OLLAMA_MAX_LOADED_MODELS = '1'
    $env:OLLAMA_KEEP_ALIVE = '5m'
    $proc = Start-Process -FilePath $ollama -ArgumentList 'serve' -PassThru -WindowStyle Hidden `
              -RedirectStandardError (Join-Path $out "serve-$($s.l).log")
    $up = $false
    for ($i = 0; $i -lt 30; $i++) { Start-Sleep 1; try { Invoke-RestMethod -TimeoutSec 2 "$url/api/version" | Out-Null; $up = $true; break } catch {} }
    if (-not $up) { Log "server did not start for $($s.l)"; exit 4 }
    Log "set $($s.l): fa=$($s.fa) kv=$($s.kv) np=$($s.np)"
    foreach ($z in $sizes) {
      $lbl = "$($s.l)-$($z.c)"
      $bargs = @($bench, '--url', $url, '--model', $model, '--label', $lbl, '--prompt-chars', "$($z.c)",
                '--gen', '256', '--repeats', '2', '--options', "num_ctx=$($z.ctx)", '--out', (Join-Path $out 'results.jsonl'))
      if ($s.np -gt 1) { $bargs += @('--parallel', "$($s.np)") }
      & python @bargs 2>&1 | Tee-Object -FilePath $log -Append
      if (UserOllamaBusy) { Log "WARN: user's Ollama loaded a model during $lbl; mark this set invalid" }
    }
    # Record where the model ran (size_vram vs size shows any spill to system RAM).
    try { (Invoke-RestMethod "$url/api/ps" | ConvertTo-Json -Depth 5 -Compress) | Out-File -Append (Join-Path $out 'ps.jsonl') } catch {}
    Stop-Bench $proc; $proc = $null; Start-Sleep 3
  }
  Log 'DONE'
} finally {
  # SECURITY: never leave the bench server running.
  if ($proc) { Stop-Bench $proc }
  Get-CimInstance Win32_Process -Filter "Name='ollama.exe'" | ? { $_.CommandLine -match ' serve' -and $_.ProcessId -ne $null } |
    ? { (Get-NetTCPConnection -OwningProcess $_.ProcessId -State Listen -ea 0).LocalPort -contains 11600 } |
    % { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
}
