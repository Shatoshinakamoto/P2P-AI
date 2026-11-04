# P2P node — Go

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Standard library only (module `github.com/shatoshinakamoto/p2p-ai-nodes/go`).

```
go build -o p2pnode ./cmd/p2pnode
go vet ./... && go test ./...
./p2pnode --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json). Supports independent TLS trust for the gateway (`tls.*`) and provider-local Ollama (`ollama_tls.*`), including CA files, optional client certificates (mTLS), and SHA-256 leaf-certificate pins. Redirects are rejected to prevent prompts, signed commands, or bearer credentials from being forwarded to a different authority. Relative TLS file paths are resolved beside `node.json`. `P2P_REAL_OLLAMA=1` enables the real-Ollama test.
