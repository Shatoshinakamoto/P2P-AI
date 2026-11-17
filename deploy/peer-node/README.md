# deploy/peer-node: lend a computer to a gateway

> **Deprecated (ADR-025 follow-up, 2026-11-17).** This stack is replaced by [`deploy/volunteer`](../volunteer/) and the P2P-AI desktop app and is removed after the next release. It still works and still gets security fixes until then.

A node and its own Ollama, attached to a gateway on another machine. The node calls out to the gateway, so this machine
opens no port. **Step-by-step guide: [dockers.md section 4](../../dockers.md#4-lend-your-computer-the-peer-node).**

```bash
./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway \
  --pubkey <64 hex> --token-file ~/Downloads/enroll_token --name my-node --models llama3.2:1b
```

| File | What it does |
|---|---|
| `setup.sh`, `setup.ps1` | Write `.env`, store the token owner-only, download the models, start the node ([every option](../../docs/commands/peer-node-setup.md)) |
| `compose.yml` | The node, Ollama, the gateway relay (the node's one way out), a one-shot model download, and the optional sandbox (`sandbox`) and web tools (`web`) ([every setting](../../docs/configuration/peer-node-compose.md)) |
| `compose.direct-gateway.yml`, `compose.direct-gateway.os.<os>.yml` | For node languages other than Go, which cannot use the relay: the node connects directly (accepted risk; `setup.sh` adds them and warns) |
| `.env.example` | Every setting with a safe placeholder; copy to `.env` (mode 0600) |
| `compose.gpu.yml`, `compose.amd.yml` | Give Ollama an NVIDIA or AMD GPU ([GPUs](../../dockers.md#9-gpus-nvidia-amd-and-the-ollama-on-your-pc)) |
| `compose.host-ollama.yml` | Use the Ollama installed on this machine, through the Ollama guard |
| `compose.os.<os>.yml`, `compose.host-ollama.os.<os>.yml` | Run the sandbox on Debian 12, UBI 9 or Ubuntu 26.04 |
| `compose.tls-test.yml` | Test only: attach to a TLS gateway on the same host ([peer-node-tls-test](../../docs/commands/peer-node-tls-test.md)) |

**Security:** Ollama is on an internal network with no way out and no host port; the node is on internal networks
only and reaches its gateway through the gateway relay, which connects to the gateway's `host:port` and nothing else
(a gateway on your LAN or this machine needs `--gateway-on-lan`); the node runs as UID 10001 with all
capabilities dropped and a read-only root; the enrollment token is a Compose secret file, never an environment value
in `.env`; the node checks the gateway's key and every job's signature.
