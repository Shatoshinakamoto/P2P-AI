# Windows VM for the all-in-one volunteer stack (`setup.sh --windows`)

Status: **experimental, parts 1, 2a, 2b, 3a, 3b, 3c and 3d of the "with Windows" release, and the `os-windows` toolkit** (all added 2026-11-12). This part gives the volunteer
stack an isolated Windows VM that installs itself once and then runs with no way out. The Windows runner (jobs in
Windows, Desktop Commander's tools there, prompts for Windows routed to it) comes in the next part; until then the
VM boots and waits. Part 2a, the runner program itself (`p2psandbox.exe`, jobs in a job object at low integrity), is
built ([sandbox-runner.md](sandbox-runner.md#windows-runner)). Part 2b (2026-11-12) installs it in the VM: the image
carries the program, the prepare step installs it with its own account, folders, firewall rule and scheduled tasks,
and at every start the VM reads the gateway's id and key from a read-only CD and starts the runner on port 7400
([files/windows-vm-oem.md](../files/windows-vm-oem.md)). Part 3a (2026-11-12) connects it: a second node of the
volunteer, `p2p-node-windows`, reaches the runner through `windows-bridge`, a small container that listens on a Unix
socket only and carries each connection to the VM's port 7400, so no node ever joins the VM's network. The gateway
then lists the Windows node with a Windows sandbox. Part 3b (2026-11-12) routes work to it: the gateway checks the
Windows runner with a PowerShell step instead of `uname`, sends it only runs that ask for Windows
(`requirements` `{"os": "windows"}`), and puts no project copy on it unless asked. Part 3c (2026-11-12) brings
Desktop Commander's tools there: a project copied with `{"os": "windows"}` goes to the VM, where `run_command` and
the process tools run and the Linux-only sandbox tools are refused. Part 3d (2026-11-12) adds the OS inspection
tools there: `os_info`, `packages_list`, `disk_usage`, `processes` and `toolchains` keep their names and run a fixed
Windows PowerShell script on a Windows copy. Pheonix decided on 2026-11-12 that there are two releases, standard and with Windows, and that
setup checks for KVM and stops with a clear message when it is missing.
Parent feature: [volunteer-all-in-one.md](volunteer-all-in-one.md). Settings:
[configuration/volunteer-compose.md](../configuration/volunteer-compose.md) section "Windows VM overlay". Files in
the image: [files/windows-vm-oem.md](../files/windows-vm-oem.md).

## 1. Overview

Windows cannot run as a Linux container, so the stack runs it as a virtual machine inside a container:
[dockur/windows](https://github.com/dockur/windows) 6.06 (MIT), which runs QEMU with KVM and installs Windows from
Microsoft's own media with an unattended answer file. The project derives its own image from it
(`deploy/Dockerfile.windows-vm`, `p2p-ai/windows-vm:dev`) and adds:

- an **entry wrapper** that refuses every dockur setting that would widen what the VM can reach or run, and forces
  the settings that keep it isolated;
- a **first-logon script** (`install.bat`) that turns off what the VM does not need and shuts it down;
- a **Compose overlay** (`deploy/volunteer/compose.windows.yml`) with two steps:
  1. **prepare**, once: the VM downloads Windows through a proxy that lets only `*.microsoft.com` through, installs
     it, runs `install.bat` and shuts itself down;
  2. **run**, every start after that: the VM runs on an internal network with no way out at all.

| Edition (`--windows-version`) | What it is | Licence |
|---|---|---|
| `11` (default) | Windows 11 Pro | needs the volunteer's own licence to activate |
| `11e` | Windows 11 Enterprise evaluation | 90 days, then prepare again |
| `11l` | Windows 11 Enterprise LTSC evaluation | 90 days, then prepare again |
| `2025` | Windows Server 2025 evaluation | 180 days on Microsoft's terms; prepare again when it ends |

Hosts that can run it: a Linux machine with KVM, or Windows 11 with Docker Desktop when its WSL 2 engine exposes
`/dev/kvm` (nested virtualization). That is not the case on every Windows 11 machine: the project's own test PC
(Docker Desktop 29.9.2) has no `/dev/kvm` in its engine, and setup stops there with the KVM message. Windows 10,
macOS and Docker Desktop on Linux cannot give a container KVM; they use the standard release.

## 2. How it works

```mermaid
flowchart LR
  subgraph prepare[Prepare step, once]
    WP[windows-prepare: dockur + QEMU, KVM] -->|win_prep: internal, no host address| WE[windows-egress: p2pegress, Microsoft-only]
    WE -->|win_out| MS[*.microsoft.com, ports 80 and 443]
  end
  subgraph run[Run step, every start]
    WR[windows: dockur + QEMU, KVM] --- PR[probe-windows]
    BR[windows-bridge: p2pegress mode socket] -->|win_internal, TCP 7400 only| WR
  end
  NW[p2p-node-windows: gw_internal only] -->|Unix socket in windows_sock| BR
  NW -->|attaches| GW[the gateway]
  WP -->|volume windows_storage: disk + p2p-prepared marker| WR
```

1. `setup.sh --windows` checks, before it writes any file, that the Docker engine is Linux and runs a throw-away
   container of the stack's small probe image (`p2p-ai/ollama-guard:dev`) with `--device /dev/kvm`, no network, no
   capabilities and a read-only root, as UID 0 like dockur. Only when KVM is there does it build the 1 GB Windows VM
   image (since 2026-11-12; PC run rd29 found the image was built first). That container answers `ok`, `missing` (no `/dev/kvm`), `unwritable` (the node cannot be opened)
   or `nocpu` (no `vmx` or `svm` in `/proc/cpuinfo`). Anything but `ok` stops setup with exit 2 and the steps to turn
   KVM on. It also checks that Docker has the VM's memory plus 4 GB.
2. Setup writes `secrets/windows_password` (32 hex characters from the OS CSPRNG) and the `P2P_WINDOWS_*` lines of
   `.env`. `--force` keeps an existing `windows_password`, because the installed VM already uses it.
3. **Prepare** (only when the storage volume has no `p2p-prepared` marker): setup starts `windows-egress` (healthy
   first), runs `probe-windows-prep` (the prepare network must reach only that proxy; a failure stops setup with
   exit 5 before anything is downloaded), then runs `windows-prepare` in the foreground under a time limit
   (`--windows-prepare-minutes`, default 240). Inside, dockur downloads the edition's ISO from Microsoft through
   `https_proxy=http://windows-egress:3128`, checks it against the SHA-256 that dockur lists for that Microsoft URL,
   installs Windows and logs on once. `install.bat` then turns off Remote Desktop and insecure guest SMB logons,
   turns the firewall on with inbound blocked, writes a marker in `C:\OEM` and shuts Windows down. QEMU ends with
   exit 0, dockur ends with exit 0, and the entry wrapper writes `/storage/p2p-prepared` only then, and only when
   no stop signal arrived. Setup stops any leftover prepare container, removes the proxy and continues.
4. **Run**: `docker compose up -d --wait` starts `windows` on `win_internal`. The wrapper refuses to start a VM that
   has no marker (exit 3) and refuses any proxy setting. dockur boots the installed disk. The healthcheck is
   QEMU's own pid file and the absence of its end file. Setup then runs `probe-windows`, which must find that only
   the VM container is reachable from that network.

Networking inside the container is QEMU's **user mode with passt** (`NETWORK=passt`): no tap device, no bridge, no
`NET_ADMIN`, no `/dev/net/tun`. The guest's connections leave through the container's own network namespace, so the
guest can reach exactly what the container can: in prepare mode only `windows-egress`, in run mode only the other
members of `win_internal`. passt forwards into the guest only the Windows runner's TCP 7400 (run mode, fixed by the
entry wrapper, part 2b) and dockur's Remote Desktop default (3389), which `install.bat` turns off in the guest. Inside
the guest, Windows Firewall blocks both directions by default; the one inbound rule allows TCP 7400 to the runner's
program from the VM's own subnet only.

**The runner in the VM (part 2b).** At every start of the running VM the entry wrapper builds a small read-only CD
(label `P2PCONFIG`) with the gateway's id and node-command public key from the stack's `gateway_pub` volume and gives
it to QEMU. In the guest, the task "P2P-AI config" (SYSTEM) stops any runner left from the last start, checks the
firewall again, reads and checks the two values, writes `C:\p2p\config\runner.env` and starts the task "P2P-AI
runner", which runs `p2psandbox.exe` as the standard account `p2prunner` (no stored password, S4U logon, limited
token). The runner checks every job's signature itself and runs each job in a job object at low integrity
([sandbox-runner.md](sandbox-runner.md#windows-runner)).

**The Windows node and its bridge (part 3a).** With the running VM come two more services:

1. `windows-bridge` (the egress image in mode `socket`, [egress-proxy.md](egress-proxy.md) section 2.2) creates
   `/run/p2p-windows/sandbox.sock` (mode 0660, owner 10008, group 10001) in the tmpfs volume `windows_sock`. It is the
   only container on `win_internal` besides the VM, it has no network listener, and every connection on its socket
   goes to `windows:7400` and nowhere else: the name must resolve to a private address, the connection goes to that
   judged address.
2. `p2p-node-windows` is a second node of the same volunteer: the same image, gateway settings and enrollment
   token as `p2p-node`, its own identity key, the VM's cores and memory as its hardware claim, no GPU and no
   Ollama. Its sandbox socket is the bridge's. It sits on `gw_internal` only (with a remote gateway also on
   `relay_internal`, `compose.windows-remote.yml`), never on `win_internal` or `backend`.
3. The node asks the runner for `GET /v1/sandbox/info` through the socket at start and every 30 s and sends the
   answer to the gateway with its capabilities. The runner's record says `os.family` `windows`, so the gateway lists
   the node with a Windows sandbox (`GET /v1/peers/capabilities`, for keys that may start runs). When the runner
   stops answering, the node sends its capabilities again without the sandbox, so the gateway stops sending it runs.
4. A run the gateway signs travels gateway → `p2p-node-windows` (its own checks) → socket → bridge → the runner,
   which checks the signature again; the answer comes back the same way.
5. With `--dev-tools`, setup now turns on runs for admin keys (`GATEWAY_EXEC=admin`) also when Windows is the only
   environment.

**Routing Windows work (part 3b).** The gateway decides which runner takes a run
([probe-jobs.md](probe-jobs.md) section "Windows runners"):

1. *Check.* When the Windows node attaches, the gateway's probe job asks the runner for its OS with one PowerShell
   step (`[Environment]::OSVersion.Platform` and the OS architecture). The answer must be exactly `Win32NT` and the
   architecture the runner claims (`X64` for `amd64`, `Arm64` for `arm64`); anything else marks the probe `failed`
   and the runner gets no runs that name an OS. The Linux steps (`uname`, the `sh -c` tool list) are not sent to a
   Windows runner. Python's version is checked with `python --version` when the runner claims Python.
2. *Runs.* A run whose `requirements` name `"os": "windows"` goes only to a Windows runner whose check passed. A run
   that names no OS (or only languages or toolkits) never goes to a Windows runner, because its steps are almost
   always POSIX commands; when only Windows runners match, the gateway answers 503 and says how to ask for Windows.
3. *Project copies.* A copy of a workspace (`sync_v1`) asked for without an OS is placed on a node whose runner is
   not Windows, because most sandbox tools run POSIX commands. The Windows node attaches before the VM has booted,
   so for about a minute its runner is unknown and such a copy could land there; once the runner reports Windows,
   that copy is not reused and the next copy start moves it.
4. *Windows copies and Desktop Commander (part 3c).* `POST /v1/projects/{id}/workspace/sync` with
   `{"os": "windows"}` places the copy on the Windows node, only once its probe confirmed Windows. On that copy the
   node's file tools (`read_file`, `write_file`, `search_text` and the others) work as on Linux, since they run in
   the node's container, and `run_command` and the process tools (`process_start` and the others) run in the VM.
   Every other sandbox tool runs Linux commands and is refused there (409 `tool_unavailable`), left out of the tool
   list, refused when an agent run names it, and left out of bundles (`not_on_windows`). So the `desktop-commander`
   bundle works in Windows with all 16 tools. The agent run's environment line tells the model its commands run on
   Windows. A copy refreshed after a delta stays on Windows.
5. *OS inspection tools in Windows (part 3d).* The `os-linux` toolkit's five read-only tools (version 0.2.0) have a
   Windows build each: on a Windows copy the gateway sends `powershell.exe -NoLogo -NoProfile -NonInteractive
   -Command <script>` with one fixed script per tool instead of `sh -c`. `os_info` reads the edition, version, build
   and architecture (the registry's `CurrentVersion` key and .NET; a build of 22000 or later is marked as Windows
   11), `packages_list` lists installed programs from the 64- and 32-bit Uninstall keys (at most 300),
   `disk_usage` the free and total space of each ready drive, `processes` the id and name of at most 200 processes,
   and `toolchains` which of `python`, `py`, `go`, `node`, `npm`, `gcc`, `cargo`, `rustc`, `git`, `cmake`, `dotnet`
   and `java` exist, with their first version line. `packages_list`'s filter goes to the script in the job's
   environment (`P2P_TOOL_FILTER`), never in its text. The names stay the same on both systems, so the
   `dev-multi-os` bundle (which calls `os_info` first) works in Windows with its OS tools and `run_command`; the
   tests and `git_*` tools are still left out there (`not_on_windows`).
6. *Windows-only tools (toolkit `os-windows` 0.1.0, 2026-11-12).* `services_status` lists each service's name,
   status, start type and display name (at most 300; an optional `filter` matches the name or display name as plain
   text) and `event_log_tail` the newest events (`count` 1-50, default 20) of the `System` or `Application` log
   (`log`, default `System`): time in UTC, level, source, event id and the first line of the message (at most 200
   characters). Each is one fixed PowerShell script; the arguments go to it in the job environment
   (`P2P_TOOL_FILTER`, `P2P_TOOL_LOG`, `P2P_TOOL_COUNT`). They have no Linux build: on a Linux copy they are refused
   at every call, shown as unavailable, refused when an agent run names them and skipped by bundles
   (`windows_only`). No built-in bundle holds them yet (`dev-multi-os` is at the 16-tool limit); name them in a
   run's `tools`.
7. *Agent runs that name a system (2026-11-12).* `POST /v1/agents/runs` takes `"os": "windows"` or `"os": "linux"`.
   A client that knows a prompt is about Windows sends `windows`, and the run starts only on a Windows copy; on any
   other copy it is refused with 409 `copy_os_mismatch` and the sync request that moves the copy, so Windows
   commands never run in Linux (and the reverse). The run view shows `os`; every tool call is still checked against
   the copy's system. `"os": "macos"` (added the same day) runs on the Linux copy as a labelled baseline: the model
   is told, and the run view gains `os_baseline` ([agent-runs.md](agent-runs.md), "macOS runs are a Linux baseline").

## 3. How it is secure

**Threats.** A Windows guest is a large, unpatched-over-time system that runs code the network sends it (next
part). The risks are: the guest reaching the volunteer's LAN, host or the internet; a guest escape into the
container and from there to the host; a volunteer setting that silently opens the VM; a half-installed VM that
starts in run mode; the VM's console or QEMU's control sockets reachable from another container; and the
download coming from an untrusted mirror.

| Control | How | Standard |
|---|---|---|
| No LAN, host or internet in run mode | `win_internal` is `internal: true` with `inhibit_ipv4`, so the bridge has no host address; no proxy is allowed in run mode; `probe-windows` proves it at every setup | NIST SC-7, CM-7 |
| Microsoft-only download | `windows-egress` is `p2pegress` in mode `docs` with `ALLOW_DEFAULTS=0` and `ALLOW_HOSTS=.microsoft.com`: dockur's third-party mirrors (worproject.com, dl.bobpony.com, download.testip.xyz, archive.org) are refused; public addresses on ports 80 and 443 only, a daily cap (`P2P_WINDOWS_DOWNLOAD_MB`, default 20480 MB) and 16 connections; TLS is verified end to end by dockur's downloader | SC-7, SR-11, CWE-494 |
| Media integrity | `VERIFY=Y` is forced: dockur compares the ISO with the SHA-256 it lists for the Microsoft URL and deletes a file that does not match | SI-7, CWE-494 |
| No silent widening | the wrapper refuses `ARGUMENTS`, `HOST_PORTS`, `COMMAND`, `PASS`, and `DHCP`, `DEBUG`, `NETWORK`, `SAMBA` other than the safe value, with a fixed message and exit 2; it then forces `NETWORK=passt DHCP=N SAMBA=N VERIFY=Y DEBUG=N LOG=Y PROTECT=Y DISPLAY=disabled` | CM-7, CWE-20 |
| Deny by default | dockur reads about a hundred settings, several straight into QEMU's command line (`MONITOR`, `QMP`, `SERIAL` open control sockets). The wrapper starts dockur with `env -i` and only the checked and forced values, so any other variable the container was given is dropped (added 2026-11-12) | CM-7, CWE-20, CWE-88 |
| Allow-listed sizes and names | `VERSION`, `RAM_SIZE`, `CPU_CORES`, `DISK_SIZE`, `USERNAME`, `KVM` each match a pattern and a range, in setup and again in the wrapper; `USER_PORTS` is refused unless empty and set by the wrapper (none in prepare mode, 7400 in run mode); messages name the setting, never its value | CWE-20, CWE-117 |
| Runner settings without a network path | the gateway's id and key reach the VM on a read-only CD built at each start (no share, no download); the wrapper and `config.ps1` both check them against the runner's patterns, the key file must be a plain file in `/keys` or `/gateway` (no link, no traversal); a second line cannot add a setting (part 2b) | SC-7, CWE-20, CWE-59 |
| No node on the VM's network | the Windows node reaches the runner through `windows-bridge`'s Unix socket; it never joins `win_internal`, and the bridge has no network listener, so the guest can connect to nothing but the VM container's own services and the bridge's (none); checked from `win_internal`: only the bridge's and the VM's names resolve, and no TCP port of the bridge answers (part 3a) | SC-7, AC-4 |
| One target for the bridge | every connection on the socket goes to `windows:7400`; the name must resolve to private addresses only (never public, loopback, link-local or metadata), the judged literal is dialled and checked again before `connect(2)`; connections per minute (120), at once (8) and idle time (3900 s) are limited (part 3a) | CWE-918, CWE-367, CWE-400; SC-7 |
| Socket permissions | the socket is 0660 in a 0750 tmpfs folder owned by the bridge's UID 10008 and the node's group 10001; the node mounts it read-only; the bridge replaces only a stale socket and follows no link (part 3a) | CWE-732, CWE-59; AC-6 |
| Windows work only where it is asked for | runs reach the Windows runner only when they ask for `"os": "windows"` and the runner's PowerShell check confirmed `Win32NT` and its architecture; the check's two lines are read with an allow-list (`[A-Za-z0-9]{1,32}`, exactly two lines); runs without an OS and project copies stay on Linux (part 3b). A Windows copy needs `{"os": "windows"}` (the body takes no other field or value) and a confirmed runner; on it only the tools that run the caller's argv run, checked at every call (part 3c) | CWE-20, CWE-345; AC-3, AC-4, CM-7 |
| Runs on the system they ask for | an agent run's `os` is an allow-list of `linux`, `windows` and `macos` (`macos` is a labelled Linux baseline, [agent-runs.md](agent-runs.md)); the run starts only on a copy of that system, judged by the copy the gateway placed on a probe-confirmed runner, not by a node's claim | CWE-20, CWE-345; AC-3, CM-7 |
| Windows-only tools stay in Windows | `services_status` and `event_log_tail` have no Linux build and are refused on any other runner at every call, hidden there and skipped by bundles; their arguments pass allow-lists (the filter as above; `log` only `System` or `Application`, since the Security log needs administrator rights and holds sign-in data; `count` a whole number 1-50) and travel in the environment, and the script checks the log (without case, as Windows compares log names) and count once more before it reads anything; at most 300 services and 50 events of 200 message characters; read-only scripts (`Get-Service`, `Get-WinEvent`) | CWE-20, CWE-78, CWE-400; CM-7, AC-6 |
| Fixed PowerShell for the OS tools | each OS tool's Windows build is a constant script after fixed options (`-NoLogo -NoProfile -NonInteractive -Command`), so no profile runs and nothing asks for input; the scripts hold no double quote and no backslash before a quote, so Go's Windows command line reaches PowerShell unchanged (unit test); they only read (`Get-ItemProperty`, `Get-Process`, `DriveInfo`, `Get-Command`). `packages_list`'s filter passes the same allow-list as on Linux (letters, digits, `. + _ : -`, 1-64) and travels as data in `P2P_TOOL_FILTER`, compared with `IndexOf` (no wildcard or pattern); output is capped at 200 processes and 300 programs, and the runner's limits (no network, low integrity, job object, timeout) apply (part 3d) | CWE-78, CWE-88, CWE-400; CM-7, SC-7 |
| The Windows node is a normal node | the same hardening, gateway TLS checks and job-signature checks as `p2p-node`; no Ollama network, so it serves runs only; its hardware claim is the VM's, capped by the gateway at what its operator approved (part 3a) | SC-8, CWE-345, CM-7 |
| Runner least privilege in the guest | `p2prunner` is a standard account (Users only, refused if it is an administrator) with a random password nobody knows; S4U task with a limited token; it can change only `C:\p2p\work` and `C:\p2p\log`; the SYSTEM boot script writes only to `C:\p2p\config`, which the account cannot change; the runner task stays disabled until each start's settings are checked (part 2b) | AC-6, AC-3, IA-5, CWE-250, CWE-732, CWE-59 |
| Guest firewall both ways | inbound and outbound blocked in every profile, every outbound allow rule off but the DHCP client's, one inbound rule (TCP 7400, the runner's program, the VM's subnet); set at install and again at every start, and the runner refuses to start otherwise (part 2b) | SC-7, CM-7 |
| No unauthenticated console | dockur's default display starts QEMU with `-vnc :0`: a raw VNC server on every container address with **no password**, so any container on the VM's network could drive its screen and keyboard (found 2026-11-12 by a port check after #434). `DISPLAY=disabled` turns VNC off; outside loopback the container now listens only on 3389 (passt into the VM, where Remote Desktop is off) and 8006. dockur's page on 8006 has no password by default either: `PROTECT=Y` puts HTTP basic authentication on it with `USERNAME` and the secret password, and `PASS` (a second, unmanaged password) is refused | CWE-306, CWE-1188, IA-2 |
| Secret handling | the admin password comes from a Compose secret file, never a container setting `docker inspect` shows; read with a length cap, checked against `[A-Za-z0-9._~-]{16,128}`, never printed | CWE-526, CWE-532, SP 800-63B |
| Least privilege for the container | `cap_drop: ALL`, only `SETUID` and `SETGID` back (passt and dnsmasq drop to their own users); `no-new-privileges`; Docker's default seccomp profile; only `/dev/kvm`; memory, CPU and 512-pid limits; no core dumps; the derived image gives nginx's logs to root so `DAC_OVERRIDE` is not needed | AC-6, CM-7, CIS Docker 5.3, 5.25 |
| Least function in the guest | Remote Desktop off, insecure guest SMB logons off, firewall on in every profile with inbound and outbound blocked, Remote Desktop, Network Discovery and File and Printer Sharing rule groups off | CM-7, AC-17 |
| No half-installed VM in run mode | the marker is written only after a clean, unprompted shutdown; Ctrl-C, a stop, a time limit or a crash leaves none, and run mode then stops with exit 3 | SI-10, fail closed |
| Audit trail | `LOG=Y` keeps `install.bat`'s output, with each step's exit code, in `C:\OEM\install.log`; the proxy logs every decision (`egress kind=... host=... outcome=...`) | AU-2, AU-3 |
| Reproducible runner program | `p2psandbox.exe` is built in the image from this repository with the pinned Go image, no cgo, `-buildvcs=false -trimpath` and an empty build id, so a local build with Go 1.27.4 has the same SHA-256 ([files/windows-vm-oem.md](../files/windows-vm-oem.md#check-the-runner-program)) (part 2b) | SR-4, SLSA, SI-7 |
| Supply chain | the base image is pinned by digest; the overlay's services are checked by `compose-hardening-check.py`, which allows `/dev/kvm`, the two capabilities and the writable root only for `windows` and `windows-prepare` | SR-4, SLSA, CM-2 |

**Accepted risk: the Windows VM container** (SECURITY-LOG 2026-11-12). The container must have `/dev/kvm`, runs
dockur's scripts as root inside the container (with only two capabilities), and has a writable root, because dockur
writes its configuration at start. A QEMU or KVM escape from the guest would land there, not in a privileged
container: no `NET_ADMIN`, no tun device, no host mounts, no Docker socket, `no-new-privileges`, seccomp, and a
network with no host address.

## 4. How to use it

```bash
cd deploy/volunteer
# Basic: the standard stack plus a Windows 11 Pro VM with 8 GB, 4 cores, a 64 GB disk
./setup.sh --windows
# A 90-day evaluation, more memory and a bigger disk
./setup.sh --windows --windows-version 11e --windows-ram 12 --windows-cpus 6 --windows-disk 128
# Slow connection: allow 8 hours for the one-time download and install
./setup.sh --windows --windows-prepare-minutes 480
# With toolkits in the VM (each downloaded at build time and checked against its pinned SHA-256)
./setup.sh --windows --windows-git --windows-python --windows-node --windows-pwsh
# Write the files only; the next run without --no-start prepares the VM
./setup.sh --windows --no-start
```

The first run downloads about 5 to 8 GB from Microsoft and installs Windows: 30 to 90 minutes with KVM. The VM's
log follows in the terminal. Later runs find the marker and start the VM in run mode in about a minute.

On Windows 11 with Docker Desktop, run `setup.sh` in Git Bash. If setup says KVM is missing, check that
virtualization is on in the firmware and that `nestedVirtualization` is not set to `false` in
`%UserProfile%\.wslconfig`, then restart WSL (`wsl --shutdown`) and Docker Desktop. If `/dev/kvm` is still missing,
use a Linux host with KVM for the with-Windows release.

To start over (a new edition, or after an evaluation ended): stop the stack, remove the VM's volume and run setup
again.

```bash
docker compose stop windows && docker compose rm -f windows
docker volume rm "$(docker compose config | sed -n 's/^name: //p')_windows_storage"
./setup.sh --windows --force
```

To send a run to the Windows VM (an admin key with `GATEWAY_EXEC=admin`, the default with `--dev-tools`), name the
OS in `requirements`. A run without it stays on Linux. To work on a project there with Desktop Commander's tools,
copy it with `{"os": "windows"}` and start an agent run with the bundle
([tool-bundles.md](tool-bundles.md), [node-workspace-sync.md](node-workspace-sync.md)):

```bash
curl --cacert tls/ca/ca.pem -H "Authorization: Bearer $(cat secrets/admin_key)" -H 'Content-Type: application/json' \
     -X POST "https://127.0.0.1:8080/v1/projects/$P/workspace/sync" -d '{"os": "windows"}'
curl --cacert tls/ca/ca.pem -H "Authorization: Bearer $(cat secrets/admin_key)" -H 'Content-Type: application/json' \
     https://127.0.0.1:8080/v1/agents/runs -d '{"project_id": "'"$P"'", "model": "qwen2.5-coder:7b",
       "bundle": "desktop-commander", "messages": [{"role": "user", "content": "Run the build with build.cmd"}]}'
```

```bash
curl --cacert tls/ca/ca.pem -H "Authorization: Bearer $(cat secrets/admin_key)" \
     -H 'Content-Type: application/json' https://127.0.0.1:8080/v1/runs -d '{
       "requirements": {"os": "windows"},
       "steps": [{"argv": ["powershell.exe", "-NoProfile", "-Command", "[Environment]::OSVersion.VersionString"],
                  "timeout_s": 60}]
     }'
```

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `ghcr.io/dockur/windows` | 6.06 (released 2026-10-05), `sha256:16fd7c39a3e48bb946d29c59dc6015942e5b900a1fa5d7e5552053bfc48ee2ea`, same digest on Docker Hub | QEMU, passt, dnsmasq, nginx and noVNC with dockur's install scripts | **No live scan was possible on 2026-11-12**: trivy and grype could not be downloaded in the cloud session. Inside: Debian 13, QEMU 11.1.1, passt 2026_07_28.f8df3f1, dnsmasq 2.91, nginx 1.26.3. A web search that day found no advisory confirmed for these versions. Run `trivy image ghcr.io/dockur/windows:6.06@sha256:16fd7c39a3e48bb946d29c59dc6015942e5b900a1fa5d7e5552053bfc48ee2ea` before relying on it (TODO(security): PC run) |
| Optional toolkits | Git for Windows 2.56.1, Python 3.14.10, Node.js 26.13.1 LTS, PowerShell 7.7.0 (2026-11-17) | tools for Windows jobs, only when chosen | pinned by SHA-256 in [toolkits.lock](../files/windows-toolkits-lock.md); each is the publisher's newest release of 2026-11-10 to 2026-10-26; no advisory was looked up for these exact versions in this session (run `osv-scanner` or check the publishers' security pages before relying on them) |
| Windows media | the edition's current ISO from Microsoft | the guest | Microsoft's own media; the guest gets no updates in run mode (section 6) |
| `p2p-ai/egress` (`p2pegress`) | built from this repository | the Microsoft-only proxy | covered by the project's govulncheck runs; this change only raises the per-connection ceiling to 14400 s |
| `p2p-ai/isolation-probe` | built from this repository | `probe-windows`, `probe-windows-prep` | Python standard library only |

## 6. Limitations and known risks

- **Only some sandbox tools run in Windows.** On a Windows copy `run_command`, the process tools and the five OS
  inspection tools run in the VM (Desktop Commander's bundle works with all 16 tools, `dev-multi-os` with its OS
  tools); `run_tests`, the `git_*` tools, `run_python`, `diagnostics`, `lookup_docs` and the other fixed-command
  tools run Linux commands and are refused there. The Windows-only tools of the `os-windows` toolkit
  (`services_status`, `event_log_tail`) run only there. `event_log_tail` shows text that programs on the runner's
  machine wrote to its logs (in the VM: the VM's own events), which the model reads as untrusted data. `processes` lists only what the runner's job can see,
  and `toolchains` finds only programs on the runner's fixed `PATH` (system folders and Windows PowerShell;
  `P2P_SANDBOX_PATH` adds toolchain folders). Chat prompts that name `"os": "windows"` still go to model nodes as
  before (the Windows node serves no models). The PowerShell check and the five OS-tool scripts have run in a real
  confined job on a Windows 11 PC, not yet in the VM (section 8).
- **The runner's tools are not confirmed on Windows.** The probe confirms the OS, the architecture and Python's
  version, not the tool list (it needs `sh -c` in Linux). A Windows runner that claims tools is listed with
  `probe` `partial`; requirements that name tools are not met there.
- **Tested with a stand-in, not a real VM.** The bridge and the Windows node ran in the cloud with a small Python
  program in place of the VM (no KVM there). The install and boot scripts have been checked in PowerShell 7 on
  Linux, the boot script also in Windows PowerShell 5.1 on the PC; not yet in a real Windows VM (no KVM on the test
  PC yet).
- **The runner's inbound rule trusts the VM's subnet.** Any container on `win_internal` can connect to port 7400:
  since part 3a that is the VM itself and `windows-bridge`. The runner still accepts only jobs signed by the
  gateway. passt shows the guest the real address of a container that connects, which is on the VM's subnet; this
  is to be confirmed in the first real VM run.
- **A second node to approve.** With `--serve-nodes` (approval on) or a remote gateway that approves nodes, the
  Windows node is a new node with its own key and waits for approval like any other; its name ends in `-windows`.
- **The Windows node's hardware claim is the VM's.** `P2P_WINDOWS_CPUS` and `P2P_WINDOWS_RAM_GB` are sent as its
  cores and memory; the gateway caps them at what its operator approved. Both nodes share the machine, so a busy
  Windows job and a model answer compete for the same CPU.
- **A job can read the runner's log and settings folders** (`C:\p2p\log`: job ids and statuses; `C:\p2p\config`:
  public values), as it runs as the runner's account at low integrity (accepted risk, SECURITY-LOG 2026-11-12).
- **Not tested with real Windows yet.** The cloud has no KVM, so the cloud tests ran QEMU without acceleration
  (`KVM=N`, test only) with a small Linux ISO in place of Windows, and the cloud's TLS interception stopped the
  Microsoft download (section 8). A full install on Docker Desktop is requested from the PC.
- **No updates in run mode.** The running VM has no internet, so Windows Update cannot run. The VM is as current as
  the day it was prepared. Prepare again every few months (and at the end of an evaluation) to get current media.
- **TLS interception breaks the download.** On a network that inspects TLS (some workplaces, some antivirus
  products), dockur's downloader refuses the certificate and the prepare step ends with exit 4. TLS verification
  stays on; use a network without inspection for the one-time download.
- **ESD fallback checksum.** When Microsoft's page does not give an ISO, dockur falls back to Microsoft's ESD
  catalog. It uses the SHA-256 listed there, or SHA-1 when an older catalog lists only that. The download still
  comes only from `*.microsoft.com` over verified TLS.
- **No console.** With VNC off there is no way to see the VM's screen; troubleshoot with the VM log
  (`docker compose logs windows`) and `C:\OEM\install.log`. dockur's page on 8006 still shows the install progress.
  It uses HTTP basic authentication without TLS, inside `win_internal` only (no port is published, no host
  address), so only containers on that network can see the password on the wire.
- **The guest can reach the container's own services.** passt maps the guest's gateway address to the container's
  loopback, so the guest reaches dockur's page on 8006 (password) and its DNS forwarder; nothing else listens there
  since VNC is off. The guest's outgoing connections leave through the container onto `win_internal`, where since
  part 3a only `windows-bridge` is, and it listens on no network address.
- **The admin password is in the VM.** dockur writes it into Windows' unattended answer file at install time; treat
  the `windows_storage` volume as holding the secret, and remove the volume when the VM is retired.
- **A prepare step that installed Windows but did not finish** (for example the time limit ended during the last
  shutdown) leaves an installed disk without a marker. Running setup again boots that disk, which does not run
  `install.bat` a second time, so the step waits until the time limit. Remove the volume (section 4) and run setup
  again.
- **Resources.** About 64 GB of disk (ISO and VM disk), the VM's memory plus 2 GB as the container limit, and the
  cores you give it.
- **Docker Desktop on Linux and macOS** run their engine in a VM without nested KVM; setup stops there.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| Exit 2, `--windows needs KVM ... (/dev/kvm is missing)` | Turn on VT-x or AMD-V in the firmware. Linux: load `kvm_intel` or `kvm_amd`. Windows 11: Docker Desktop with WSL 2, `nestedVirtualization=true` in `.wslconfig` (default) |
| Exit 2, `/dev/kvm exists but containers cannot write it` | Rootless Docker or Podman: give your user the `kvm` group (`ls -l /dev/kvm`) |
| Exit 2, `the CPU does not show VT-x or AMD-V to Docker` | Virtualization is off in the firmware, or the engine's own VM has no nested virtualization |
| Exit 2, `Docker has N GB of memory` | Lower `--windows-ram`, or give Docker Desktop more memory (Settings, Resources, or `memory=` in `.wslconfig`) |
| Exit 2, `--windows needs a Linux Docker engine` | Docker Desktop is in Windows containers mode: switch to Linux containers |
| Exit 5, `the Windows download network is not isolated` | Read the probe's JSON lines; nothing was downloaded. Restore `compose.windows.yml` and update Docker |
| Exit 4, `preparing the Windows VM did not finish (exit code 124 ...)` | The time limit ended: run again with a larger `--windows-prepare-minutes`; the download resumes |
| Exit 4 and `SSL certificate problem` in the VM log | TLS inspection on your network (section 6) |
| Exit 4 and `egress ... outcome=refused` for a Microsoft host | The host is not under `microsoft.com`; report it, do not widen the list without review |
| dockur says exit code 68 | The download failed (see the lines above it); 88 means no KVM |
| `windows` stops with exit 3, `not prepared yet` | Run `./setup.sh --windows`; the prepare step has not finished |
| `windows` stops with exit 2 and a setting name | `.env` or the environment holds a refused value; restore it from setup |
| The gateway lists `<name>-windows-<id>` without a sandbox | The runner in the VM does not answer yet (Windows boots in about a minute; the node re-checks every 30 s). `docker compose logs windows-bridge`: `refused:connect_failed` means nothing listens on 7400 yet (see `C:\p2p\config\config.log` in the VM), `refused:resolve_failed` means the `windows` container is not running |
| `windows-bridge` is unhealthy | Its socket is missing: `docker compose logs windows-bridge` names the setting or the folder problem ([commands/p2pegress.md](../commands/p2pegress.md), mode `socket`) |
| A run answers 503 `the matching peers run Windows, which takes only runs that ask for it` | Add `"requirements": {"os": "windows"}` to send it to the VM, or start the standard stack's Linux sandbox for runs without an OS |
| 503 `no attached node with a confirmed Windows sandbox runner can hold this workspace` on a copy with `{"os": "windows"}` | The Windows node is not attached or approved, its runner does not answer yet, or its probe failed (next row) |
| 409 `tool_unavailable`, `this tool runs Linux commands and the copy is on a Windows runner` | Use `run_command`, the process tools or the OS tools (`os_info`, `packages_list`, `disk_usage`, `processes`, `toolchains`) on a Windows copy, or copy the project again without `{"os": "windows"}` |
| `os_info` on a Windows copy says `ProductName: Windows 10 ...` on Windows 11 | Expected: Microsoft kept that registry value; the `Build` line (22000 or later) and the `Note` line say it is Windows 11 |
| An agent run answers 409 `copy_os_mismatch` | The run's `os` is not the copy's system: `POST .../workspace/sync` with `{"os": "windows"}` (or no body for Linux), wait for `ready`, start the run again |
| `services_status` or `event_log_tail` answers 409 `this tool runs Windows commands and the copy is not on a Windows runner` | Copy the project with `{"os": "windows"}` (they have no Linux build) |
| `event_log_tail` prints `error: <exception type>` | The log could not be read by the job (at low integrity, or the runner's account may not read it); `error: bad log or count` means the script refused its settings, which the gateway checks first, so report it |
| `packages_list` on Windows answers 400 `filter may only hold ...` | The filter takes letters, digits and `. + _ : -` only (1-64); it is matched as plain text, so leave out wildcards and spaces |
| `toolchains` on Windows says `not installed` for a program you installed | Jobs search only the runner's fixed `PATH` (system folders and Windows PowerShell): add the program's folder with `P2P_SANDBOX_PATH` in the runner's settings, or call it by its full path with `run_command` |
| The Windows node's sandbox shows `probe` `failed` | The runner's PowerShell answer was not `Win32NT` and its claimed architecture: `docker compose logs gateway` names the step; check that `powershell.exe` runs in the VM (`C:\p2p\logs`) |
| `p2p-node-windows` does not appear at the gateway | It waits for approval (`--serve-nodes` or a remote gateway), or it cannot reach the gateway: `docker compose logs p2p-node-windows` |

## 8. Test evidence

- `HistoryTest/runs/2026-11-12_163759Z_windows-vm_8cc3b88`: unit and static checks (p2pegress ranges and the
  Microsoft-only list, compose-hardening-check's new allow-lists, setup.sh bounds and syntax, the static hardening
  check over the stack with the overlay: 135, 150 and 30 checks), **pass**.
- `HistoryTest/runs/2026-11-12_163904Z_windows-vm_8cc3b88`: entry wrapper, 31 cases, **pass**.
- `HistoryTest/runs/2026-11-12_163955Z_windows-vm_8cc3b88`: setup stops without KVM, **fail** (a fault in the test
  harness's own `grep`, see its notes); re-run `..._164010Z_windows-vm_8cc3b88`, 9 checks, **pass**.
- `HistoryTest/runs/2026-11-12_164037Z_windows-vm_8cc3b88`: the overlay in Docker without KVM, 15 checks, **pass**.
- `HistoryTest/runs/2026-11-12_164625Z_windows-vm_eacefb5`: entry wrapper with the console password (`PASS`
  refused), 32 cases, **pass**.
- `HistoryTest/runs/2026-11-12_164717Z_windows-vm_eacefb5`: the overlay in Docker without KVM with the console
  password, 16 checks, **pass**: the proxy let only `*.microsoft.com` through and refused four third-party mirrors,
  a failed prepare left no marker, the run-mode container had only `SETUID` and `SETGID`, user-mode networking, no
  tap or bridge, an isolated network, a passing running hardening check, and a console page that answered 401, 401
  and 200 (no, wrong and right password).
- `HistoryTest/runs/2026-11-12_165904Z_windows-vm_c3d03b0` (harness fault, see its notes) and
  `..._165915Z_windows-vm_c3d03b0`: port listing of the VM container from main after #434. **Finding:** QEMU's VNC
  server answered on 5900 from another container with no password.
- `HistoryTest/runs/2026-11-12_170325Z_windows-vm_4924f43`: the wrapper with the deny-by-default environment,
  **fail** (an unset `USER_PORTS` stopped it; fixed). `..._170359Z_windows-vm_87282cc`: 35 cases, **pass**,
  including that only the allow-listed variables reach dockur although `MONITOR`, `QMP`, `SERIAL`, `DISPLAY`, `VGA`
  and `GPU` were set.
- `HistoryTest/runs/2026-11-12_170445Z_windows-vm_87282cc`: the port check with assertions and the same settings in
  the environment, **pass**: outside loopback only 3389 and 8006 listen; 5900 and 7100-7102 closed; 8006 answers.
- `HistoryTest/runs/2026-11-12_170557Z_windows-vm_87282cc`: the overlay in Docker without KVM after the fix, 16
  checks, **pass** (the proxies still reach dockur through the clean environment: Microsoft requests went through
  `windows-egress`, mirrors refused).
- PC (Docker Desktop on Windows 11, 2026-11-12): a pre-check found no `/dev/kvm` in Docker Desktop's engine there,
  so that run records the KVM stop: `HistoryTest/runs/2026-11-12_170707Z_windows-vm_c3d03b0`, **partial** (setup
  stopped with exit 2 and the KVM message as designed, nothing left behind; it also showed the VM image was built
  before the check, fixed next).
- `HistoryTest/runs/2026-11-12_170900Z_windows-vm_36cafcc`: the KVM stop after moving the check into the probe
  image, 11 checks, **pass**, including a run with no Windows VM image present.
- Part 2b (the runner in the VM), cloud, 2026-11-12:
  - `HistoryTest/runs/2026-11-12_180902Z_windows-vm_310b9f0`: entry wrapper, 52 cases, **pass**, including the
    configuration CD (label, files, CRLF, staging folder removed), `ARGUMENTS` and `USER_PORTS=7400` in run mode,
    `USER_PORTS=` and no CD in prepare mode, and the refusals of a set `USER_PORTS`, a bad gateway id and a bad,
    missing or outside key. `..._181648Z_windows-vm_310b9f0`: 53 cases after the key-link refusal, **pass**.
    `..._182653Z_windows-vm_310b9f0`: 55 cases on the final wrapper (a remote gateway's key in `/gateway` accepted,
    a subfolder refused), **pass**.
  - `HistoryTest/runs/2026-11-12_181142Z_windows-vm-image_310b9f0`, `..._182141Z_windows-vm-image_310b9f0` and, on
    the final image, `..._182755Z_windows-vm-image_310b9f0` and `..._183505Z_windows-vm-image_b9a622e` (the committed
    state): the image's `/oem` equals the repository's and `p2psandbox.exe` has the
    SHA-256 of a local build, 7 checks, **pass** (see their notes for the `-buildvcs` finding).
  - `HistoryTest/runs/2026-11-12_181523Z_windows-vm-compose_310b9f0`, `..._182141Z_windows-vm-compose_310b9f0` and,
    on the final files and image, `..._182756Z_windows-vm-compose_310b9f0` (also checks that the VM's only mounts
    are `/storage`, `/keys` and `/gateway`, the last two read-only): the resolved Compose file and the VM container with a test ISO and a
    test key, 14 checks, **pass**: QEMU gets the CD read-only, passt forwards TCP 7400 (and dockur's 3389), the
    isolation probe and both hardening checks pass.
  - `HistoryTest/runs/2026-11-12_182120Z_windows-vm-scripts_310b9f0`: `setup-runner.ps1` and `config.ps1` parse and
    are ASCII; `config.ps1 -NoSystem` in PowerShell 7 with 19 good and bad CDs and addresses, 31 checks, and the
    runner's own env-file parser accepts the `runner.env` it writes, **pass**; again on the committed scripts:
    `..._183507Z_windows-vm-scripts_b9a622e`, **pass**.
  - PC, Windows PowerShell 5.1 (rd37, no administrator, no system change):
    `HistoryTest/runs/2026-11-12_183910Z_windows-vm-scripts_5b525f2`, **pass**: both scripts parse; `config.ps1
    -NoSystem` with a good CD gives exit 0 and an 8-line `runner.env`, with a bad gateway id exit 2 and no file.
    `setup-runner.ps1` itself was not run on the desktop (it creates an account and changes the firewall).
- Part 3a (the Windows node and its bridge), cloud, 2026-11-12:
  - `HistoryTest/runs/2026-11-12_185800Z_egress-socket-bridge_3af3362`: the bridge and `p2pegress` mode `socket`:
    gofmt, vet for linux, windows and darwin, every node-module test with `-race`, govulncheck, 14 `--check` cases,
    **pass**; again on the tree merged with main, with the bridge's own refusal code `address_not_allowed`:
    `..._190352Z_egress-socket-bridge_3b170d2`, **pass**.
  - `HistoryTest/runs/2026-11-12_185511Z_windows-bridge-stack_3af3362`: **fail**, 14 of 17, faults of the harness
    (node names carry an id suffix; the stand-in's own health check counted as a second source), see its notes.
    Re-run `..._185640Z_windows-bridge-stack_3af3362`, 18 checks, **pass**: the resolved Compose files (own and remote
    gateway), both hardening checks, setup.sh with `--windows`, and a real stack with a stand-in runner: the node's
    requests reach the stand-in from the bridge's address only, the gateway's probe job travels through, the gateway
    lists `bt-windows-<id>` with a Windows sandbox (runner 0.4.0, windows amd64) and no models, from `win_internal`
    only the bridge's and the VM's names resolve and no bridge port in 1-65535 answers, and when the stand-in stops
    the gateway drops the sandbox within 16 s. Again on the merged tree with rebuilt images:
    `..._190449Z_windows-bridge-stack_3b170d2`, 18 checks, **pass**.
- Part 3b (Windows work to the Windows node only), cloud, on the tree merged with main:
  `HistoryTest/runs/2026-11-12_193051Z_gateway-windows-routing_fdf9124`, **pass**: the gateway's PowerShell check and its allow-list, runs
  without an OS and project copies kept off the Windows runner, runs with `"os": "windows"` sent only to a confirmed
  Windows runner; seven mutations each caught by a test ([probe-jobs.md](probe-jobs.md) section 8).
- Part 3b, PC (rd38, Windows 11, medium integrity, PR #451 head 0b399cab):
  `HistoryTest/runs/2026-11-12_194703Z_sandbox-windows_0b399ca`, **pass**: `TestGatewayProbeOSCommand` runs the
  gateway's exact PowerShell step in a confined job and gets `Win32NT` and `X64`; the whole sandbox package passes.
- Part 3c (Windows copies and Desktop Commander's tools), cloud, on main: `HistoryTest/runs/2026-11-12_195338Z_gateway-windows-copies_d8058fb`, **pass**: a copy
  with `{"os": "windows"}` only on a confirmed Windows runner, hostile bodies refused, a copy without it never there,
  Linux-only tools refused, hidden, refused by agent runs and skipped by bundles, a refreshed copy stays on Windows;
  fourteen mutations (3b and 3c) each caught by a named test.
- Part 3d (OS inspection tools in Windows), cloud, on commit dbb5fd4: `HistoryTest/runs/2026-11-12_201228Z_gateway-windows-os-tools_dbb5fd4`, **pass** (an earlier run before the commit,
  `..._200749Z_gateway-windows-os-tools_9485b2e`, failed on a stale scorecard copy of `os_info`, see its notes): each
  OS tool sends its fixed PowerShell script on a Windows copy and `sh -c` on a Linux one, the filter travels only in
  the environment, hostile filters are refused by both builds, `dev-multi-os` keeps its OS tools in Windows; seven
  mutations each caught by a named test; PowerShell 7 (pinned container) parses all five scripts and runs the
  three that work on Linux. Windows PowerShell 5.1 on the PC (rd39, Windows 11, medium integrity, on dbb5fd4):
  `TestGatewayOSToolScripts` **fail**, `HistoryTest/runs/2026-11-12_201603Z_sandbox-windows_dbb5fd4`:
  the five scripts ran with exit 0, but the filtered `packages_list` printed every program. **Finding:** the job
  helper left a token-started command's environment to Go's `os/exec`, which then builds it from the account's
  defaults, so confined jobs on Windows never got the runner's environment (fixed in `confine_windows.go`, new test
  `TestJobEnvironmentIsTheRunners`; SECURITY-LOG 2026-11-12). PC re-run on the fix (rd40, cf321f9):
  `HistoryTest/runs/2026-11-12_202427Z_sandbox-windows_cf321f9`, **pass**: every tool's subtest, the filtered
  `packages_list` with no output, `TestJobEnvironmentIsTheRunners` confined and not, the probe, the whole sandbox
  package (KillAll skipped by rule) and `cmd/p2psandbox`.
- `os-windows` 0.1.0 (Windows-only tools), cloud, on commit b92036c: `HistoryTest/runs/2026-11-12_204032Z_gateway-windows-only-tools_9cd1499`, **pass** (the first run,
  `..._203501Z_gateway-windows-only-tools_b92036c`, failed on a wrong expectation of the harness, see its notes):
  both tools send their fixed PowerShell script with the arguments in the environment on a Windows copy and are
  refused, hidden, refused by agent runs and skipped by bundles on a Linux copy; hostile arguments refused; eleven
  mutations each caught by a named test; PowerShell 7 parses all seven Windows scripts and the event log script
  refuses bad settings itself. Windows PowerShell 5.1 on the PC (rd41, Windows 11, medium integrity, b92036c):
  `HistoryTest/runs/2026-11-12_203803Z_sandbox-windows_b92036c`, **pass**: all ten subtests of `TestGatewayOSToolScripts`, including
  `services_status` (it lists `EventLog Running`), its filter with no output, and `event_log_tail` for System and
  Application with UTC lines and no `error:` line, so both logs are readable from a low-integrity job; the
  environment test and the whole sandbox package too.
- Agent runs that name a system, cloud, on commit 32d5f6b: `HistoryTest/runs/2026-11-12_204802Z_gateway-agent-run-os_32d5f6b`, **pass**: `os` values
  allow-listed, a `windows` run refused on a Linux copy and started on a Windows one, a `linux` run the reverse,
  the view shows `os`; five mutations each caught by a named test.
- Not yet shown: a real Windows download, install and run on a KVM host, including `setup-runner.ps1` and
  `config.ps1` in Windows PowerShell 5.1 there, and a job through the bridge to the real runner. (The gateway's
  PowerShell check passed in a real Windows runner on the PC, rd38, above.)
