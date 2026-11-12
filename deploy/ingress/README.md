# deploy/ingress: the front-door proxy

Go source of the ingress proxy, the only container on the host-facing network of the development and everything
stacks. It forwards to one fixed gateway upstream and one fixed web upstream, and adds no routes of its own
([API](../../docs/api/node-local.md#ingress-proxy)).

| File | What it does |
|---|---|
| `main.go` | The proxy. Settings: `INGRESS_GATEWAY_UPSTREAM`, `INGRESS_WEB_UPSTREAM`, optional `INGRESS_TLS_CERT` and `INGRESS_TLS_KEY` (both or neither) |
| `gencert.go` | `ingress gencert`: makes the local CA and server certificate for the [everything bundle](../everything/README.md) |
| `*_test.go` | Unit tests: `go test ./...` in this folder |

Image: `deploy/Dockerfile.ingress`. It runs as UID 10002 with a read-only root.
