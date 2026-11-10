# scripts/ollama_models.py

Picks the Ollama models this machine can run and, with `--pull`, downloads them through the dev stack's real Ollama.
Added 2026-11-10 at the maintainer's request (Pheonix). Needs Python 3.9+; `--pull` needs Docker. No root.

```
python scripts/ollama_models.py [--ram-gb N] [--vram-gb N] [--disk-gb N] [--max-models N] [--allow-cloud] [--json] [--pull] [--candidates FILE]
```

| Flag | Default | What it does |
|---|---|---|
| `--ram-gb`, `--vram-gb`, `--disk-gb` | detected | Override the detected RAM, VRAM of one device, free disk (plan for another machine). |
| `--max-models` | 4 | Most local models to choose. |
| `--allow-cloud` | off | Also list the cloud entries. **Their prompts leave this machine**; they need `ollama signin` and are never pulled by `--pull`. |
| `--json` | off | Print the plan as JSON. |
| `--pull` | off | Run `docker compose ... --profile init run --rm ollama-pull` with `P2P_MODEL` set to the chosen tags (needs `deploy/.env` from `generate_env.py`). Exit 3 when it fails. |
| `--candidates` | `deploy/ollama-models.json` | Candidate list ([../files/ollama-models.md](../files/ollama-models.md)). |

Windows: NVIDIA via `nvidia-smi`, other adapters (AMD, Intel) from the display-adapter registry keys (real 64-bit VRAM). A GPU the Docker Ollama cannot use (AMD on Windows or macOS, Intel, Apple) is reported and left out of the plan; the CPU plan is capped at 16 GB so a big-RAM machine is not sent a 70B model.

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
