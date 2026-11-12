# P2P AI Go client (`p2pai`)

The Go library and command-line client of a P2P AI gateway. Standard library only; Go 1.27 or newer (`go 1.27.0` in
`go.mod`, so builds get Go 1.27's secure GODEBUG defaults; releases use the Go version the repository pins).

* Library: `github.com/shatoshinakamoto/p2p-ai-clients/go/p2pai` ([docs/features/client-sdk-go.md](../../docs/features/client-sdk-go.md))
* CLI: `cmd/p2pai` ([docs/commands/p2pai.md](../../docs/commands/p2pai.md))

```sh
go build -o p2pai ./cmd/p2pai
umask 077; printf '%s\n' "$MY_KEY" > ~/.p2pai.key     # the key never goes on a command line
export P2P_AI_URL=https://gateway.example:8080 P2P_AI_KEY_FILE=~/.p2pai.key
./p2pai models
./p2pai chat -m qwen2.5:7b --stream "Explain Landlock in two sentences"
```

```go
c, err := p2pai.New("https://gateway.example:8080", key, p2pai.Options{})
if err != nil { return err }
r, err := c.Chat(ctx, p2pai.ChatRequest{Model: "qwen2.5:7b",
	Messages: []p2pai.Message{{Role: "user", Content: "hello"}}})
```

Tests: `go vet ./... && go test -race ./...` (fake gateways on loopback), and
`python3 scripts/client_sdk_e2e.py` from the repository root (a real gateway and node over TLS).
