# P2P node — Go

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Standard library only (module `github.com/shatoshinakamoto/p2p-ai-nodes/go`).

```
go build -o p2pnode ./cmd/p2pnode
go vet ./... && go test ./...
./p2pnode --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json). Supports TLS CA file, client cert (mTLS) and SPKI pinning via `tls.*`. `P2P_REAL_OLLAMA=1` enables the real-Ollama test.
