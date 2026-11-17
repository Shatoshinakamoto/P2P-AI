# Windows VM image files (`deploy/volunteer/windows/`)

**What they are.** The files the project adds to dockur/windows in `deploy/Dockerfile.windows-vm`
(feature: [features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)):

| File | Where it lands in the image | What reads it |
|---|---|---|
| `deploy/volunteer/windows/p2p-windows-entry.sh` | `/usr/local/bin/p2p-windows-entry` (mode 0755), the image's entry point under `tini -s` | the container at start, before dockur's own `/run/entry.sh` |
| `deploy/volunteer/windows/oem/install.bat` | `/oem/install.bat`; dockur copies `/oem` into the VM as `C:\OEM` | Windows, once, at the first logon after the unattended install |
| `deploy/volunteer/windows/oem/p2p/setup-runner.ps1` | `/oem/p2p/setup-runner.ps1`, in the VM `C:\OEM\p2p\setup-runner.ps1` | `install.bat` step 4, once, as the VM's administrator (added 2026-11-12, part 2b) |
| `deploy/volunteer/windows/oem/p2p/config.ps1` | `/oem/p2p/config.ps1`; `setup-runner.ps1` copies it to `C:\p2p\bin` | the scheduled task "P2P-AI config", as SYSTEM, at every start of the VM (part 2b) |
| `p2psandbox.exe` (built, not a file in the repository) | `/oem/p2p/p2psandbox.exe`, built from `P2P-AI-Nodes/Go/cmd/p2psandbox` in the Dockerfile's first stage; `setup-runner.ps1` copies it to `C:\p2p\bin` | the scheduled task "P2P-AI runner" ([commands/p2psandbox.md](../commands/p2psandbox.md#windows-p2psandboxexe)) (part 2b) |

The wrapper also builds one file at every start of the running VM: the runner's configuration CD
(`/run/p2p-config.iso`, section "The runner's configuration CD").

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
| `KVM` | `Y` (default) or `N` | `N` is for the cloud test only (no acceleration, still isolated by QEMU); it prints a note |
| `P2P_WINDOWS_GATEWAY_ID` (run mode) | 1-64 of `A-Z a-z 0-9 . _ -`, the runner's own pattern | the gateway's `GATEWAY_ID`, put on the configuration CD (part 2b, 2026-11-12) |
| `P2P_WINDOWS_GATEWAY_PUBKEY_FILE` (run mode) | `/keys/` or `/gateway/`, then 1-64 of `A-Z a-z 0-9 . _ -` (no `/`, so no traversal or subfolder); default `/keys/gateway_public_key_hex` | the gateway's node-command public key: the own gateway's read-only `gateway_pub` volume at `/keys`, or a remote gateway's key in the operator's public folder `deploy/volunteer/gateway/` at `/gateway` (read-only), the same two places the node reads; the file must exist, be readable, not be a symbolic link (CWE-59) and hold 64 hex characters (first 130 bytes read, CR and LF dropped) (part 2b) |

### Settings it refuses

| Setting | Refused when | Why |
|---|---|---|
| `ARGUMENTS` | set | raw QEMU options could add devices, host forwards or a second network; in run mode the wrapper sets it itself to one fixed option, the configuration CD (part 2b) |
| `USER_PORTS` | set to anything but empty | the ports passt forwards into the VM are fixed by the wrapper: none in prepare mode, the runner's `7400` in run mode; a merged list could open another port of the guest to the container's network (changed from a checked list to a refusal 2026-11-12, part 2b) |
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
and `HOME` (fixed), the checked `VERSION`, `RAM_SIZE`, `CPU_CORES`, `DISK_SIZE`, `USERNAME`, `PASSWORD`, `KVM`,
the forced values above, in prepare mode `https_proxy` and `http_proxy` in their fixed form and `USER_PORTS=` (empty),
and in run mode `USER_PORTS=7400` and `ARGUMENTS=-drive file=/run/p2p-config.iso,id=p2pconfig,format=raw,readonly=on,media=cdrom`
(both fixed strings, part 2b). Any other variable the container was given is dropped. Adding a variable to this list is a change to this
page and the wrapper's test cases.

| Value | Why |
|---|---|
| `NETWORK=passt` | user-mode networking: no tap, no bridge, no `NET_ADMIN`; only the runner's TCP 7400 (run mode) and dockur's default 3389 (TCP and UDP; Remote Desktop is off in the VM) are forwarded in, from the container's own network |
| `DHCP=N`, `SAMBA=N`, `DEBUG=N` | see the refusals above |
| `VERIFY=Y` | dockur checks the ISO against its listed SHA-256 and deletes a file that does not match (CWE-494) |
| `LOG=Y` | dockur keeps `install.bat`'s output in `C:\OEM\install.log` (NIST AU-2) |
| `DISPLAY=disabled` | no VNC server. dockur's default (`web`) starts QEMU with `-vnc :0`, which listened on every container address with no password: any container on `win_internal`, and the guest through passt's gateway address, could drive the VM's screen and keyboard (CWE-306, CWE-1188; found by HistoryTest run `2026-11-12_165915Z_windows-vm_c3d03b0`, fixed 2026-11-12). The VM keeps its display adapter; nothing in this stack uses the console |
| `PROTECT=Y` | HTTP basic authentication with `USERNAME` and the secret password on dockur's page on port 8006 (the install progress; it carried the console before `DISPLAY=disabled`); dockur has none by default (CWE-306; added 2026-11-12) |

### Mode rules

- **Run:** stops with exit 3 unless `/storage/p2p-prepared` exists, builds the configuration CD (below), then
  `exec /run/entry.sh` so `tini` signals dockur directly and the VM shuts down gracefully on a stop.
- **Prepare:** removes an old marker, runs dockur's entry as a child, forwards `TERM` and `INT` to it and remembers
  them. It writes `/storage/p2p-prepared` only when dockur ended with exit 0 and no signal arrived, which happens
  when the VM shut itself down at the end of `install.bat`. Otherwise it prints the exit code and stops with exit 4.

### The runner's configuration CD (run mode, part 2b)

The Windows runner in the VM checks every job's signature itself, so it needs the gateway's id and node-command
public key. They reach the VM on a small read-only CD that the wrapper builds at every start of the running VM; the
VM needs no network path to fetch them and no shared folder (NIST SC-7), and a rotated key reaches the VM at its next
start.

| Step | What the wrapper does | Why |
|---|---|---|
| 1 | checks `P2P_WINDOWS_GATEWAY_ID`, `P2P_WINDOWS_GATEWAY_PUBKEY_FILE` and the key file as in the table above; exit 2 on any failure | both values are public but still allow-listed (CWE-20); a link is refused (CWE-59) |
| 2 | writes `gateway.id` and `gateway.pub` (one line each, CRLF) into a new folder `/run/p2p-config` (mode 0700) | the only two files on the CD |
| 3 | `genisoimage -quiet -input-charset utf-8 -V P2PCONFIG -J -r -o /run/p2p-config.iso /run/p2p-config`, then removes the folder | ISO 9660 with Joliet names; `config.ps1` looks for exactly this label on a CD-ROM drive |
| 4 | adds the fixed QEMU option `-drive file=/run/p2p-config.iso,id=p2pconfig,format=raw,readonly=on,media=cdrom` (as `ARGUMENTS`) and `USER_PORTS=7400` | the guest sees a read-only CD-ROM; passt forwards only the runner's port |

**Format of the CD.** Two ASCII files in the root: `gateway.id` (the gateway id, `[A-Za-z0-9._-]{1,64}`) and
`gateway.pub` (64 hex characters), each one line ending in CR LF. Nothing else. `config.ps1` reads only the first
line of each, at most 256 bytes, and checks it again.

## The first-logon script (`install.bat`)

**Format.** A Windows batch file, ASCII only, comments with `rem`. Each step prints `[p2p] N. ...` and then its exit
code. It reads nothing from outside the VM.

| Step | Command | Why it is there |
|---|---|---|
| 1 | `reg add ...\Terminal Server /v fDenyTSConnections /d 1` | Remote Desktop off: dockur forwards 3389 into the VM by default and nothing here uses it (NIST AC-17) |
| 2 | `reg add ...\LanmanWorkstation\Parameters /v AllowInsecureGuestAuth /d 0` | dockur turns insecure guest SMB logons on for its share, which this stack disables (`SAMBA=N`) |
| 3a | `netsh advfirewall set allprofiles state on` | firewall on in the domain, private and public profiles (SC-7) |
| 3b | `netsh advfirewall set allprofiles firewallpolicy blockinbound,blockoutbound` | inbound and outbound blocked by default (outbound was allowed before part 2b; the runner refuses to start unless outbound is blocked, because a job could otherwise reach every container on `win_internal`) |
| 3c | rule group `@FirewallAPI.dll,-28752` off | Remote Desktop rules |
| 3d | rule group `@FirewallAPI.dll,-32752` off | Network Discovery rules |
| 3e | rule group `@FirewallAPI.dll,-28502` off | File and Printer Sharing rules |
| 4 | `powershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File C:\OEM\p2p\setup-runner.ps1` (absolute path of Windows PowerShell) | installs the Windows runner (next section); a failure is logged in `C:\OEM\install.log` and the prepare step still ends, so the runner is missing; since part 3a the gateway then lists the Windows node without a sandbox, because nothing answers through the bridge (part 2b) |
| 5 | `C:\OEM\p2p-prepared.txt` with the date | a marker inside the VM for troubleshooting |
| 6 | `shutdown /s /t 30` | ends the prepare step: the clean shutdown is what lets the wrapper write the marker |

The rule groups are named by their resource strings, not their display names, so the commands work in every display
language of Windows.

## The toolkit install script (`oem/p2p/install-toolkits.ps1`, added 2026-11-17)

install.bat step 4a runs it before the runner is set up. It reads `C:\OEM\toolkits\toolkits.lock` (the chosen lines
of [toolkits.lock](windows-toolkits-lock.md), empty when none was chosen), checks each installer's SHA-256 again,
installs it silently with a fixed argument list, logs each exit code to `C:\OEM\install.log`, and deletes the
installers afterwards. A failure is logged and the prepare step goes on. `config.ps1` then adds the toolkit folders
that exist to the runner's `P2P_SANDBOX_PATH` (a fixed list, never read from a file).

## The runner's install script (`oem/p2p/setup-runner.ps1`, part 2b)

**Format.** Windows PowerShell 5.1, comment-based help, `Set-StrictMode -Version 3.0`, stop on the first error. Each
step prints `[p2p-runner] N. ...`; exit 0 when every step worked, 1 otherwise (`[p2p-runner] FAILED: ...`, never a
secret). It reads only `C:\OEM\p2p` and downloads nothing. Runs once, as the VM's administrator, before any job
exists.

| Step | What it does | Why it is there |
|---|---|---|
| 1 | creates `C:\p2p\{bin,config,work,log}` and copies `p2psandbox.exe` and `config.ps1` to `C:\p2p\bin` | the runner's own folders, outside `C:\OEM` |
| 2 | creates the local account `p2prunner`, member of Users (`S-1-5-32-545`) only, with a random 32-character password from a CSPRNG that exists only in the script's memory; stops if the account is an administrator; grants it "Log on as a batch job" with `secedit` (the Windows default holders Administrators, Backup Operators and Performance Log Users are listed too, because secedit sets the right to exactly the listed holders) | least privilege (NIST AC-6, CWE-250); no stored or known password (IA-5, CWE-798); the S4U task needs the batch right |
| 3 | `icacls`: `C:\p2p` loses its inherited entries; SYSTEM and Administrators full control, `p2prunner` read and run; `C:\p2p\work` full control for `p2prunner` (it labels each workspace low, which needs `WRITE_OWNER`, and deletes it); `C:\p2p\log` modify for `p2prunner` | the runner can change only its workspaces and its log (AC-3, CWE-732); `C:\p2p\config` stays read-only to it |
| 4 | firewall: every profile on, inbound and outbound blocked by default; every enabled outbound allow rule turned off except `CoreNet-DHCP-Out`; the one inbound rule `P2P-AI-Runner-In`: TCP, local port 7400, remote address `LocalSubnet`, program `C:\p2p\bin\p2psandbox.exe`, every profile | deny by default (SC-7, CM-7). Windows ships outbound allow rules by program (a browser's, for example) that a job could start, so they go; DHCP is needed for the address. A rule by program also covers a copy of the program a job starts, so the port and the subnet are named too: the runner holds the port, and only `win_internal`'s containers share the VM's subnet |
| 5 | registers the task "P2P-AI config" (SYSTEM, at startup, `config.ps1`, 10-minute limit) and the task "P2P-AI runner" (`p2prunner`, S4U logon, `RunLevel Limited`, action `C:\p2p\bin\p2psandbox.exe --env-file C:\p2p\config\runner.env`, no time limit, one instance, a trigger every minute that starts it again if it stopped), then disables "P2P-AI runner" | S4U: no stored password, a limited token, no network credentials (IA-5, AC-6); the runner task stays disabled until `config.ps1` has checked the settings of a start (fail closed) |

**Accepted risks (2026-11-12).** A job runs as `p2prunner` at low integrity and can read `C:\p2p\log` (job ids and
statuses, no job content) and `C:\p2p\config` (public values only). The account has no "deny log on locally" or
"deny log on through Remote Desktop" right; nobody knows its password and Remote Desktop is off, so no interactive
logon is possible. Both are logged in `docs/SECURITY-LOG.md`.

## The runner's boot script (`oem/p2p/config.ps1`, part 2b)

**Format.** Windows PowerShell 5.1, comment-based help, strict mode. The task "P2P-AI config" runs it as SYSTEM at
every start of the VM. Its log is `C:\p2p\config\config.log` (one line per step with a UTC time stamp; values from
the CD are never logged, CWE-117). Exit codes: 0 configured and the runner started; 2 a value on the CD (or the
address) is invalid; 3 no CD or no address within `WaitSeconds`; 1 any other failure. Every exit but 0 leaves no
`runner.env` and the runner task disabled.

| Step | What it does | Why it is there |
|---|---|---|
| 0 | disables, then stops "P2P-AI runner"; removes the last start's `runner.env` and `gateway.pub` | the every-minute trigger may have started a runner with last start's settings (a rotated key, for example); nothing starts until the new ones are checked |
| 1 | sets the firewall of `setup-runner.ps1` step 4 again (profiles, outbound allow rules) | in case anything changed it; the runner checks it again itself |
| 2 | waits for exactly one CD-ROM drive (`Win32_LogicalDisk` `DriveType=5`) labelled `P2PCONFIG`, and for exactly one preferred IPv4 address from DHCP (passt gives the VM the container's address on `win_internal`) | a job cannot create a CD-ROM drive; two CDs or two addresses are refused |
| 3 | reads the first line of `gateway.id` and `gateway.pub` (at most 256 bytes, ASCII, trimmed), checks them against the runner's patterns (`^[A-Za-z0-9._-]{1,64}$`, `^[0-9a-fA-F]{64}$`) and the address (a dotted IPv4 address), writes `gateway.pub` and `runner.env` to a temporary name and renames them | allow-lists (CWE-20); a second line cannot add a setting; the runner never reads half a file |
| 4 | enables and starts "P2P-AI runner" | the runner reads `runner.env` through `--env-file` |

**`runner.env`** (read by `p2psandbox.exe --env-file`; [commands/p2psandbox.md](../commands/p2psandbox.md#windows-p2psandboxexe)):

| Key | Value | Why |
|---|---|---|
| `P2P_SANDBOX_GATEWAY_ID` | the CD's `gateway.id` | jobs must be signed for this gateway |
| `P2P_SANDBOX_GATEWAY_PUBKEY_FILE` | `C:\p2p\config\gateway.pub` | the key that checks every job's signature |
| `P2P_SANDBOX_LISTEN` | the VM's DHCP address and `:7400` | a specific address, never `0.0.0.0` |
| `P2P_SANDBOX_WORK_DIR` | `C:\p2p\work` | the runner's workspaces |
| `P2P_SANDBOX_KILL_ALL` | `1` | the VM is the runner's own: at each start and after each job it ends every other process of `p2prunner` and clears its low-integrity stores |
| `P2P_SANDBOX_LOG_FILE` | `C:\p2p\log\runner.log` | the runner's log (a scheduled task has no console) |
| `P2P_SANDBOX_PLATFORM` | `auto` | the platform record from the running Windows |

**SECURITY.** The script runs as SYSTEM, so it writes only below `C:\p2p\config`, which `p2prunner` can read but not
change. It never writes into `C:\p2p\log` or `C:\p2p\work`, where `p2prunner` could put a link or a junction and
turn a SYSTEM write into a write anywhere (CWE-59; found in the review of 2026-11-12, before the first release).

**Test switches** (no administrator needed): `-SourceDir FOLDER` reads the two files from a folder instead of the
CD, `-ListenAddress IPV4` replaces the DHCP lookup, `-NoSystem` skips the firewall and the scheduled tasks, and
`-ConfigDir FOLDER` writes elsewhere. `-WaitSeconds 1-600` (default 120) bounds the waits. Example:
`powershell -NoProfile -File config.ps1 -SourceDir C:\temp\cd -ConfigDir C:\temp\out -ListenAddress 10.0.0.5 -NoSystem`.

### Check the runner program

`p2psandbox.exe` is built in the Dockerfile's first stage with the pinned `golang:1.27.4-alpine` image, `CGO_ENABLED=0
GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w -buildid="`. The same command with Go
1.27.4 on any machine gives the same file, so the image's copy can be checked:

```sh
docker create --name exe-check p2p-ai/windows-vm:dev && docker cp exe-check:/oem/p2p/p2psandbox.exe /tmp/image.exe
docker rm exe-check
(cd P2P-AI-Nodes/Go && GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -buildid=" -o /tmp/local.exe ./cmd/p2psandbox)
sha256sum /tmp/image.exe /tmp/local.exe   # the two sums must be equal
```

Without `-buildvcs=false`, a build inside a git checkout stamps the commit into the program and the sums differ.

## How to change

1. Edit the file, keeping the `SECURITY:` comments and the header in step with this page.
2. For the wrapper, add a case to the cloud harness (each refused setting has one) and rebuild the image:
   `docker build -t p2p-ai/windows-vm:dev -f deploy/Dockerfile.windows-vm .` (a stale image tests the old file).
3. Run the cloud compose test and, for `install.bat`, a real install on a KVM host; archive both in `HistoryTest/`.
   For the two PowerShell scripts, also run the parse check and `config.ps1 -NoSystem` cases (HistoryTest run
   `2026-11-12_182120Z_windows-vm-scripts_310b9f0` shows the harness).
4. Add a row here with the date and who asked, and an entry in `docs/CHANGELOG.md` and `docs/SECURITY-LOG.md`.

**Risks of a wrong change.** Allowing `ARGUMENTS`, `NETWORK` other than `passt`, `DHCP` or `HOST_PORTS` can put the
VM on the LAN or open host ports; dropping `DISPLAY=disabled` or `env -i` opens an unauthenticated VNC server or
QEMU control sockets again; dropping `PROTECT=Y` leaves dockur's page open to every container
on its network; writing the marker on any exit lets a half-installed VM start in run mode; removing step 1 or 3
leaves Remote Desktop and file sharing listening inside the VM, for the runner and anything else on its network.
Allowing `USER_PORTS` opens more of the guest to `win_internal`; dropping `blockoutbound` or the outbound-rule
cleanup lets a job reach every container on `win_internal`; a wider inbound rule (any port, any address) lets other
programs a job starts listen for the network; giving `p2prunner` write access to `C:\p2p\config` or `C:\p2p\bin`
lets a runner that a job took over change its own settings or program; letting `config.ps1` write where `p2prunner`
can turns a link into a SYSTEM write anywhere; registering the runner task enabled lets it start with last start's
gateway key.
