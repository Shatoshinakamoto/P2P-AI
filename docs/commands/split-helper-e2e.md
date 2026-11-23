# `scripts/split_helper_e2e.py`

## Purpose
This script is the end-to-end test of the split helper ([p2psplit](p2psplit.md)), the desktop app's **Split a big model across my GPUs**. It runs real binaries on a real model. There are two modes:

- **`native`** makes a stand-in setup folder with `.env`, `secrets/` and `tls/`, laid out the way `setup.sh` makes them.
  - It runs `p2psplit init`, then the Go gateway natively over HTTPS with the helper's pipelines file and its CA in `SSL_CERT_DIR`. That is what `compose.split.yml` sets.
  - Then it runs `p2psplit run`.
  - It needs `host.docker.internal` to resolve to 127.0.0.1, for example through a hosts-file line on a test machine.
- **`compose`** uses a real `deploy/volunteer` setup made with `setup.sh --split-model`, with the gateway in its container. It runs only `p2psplit run` and the checks.

Checks:
1. `init` succeeds (native mode).
2. `run` becomes ready.
3. A non-streamed answer comes back through the gateway.
4. A streamed answer comes back with the same greedy text.
5. The head stayed resident (added 2026-11-23): p2pshard loaded its layers once, before it registered, and both answers used that one head (`resident head ready` appears once in `p2pshard.log`).
6. The gateway logs one audit line per plan (native mode).
7. On POSIX, the state folder is 0700 and its files are 0600.
8. The gateway-facing folder holds no private key.
9. The helper's CA has its name constraints.
10. Stopping the helper closes both stages' ports.

## Synopsis
```
python3 scripts/split_helper_e2e.py native --p2psplit BIN --gateway BIN --bin DIR --model FILE.gguf
    [--split K] [--backend cpu|vulkan|...] [--head-gpu I] [--tail-gpu J] [--tokens N] [--out DIR] [--keep]
python3 scripts/split_helper_e2e.py compose --p2psplit BIN --bin DIR --setup DEPLOY_VOLUNTEER [--tokens N] [--out DIR]
```

| Flag | Default | Description |
|---|---|---|
| `native`, `compose` | required | Mode (above) |
| `--p2psplit` | required | The helper binary |
| `--bin` | required | Folder with `p2pshard`, `p2p_stage_head`, `p2p_stage_worker` |
| `--gateway` | native: required | The Go gateway binary |
| `--model` | native: required | The GGUF file |
| `--setup` | compose: required | The setup folder |
| `--split`, `--backend`, `--head-gpu`, `--tail-gpu` | auto, `cpu`, 0, 0 | Passed to `p2psplit init` (native) |
| `--tokens` | 12 | New tokens per answer |
| `--out` | none | Writes `results.json` and the logs (gateway, helper, tail, p2pshard) for the HistoryTest record |
| `--keep` | off | Keeps the native work folder. **Debugging only**: it holds that run's keys |

**Needs:** Python 3.10+. Native mode also needs `openssl` on PATH.
**Privileges:** an ordinary user.

## Security
- Native mode makes every key per run from the OS CSPRNG and deletes it at the end (CWE-798).
- Compose mode reads the setup's admin key to call its gateway and never prints it (CWE-532).
- The gateway is always called over HTTPS with the setup CA pinned (CWE-295).
- No shell is used (CWE-78).

## Exit codes and output
Exit codes: 0 when all checks passed, 1 when any failed, 2 on a setup problem.

Output: one `PASS` or `FAIL` line per check, the answer, and the summary `split helper e2e: N passed, M failed`.

## Examples
```
# Cloud container (root, so the helper's test switch is set by the script)
echo "127.0.0.1 host.docker.internal" >> /etc/hosts
python3 scripts/split_helper_e2e.py native --p2psplit bin/p2psplit --gateway bin/gateway --bin bin \
  --model qwen2.5-0.5b-instruct-q4_0.gguf --split 12 --out out/
# Windows PC with Docker Desktop, after: bash deploy/volunteer/setup.sh --split-model --split-model-file D:/models/x.gguf
python scripts\split_helper_e2e.py compose --p2psplit deploy\volunteer\split-bin\p2psplit.exe ^
  --bin deploy\volunteer\split-bin --setup deploy\volunteer --out out
```
