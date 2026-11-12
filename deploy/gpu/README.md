# deploy/gpu: GPU overlays for the development stacks

Add one of these as an extra `-f` file to give a stack's Ollama the GPU. The peer node has its own GPU files in
`deploy/peer-node/`. Guide: [dockers.md section 9](../../dockers.md#9-gpus-nvidia-amd-and-the-ollama-on-your-pc).

| File | GPU | For the Ollama service | Used with |
|---|---|---|---|
| `nvidia.yml` | NVIDIA | `ollama` | root `docker-compose.yml` profile `direct-ollama`, or `deploy/compose.yml` + `compose.ollama.yml` |
| `amd.yml` | AMD, Linux with ROCm | `ollama` | the same; set `P2P_RENDER_GID=$(getent group render \| cut -d: -f3)` |
| `p2p-nvidia.yml` | NVIDIA | `p2p-ollama` | root `docker-compose.yml` profile `p2p-node` |
| `p2p-amd.yml` | AMD, Linux with ROCm | `p2p-ollama` | the same, with `P2P_RENDER_GID` |

NVIDIA needs the NVIDIA Container Toolkit. AMD needs `/dev/kfd` and `/dev/dri`, so it works on Linux only.
Details: [gpu-overrides](../../docs/files/gpu-overrides.md).
