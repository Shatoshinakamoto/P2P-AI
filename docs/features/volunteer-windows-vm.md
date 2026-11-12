# Windows VM for the all-in-one volunteer stack (`setup.sh --windows`)

Status: **experimental, part 1 of the "with Windows" release** (added 2026-11-12). This part gives the volunteer
stack an isolated Windows VM that installs itself once and then runs with no way out. The Windows runner (jobs in
Windows, Desktop Commander's tools there, prompts for Windows routed to it) comes in the next part; until then the
VM boots and waits. Part 2a, the runner program itself (`p2psandbox.exe`, jobs in a job object at low integrity), is
built ([sandbox-runner.md](sandbox-runner.md#windows-runner)); installing it in the VM is next. Pheonix decided on 2026-11-12 that there are two releases, standard and with Windows, and that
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
    WR -.- NODE[the node, next part]
  end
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
members of `win_internal`. passt forwards into the guest only the ports in `USER_PORTS` (empty in this part) and
dockur's Remote Desktop default (3389), which `install.bat` turns off in the guest.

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
| Allow-listed sizes and names | `VERSION`, `RAM_SIZE`, `CPU_CORES`, `DISK_SIZE`, `USERNAME`, `USER_PORTS`, `KVM` each match a pattern and a range, in setup and again in the wrapper; messages name the setting, never its value | CWE-20, CWE-117 |
| No unauthenticated console | dockur's default display starts QEMU with `-vnc :0`: a raw VNC server on every container address with **no password**, so any container on the VM's network could drive its screen and keyboard (found 2026-11-12 by a port check after #434). `DISPLAY=disabled` turns VNC off; outside loopback the container now listens only on 3389 (passt into the VM, where Remote Desktop is off) and 8006. dockur's page on 8006 has no password by default either: `PROTECT=Y` puts HTTP basic authentication on it with `USERNAME` and the secret password, and `PASS` (a second, unmanaged password) is refused | CWE-306, CWE-1188, IA-2 |
| Secret handling | the admin password comes from a Compose secret file, never a container setting `docker inspect` shows; read with a length cap, checked against `[A-Za-z0-9._~-]{16,128}`, never printed | CWE-526, CWE-532, SP 800-63B |
| Least privilege for the container | `cap_drop: ALL`, only `SETUID` and `SETGID` back (passt and dnsmasq drop to their own users); `no-new-privileges`; Docker's default seccomp profile; only `/dev/kvm`; memory, CPU and 512-pid limits; no core dumps; the derived image gives nginx's logs to root so `DAC_OVERRIDE` is not needed | AC-6, CM-7, CIS Docker 5.3, 5.25 |
| Least function in the guest | Remote Desktop off, insecure guest SMB logons off, firewall on in every profile with inbound blocked, Remote Desktop, Network Discovery and File and Printer Sharing rule groups off | CM-7, AC-17 |
| No half-installed VM in run mode | the marker is written only after a clean, unprompted shutdown; Ctrl-C, a stop, a time limit or a crash leaves none, and run mode then stops with exit 3 | SI-10, fail closed |
| Audit trail | `LOG=Y` keeps `install.bat`'s output, with each step's exit code, in `C:\OEM\install.log`; the proxy logs every decision (`egress kind=... host=... outcome=...`) | AU-2, AU-3 |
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

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `ghcr.io/dockur/windows` | 6.06 (released 2026-10-05), `sha256:16fd7c39a3e48bb946d29c59dc6015942e5b900a1fa5d7e5552053bfc48ee2ea`, same digest on Docker Hub | QEMU, passt, dnsmasq, nginx and noVNC with dockur's install scripts | **No live scan was possible on 2026-11-12**: trivy and grype could not be downloaded in the cloud session. Inside: Debian 13, QEMU 11.1.1, passt 2026_07_28.f8df3f1, dnsmasq 2.91, nginx 1.26.3. A web search that day found no advisory confirmed for these versions. Run `trivy image ghcr.io/dockur/windows:6.06@sha256:16fd7c39a3e48bb946d29c59dc6015942e5b900a1fa5d7e5552053bfc48ee2ea` before relying on it (TODO(security): PC run) |
| Windows media | the edition's current ISO from Microsoft | the guest | Microsoft's own media; the guest gets no updates in run mode (section 6) |
| `p2p-ai/egress` (`p2pegress`) | built from this repository | the Microsoft-only proxy | covered by the project's govulncheck runs; this change only raises the per-connection ceiling to 14400 s |
| `p2p-ai/isolation-probe` | built from this repository | `probe-windows`, `probe-windows-prep` | Python standard library only |

## 6. Limitations and known risks

- **No Windows runner in the VM yet.** The VM boots and waits; jobs for Windows, Desktop Commander in Windows and
  OS-specific prompt routing come in the next part. The runner program is built (part 2a,
  [sandbox-runner.md](sandbox-runner.md#windows-runner)); the VM's firewall rule for its port must name the local port
  and the bridge's address, not only the program, since a rule by program also covers a copy a job starts.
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
  since VNC is off. The guest's outgoing connections leave through the container onto `win_internal`, so whatever
  joins that network next (the node, in part 2) must treat the VM as untrusted.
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
- Not yet shown: a real Windows download, install and run on a KVM host.
