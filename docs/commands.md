# Commands — P2P Network GPU CLI Reference

This document describes the command-line interface for the P2P Network GPU.
Commands are grouped by the binary they belong to.

> **Note:** The CLI binaries are planned but not yet implemented in code.
> This document specifies the intended interface. See `TODO.md` for
> implementation status.

---

## 1. Gateway Server — `ollama-p2p-gateway`

The sole verified HTTPS gateway peer. Coordinates workers, schedules jobs,
issues signed execution plans, and exposes the Ollama-compatible API.

### `ollama-p2p-gateway serve`

Start the gateway server.

```bash
ollama-p2p-gateway serve \
  --listen-https "0.0.0.0:8443" \
  --tls-cert "/etc/ollamamesh/gateway.crt" \
  --tls-key "/etc/ollamamesh/gateway.key" \
  --target-cluster-splits 3 \
  --apex-cluster-min-vram-gb 64 \
  --shard-wire-compression "zstd-json-binary" \
  --strict-max-models-per-peer 2 \
  --enable-cpu-offload-cluster
```

| Flag | Default | Description |
|------|---------|-------------|
| `--listen-https` | `0.0.0.0:8443` | HTTPS listen address |
| `--tls-cert` | (required) | Path to TLS certificate |
| `--tls-key` | (required) | Path to TLS private key |
| `--target-cluster-splits` | `3` | Number of worker clusters (1-6) |
| `--apex-cluster-min-vram-gb` | `64` | Minimum VRAM for apex cluster (32-128) |
| `--shard-wire-compression` | `zstd-json-binary` | Compression format: `zstd-json-binary`, `toon-compact`, `lz4-msgpack` |
| `--strict-max-models-per-peer` | `2` | Hard cap on loaded models per peer |
| `--enable-cpu-offload-cluster` | `true` | Enable CPU-only peer mesh cluster |

### `ollama-p2p-gateway config`

View or modify gateway configuration.

```bash
ollama-p2p-gateway config show
ollama-p2p-gateway config set --apex-min-vram-gb 80
ollama-p2p-gateway config set --cluster-splits 4
```

### `ollama-p2p-gateway peers`

List connected peers.

```bash
ollama-p2p-gateway peers list
ollama-p2p-gateway peers inspect <peer-id>
ollama-p2p-gateway peers rebalance
```

### `ollama-p2p-gateway clusters`

Manage worker clusters.

```bash
ollama-p2p-gateway clusters list
ollama-p2p-gateway clusters create --name "gpu-cluster-1" --min-vram 24
ollama-p2p-gateway clusters delete <cluster-id>
```

---

## 2. Worker Daemon — `ollama-p2p-worker`

Contributor-installed daemon that offers GPU/CPU resources to the network.

### `ollama-p2p-worker join`

Connect a worker node to the gateway.

```bash
ollama-p2p-worker join \
  --node-name "community-rtx4090-rig" \
  --gateway "https://gateway.ollamamesh.p2p:8443/v1" \  # Example production TLS URL; for local testing without TLS, use http://127.0.0.1:8080
  --verify-tls-pin "SHA256:9F:86:D0:81:88:4C:7D:65:9A:2F:EA:A0:C5:5A:D0:15" \
  --compute-mode "gpu" \
  --advertise-vram-gb 24 \
  --max-loaded-models 2 \
  --enable-virtual-gpu-rpc
```

| Flag | Default | Description |
|------|---------|-------------|
| `--node-name` | (required) | Human-readable node hostname |
| `--gateway` | (required) | Gateway HTTPS endpoint |
| `--verify-tls-pin` | (required) | TLS fingerprint pin for gateway verification |
| `--compute-mode` | `gpu` | `gpu`, `cpu`, or `hybrid` |
| `--advertise-vram-gb` | `0` | Advertised GPU VRAM (GB) |
| `--max-loaded-models` | `2` | Max models loaded simultaneously |
| `--enable-virtual-gpu-rpc` | `false` | Enable virtual GPU RPC adapter |

### `ollama-p2p-worker status`

View worker status.

```bash
ollama-p2p-worker status
ollama-p2p-worker models list
ollama-p2p-worker health
```

### `ollama-p2p-worker model`

Manage models on the worker.

```bash
ollama-p2p-worker model load <model-digest>
ollama-p2p-worker model unload <model-digest>
```

---

## 3. Client CLI — `ollama-p2p` (end-user)

Drop-in Ollama-compatible client for end users.

### `ollama-p2p chat`

Send a chat request through the gateway.

```bash
ollama-p2p chat \
  --model "llama3.1:8b" \
  --message "Explain distributed GPU networks" \
  --stream \
  --mode "replica"
```

### `ollama-p2p generate`

Send a generation request.

```bash
ollama-p2p generate \
  --model "llama3.1:8b" \
  --prompt "Hello, P2P network!" \
  --stream
```

### `ollama-p2p models`

List available models.

```bash
ollama-p2p models list
```

---

## 4. SDK Usage Examples

### Go SDK

```go
import "github.com/p2p-network-gpu/sdk"

client, err := sdk.NewClient("http://localhost:8080")
if err != nil {
    log.Fatal(err)
}

resp, err := client.Chat(ctx, &sdk.ChatRequest{
    Model: "llama3.1:8b",
    Messages: []sdk.Message{
        {Role: "user", Content": "Hello, P2P network!"},
    },
    Stream: true,
})
for event := range resp.Events() {
    switch event.Type {
    case sdk.EventToken:
        fmt.Print(event.Token)
    case sdk.EventDone:
        fmt.Printf("\nStats: %+v\n", event.Stats)
    }
}
```

### Python SDK

```python
from p2p_network_gpu import Client

client = Client("http://localhost:8080")
for chunk in client.chat(
    model="llama3.1:8b",
    messages=[{"role": "user", "content": "Hello!"}],
    stream=True,
):
    print(chunk.token, end="", flush=True)
```

### TypeScript SDK

```typescript
import { Client } from '@p2p-network-gpu/sdk';

const client = new Client('http://localhost:8080');
for await (const event of client.chat({
  model: 'llama3.1:8b',
  messages: [{ role: 'user', content: 'Hello!' }],
  stream: true,
})) {
  if (event.type === 'token') process.stdout.write(event.token);
}
```
