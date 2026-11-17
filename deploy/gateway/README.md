# deploy/gateway: host a network that other machines' nodes join

> **Deprecated (ADR-025 follow-up, 2026-11-17).** This stack is replaced by [`deploy/volunteer`](../volunteer/) and the P2P-AI desktop app and is removed after the next release. It still works and still gets security fixes until then.

The Go gateway with TLS and node approval on, publishing only its node port. Optional web app (profile `web`).
**Step-by-step guide: [dockers.md section 5](../../dockers.md#5-host-a-network-the-peer-gateway).**

| File | What it does |
|---|---|
| `compose.yml` | The gateway and the optional web app ([every setting](../../docs/configuration/gateway-compose.md)) |
| `.env.example` | Every setting with a safe placeholder; copy to `.env` (mode 0600) and fill the secrets |
| `presets/*.env` | Feature switches to append to `.env`: `minimal`, `exec`, `workspace`, `context-pool`, `agents`, `all-dev` ([presets](../../docs/features/gateway-presets.md)) |

The presets hold no secrets. `all-dev` is for development only.

**Security:** the gateway refuses to start without TLS off loopback; the API binds to loopback and only the node port
8090 is published; new nodes get no work until approved; the TLS key must be owned by UID 10001 with mode 0600.
