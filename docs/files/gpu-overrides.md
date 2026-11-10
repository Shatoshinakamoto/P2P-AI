# GPU and real-Ollama override files

Added 2026-11-10 at the maintainer's request (Pheonix). Extra `-f` files for Docker Compose; none is loaded by default.

| File | Applies to | What it does |
|---|---|---|
| `deploy/compose.ollama.yml` | `deploy/compose.yml` | Moves the test mock to profile `mock`, adds the pinned real `ollama`, the `ollama-pull` job (profile `init`) and a `node` that waits for it. |
| `deploy/compose.ollama-port.yml` | `deploy/compose.yml` + `compose.ollama.yml` | Optional: publishes the bundled Ollama on `127.0.0.1:${P2P_OLLAMA_HOST_PORT:-11500}` (never 11434) so the host CLI can reach it. Loopback only. |
| `deploy/gpu/nvidia.yml`, `deploy/gpu/amd.yml` | service `ollama` (root compose `direct-ollama`, `compose.ollama.yml`) | NVIDIA reservation / AMD ROCm image plus `/dev/kfd`, `/dev/dri`, `group_add`. |
| `deploy/gpu/p2p-nvidia.yml`, `deploy/gpu/p2p-amd.yml` | service `p2p-ollama` (root compose `p2p-node`) | Same for the provider node's Ollama. |
| `deploy/compose.host-ollama.yml`, `deploy/peer-node/compose.host-ollama.yml` | dev stack / production node | Use the host Ollama (AMD on Windows/macOS) through `ollama-guard`; replaces the bundled Ollama. See [../features/host-ollama.md](../features/host-ollama.md). |
| `deploy/peer-node/compose.amd.yml` | `deploy/peer-node/compose.yml` | Same for the production node (`setup.sh --amd`). |

AMD files need `P2P_RENDER_GID` (and optionally `P2P_VIDEO_GID`, default 44). Images are pinned by digest
(`ollama/ollama:0.40.13`, `-rocm` variant; digests read from the registry 2026-11-10); update them together.
Review before use: a device entry hands hardware to a container (CIS Docker 5.17). Guide: [../tutorials/gpu-ollama.md](../tutorials/gpu-ollama.md).
