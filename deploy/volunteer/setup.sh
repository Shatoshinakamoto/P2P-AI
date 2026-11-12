#!/usr/bin/env bash
# deploy/volunteer/setup.sh -- one-command setup of the all-in-one volunteer stack (EXPERIMENTAL).
#
# Purpose: look at this host (GPU, operating system, an Ollama already running here), pick the parts that
# fit, write .env, secrets/, gateway/ and tls/ in this folder, build, download the model once, start
# deploy/volunteer/compose.yml and run the isolation probes. Two modes:
#   own gateway (default)   node + volunteer gateway on this machine; the API is on https://127.0.0.1:8080
#   remote gateway          --gateway-url ...: the node works for a gateway on another machine
# Guide: docs/features/volunteer-all-in-one.md. Every option: docs/commands/volunteer-setup.md.
#
# Synopsis:
#   deploy/volunteer/setup.sh [--linux base|dev-core-debian12|dev-core-ubi9|dev-core-ubuntu2604|off]
#       [--web off|docs|open] [--gpu auto|nvidia|amd|none] [--host-ollama] [--models LIST] [--dev-tools]
#       [--docker-tests] [--windows [--windows-version 11|11e|11l|2025] [--windows-ram GB] [--windows-cpus N]
#       [--windows-disk GB] [--windows-prepare-minutes N]]
#   deploy/volunteer/setup.sh --gateway-url https://gw.example.org:8090 --gateway-id GW \
#       --pubkey <64 hex> --token-file ./enroll_token [options]
#
# Inputs (trust boundaries): command-line options and the token file (operator input, allow-list
# validated with the same patterns as deploy/node-native-entrypoint.sh; CWE-20, OWASP ASVS V5.1); host
# facts read from nvidia-smi, /dev/kfd, getent and the routing table (local, trusted).
# Outputs: .env (no secret), secrets/ (owner-only folder), gateway/ (public files), tls/ (own gateway:
# a local CA and a server certificate; the CA key never leaves tls/ca), then the running Compose project.
#
# Security:
#   - Secrets are made here from the OS CSPRNG (/dev/urandom), written only into secrets/ (0700), never
#     printed and never put on a command line (CWE-214, CWE-522, CWE-532). A remote gateway's token comes
#     from a file or stdin, never from an option.
#   - The own gateway runs TLS on both ports with a certificate from a fresh local CA; the node checks it
#     against that CA (CWE-295, CWE-319, NIST SC-8). The CA key stays in tls/ca and is never mounted.
#   - Remote gateways must be https:// (CWE-319). In remote mode the node stays on internal networks; its only
#     way out is the gateway relay, which tunnels to the gateway's host:port and nothing else. A gateway on a
#     private address (the LAN, this host) needs --gateway-on-lan, which opens private ranges for that one
#     target; loopback, link-local and cloud metadata stay closed (NIST SC-7, CWE-918).
#   - Ports are published on 127.0.0.1 only unless --serve-nodes (node port) is given (CIS Docker 5.13).
#   - Every optional part is off unless chosen or detected (NIST CM-7). The probes must pass after start;
#     a failed probe stops the stack and the script exits 5 (NIST SC-7, fail closed).
#   - Runs as the invoking user; needs only permission to use Docker, never sudo (NIST AC-6).
#   - --docker-tests (opt-in) adds the compose broker, the one container that holds this machine's Docker socket
#     (an accepted risk, docs/SECURITY-LOG.md 2026-11-12): it has no network, no capabilities and a read-only
#     root, and runs only tests signed by this node's gateway. Setup refuses an engine that is not Linux or older
#     than 26 (CVE-2024-29018) and reads the socket's group with the broker itself, in a container with no
#     network and the socket mounted read-only (docs/features/compose-broker.md).
#   - --windows (opt-in, the "with Windows" release) adds a Windows 11 VM (dockur/windows, QEMU with KVM). Setup first
#     checks, in a throw-away container of the VM image with no network and no capabilities, that the engine gives
#     containers a writable /dev/kvm and a CPU with VT-x or AMD-V, and stops with a clear message when not. The VM's
#     admin password comes from the CSPRNG into secrets/windows_password. The one-time download goes through a proxy
#     that allows Microsoft's hosts only; the running VM sits on an internal network with no way out
#     (docs/features/volunteer-windows-vm.md, docs/SECURITY-LOG.md 2026-11-12 "Windows VM container").
#   - Files are written to a temporary name and renamed (CWE-367); existing files are kept unless --force.
# Exit codes: 0 done; 1 usage; 2 bad value or host check failed (also: no KVM for --windows); 3 tool missing;
#   4 a Docker step failed (also: the Windows VM's preparation did not finish); 5 an isolation probe failed.
# Dependencies: bash 4+, Docker with Compose 2.24 or newer; curl (optional, to find a host Ollama). Works in Git
# Bash on Windows (paths are converted for Docker with cygpath).
set -euo pipefail
# SECURITY: byte-wise character classes so the allow-lists mean the same in every locale.
export LC_ALL=C
umask 077

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
readonly here

# Same patterns as deploy/node-native-entrypoint.sh and deploy/peer-node/setup.sh (keep them in step).
readonly name_re='^[A-Za-z0-9._-]{1,64}$'
readonly https_re='^https://[A-Za-z0-9.-]{1,253}(:[0-9]{1,5})?/?$'
readonly hex64_re='^[0-9a-f]{64}$'
readonly pin_list_re='^[0-9a-f]{64}(,[0-9a-f]{64}){0,3}$'
readonly models_re='^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}(,[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}){0,7}$'
readonly gpus_re='^((nvidia|amd|intel|apple|other):[A-Za-z0-9 ._()+-]{1,64}:[0-9]{1,4}(\.[0-9]{1,2})?|none)$'
# SECURITY: the token's 16-512 length is checked with ${#...} (token_ok), not with a {16,512} bound: POSIX only
# guarantees RE_DUP_MAX 255, and Git Bash's (and musl's) regex engine refuses larger bounds as an invalid pattern,
# which stopped setup on Windows (PC run rd20). Keep every repeat bound in this file at 255 or below.
readonly token_re='^[!-~]+$'
readonly host_re='^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$'

gateway_url="" gateway_id="volunteer-gw" pubkey="" pubkey_file="" token_file="" token_stdin=0 ca_file="" pin=""
node_name="volunteer-node" models="llama3.2:1b" gpu="auto" host_ollama=0 linux="base" web="off" dev_tools=0
serve_nodes=0 public_host="" gpus="" mock=0 start=1 build=1 probe=1 force=0 gateway_on_lan=0 browser=0
docker_tests=0
windows=0 windows_version="11" windows_ram=8 windows_cpus=4 windows_disk=64 windows_minutes=240

die() { local code="$1"; shift; echo "setup: $*" >&2; exit "$code"; }
match() { [[ "$1" =~ $2 ]]; }
# token_ok TOKEN: true when TOKEN is 16-512 printable ASCII characters without spaces (CWE-20).
token_ok() { [ "${#1}" -ge 16 ] && [ "${#1}" -le 512 ] && match "$1" "$token_re"; }

usage() {
    cat <<'EOF'
Usage: deploy/volunteer/setup.sh [options]

Sets up and starts the all-in-one volunteer stack in deploy/volunteer (EXPERIMENTAL).
Default: node + its own volunteer gateway on this machine, one Linux environment, Ollama chosen for this host.

What runs:
  --linux KIND         Linux environment: base (default), dev-core-debian12, dev-core-ubi9, dev-core-ubuntu2604, off
  --web MODE           web tools: off (default), docs (documentation sites only), open (any public site)
  --browser            with --web: a headless browser in the web runner for web_browse (Playwright MCP,
                       Chromium; about 1 GB of memory)
  --docker-tests       compose tests: a broker starts tested compose stacks on this machine's Docker with no
                       network and removes them afterwards (it holds the Docker socket; Linux engine, Docker 26+;
                       with --dev-tools the own gateway offers compose_up_test to admin keys)
  --windows            the "with Windows" release: an optional Windows 11 VM (needs KVM: Linux with KVM, or
                       Windows 11 with nested virtualization for Docker Desktop). Setup checks KVM first and
                       stops when it is missing. The first run downloads Windows from Microsoft and installs
                       it (30-90 minutes, about 64 GB of disk); after that the VM runs with no network way out
  --windows-version V  11 (Windows 11 Pro, default; your licence), 11e or 11l (Enterprise or LTSC evaluation,
                       90 days), 2025 (Windows Server 2025 evaluation)
  --windows-ram GB     VM memory, 4-256 (default 8)
  --windows-cpus N     VM cores, 1-64 (default 4)
  --windows-disk GB    VM disk, 64-2048 (default 64; grows as Windows writes)
  --windows-prepare-minutes N   time limit of the one-time download and install, 30-1440 (default 240)
  --gpu KIND           auto (default), nvidia, amd (Linux only), none (CPU)
  --host-ollama        use the Ollama installed on this host (AMD on Windows, macOS); auto-picked when no
                       GPU can be passed in and an Ollama answers on 127.0.0.1:11434
  --models LIST        comma list of models to serve (default llama3.2:1b)
  --gpus CLAIM         GPU claim for the gateway, vendor:model:vram_gb or none (setup fills it for NVIDIA)
  --name NAME          node name (default volunteer-node)
Own gateway (default mode):
  --gateway-id ID      the gateway's id (default volunteer-gw)
  --dev-tools          turn on workspace sync, workspace tools, agent runs, code runs for admin keys
                       (and web_fetch for admin keys with --web)
  --public-host NAME   add a DNS name to the gateway certificate (for clients on other machines)
  --serve-nodes        publish the node port 8090 on all addresses and require approval of new nodes
Remote gateway (instead of the own gateway):
  --gateway-url URL    the gateway's https node address, e.g. https://gw.example.org:8090
  --gateway-id ID      the gateway's id, from its operator
  --pubkey HEX | --pubkey-file FILE   the gateway's public node key (64 hex)
  --token-file FILE | --token-stdin   the enrollment token (never on the command line)
  --ca-file FILE       CA certificate for a gateway with a private CA
  --pin HEX[,HEX...]   SHA-256 pin of the gateway's leaf certificate; up to four separated by
                       commas (the current certificate plus backups for a rotation)
  --gateway-on-lan     the gateway has a private address (your LAN, a VPN, this host): let the gateway
                       relay connect to that one address (default: public addresses only)
Other:
  --no-start           write the files only
  --no-build           use images that already exist (a release archive)
  --no-probe           skip the isolation probes after start (not recommended)
  --force              overwrite existing .env, secrets/, gateway/ and tls/
  --mock-ollama        TEST-ONLY: a mock Ollama instead of a model (cloud checks, comparison runs)
  -h, --help           this text
Exit codes: 0 done, 1 usage, 2 bad value or host check, 3 tool missing, 4 Docker step failed, 5 probe failed.
EOF
}

while [ $# -gt 0 ]; do
    need() { [ $# -ge 2 ] || die 1 "$1 needs a value"; }
    case "$1" in
        --linux) need "$@"; linux="$2"; shift 2 ;;
        --web) need "$@"; web="$2"; shift 2 ;;
        --browser) browser=1; shift ;;
        --docker-tests) docker_tests=1; shift ;;
        --windows) windows=1; shift ;;
        --windows-version) need "$@"; windows_version="$2"; shift 2 ;;
        --windows-ram) need "$@"; windows_ram="$2"; shift 2 ;;
        --windows-cpus) need "$@"; windows_cpus="$2"; shift 2 ;;
        --windows-disk) need "$@"; windows_disk="$2"; shift 2 ;;
        --windows-prepare-minutes) need "$@"; windows_minutes="$2"; shift 2 ;;
        --gpu) need "$@"; gpu="$2"; shift 2 ;;
        --host-ollama) host_ollama=1; shift ;;
        --models) need "$@"; models="$2"; shift 2 ;;
        --gpus) need "$@"; gpus="$2"; shift 2 ;;
        --name) need "$@"; node_name="$2"; shift 2 ;;
        --gateway-id) need "$@"; gateway_id="$2"; shift 2 ;;
        --dev-tools) dev_tools=1; shift ;;
        --public-host) need "$@"; public_host="$2"; shift 2 ;;
        --serve-nodes) serve_nodes=1; shift ;;
        --gateway-url) need "$@"; gateway_url="$2"; shift 2 ;;
        --pubkey) need "$@"; pubkey="$2"; shift 2 ;;
        --pubkey-file) need "$@"; pubkey_file="$2"; shift 2 ;;
        --token-file) need "$@"; token_file="$2"; shift 2 ;;
        --token-stdin) token_stdin=1; shift ;;
        --token|--enroll-token) die 1 "$1 is not accepted: the token would show in ps and shell history (use --token-file or --token-stdin)" ;;
        --ca-file) need "$@"; ca_file="$2"; shift 2 ;;
        --pin) need "$@"; pin="$2"; shift 2 ;;
        --gateway-on-lan) gateway_on_lan=1; shift ;;
        --no-start) start=0; shift ;;
        --no-build) build=0; shift ;;
        --no-probe) probe=0; shift ;;
        --force) force=1; shift ;;
        --mock-ollama) mock=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) die 1 "unknown option (see --help)" ;;  # SECURITY: never echo the input (CWE-117)
    esac
done

# ---- 1. Validate every value (CWE-20) ------------------------------------------------------------
mode="local"; [ -n "$gateway_url" ] && mode="remote"
case "$linux" in base|dev-core-debian12|dev-core-ubi9|dev-core-ubuntu2604|off) ;; *) die 2 "--linux: base, dev-core-debian12, dev-core-ubi9, dev-core-ubuntu2604 or off" ;; esac
case "$web" in off|docs|open) ;; *) die 2 "--web: off, docs or open" ;; esac
# SECURITY: the browser exists only inside the web runner, behind the egress proxy (fail closed).
[ "$browser" = 1 ] && [ "$web" = off ] && die 1 "--browser needs --web docs or --web open"
case "$gpu" in auto|nvidia|amd|none) ;; *) die 2 "--gpu: auto, nvidia, amd or none" ;; esac
# in_range VALUE LOW HIGH: VALUE is a decimal number (no sign, no leading zero) from LOW to HIGH (CWE-20).
in_range() { match "$1" '^[1-9][0-9]{0,4}$' && [ "$1" -ge "$2" ] && [ "$1" -le "$3" ]; }
case "$windows_version" in 11|11e|11l|2025) ;; *) die 2 "--windows-version: 11, 11e, 11l or 2025" ;; esac
in_range "$windows_ram" 4 256 || die 2 "--windows-ram: 4-256 (GB)"
in_range "$windows_cpus" 1 64 || die 2 "--windows-cpus: 1-64"
in_range "$windows_disk" 64 2048 || die 2 "--windows-disk: 64-2048 (GB)"
in_range "$windows_minutes" 30 1440 || die 2 "--windows-prepare-minutes: 30-1440"
match "$node_name" "$name_re" || die 2 "--name: 1-64 of A-Z a-z 0-9 . _ -"
match "$gateway_id" "$name_re" || die 2 "--gateway-id: 1-64 of A-Z a-z 0-9 . _ -"
match "$models" "$models_re" || die 2 "--models: up to 8 comma-separated model names"
[ -z "$gpus" ] || match "$gpus" "$gpus_re" || die 2 "--gpus: vendor:model:vram_gb (vendor nvidia, amd, intel, apple, other) or none"
[ -z "$public_host" ] || match "$public_host" "$host_re" || die 2 "--public-host: a DNS name or an IPv4 address"
if [ "$mode" = remote ]; then
    match "$gateway_url" "$https_re" || die 2 "--gateway-url must be https://host[:port] (plain http is refused, CWE-319)"
    [ "$dev_tools" = 0 ] && [ "$serve_nodes" = 0 ] && [ -z "$public_host" ] || die 1 "--dev-tools, --serve-nodes and --public-host are for the own gateway only"
    if [ -n "$pubkey_file" ]; then
        [ -f "$pubkey_file" ] || die 2 "--pubkey-file: not a file"
        pubkey="$(tr -d ' \r\n' < "$pubkey_file")"
    fi
    match "$pubkey" "$hex64_re" || die 2 "--pubkey: 64 lowercase hex characters"
    # SECURITY: one to four lowercase digests, comma-separated (backup pins); fail closed (CWE-20).
    [ -z "$pin" ] || match "$pin" "$pin_list_re" || die 2 "--pin: 64 lowercase hex characters, or up to four separated by commas"
    [ -z "$ca_file" ] || [ -f "$ca_file" ] || die 2 "--ca-file: not a file"
    [ -n "$token_file" ] || [ "$token_stdin" = 1 ] || die 1 "a remote gateway needs --token-file or --token-stdin"
    # The gateway relay's one target: host:port of the gateway URL (port 443 when the URL names none).
    relay_host="${gateway_url#https://}"; relay_host="${relay_host%/}"
    case "$relay_host" in *:*) relay_target="$relay_host" ;; *) relay_target="$relay_host:443" ;; esac
    relay_name="${relay_target%:*}" relay_port="${relay_target##*:}"
    [ "$relay_port" -ge 1 ] && [ "$relay_port" -le 65535 ] || die 2 "--gateway-url: the port must be 1-65535"
    # SECURITY: fail early with a clear message instead of a relay that refuses to start. Loopback and
    # link-local are never reachable through the relay (CWE-918); a private address needs the explicit switch.
    if match "$relay_name" '^(127\.|169\.254\.|0\.)' || [ "$relay_name" = localhost ]; then
        die 2 "--gateway-url: a loopback or link-local gateway cannot be reached from the stack; use the host's own address with --gateway-on-lan"
    fi
    if [ "$gateway_on_lan" = 0 ] && match "$relay_name" '^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.)'; then
        die 2 "--gateway-url has a private address; add --gateway-on-lan if the gateway really is on your LAN or this host"
    fi
else
    [ -z "$pubkey$pubkey_file$token_file$ca_file$pin" ] && [ "$token_stdin" = 0 ] && [ "$gateway_on_lan" = 0 ] \
        || die 1 "--pubkey, --token-*, --ca-file, --pin and --gateway-on-lan need --gateway-url"
fi

# ---- 2. Tools and host facts --------------------------------------------------------------------
command -v docker >/dev/null 2>&1 || die 3 "docker is not installed"
cv="$(docker compose version --short 2>/dev/null || true)"
match "$cv" '^v?[0-9]+\.[0-9]+' || die 3 "Docker Compose v2.24 or newer is needed (docker compose version)"
major="$(printf '%s' "$cv" | sed -E 's/^v?([0-9]+)\..*/\1/')" minor="$(printf '%s' "$cv" | sed -E 's/^v?[0-9]+\.([0-9]+).*/\1/')"
# depends_on `required: false` needs Compose 2.20; 2.24 is the tested floor.
[ "$major" -gt 2 ] || { [ "$major" = 2 ] && [ "$minor" -ge 24 ]; } || die 3 "Docker Compose 2.24 or newer is needed"

os="$(uname -s)"
win=0; case "$os" in MINGW*|MSYS*|CYGWIN*) win=1 ;; esac
# Docker on Windows needs Windows paths for bind mounts; Git Bash must not rewrite /paths in arguments.
hostpath() { if [ "$win" = 1 ]; then cygpath -m "$1"; else printf '%s' "$1"; fi; }
if [ "$win" = 1 ]; then export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*'; fi

# Ollama path: bundled (CPU, NVIDIA, AMD on Linux) or the host's own Ollama through the guard.
ollama="bundled" overlay_gpu="" render_gid="" video_gid=""
host_ollama_up() { command -v curl >/dev/null 2>&1 && curl -fsS -m 3 -o /dev/null http://127.0.0.1:11434/api/version 2>/dev/null; }
if [ "$mock" = 1 ]; then
    ollama="mock"
elif [ "$host_ollama" = 1 ]; then
    ollama="host"
else
    if [ "$gpu" = auto ]; then
        if command -v nvidia-smi >/dev/null 2>&1 && nvidia-smi -L >/dev/null 2>&1; then gpu=nvidia
        elif [ "$os" = Linux ] && [ -e /dev/kfd ]; then gpu=amd
        elif host_ollama_up; then
            gpu=none; ollama="host"
            echo "setup: no GPU can be passed into Docker here, and an Ollama answers on this host: using it (--gpu none to stay on CPU)"
        else gpu=none
        fi
    fi
    case "$gpu" in
        nvidia) overlay_gpu="compose.nvidia.yml"
            if [ -z "$gpus" ] && command -v nvidia-smi >/dev/null 2>&1; then
                # First GPU's name and memory as the claim, cleaned to the allowed characters.
                g="$(nvidia-smi --query-gpu=name,memory.total --format=csv,noheader,nounits 2>/dev/null | head -n1 || true)"
                gname="$(printf '%s' "${g%%,*}" | tr -cd 'A-Za-z0-9 ._()+-' | cut -c1-64)"
                gmem="$(printf '%s' "${g##*,}" | tr -cd '0-9')"
                [ -n "$gname" ] && [ -n "$gmem" ] && gpus="nvidia:${gname}:$(( (gmem + 512) / 1024 ))"
                match "${gpus:-none}" "$gpus_re" || gpus=""
            fi ;;
        amd) [ "$os" = Linux ] || die 2 "--gpu amd works on Linux only; on Windows and macOS use --host-ollama"
            [ -e /dev/kfd ] || die 2 "--gpu amd: /dev/kfd not found (amdgpu/ROCm driver missing?)"
            overlay_gpu="compose.amd.yml"
            render_gid="$(getent group render | cut -d: -f3 || true)"
            video_gid="$(getent group video | cut -d: -f3 || true)"; video_gid="${video_gid:-44}"
            match "$render_gid" '^[0-9]{1,10}$' || die 2 "--gpu amd: cannot read the host render group id (getent group render)" ;;
        none) ;;
    esac
fi

# Compose tests: the broker needs a Linux engine (Docker Desktop's counts) that has the fix of CVE-2024-29018.
# SECURITY: checked before anything is written; the broker checks the engine again at every start (fail closed).
if [ "$docker_tests" = 1 ]; then
    engine_os="" engine_ver=""
    read -r engine_os engine_ver <<EOT || true
$(docker version --format '{{.Server.Os}} {{.Server.Version}}' 2>/dev/null || true)
EOT
    [ "$engine_os" = linux ] || die 2 "--docker-tests needs a Linux Docker engine (Docker Desktop in Linux containers mode counts)"
    engine_major="${engine_ver%%.*}"
    case "$engine_major" in '' | *[!0-9]*) engine_major=0 ;; esac
    [ "$engine_major" -ge 26 ] || die 2 "--docker-tests needs Docker Engine 26 or newer (older engines let an internal network resolve outside names, CVE-2024-29018)"
fi

# The "with Windows" release: KVM, checked where the VM will run (on Docker Desktop that is Docker's own VM, not
# the Windows host). SECURITY: checked before anything is written, in a throw-away container with no network, no
# capabilities, no privilege gain and a read-only root; only /dev/kvm is passed in (NIST AC-6). The check runs in
# the stack's small probe image (p2p-ai/ollama-guard:dev, which setup needs anyway), so a machine without KVM stops
# before the 1 GB Windows VM image is downloaded (PC run rd29, 2026-11-12). It runs as UID 0 like dockur does, so
# the device's owner permissions are tested the way the VM will use them.
windows_image="p2p-ai/windows-vm:dev"
kvm_image="p2p-ai/ollama-guard:dev"
kvm_help="Turn on virtualization (Intel VT-x or AMD-V/SVM) in the firmware. Linux: load the kvm module (kvm_intel or kvm_amd) and let your user use /dev/kvm. Windows 11 with Docker Desktop: Docker's WSL 2 engine must expose /dev/kvm (nested virtualization; make sure 'nestedVirtualization' is not false in %UserProfile%\\.wslconfig, then run 'wsl --shutdown' and restart Docker Desktop); not every Windows 11 machine does. Windows 10, macOS and Docker Desktop on Linux cannot give containers KVM: use the standard release or a Linux host with KVM. See docs/features/volunteer-windows-vm.md"
if [ "$windows" = 1 ]; then
    engine_os="$(docker version --format '{{.Server.Os}}' 2>/dev/null || true)"
    [ "$engine_os" = linux ] || die 2 "--windows needs a Linux Docker engine (Docker Desktop in Linux containers mode counts)"
    if [ "$build" = 1 ]; then
        docker build -q -t "$kvm_image" -f "$(hostpath "$here/../Dockerfile.ollama-guard")" "$(hostpath "$here/../..")" >/dev/null \
            || die 4 "building the probe image (p2p-ai/ollama-guard:dev) for the KVM check failed"
    fi
    docker image inspect "$kvm_image" >/dev/null 2>&1 || die 3 "--windows: the image p2p-ai/ollama-guard:dev is missing (build it, or leave out --no-build)"
    # The same three tests as dockur's own start: the device exists, it opens for writing, the CPU has VT-x/AMD-V.
    # The open runs in a child shell: a failed redirection on `:` would end the outer shell with no answer.
    kvm_state="$(docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --read-only \
        --user 0:0 --device /dev/kvm --entrypoint /bin/sh "$kvm_image" -c \
        'if [ ! -c /dev/kvm ]; then echo missing; elif ! sh -c ": > /dev/kvm" 2>/dev/null; then echo unwritable; elif ! grep -qwE "vmx|svm" /proc/cpuinfo; then echo nocpu; else echo ok; fi' \
        2>/dev/null || echo missing)"
    case "$kvm_state" in
        ok) echo "setup: KVM is available to containers: the Windows VM can run" ;;
        unwritable) die 2 "--windows: /dev/kvm exists but containers cannot write it. $kvm_help" ;;
        nocpu) die 2 "--windows: the CPU does not show VT-x or AMD-V to Docker (off in the firmware?). $kvm_help" ;;
        *) die 2 "--windows needs KVM, and this Docker engine has none (/dev/kvm is missing). $kvm_help" ;;
    esac
    if [ "$build" = 1 ]; then
        echo "setup: building the Windows VM image (the first time this downloads dockur/windows, about 1 GB)"
        docker build -q -t "$windows_image" -f "$(hostpath "$here/../Dockerfile.windows-vm")" "$(hostpath "$here/../..")" >/dev/null \
            || die 4 "building the Windows VM image (p2p-ai/windows-vm:dev) failed"
    fi
    docker image inspect "$windows_image" >/dev/null 2>&1 || die 3 "--windows: the image p2p-ai/windows-vm:dev is missing (build it, or leave out --no-build)"
    # Memory: the VM's RAM plus 2 GB for QEMU, and 2 GB for the rest of the stack.
    mem_total="$(docker info --format '{{.MemTotal}}' 2>/dev/null || true)"
    case "$mem_total" in '' | *[!0-9]*) mem_total=0 ;; esac
    if [ "$mem_total" -gt 0 ] && [ "$(( mem_total / 1073741824 ))" -lt "$(( windows_ram + 4 ))" ]; then
        die 2 "--windows: Docker has $(( mem_total / 1073741824 )) GB of memory; a $windows_ram GB VM needs $(( windows_ram + 4 )) GB (lower --windows-ram, or give Docker more memory)"
    fi
fi

# ---- 3. Files ------------------------------------------------------------------------------------
cd "$here"
for f in .env secrets gateway tls; do
    if [ -e "$f" ] && [ "$force" = 0 ]; then die 2 "$f exists (use --force to replace it, or remove it deliberately)"; fi
done
# The Windows VM's admin password is set at install time, inside the VM. --force must not leave an installed VM
# with a password file that no longer matches it, so the existing file is carried over (never printed, CWE-532).
keep_windows_password=""
if [ "$force" = 1 ] && [ -f secrets/windows_password ]; then keep_windows_password="$(tr -d '\r\n' < secrets/windows_password)"; fi
if [ "$force" = 1 ]; then
    # A running stack keeps the certificate, keys and secrets it read at start, and `up` does not recreate a
    # container whose settings did not change, so new files would sit beside old containers (the gateway
    # would serve the old certificate). Stop the old stack first, while its .env still names its files.
    # Volumes stay (the downloaded model, node and gateway data). SECURITY: no half-old, half-new trust state.
    if [ -e .env ] && docker compose ps -q 2>/dev/null | grep -q .; then
        echo "setup: --force: stopping the running stack before replacing its files"
        docker compose down --remove-orphans >/dev/null 2>&1 || die 4 "could not stop the running stack"
    fi
    rm -rf secrets gateway tls .env
fi
# set_mode MODE PATH: apply a POSIX mode. On Linux and macOS a failure stops setup (fail closed, CWE-732).
# SECURITY-WARNING: Git Bash on NTFS (Windows) cannot apply POSIX modes, and `mkdir -m` there fails with
# "cannot change permissions" (found by the PC run rd11, 2026-11-12). On Windows the folders keep the NTFS
# permissions they inherit from deploy/volunteer, which under the user's own profile already shuts out other
# users; keep the checkout there. TODO(security): restrict secrets/ and tls/ with icacls in setup.ps1.
set_mode() {
    if [ "$win" = 1 ]; then chmod "$1" "$2" 2>/dev/null || true; else chmod "$1" "$2"; fi
}
# make_dir MODE DIR: a new folder with MODE (see set_mode). On Linux the mode is set at creation (mkdir -m),
# so the folder is never readable by others, not even for a moment (CWE-367).
make_dir() {
    if [ "$win" = 1 ]; then mkdir "$2" && set_mode "$1" "$2"; else mkdir -m "$1" "$2"; fi
}
make_dir 700 secrets
make_dir 755 gateway

# write_file PATH MODE: stdin to PATH through a temporary file and a rename (CWE-367).
write_file() { local tmp; tmp="$(mktemp "$1.XXXXXX")"; cat > "$tmp"; set_mode "$2" "$tmp"; mv -f "$tmp" "$1"; }
# A secret from the OS CSPRNG: 32 random bytes, URL-safe base64 (same strength as generate_env.py).
new_secret() { head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n'; }

# SECURITY: the secret files are 0644 inside the 0700 secrets/ folder: Compose bind-mounts them into
# containers whose user (UID 10001) is not the host owner; the folder is the host-side control (CWE-732).
if [ "$windows" = 1 ]; then
    # SECURITY: 32 random bytes as URL-safe base64 (43 characters), the entry wrapper's allow-list (CWE-521, CWE-522).
    if [ -n "$keep_windows_password" ]; then printf '%s' "$keep_windows_password" | write_file secrets/windows_password 644
    else new_secret | write_file secrets/windows_password 644; fi
fi
unset keep_windows_password
if [ "$mode" = local ]; then
    for s in enroll_token admin_key signing_key; do new_secret | write_file "secrets/$s" 644; done
    node_url="https://gateway:8090" pubkey_path="/keys/gateway_public_key_hex" node_ca="/gateway/ca.pem"
else
    if [ "$token_stdin" = 1 ]; then IFS= read -r token || true; else
        [ -f "$token_file" ] || die 2 "--token-file: not a file"; token="$(tr -d '\r\n' < "$token_file")"; fi
    token_ok "$token" || die 2 "the enrollment token must be 16-512 printable characters"
    printf '%s' "$token" | write_file secrets/enroll_token 644
    unset token
    printf '%s\n' "$pubkey" | write_file gateway/gateway_public_key_hex 644
    node_ca=""
    if [ -n "$ca_file" ]; then write_file gateway/ca.pem 644 < "$ca_file"; node_ca="/gateway/ca.pem"; fi
    node_url="$gateway_url" pubkey_path="/gateway/gateway_public_key_hex"
fi

# ---- 4. Compose files, profiles and settings ----------------------------------------------------
files="compose.yml" profiles=""
add_profile() { profiles="${profiles:+$profiles,}$1"; }
[ "$mode" = remote ] && files="$files:compose.remote-gateway.yml"
[ "$mode" = local ] && add_profile gateway
case "$ollama" in
    bundled) add_profile ollama; ollama_url="http://ollama:11434"; backend_pass="ollama:11434"
        [ -n "$overlay_gpu" ] && files="$files:$overlay_gpu" ;;
    host) add_profile host-ollama; ollama_url="http://ollama-guard:11434"; backend_pass="ollama-guard:11434" ;;
    mock) files="$files:compose.mock-ollama.yml"; ollama_url="http://ollama-mock:11434"; backend_pass="ollama-mock:11434" ;;
esac
sandbox_socket="" toolkit=""
if [ "$linux" != off ]; then
    add_profile linux; sandbox_socket="/run/p2p-sandbox/sandbox.sock"
    [ "$linux" = base ] || toolkit="$linux"
fi
web_socket="" web_pass=""
if [ "$web" != off ]; then add_profile web; web_socket="/run/p2p-web/web.sock"; web_pass="egress:3128"; fi
[ "$browser" = 1 ] && files="$files:compose.browser.yml"
broker_lines=""
if [ "$docker_tests" = 1 ]; then
    files="$files:compose.docker-tests.yml"; add_profile docker-tests
    broker_image="p2p-ai/compose-broker:dev"
    if [ "$build" = 1 ]; then
        docker build -q -t "$broker_image" -f "$(hostpath "$here/../Dockerfile.compose-broker")" "$(hostpath "$here/../..")" >/dev/null \
            || die 4 "building the compose broker (p2p-ai/compose-broker:dev) failed"
    fi
    docker image inspect "$broker_image" >/dev/null 2>&1 || die 3 "--docker-tests: the image p2p-ai/compose-broker:dev is missing (build it, or leave out --no-build)"
    # The group that may open the engine socket, read where the broker will run: on Docker Desktop it exists only
    # inside Docker's VM (it is 0 there). SECURITY: a throw-away broker container with no network, no capabilities,
    # a read-only root and the socket mounted read-only; --socket-gid only stats the socket (CWE-250, NIST AC-6).
    sock_gid="$(docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
        --user 10007:10007 --mount type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock,readonly \
        "$broker_image" --socket-gid 2>/dev/null || true)"
    match "$sock_gid" '^[0-9]{1,10}$' || die 4 "--docker-tests: could not read the Docker socket's group (p2pcompose --socket-gid)"
    broker_lines="# Compose tests (setup.sh --docker-tests; docs/features/compose-broker.md): the broker's group for the
# engine socket, read by p2pcompose --socket-gid.
P2P_DOCKER_SOCKET_GID=$sock_gid
P2P_COMPOSE_BROKER_IMAGE=$broker_image"
fi
windows_lines="" windows_pass=""
if [ "$windows" = 1 ]; then
    files="$files:compose.windows.yml"; add_profile windows; windows_pass="windows:8006"
    # A remote gateway: the Windows node gets the same relay as p2p-node, nothing more.
    [ "$mode" = remote ] && files="$files:compose.windows-remote.yml"
    windows_lines="# Windows VM (setup.sh --windows; docs/features/volunteer-windows-vm.md). Memory limit = VM RAM + 2 GB.
P2P_WINDOWS_IMAGE=$windows_image
P2P_WINDOWS_VERSION=$windows_version
P2P_WINDOWS_RAM_GB=$windows_ram
P2P_WINDOWS_CPUS=$windows_cpus
P2P_WINDOWS_DISK_GB=$windows_disk
P2P_WINDOWS_MEM_LIMIT_GB=$(( windows_ram + 2 ))
P2P_PROBE_WINDOWS_PASS=$windows_pass"
fi
gw_pass=""; [ "$mode" = local ] && gw_pass="gateway:8090"
relay_lines=""
if [ "$mode" = remote ]; then
    relay_lines="# Gateway relay (remote mode): the node's one way out, to this gateway address only.
P2P_RELAY_TARGETS=$relay_target
P2P_RELAY_ALLOW_PRIVATE=$gateway_on_lan"
fi

# Addresses the probes must NOT reach: this host's default router and its own LAN address. Best effort;
# the probes also try fixed private, metadata and public addresses (deploy/volunteer/isolation_probe.py).
lan_targets=""
add_lan() { match "$1" '^([0-9]{1,3}\.){3}[0-9]{1,3}$' && lan_targets="${lan_targets:+$lan_targets,}$1:22,$1:80,$1:443,$1:445"; return 0; }
case "$os" in
    Linux) r="$(ip -4 route show default 2>/dev/null | awk '{print $3; exit}' || true)"; add_lan "${r:-x}"
        r="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<NF;i++) if($i=="src") print $(i+1); exit}' || true)"; add_lan "${r:-x}" ;;
    Darwin) r="$(route -n get default 2>/dev/null | awk '/gateway:/{print $2; exit}' || true)"; add_lan "${r:-x}" ;;
    *) if [ "$win" = 1 ]; then
           r="$(route print -4 0.0.0.0 2>/dev/null | awk '$1=="0.0.0.0" && $2=="0.0.0.0" {print $3; exit}' || true)"; add_lan "${r:-x}"
       fi ;;
esac

gw_tools=""
if [ "$mode" = local ]; then
    exec_mode="off"; net_tools="off"; ws="false" compose_tests="false"
    if [ "$dev_tools" = 1 ]; then
        ws="true"; [ "$web" != off ] && net_tools="admin"
        # Runs for admin keys when there is an environment to run them in: the Linux sandbox, or the Windows VM's
        # runner behind the Windows node (part 3a). SECURITY: admin keys only, never "all" (NIST AC-6).
        if [ "$linux" != off ] || [ "$windows" = 1 ]; then exec_mode="admin"; fi
        # compose_up_test is an exec tool: it needs GATEWAY_EXEC, which --dev-tools sets with a Linux or Windows
        # environment.
        if [ "$docker_tests" = 1 ]; then
            if [ "$exec_mode" != off ]; then compose_tests="true"
            else echo "setup: --docker-tests with --linux off: the own gateway does not offer compose_up_test (it needs GATEWAY_EXEC, which needs a Linux or Windows environment)"
            fi
        fi
    fi
    approval="false" node_bind="127.0.0.1" approvals_file=""
    [ "$serve_nodes" = 1 ] && approval="true" node_bind="0.0.0.0" approvals_file="/data/node-approvals.json"
    gw_tools="# Own gateway (docs/configuration/volunteer-compose.md). Developer features: setup.sh --dev-tools.
GATEWAY_WORKSPACE_SYNC=$ws
GATEWAY_WORKSPACE_TOOLS=$ws
GATEWAY_AGENT_RUNS=$ws
GATEWAY_EXEC=$exec_mode
GATEWAY_NET_TOOLS=$net_tools
GATEWAY_COMPOSE_TESTS=$compose_tests
# 127.0.0.1 = only this stack's node attaches; setup.sh --serve-nodes = 0.0.0.0 with approval on.
GATEWAY_NODE_BIND=$node_bind
GATEWAY_NODE_REQUIRE_APPROVAL=$approval
GATEWAY_NODE_APPROVALS_FILE=$approvals_file"
fi
mcp_path=""; [ "$dev_tools" = 1 ] && mcp_path="/usr/local/bin/node"

write_file .env 644 <<EOF
# deploy/volunteer/.env -- written by setup.sh on $(date -u +%Y-%m-%dT%H:%M:%SZ). No secrets here: they are
# in secrets/. Every setting: docs/configuration/volunteer-compose.md. Re-run setup.sh --force to change it.
COMPOSE_FILE=$files
COMPOSE_PATH_SEPARATOR=:
COMPOSE_PROFILES=$profiles
P2P_NODE_NAME=$node_name
P2P_GATEWAY_ID=$gateway_id
P2P_GATEWAY_NODE_URL=$node_url
P2P_GATEWAY_PUBKEY_PATH=$pubkey_path
P2P_NODE_TLS_CA_FILE=$node_ca
P2P_NODE_TLS_PIN_SHA256=$pin
P2P_NODE_OLLAMA_URL=$ollama_url
P2P_NODE_MODELS=$models
P2P_NODE_GPUS=$gpus
P2P_RENDER_GID=$render_gid
P2P_VIDEO_GID=$video_gid
SANDBOX_TOOLKIT=$toolkit
P2P_NODE_SANDBOX_SOCKET=$sandbox_socket
P2P_NODE_WEB_SOCKET=$web_socket
P2P_EGRESS_MODE=${web/off/docs}
P2P_NODE_MCP_NODE_PATH=$mcp_path
$gw_tools
$relay_lines
$broker_lines
$windows_lines
# Isolation probes (profile probe): addresses that must stay unreachable, and what each place needs.
P2P_PROBE_MUST_FAIL=$lan_targets
P2P_PROBE_BACKEND_PASS=$backend_pass
P2P_PROBE_GATEWAY_PASS=$gw_pass
P2P_PROBE_WEB_PASS=$web_pass
EOF

# ---- 5. Own gateway: a local CA and the gateway's certificate ------------------------------------
if [ "$mode" = local ]; then
    names="gateway,localhost,127.0.0.1${public_host:+,$public_host}"
    if [ "$build" = 1 ]; then
        docker build -q -t p2p-ai/ingress:dev -f "$(hostpath "$here/../Dockerfile.ingress")" "$(hostpath "$here/../..")" >/dev/null \
            || die 4 "building the certificate tool (p2p-ai/ingress:dev) failed"
    fi
    make_dir 700 tls
    # SECURITY: gencert runs with no network, no capabilities and a read-only root; only tls/ is mounted.
    uid="$(id -u)"; gid="$(id -g)"
    docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
        --user "$uid:$gid" --mount "type=bind,source=$(hostpath "$here/tls"),target=/certs" \
        --entrypoint /usr/local/bin/ingress p2p-ai/ingress:dev gencert --dir /certs --names "$names" --days 365 >/dev/null \
        || die 4 "creating the gateway certificate failed"
    # The gateway runs as UID 10001, not this user: it must read the server key. tls/ stays 0700 (only this
    # user gets in on the host); the CA key stays 0600 and is never mounted (NIST SC-12, CWE-522).
    # The modes are set inside a container, by the user that made the files, not by a host chmod: Docker
    # Desktop for Windows keeps the Linux modes of files a container writes in the shared folder's own
    # metadata, which chmod in Git Bash (NTFS) does not change, so the gateway met a 0600 key it could not read
    # (PC run rd14, 2026-11-12). On Linux this is the same as a host chmod.
    # SECURITY: same image and limits as gencert above (no network, no capabilities, read-only root, this
    # user); the command is a fixed string with no outside input (CWE-78); only tls/ is mounted.
    docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges \
        --user "$uid:$gid" --mount "type=bind,source=$(hostpath "$here/tls"),target=/certs" \
        --entrypoint /bin/sh p2p-ai/ingress:dev -c 'chmod 755 /certs/server && chmod 644 /certs/server/tls.key' \
        || die 4 "setting the modes of the gateway certificate files failed"
    write_file gateway/ca.pem 644 < tls/ca/ca.pem
fi

echo "setup: mode $mode; Ollama $ollama${overlay_gpu:+ ($gpu)}; profiles $profiles; files written in $here"
if [ "$start" = 0 ]; then
    if [ "$windows" = 1 ]; then
        echo "setup: --no-start: the Windows VM is not prepared yet; run this setup again without --no-start to download and install it"
    fi
    echo "setup: --no-start: run 'docker compose up -d --wait' in $here when ready"
    exit 0
fi

# ---- 6. Build, model, start, probe --------------------------------------------------------------
dc() { docker compose --project-directory "$(hostpath "$here")" "$@"; }
if [ "$build" = 1 ]; then dc build || die 4 "docker compose build failed"; fi
if [ "$ollama" = bundled ]; then
    dc up -d --wait ollama || die 4 "Ollama did not start"
    dc --profile init run --rm model-init || die 4 "the model download failed"
fi
# The Windows VM, once: download (through the Microsoft-only proxy) and install, ended by the VM's own shutdown. The
# entry wrapper writes /storage/p2p-prepared only after a clean, unprompted shutdown; an interrupted run leaves no
# marker and resumes on the next setup.sh --windows.
if [ "$windows" = 1 ]; then
    proj="$(dc config 2>/dev/null | sed -n 's/^name: //p' | head -n 1)"
    match "$proj" '^[a-z0-9][a-z0-9_-]{0,62}$' || die 4 "could not read the Compose project name"
    windows_volume="${proj}_windows_storage"
    # SECURITY: the marker is read in a throw-away container with no network, no capabilities and the volume read-only.
    windows_prepared() {
        docker volume inspect "$windows_volume" >/dev/null 2>&1 || return 1
        docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges --read-only \
            --mount "type=volume,source=$windows_volume,target=/storage,readonly" --entrypoint /bin/test \
            "$windows_image" -f /storage/p2p-prepared
    }
    if windows_prepared; then
        echo "setup: the Windows VM is already prepared"
    else
        echo "setup: preparing the Windows VM once: Windows $windows_version is downloaded from Microsoft and installed."
        echo "setup: this takes 30 to 90 minutes (limit: $windows_minutes minutes); the VM's log follows."
        dc --profile windows-prepare up -d --wait windows-egress || die 4 "the Windows download proxy (windows-egress) did not start"
        if [ "$probe" = 1 ]; then
            if [ "$build" = 1 ]; then dc --profile probe-windows-prep build probe-windows-prep >/dev/null || die 4 "building the probe image failed"; fi
            if ! dc --profile probe-windows-prep run --rm probe-windows-prep; then
                dc --profile windows-prepare rm -sf windows-egress >/dev/null 2>&1 || true
                die 5 "the Windows download network is not isolated; nothing was downloaded. See docs/commands/isolation-probe.md"
            fi
            echo "setup: probe-windows-prep: isolated (Microsoft-only proxy)"
        fi
        rc=0
        timeout --foreground "${windows_minutes}m" docker compose --project-directory "$(hostpath "$here")" \
            --profile windows-prepare run --rm -T windows-prepare || rc=$?
        # Whatever happened: stop a VM that is still running (graceful, 2 minutes) and remove the proxy.
        for c in $(docker ps -q --filter "label=com.docker.compose.project=$proj" --filter "label=com.docker.compose.service=windows-prepare"); do
            docker stop -t 120 "$c" >/dev/null 2>&1 || true
        done
        dc --profile windows-prepare rm -sf windows-egress >/dev/null 2>&1 || true
        if [ "$rc" != 0 ] || ! windows_prepared; then
            die 4 "preparing the Windows VM did not finish (exit code $rc; 124 = time limit). Run setup.sh --windows again to resume; see docs/features/volunteer-windows-vm.md"
        fi
        echo "setup: the Windows VM is prepared"
    fi
fi
dc up -d --wait || die 4 "the stack did not become healthy (docker compose ps; docker compose logs)"

# SECURITY: every internal network must leave its bridge without a host address (inhibit_ipv4 in
# compose.yml); otherwise a container could reach any service on the host that listens on all addresses.
# This runs even with --no-probe, because it costs nothing and fails closed (NIST SC-7, CM-6).
# Docker Engine 28 and newer also stop reserving a gateway address for such a network, so there the
# inspected gateway must be empty as well; older engines still list one they never configure.
check_networks() {
    local proj engine major n internal inhibit gw bad=0
    proj="$(dc config 2>/dev/null | sed -n 's/^name: //p' | head -n 1)"
    [ -n "$proj" ] || { echo "setup: could not read the Compose project name" >&2; return 1; }
    engine="$(docker version --format '{{.Server.Version}}' 2>/dev/null || true)"
    major="${engine%%.*}"
    case "$major" in '' | *[!0-9]*) major=0 ;; esac
    for n in $(docker network ls --filter "label=com.docker.compose.project=$proj" --format '{{.Name}}'); do
        read -r internal inhibit gw <<EOT
$(docker network inspect "$n" --format '{{.Internal}} {{index .Options "com.docker.network.bridge.inhibit_ipv4"}} {{range .IPAM.Config}}{{.Gateway}} {{end}}')
EOT
        [ "$internal" = true ] || continue
        if [ "$inhibit" != true ]; then
            echo "setup: internal network $n gives the host an address (inhibit_ipv4 is not set)" >&2; bad=1
        elif [ "$major" -ge 28 ] && printf '%s' "$gw" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$'; then
            echo "setup: internal network $n still has a host gateway address" >&2; bad=1
        fi
    done
    [ "$bad" = 0 ]
}
if ! check_networks; then
    dc down >/dev/null 2>&1 || true
    die 5 "an internal network could reach the host; the stack was stopped. See docs/commands/volunteer-setup.md"
fi
echo "setup: internal networks have no host address"

if [ "$probe" = 1 ]; then
    if [ "$build" = 1 ]; then dc --profile probe build probe-backend >/dev/null || die 4 "building the probe image failed"; fi
    failed=0
    relay_probe=""; [ "$mode" = remote ] && relay_probe="probe-relay"
    for p in probe-backend ${gw_pass:+probe-gateway} ${web_pass:+probe-web} $relay_probe ${windows_pass:+probe-windows}; do
        if dc --profile probe run --rm "$p"; then echo "setup: $p: isolated"; else echo "setup: $p: NOT isolated" >&2; failed=1; fi
    done
    if [ "$failed" = 1 ]; then
        # SECURITY: fail closed: a stack that can reach the LAN does not stay up (NIST SC-7).
        dc down >/dev/null 2>&1 || true
        die 5 "an isolation probe failed; the stack was stopped. Details above; see docs/commands/isolation-probe.md"
    fi
fi

if [ "$mode" = local ]; then
    cat <<MSG

Done. Your volunteer gateway and node are running.
  API (HTTPS, this machine only): https://127.0.0.1:8080   CA certificate: $here/tls/ca/ca.pem
  Admin key: $here/secrets/admin_key (keep it private)
  Make an API key:  curl --cacert tls/ca/ca.pem -H "Authorization: Bearer \$(cat secrets/admin_key)" \\
                      -H 'Content-Type: application/json' -d '{"name":"me"}' https://127.0.0.1:8080/v1/admin/keys
Start again later with: docker compose up -d   (in $here)
MSG
    if [ "$windows" = 1 ]; then
        echo "Windows VM: running on its own internal network with no way out (jobs reach it in the next release)."
    fi
else
    echo "setup: done. The node works for $gateway_id; it needs the gateway operator's approval if they require it."
fi
