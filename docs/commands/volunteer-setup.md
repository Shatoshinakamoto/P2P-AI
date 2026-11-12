# `deploy/volunteer/setup.sh`

One-command setup of the all-in-one volunteer stack ([features/volunteer-all-in-one.md](../features/volunteer-all-in-one.md)).
Added 2026-11-12. Experimental.

## Synopsis

```
deploy/volunteer/setup.sh [--linux KIND] [--web MODE [--browser]] [--gpu KIND] [--host-ollama] [--models LIST]
                          [--gpus CLAIM] [--name NAME] [--gateway-id ID] [--dev-tools] [--public-host NAME]
                          [--serve-nodes] [--docker-tests] [--no-start] [--no-build] [--no-probe] [--force]
                          [--mock-ollama]
                          [--windows [--windows-version V] [--windows-ram GB] [--windows-cpus N]
                           [--windows-disk GB] [--windows-prepare-minutes N]]
deploy/volunteer/setup.sh --gateway-url URL --gateway-id ID (--pubkey HEX | --pubkey-file FILE)
                          (--token-file FILE | --token-stdin) [--ca-file FILE] [--pin HEX[,HEX...]] [--gateway-on-lan]
                          [options]
```

**Privileges:** a normal user that may use Docker. Never `sudo`: the files it writes belong to the user, and
the containers run as their own non-root users. Works in Git Bash on Windows (paths are converted with `cygpath`).
**Windows note (2026-11-12):** NTFS has no POSIX modes, so under Git Bash the 0700 and 0644 modes below are tried and
skipped when they cannot apply (before this, `mkdir -m` stopped setup). The folders then keep the NTFS permissions
they inherit, so keep the checkout inside your own user profile, where other users cannot read it. On Linux and
macOS a mode that cannot be set still stops setup. The certificate files are the exception: Docker Desktop keeps the
Linux modes of files a container writes in the shared folder's own metadata, which a Git Bash `chmod` does not
change, so the gateway (UID 10001) could not read `tls/server/tls.key` (PC run rd14). Setup therefore sets
`tls/server` to 0755 and `tls.key` to 0644 inside the same locked-down container that made them (no network, no
capabilities, read-only root, your user), on every platform; the CA key stays 0600 and is never mounted.

## Options

| Option | Argument | Default | Allowed | What it does | Security note |
|---|---|---|---|---|---|
| `--linux` | kind | `base` | `base`, `dev-core-debian12`, `dev-core-ubi9`, `dev-core-ubuntu2604`, `off` | which Linux sandbox image runs (profile `linux`) | the sandbox has no network in every kind |
| `--web` | mode | `off` | `off`, `docs`, `open` | web runner and egress proxy; `docs` = documentation sites only, `open` = any public site | `open` widens what jobs can read; never private addresses |
| `--browser` | none | off | with `--web docs` or `--web open` | the web runner's browser image (Playwright MCP, Chromium) for `web_browse`: adds `compose.browser.yml` ([features/web-browse.md](../features/web-browse.md)); about 1.3 GB of image and 1 GB of memory | same networks and hardening as the web runner; Chromium's own sandbox is off, the container is the sandbox (accepted risk); without `--web` setup stops with exit 1 |
| `--docker-tests` | none | off | own or remote gateway; a Linux Docker engine (Docker Desktop with Linux containers counts) 26.0 or later | compose tests ([features/compose-broker.md](../features/compose-broker.md)): adds `compose.docker-tests.yml` and the profile `docker-tests`, builds `p2p-ai/compose-broker:dev` (with `--no-build` the image must exist), reads the engine socket's group with `p2pcompose --socket-gid` in a throw-away container and writes `P2P_DOCKER_SOCKET_GID` and `P2P_COMPOSE_BROKER_IMAGE`; with `--dev-tools` and a Linux environment also `GATEWAY_COMPOSE_TESTS=true`, so the own gateway offers `compose_up_test` to admin keys (with `--linux off` it says why it does not) | **the broker holds the Docker socket** (root on the machine; accepted risk, SECURITY-LOG 2026-11-12): it has no network, no capabilities, a read-only root and runs only tests the gateway signed. Setup stops with exit 2 for a non-Linux engine or one older than 26.0 (CVE-2024-29018), and exit 3/4 when the image is missing or the group cannot be read. The group-reading container has no network, no capabilities, a read-only root, and the socket mounted read-only |
| `--windows` | none | off | a Linux Docker engine with KVM: Linux with `/dev/kvm`, or Windows 11 with Docker Desktop (WSL 2 nested virtualization) | the "with Windows" release ([features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)): before any file is written, checks KVM in a throw-away container of the small probe image `p2p-ai/ollama-guard:dev` (built first; since 2026-11-12, so a machine without KVM stops before the 1 GB VM image is downloaded), then builds `p2p-ai/windows-vm:dev` (with `--no-build` both images must exist, exit 3) and checks that Docker has the VM's memory plus 4 GB; writes `secrets/windows_password` and the `P2P_WINDOWS_*` lines; adds `compose.windows.yml` and the profile `windows`; on the first start downloads Windows from Microsoft through the Microsoft-only proxy `windows-egress`, installs it and waits for the VM's own shutdown (the prepare step), then starts it in run mode and runs `probe-windows` | **stops with exit 2 when KVM is missing** (Pheonix's rule, 2026-11-12) and names the cause (`/dev/kvm` missing, not writable, or no VT-x/AMD-V). The KVM check container has no network, no capabilities, a read-only root and only `/dev/kvm`, and runs as UID 0 like dockur so the device's owner permissions are tested as the VM will use them. The VM container has `/dev/kvm`, `SETUID` and `SETGID` and a writable root (accepted risk, SECURITY-LOG 2026-11-12 "Windows VM container"); its run network is internal with no host address, and its console page needs the secret password |
| `--windows-version` | edition | `11` | `11` (Windows 11 Pro, your licence), `11e`, `11l` (Enterprise or LTSC evaluation, 90 days), `2025` (Windows Server 2025 evaluation) | which Windows dockur downloads from Microsoft | only editions with media from Microsoft and a listed SHA-256 |
| `--windows-ram` | GB | `8` | 4-256 | VM memory; the container limit is this plus 2 GB | Docker must have this plus 4 GB |
| `--windows-cpus` | count | `4` | 1-64 | VM cores and the container's CPU limit | |
| `--windows-disk` | GB | `64` | 64-2048 | VM disk (grows as Windows writes) | |
| `--windows-prepare-minutes` | minutes | `240` | 30-1440 | time limit of the one-time download and install; at the limit the VM is stopped (2 minutes to shut down) and setup stops with exit 4 | an interrupted prepare leaves no marker, so a half-installed VM never starts in run mode; the next run resumes |
| `--gpu` | kind | `auto` | `auto`, `nvidia`, `amd`, `none` | GPU for the bundled Ollama; `auto` uses `nvidia-smi`, then `/dev/kfd` (Linux), then a host Ollama | `amd` is Linux only (devices `/dev/kfd`, `/dev/dri`) |
| `--host-ollama` | none | off | | use the Ollama installed on this host through `ollama-guard` (AMD on Windows, macOS) | the guard reaches `host.docker.internal` only |
| `--models` | list | `llama3.2:1b` | up to 8 names, comma-separated | models to serve; downloaded once by `model-init` | the node never pulls a model a job names |
| `--gpus` | claim | NVIDIA: read from `nvidia-smi`; else empty | `vendor:model:vram_gb` or `none` | GPU claim sent to the gateway | a claim, not a credential |
| `--name` | name | `volunteer-node` | `[A-Za-z0-9._-]{1,64}` | node name | |
| `--gateway-id` | id | `volunteer-gw` | `[A-Za-z0-9._-]{1,64}` | own gateway's id, or the remote gateway's id | signatures are bound to it |
| `--dev-tools` | none | off | own gateway only | workspace sync and tools, agent runs, code runs for admin keys (`GATEWAY_EXEC=admin` with a sandbox), `web_fetch` for admin keys (with `--web`), the workspace tool host in the node | admin keys only; never `GATEWAY_EXEC=all` |
| `--public-host` | name | none | DNS name or IPv4 | adds a name to the gateway certificate for clients on other machines | also set `GATEWAY_API_BIND` to publish the API |
| `--serve-nodes` | none | off | own gateway only | publishes the node port 8090 on all addresses and turns node approval on | other people's nodes can attach only after approval |
| `--gateway-url` | URL | none | `https://host[:port]` | remote mode: the gateway's node address | plain `http` is refused (CWE-319) |
| `--pubkey` / `--pubkey-file` | hex / file | none | 64 lower-case hex | remote gateway's public command key | jobs signed by any other key are refused |
| `--token-file` / `--token-stdin` | file / none | none | 16-512 printable characters | remote gateway's enrollment token; the length is checked with `${#token}`, not a regex bound, since Git Bash refuses bounds over 255 (fixed 2026-11-12, PC run rd20) | `--token` is refused: it would show in `ps` and history (CWE-214) |
| `--ca-file` | file | none | PEM | CA of a remote gateway with a private CA | verification stays on |
| `--pin` | hex list | none | 64 lower-case hex, or up to four separated by commas | SHA-256 pin of the remote gateway's leaf certificate; later entries are backups for a certificate rotation | a backup pin trusts that certificate's key too; remove retired pins |
| `--gateway-on-lan` | none | off | remote mode only | the gateway has a private address (your LAN, a VPN such as 100.64/10, this host's Docker bridge): writes `P2P_RELAY_ALLOW_PRIVATE=1`, so the gateway relay may connect to that one address | without it a private address in `--gateway-url` stops setup (exit 2), and a name that resolves to one is refused by the relay; loopback and link-local are refused either way (CWE-918) |
| `--no-start` | none | off | | write the files only | |
| `--no-build` | none | off | | use images that exist (a release archive, or prebuilt test images) | |
| `--no-probe` | none | off | | skip the isolation probes | **not recommended**; the internal-network host-address check still runs |
| `--force` | none | off | | replace `.env`, `secrets/`, `gateway/` and `tls/`; a running stack is stopped first | new secrets: clients need the new admin key |
| `--mock-ollama` | none | off | | **TEST-ONLY**: mock Ollama overlay instead of a model | never for real work |
| `-h`, `--help` | none | | | print the help | |

**Remote mode and the gateway relay (2026-11-12).** With `--gateway-url` the node stays on internal networks
only. Setup adds `compose.remote-gateway.yml`, which starts `gateway-relay` (`p2pegress` in mode `gateway`) as the
only container with a way out, and writes the relay's one target, `host:port` of `--gateway-url` (port 443 when the
URL has none), as `P2P_RELAY_TARGETS`. The node's gateway connection is a CONNECT tunnel through the relay with TLS
end to end ([features/egress-proxy.md](../features/egress-proxy.md) section 2.1). Before this, the node joined the
outbound bridge itself and could reach the LAN and the host.

## What it does

1. Validates every value against an allow-list (CWE-20); never echoes a rejected value (CWE-117).
2. Checks Docker and Compose 2.24 or newer; detects the GPU, the OS and a host Ollama.
3. Writes `secrets/` (0700; secrets from `/dev/urandom`), `gateway/` and `.env` through temporary files and renames
   (CWE-367). Existing files are kept unless `--force`.
4. Own gateway: builds `p2p-ai/ingress:dev` and runs `ingress gencert` with no network, no capabilities and a read-only
   root to make `tls/ca` and `tls/server` for `gateway,localhost,127.0.0.1[,--public-host]`.
5. Builds the images (unless `--no-build`), downloads and warms the models (bundled Ollama), `docker compose up -d --wait`.
6. **Checks every internal network has no host address** (`inhibit_ipv4`; on Engine 28+ also an empty gateway).
   Runs even with `--no-probe`.
7. Runs `probe-backend`, `probe-gateway` (own gateway), `probe-web` (with `--web`) and `probe-relay` (remote
   gateway). Any failure stops the stack.
8. Prints the API address, the CA path and the admin key's path (never the key).

With `--windows` the KVM and memory checks run before step 3, and the Windows VM's prepare step runs before step 5's
`up` when the storage volume has no `p2p-prepared` marker: `windows-egress` starts, `probe-windows-prep` must pass,
then `docker compose run --rm -T windows-prepare` runs in the foreground under `timeout`
(`--windows-prepare-minutes`); afterwards any leftover prepare container is stopped and the proxy removed. The marker
is read in a throw-away container with no network, no capabilities and the volume mounted read-only.
`probe-windows` joins step 7's probes.

Environment read: none of its own (it sets `MSYS_NO_PATHCONV`, `MSYS2_ARG_CONV_EXCL` under Git Bash, `LC_ALL=C` and
`umask 077`). Output files: see [configuration/volunteer-compose.md](../configuration/volunteer-compose.md).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | done |
| 1 | usage error (unknown option, missing value, an option that needs another mode) |
| 2 | a bad value or a failed host check (for example `.env exists` without `--force`, `--gpu amd` on Windows, a private `--gateway-url` without `--gateway-on-lan`, a loopback or link-local `--gateway-url`, `--windows` without KVM or without enough memory for the VM) |
| 3 | a tool is missing (Docker, Compose 2.24+, or with `--no-build` the probe image or the Windows VM image for `--windows`) |
| 4 | a Docker step failed (build, certificate, model download, start, stopping the old stack, or the Windows VM's prepare step did not finish; exit code 124 in its message means the time limit) |
| 5 | isolation failed: an internal network has a host address or a probe found a way out (also `probe-windows-prep` before the Windows download, which then does not start); the stack was stopped |

## Examples

```bash
# Basic: own gateway, Ollama for this host, base Linux sandbox
./setup.sh --models llama3.2:1b
# Common: developer tools, a toolkit image and documentation pages
./setup.sh --models qwen2.5-coder:7b --linux dev-core-ubuntu2604 --web docs --dev-tools
# AMD on Windows (Git Bash) or macOS: the host's Ollama
./setup.sh --host-ollama --models llama3.2:3b
# Advanced: lend the node to a remote gateway with a private CA, token from stdin
./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id p2p-gateway --pubkey-file ./gw.pub \
    --ca-file ./gw-ca.pem --token-stdin --models llama3.2:1b < ./enroll_token
# A gateway on your own LAN (the relay may then reach that one private address and port)
./setup.sh --gateway-url https://192.168.1.20:8090 --gateway-id home-gw --pubkey-file ./gw.pub \
    --ca-file ./gw-ca.pem --token-file ./enroll_token --gateway-on-lan
# The "with Windows" release: a Windows 11 Pro VM (needs KVM); the first run downloads and installs it
./setup.sh --windows --models llama3.2:1b
# A 90-day evaluation edition with more memory and 8 hours for a slow download
./setup.sh --windows --windows-version 11e --windows-ram 12 --windows-prepare-minutes 480
# Test machine: mock Ollama, all parts, prebuilt images
./setup.sh --force --no-build --mock-ollama --models mock-model:1b --linux base --web docs --dev-tools
```

The remote mode with `--gateway-on-lan` is tested end to end, against a throw-away gateway on this host's LAN address,
by [remote-gateway-e2e.md](remote-gateway-e2e.md) (`scripts/remote_gateway_e2e.py`, Linux and Windows).

**Portability test.** `python3 -I scripts/test_shell_regex_bounds.py` (standard library, no Docker) fails when any
shell script in `deploy/` or `scripts/` uses a regex repeat bound over 255 (Git Bash and musl refuse those), and runs
`setup.sh`'s `token_ok` with tokens of 15, 16, 512 and 513 characters and with spaces, tabs and non-ASCII characters.
It runs bash from `P2P_TEST_BASH` when set, else Git Bash (`%ProgramFiles%\Git\bin\bash.exe`) on Windows, else
`bash` on `PATH`; it never uses `C:\Windows\System32\bash.exe`, the WSL launcher. Without a usable bash the token
tests are skipped and the bound check still runs.
