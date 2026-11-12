# P2P-AI-Clients

Client libraries for the gateway API ([docs/api/gateway.md](../docs/api/gateway.md)) and the `p2pai` command-line
client. One folder per language, like the other projects.

| Folder | What it is | Status | Docs |
|---|---|---|---|
| `Go/` | Go library `p2pai` (standard library only) and the `p2pai` CLI | 0.1.0, tested against fake gateways and a real gateway over TLS | [features/client-sdk-go.md](../docs/features/client-sdk-go.md), [commands/p2pai.md](../docs/commands/p2pai.md) |
| `TypeScript/` | TypeScript library `p2pai-client` for Node.js 20+ (no runtime dependencies) | 0.1.0, tested against loopback test gateways and a real gateway over TLS | [features/client-sdk-typescript.md](../docs/features/client-sdk-typescript.md) |
| `Python/` | Python library `p2pai` (standard library only, Python 3.9+) | 0.1.0, tested against loopback test gateways and a real gateway over TLS | [features/client-sdk-python.md](../docs/features/client-sdk-python.md) |

Every client follows the same rules: https except to a loopback gateway, certificate verification always on (an
optional private CA file), no redirects, bounded responses, no key on a command line or in an error.
