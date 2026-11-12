# Windows VM image files (`deploy/volunteer/windows/`)

**What they are.** The two files the project adds to dockur/windows in `deploy/Dockerfile.windows-vm`
(feature: [features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)):

| File | Where it lands in the image | What reads it |
|---|---|---|
| `deploy/volunteer/windows/p2p-windows-entry.sh` | `/usr/local/bin/p2p-windows-entry` (mode 0755), the image's entry point under `tini -s` | the container at start, before dockur's own `/run/entry.sh` |
| `deploy/volunteer/windows/oem/install.bat` | `/oem/install.bat`; dockur copies `/oem` into the VM as `C:\OEM` | Windows, once, at the first logon after the unattended install |

Every entry below was requested by Pheonix on 2026-11-12 (the "with Windows" release: an isolated Windows 11 VM that
needs KVM, containers that never reach the LAN) and added on 2026-11-12 by the thread "Prebundle dev MCP tools and
context pooling". Changes are reviewed like code: each one changes what the VM can reach or run, so it needs a
review of this page, the wrapper's test cases and a cloud compose run (section "How to change").

## The entry wrapper (`p2p-windows-entry.sh`)

**Format.** A Bash script (`set -euo pipefail`). It reads environment variables and one secret file, refuses or
forces settings, then either `exec`s dockur's entry (run mode) or runs it as a child (prepare mode). Messages go to
stderr and name a setting, never its value. Exit codes: 2 a refused setting, 3 a run without a prepared VM, 4 a
prepare step that did not finish.

### Settings it checks (allow-lists)

| Setting | Allowed | Why it is there |
|---|---|---|
| `P2P_WINDOWS_MODE` | `prepare`, `run` | the two steps; anything else stops (exit 2) |
| `/run/secrets/windows_password` | 16-128 of `A-Z a-z 0-9 . _ ~ -`, first 129 bytes read, newline dropped | the VM's admin password and the status page's password; a Compose secret, so `docker inspect` never shows it (CWE-526); setup writes 32 hex characters |
| `VERSION` | `11`, `11e`, `11l`, `2025` | editions whose media dockur takes from Microsoft with a listed SHA-256; dockur's other values include Windows versions without support and third-party sources |
| `RAM_SIZE` | `4G` to `256G` | VM memory |
| `CPU_CORES` | 1 to 64 | VM cores |
| `DISK_SIZE` | `64G` to `2048G` | VM disk; Windows 11 needs 64 GB |
| `USERNAME` | a letter, then up to 19 of `A-Z a-z 0-9 _ -` | the Windows account and the status page's user; Windows limits names to 20 characters |
| `USER_PORTS` | empty, or up to four port numbers separated by commas | ports passt forwards into the VM; the runner's one port in the next part |
| `KVM` | `Y` (default) or `N` | `N` is for the cloud test only (no acceleration, still isolated by QEMU); it prints a note |

### Settings it refuses

| Setting | Refused when | Why |
|---|---|---|
| `ARGUMENTS` | set | raw QEMU options could add devices, host forwards or a second network |
| `HOST_PORTS` | set | changes which ports stay in the container instead of going to the VM |
| `COMMAND` | set | a second first-logon command next to `install.bat`, not reviewed |
| `PASS` | set | dockur's legacy page password; it would override the managed one (added with the page password, 2026-11-12) |
| `DHCP` | not `N` | puts the VM on the LAN through a macvlan |
| `DEBUG` | not `N` | prints QEMU's full arguments and network internals to the log, and changes dockur's fallbacks (for example it keeps going without KVM instead of stopping with exit 88) |
| `NETWORK` | not `passt` | other modes need a tap device and `NET_ADMIN`, or bridge the VM |
| `SAMBA` | not `N` | a file share between the container and the VM |
| `https_proxy`, `http_proxy`, `all_proxy` (any case) | set in run mode | the running VM has no way out |
| `https_proxy` | not `http://windows-egress:3128` in prepare mode | the download goes only through the Microsoft-only proxy |
| `http_proxy` | set to anything but `http://windows-egress:3128` in prepare mode | the same proxy for plain HTTP (added 2026-11-12 with the deny-by-default environment) |

### Values it forces

`NETWORK=passt DHCP=N SAMBA=N VERIFY=Y DEBUG=N LOG=Y PROTECT=Y DISPLAY=disabled`, whatever the environment held
(defence in depth after the checks above).

**Deny by default (2026-11-12).** dockur reads about a hundred settings from its environment, and several reach
QEMU's command line unquoted: `MONITOR`, `QMP` and `SERIAL` open QEMU control sockets, `DISPLAY`, `VGA` and `GPU`
pass options through. The wrapper therefore starts dockur's entry with `env -i` and only these variables: `PATH`
and `HOME` (fixed), the checked `VERSION`, `RAM_SIZE`, `CPU_CORES`, `DISK_SIZE`, `USERNAME`, `PASSWORD`,
`USER_PORTS`, `KVM`, the forced values above, and in prepare mode `https_proxy` and `http_proxy` in their fixed
form. Any other variable the container was given is dropped. Adding a variable to this list is a change to this
page and the wrapper's test cases.

| Value | Why |
|---|---|
| `NETWORK=passt` | user-mode networking: no tap, no bridge, no `NET_ADMIN`; only `USER_PORTS` and 3389 forwarded in |
| `DHCP=N`, `SAMBA=N`, `DEBUG=N` | see the refusals above |
| `VERIFY=Y` | dockur checks the ISO against its listed SHA-256 and deletes a file that does not match (CWE-494) |
| `LOG=Y` | dockur keeps `install.bat`'s output in `C:\OEM\install.log` (NIST AU-2) |
| `DISPLAY=disabled` | no VNC server. dockur's default (`web`) starts QEMU with `-vnc :0`, which listened on every container address with no password: any container on `win_internal`, and the guest through passt's gateway address, could drive the VM's screen and keyboard (CWE-306, CWE-1188; found by HistoryTest run `2026-11-12_165915Z_windows-vm_c3d03b0`, fixed 2026-11-12). The VM keeps its display adapter; nothing in this stack uses the console |
| `PROTECT=Y` | HTTP basic authentication with `USERNAME` and the secret password on dockur's page on port 8006 (the install progress; it carried the console before `DISPLAY=disabled`); dockur has none by default (CWE-306; added 2026-11-12) |

### Mode rules

- **Run:** stops with exit 3 unless `/storage/p2p-prepared` exists, then `exec /run/entry.sh` so `tini` signals
  dockur directly and the VM shuts down gracefully on a stop.
- **Prepare:** removes an old marker, runs dockur's entry as a child, forwards `TERM` and `INT` to it and remembers
  them. It writes `/storage/p2p-prepared` only when dockur ended with exit 0 and no signal arrived, which happens
  when the VM shut itself down at the end of `install.bat`. Otherwise it prints the exit code and stops with exit 4.

## The first-logon script (`install.bat`)

**Format.** A Windows batch file, ASCII only, comments with `rem`. Each step prints `[p2p] N. ...` and then its exit
code. It reads nothing from outside the VM.

| Step | Command | Why it is there |
|---|---|---|
| 1 | `reg add ...\Terminal Server /v fDenyTSConnections /d 1` | Remote Desktop off: dockur forwards 3389 into the VM by default and nothing here uses it (NIST AC-17) |
| 2 | `reg add ...\LanmanWorkstation\Parameters /v AllowInsecureGuestAuth /d 0` | dockur turns insecure guest SMB logons on for its share, which this stack disables (`SAMBA=N`) |
| 3a | `netsh advfirewall set allprofiles state on` | firewall on in the domain, private and public profiles (SC-7) |
| 3b | `netsh advfirewall set allprofiles firewallpolicy blockinbound,allowoutbound` | inbound blocked by default; outbound has nowhere to go in run mode anyway |
| 3c | rule group `@FirewallAPI.dll,-28752` off | Remote Desktop rules |
| 3d | rule group `@FirewallAPI.dll,-32752` off | Network Discovery rules |
| 3e | rule group `@FirewallAPI.dll,-28502` off | File and Printer Sharing rules |
| 4 | `C:\OEM\p2p-prepared.txt` with the date | a marker inside the VM for troubleshooting |
| 5 | `shutdown /s /t 30` | ends the prepare step: the clean shutdown is what lets the wrapper write the marker |

The rule groups are named by their resource strings, not their display names, so the commands work in every display
language of Windows.

## How to change

1. Edit the file, keeping the `SECURITY:` comments and the header in step with this page.
2. For the wrapper, add a case to the cloud harness (each refused setting has one) and rebuild the image:
   `docker build -t p2p-ai/windows-vm:dev -f deploy/Dockerfile.windows-vm .` (a stale image tests the old file).
3. Run the cloud compose test and, for `install.bat`, a real install on a KVM host; archive both in `HistoryTest/`.
4. Add a row here with the date and who asked, and an entry in `docs/CHANGELOG.md` and `docs/SECURITY-LOG.md`.

**Risks of a wrong change.** Allowing `ARGUMENTS`, `NETWORK` other than `passt`, `DHCP` or `HOST_PORTS` can put the
VM on the LAN or open host ports; dropping `DISPLAY=disabled` or `env -i` opens an unauthenticated VNC server or
QEMU control sockets again; dropping `PROTECT=Y` leaves dockur's page open to every container
on its network; writing the marker on any exit lets a half-installed VM start in run mode; removing step 1 or 3
leaves Remote Desktop and file sharing listening inside the VM, for the runner and anything else on its network.
