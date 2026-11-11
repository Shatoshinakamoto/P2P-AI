# Tutorial: a real Ollama in Docker, on the GPU (NVIDIA and AMD)

Written 2026-11-10 at the maintainer's request (Pheonix). The released Docker stacks run their own pinned Ollama,
so models run inside Docker and, with a GPU file, on the GPU. The test mock Ollama (`mock_ollama.py`) is only a
wiring check.

> **WARNING: an Ollama running outside Docker can conflict with this one.** The Ollama desktop app or a systemd
> `ollama` service listens on port 11434, holds GPU memory (models stay loaded) and keeps its own model store.
> Symptoms: "port already allocated", out-of-memory when the container loads a model, a node that advertises the
> models of the *other* Ollama (when `P2P_NODE_OLLAMA_URL` points at `host.docker.internal`), or slow CPU fallback.
> **Quit the outside Ollama before you start these stacks** (`systemctl stop ollama`, or exit the app and check
> `ollama ps` / `curl -s localhost:11434/api/version` fail). Use a host Ollama deliberately only by setting
> `P2P_NODE_OLLAMA_URL` yourself, and never run both against the same GPU.

## 1. What runs where

| Stack | Ollama service | GPU files |
|---|---|---|
| `deploy/peer-node` (production node) | `ollama` | NVIDIA `compose.gpu.yml`, AMD `compose.amd.yml` (or `setup.sh --nvidia` / `--amd`) |
| root `docker-compose.yml`, `--profile p2p-node` | `p2p-ollama` | `deploy/gpu/p2p-nvidia.yml`, `deploy/gpu/p2p-amd.yml` |
| root `docker-compose.yml`, `--profile direct-ollama` | `ollama` | `deploy/gpu/nvidia.yml`, `deploy/gpu/amd.yml` |
| `deploy/compose.yml` dev stack | `ollama` via `deploy/compose.ollama.yml` (replaces the mock) | `deploy/gpu/nvidia.yml`, `deploy/gpu/amd.yml` |

**Ports:** the bundled Ollama publishes no host port, so it cannot clash with an Ollama on the host at 11434 (what can still
clash is GPU memory and the model list). To use the host's `ollama` CLI against the bundled one, add
`-f deploy/compose.ollama-port.yml`: it publishes `127.0.0.1:11500` only (`P2P_OLLAMA_HOST_PORT` changes it), for example
`OLLAMA_HOST=127.0.0.1:11500 ollama ps`. Leave it out otherwise.

## 2. Host prerequisites

* **NVIDIA** (Linux, or Windows with Docker Desktop's WSL 2 backend): the NVIDIA driver and the NVIDIA Container
  Toolkit. Check: `docker run --rm --gpus all ubuntu nvidia-smi`.
* **AMD** (Linux only): the `amdgpu` driver with ROCm support for your card (check AMD's ROCm support matrix;
  older cards such as the RX 580 are not supported and Ollama falls back to CPU). `/dev/kfd` and `/dev/dri` must
  exist. Docker Desktop on Windows and macOS **cannot** pass an AMD GPU into a container; there use NVIDIA, CPU, or the Ollama installed on the host through a security proxy: [host-ollama-amd.md](host-ollama-amd.md).

## 3. Production node

```bash
# NVIDIA
./deploy/peer-node/setup.sh ... --nvidia --gpus "nvidia:RTX 4090:24"
# AMD (reads the host render/video group ids and writes them to .env)
./deploy/peer-node/setup.sh ... --amd --gpus "amd:RX 7900 XT:20"
```

`--gpus` is what the gateway believes for tiering; the node container cannot see the GPU. Set `P2P_OLLAMA_MEM_GB`
to what the model plus context needs. Download the model once: `docker compose --profile init run --rm model-init`.

## 4. Development stack with a real Ollama

```bash
python deploy/generate_env.py
export P2P_MODEL=llama3.2:1b P2P_OLLAMA_MEM_GB=8
F="-f deploy/compose.yml -f deploy/compose.ollama.yml -f deploy/gpu/nvidia.yml"   # or gpu/amd.yml, or leave the GPU file out
docker compose $F --env-file deploy/.env up -d --wait ollama
docker compose $F --env-file deploy/.env --profile init run --rm ollama-pull
docker compose $F --env-file deploy/.env up --build --wait
```

`P2P_MODEL` may list several models separated by commas (`nomic-embed-text,llama3.2:1b`). `ollama-pull` downloads and
then warms each one, because a node only advertises models that are loaded. They must fit `P2P_OLLAMA_MEM_GB` together;
if they do not, Ollama unloads the oldest, so put the model you need most last.

For AMD export `P2P_RENDER_GID=$(getent group render | cut -d: -f3)` first. The smoke test (`--profile test`) needs
the mock; run it with the plain `deploy/compose.yml` instead.

### Pick and download models for this machine

```bash
python scripts/ollama_models.py            # prints the models this RAM/GPU/disk can run
python scripts/ollama_models.py --pull     # and downloads them with the ollama-pull job
```

To bake them into the Ollama image (no download on the first run): `P2P_PRELOAD_MODELS="llama3.2:1b,qwen2.5:7b"
docker compose $F build ollama`. Reference: [../commands/ollama-models.md](../commands/ollama-models.md).

## 5. Check that the GPU is used

```bash
docker compose exec ollama ollama ps        # PROCESSOR column: "100% GPU" (CPU means the GPU was not passed in)
docker compose logs ollama | grep -i -E "gpu|rocm|cuda"
```

## 6. Troubleshooting

* `port is already allocated` / odd model list: an outside Ollama is running (warning above).
* `could not select device driver "nvidia"`: install the NVIDIA Container Toolkit and restart Docker.
* AMD `required variable P2P_RENDER_GID`: export it (section 4) or use `setup.sh --amd`.
* Model runs on CPU: unsupported GPU, or the model is bigger than VRAM; pick a smaller one.

Security notes: the GPU devices go to the Ollama container only, never the whole `/dev`, never `--privileged`
(CIS Docker 5.17); all capabilities stay dropped. The node's GPU list is a claim (CWE-345).
Files: [../files/gpu-overrides.md](../files/gpu-overrides.md).
