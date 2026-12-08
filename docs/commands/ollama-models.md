# scripts/ollama_models.py

Picks the Ollama models this machine can run and, with `--pull`, downloads them through the dev stack's real Ollama.
Added 2026-11-10 at the maintainer's request (Pheonix). Needs Python 3.9+; `--pull` needs Docker. No root.

```
python scripts/ollama_models.py [--ram-gb N] [--vram-gb N] [--disk-gb N] [--max-models N] [--allow-cloud] [--json] [--commercial-only] [--debug-detect] [--pull] [--candidates FILE]
```

| Flag | Default | What it does |
|---|---|---|
| `--ram-gb`, `--vram-gb`, `--disk-gb` | detected | Override the detected RAM, VRAM of one device, free disk (plan for another machine). |
| `--max-models` | 4 | Most local models to choose. |
| `--allow-cloud` | off | Also list the cloud entries. **Their prompts leave this machine**; they need `ollama signin` and are never pulled by `--pull`. |
| `--json` | off | Print the plan as JSON. |
| `--commercial-only` | off | ADR-056 L-F1: skip candidates whose `licence` is non-commercial (`qwen-research`, `cc-by-nc-*`, `mnpl-0.1`, `mrl`, FLUX dev NC). Today that removes `qwen2.5:3b` and `qwen2.5-coder:3b` (Qwen Research licence; the 0.5b/7b/14b sizes are Apache-2.0). Each skipped model is listed as a note. A bad `licence` value in the candidate file stops the script (exit 2). |
| `--debug-detect` | off | Also print what GPU detection tried (`detect:` lines, or `detect` in the JSON): registry key names, counts and error types. No machine identifiers. Use it when a GPU is not found. |
| `--pull` | off | Run `docker compose ... --profile init run --rm ollama-pull` with `P2P_MODEL` set to the chosen tags (needs `deploy/.env` from `generate_env.py`). Exit 3 when it fails. |
| `--candidates` | `deploy/ollama-models.json` | Candidate list ([../files/ollama-models.md](../files/ollama-models.md)). |

Windows: NVIDIA via `nvidia-smi`, other adapters (AMD, Intel) from the display-adapter registry keys (real 64-bit VRAM). A GPU the Docker Ollama cannot use (AMD on Windows or macOS, Intel, Apple) is reported and left out of the plan; the CPU plan is capped at 16 GB so a big-RAM machine is not sent a 70B model. Two registry places are read, because drivers differ in where they write the memory size: the display-adapter class key and `Control\Video`; the 64-bit `HardwareInformation.qwMemorySize` wins over the 32-bit `MemorySize` (which caps at 4 GB). Checked on a Windows PC with two AMD cards on 2026-11-11: both were found through `Control\Video` (the class key did not exist there). If `GPUs: none` is printed on a machine with a GPU, run with `--debug-detect` and report the `detect:` lines, or pass `--vram-gb`.

How it chooses: fast memory is the largest single GPU's VRAM (NVIDIA through `nvidia-smi`, AMD through sysfs on Linux, Apple
unified memory), or 60% of RAM without a GPU. A model must fit in `size_gb * 1.3`. Per role it takes the embedding model, a
tiny fast model, then the largest general and coder models that fit, within half the free disk. Exit 2: bad arguments or
candidate file. It prints the stack command with the right GPU file (`deploy/gpu/nvidia.yml`, or `amd.yml` on Linux).

Examples: `python scripts/ollama_models.py` (plan only); `python scripts/ollama_models.py --pull`;
`python scripts/ollama_models.py --ram-gb 8 --vram-gb 0 --json`. Bake the chosen models into the image instead of pulling:
`P2P_PRELOAD_MODELS="llama3.2:1b,qwen2.5:7b" docker compose -f deploy/compose.yml -f deploy/compose.ollama.yml build ollama`
([../../deploy/Dockerfile.ollama-dev](../../deploy/Dockerfile.ollama-dev); the build needs internet, the run does not).

Security: stdlib only, fixed argument lists (no shell), tags checked against an allow-list and taken only from the reviewed
candidate file (CWE-78, CWE-88); nothing secret is read. Tests: `python -m unittest scripts/test_ollama_models.py`.
