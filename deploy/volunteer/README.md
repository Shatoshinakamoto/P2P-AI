# deploy/volunteer: the all-in-one volunteer stack (experimental)

One folder and one command for a volunteer: a node, optionally its own volunteer gateway, Ollama for this machine's
GPU (or the Ollama already installed here), a Linux sandbox for code jobs and web tools that reach public sites only.
Every container sits on networks that cannot reach your LAN, your router or your machine, and setup proves it after
every start. **Guide: [docs/features/volunteer-all-in-one.md](../../docs/features/volunteer-all-in-one.md).**

```bash
./setup.sh --models llama3.2:1b        # own gateway on https://127.0.0.1:8080
./setup.sh --role gateway --public-host gw.example.org   # a gateway only, for other machines' nodes
./setup.sh --help                      # every option
.\setup.ps1 --models llama3.2:1b      # the same from PowerShell on Windows (runs setup.sh in Git Bash)
```

| File | What it does |
|---|---|
| `setup.sh` | Detects the GPU and a host Ollama, writes `.env`, `secrets/`, `gateway/`, `tls/`, builds, starts, checks isolation ([every option](../../docs/commands/volunteer-setup.md)) |
| `setup.ps1` | Windows launcher: finds Git Bash and runs `setup.sh` with the same options; refuses token options that would expose the token ([guide](../../docs/commands/volunteer-setup-ps1.md)) |
| `compose.yml` | Every service under a profile: `ollama`, `init`, `host-ollama`, `gateway`, `linux`, `web`, `probe` ([every setting](../../docs/configuration/volunteer-compose.md)) |
| `compose.nvidia.yml`, `compose.amd.yml` | An NVIDIA GPU, or an AMD GPU with ROCm on Linux, for the bundled Ollama |
| `compose.remote-gateway.yml` | The node works for a gateway on another machine, reaching it only through `gateway-relay` (a CONNECT relay to that gateway's `host:port` and nothing else) |
| `compose.browser.yml` | A headless browser in the web runner for `web_browse` (Playwright MCP, Chromium; `setup.sh --web docs\|open --browser`, [guide](../../docs/features/web-browse.md)) |
| `compose.docker-tests.yml` | Docker compose tests on this machine's engine behind the compose broker (profile `docker-tests`; the broker holds the engine socket and has no network; [guide](../../docs/features/compose-broker.md)) |
| `compose.universal.yml` | The universal sandbox (ADR-035): a runner in the universal image and a second node `<name>-universal` that holds projects' universal copies (profile `universal`; no network; `setup.sh --universal`; [settings](../../docs/configuration/volunteer-compose.md)); `compose.universal-remote.yml` adds the gateway relay for a remote gateway |
| `compose.windows.yml` | The **with Windows** release: an optional Windows 11 VM (profiles `windows-prepare` once, then `windows`; needs KVM; `setup.sh --windows`; [guide](../../docs/features/volunteer-windows-vm.md)) |
| `windows/` | The VM image's entry wrapper (`p2p-windows-entry.sh`) and first-logon script (`oem/install.bat`) |
| `compose.mock-ollama.yml` | **Test only:** a mock Ollama instead of a model |
| `options.json` | Every setup choice with its label, hover hint and what it opens, for the desktop app ([format](../../docs/files/volunteer-options.md), [generated reference](../../docs/run-without-the-app.md)); `scripts/volunteer_options.py check` keeps it in step with `setup.sh` |
| `isolation_probe.py` | The isolation check each probe service runs ([isolation-probe](../../docs/commands/isolation-probe.md)) |

Written by setup and never committed: `.env` (no secrets), `secrets/` (0700), `gateway/`, `tls/`.

**Security:** internal networks with no host address on their bridges (`inhibit_ipv4`); the sandbox has no network;
the Ollama guard reaches only this machine's Ollama; web fetches and the browser go through the egress proxy to public addresses only; in remote mode the node reaches its gateway only
through the gateway relay;
TLS between the node and the gateway with a local CA whose key is never mounted; non-root containers with all
capabilities dropped and a read-only root; ports on 127.0.0.1 only.

Two releases: **standard** (any host) and **with Windows** (`./setup.sh --windows`: an optional Windows 11 VM in Docker,
which needs KVM; setup checks it first and stops with a clear message when it is missing). The Windows VM installs
once through a Microsoft-only proxy and then runs on a network with no way out; a second node reaches its job
runner through a socket-only bridge, and work that asks for `"os": "windows"` runs there. Desktop Commander's tools
are offered in the Linux sandbox by the gateway bundle `desktop-commander` (docs/features/tool-bundles.md section 1.1),
and in the Windows VM on a project copied with `{"os": "windows"}`.
