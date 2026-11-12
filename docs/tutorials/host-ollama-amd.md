# Tutorial: use the Ollama on your Windows PC (AMD GPU) from Docker

Written 2026-11-10 (Pheonix's request). Docker on Windows cannot give a container an AMD GPU; the Ollama installed on the PC can use it. This
mode connects them safely. Background and controls: [../features/host-ollama.md](../features/host-ollama.md).

1. Install Ollama on the PC and keep it on loopback (the default, `127.0.0.1:11434`).
2. Pull the models on the PC: `ollama pull qwen2.5:14b` (`python scripts/ollama_models.py --host-ollama` lists what fits your GPU).
3. Peer node: `.\deploy\peer-node\setup.ps1 ... -HostOllama -Gpus "amd:RX 7900 XT:20"` (on Linux/macOS: `setup.sh ... --host-ollama --gpus ...`).
   Dev stack: `docker compose -f deploy/compose.yml -f deploy/compose.host-ollama.yml --env-file deploy/.env up --build --wait` with `P2P_MODEL` set to a model the host has.
4. Check: `docker compose logs ollama-guard` shows `ok` lines; `ollama ps` on the PC shows the model on the GPU.

**Do not run the bundled Ollama and the host Ollama together:** both want port 11434 and the GPU. This mode switches the bundled one off.
If the guard stays unhealthy, Docker Desktop could not reach the PC's loopback Ollama; set `P2P_HOST_OLLAMA_URL` to the PC's LAN address only if you also firewall port 11434 to this PC, and set `P2P_HOST_OLLAMA_HOST_ONLY=0` with it (the guard accepts only `host.docker.internal` otherwise, so it can never be pointed at another machine on the LAN by mistake).
`-Amd` explains this mode instead of failing silently.
