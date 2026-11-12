#!/usr/bin/env bash
# deploy/volunteer/windows/p2p-windows-entry.sh -- entry wrapper of the Windows VM container
# (deploy/Dockerfile.windows-vm, docs/features/volunteer-windows-vm.md).
#
# Purpose: dockur/windows reads all of its settings from environment variables, including the VM's admin
# password and switches that would open the VM to the volunteer's LAN (DHCP on a macvlan, raw QEMU arguments,
# a Samba share, forwarded host ports). This wrapper runs before dockur's own entry (/run/entry.sh) and
#   1. reads the admin password from the Compose secret file, so it is never a container setting that
#      `docker inspect` shows (CWE-526);
#   2. checks every setting the volunteer may change against an allow-list (CWE-20) and refuses the rest;
#   3. forces the settings that keep the VM isolated, whatever the environment says (NIST SC-7, CM-7):
#      user-mode networking (passt: no tap device, no NET_ADMIN, only the listed ports forwarded in), no
#      DHCP, no Samba share, checksum verification of the downloaded media on, no VNC server, and a password
#      on dockur's status page (port 8006); then runs dockur with a fresh environment that holds only those
#      values (`env -i`), so none of dockur's other settings can reach QEMU (deny by default);
#   4. in run mode, refuses to start a VM that was never prepared (it would try to download Windows with no
#      internet route and loop), and refuses proxy settings (the running VM has no way out at all); builds the
#      Windows runner's read-only configuration CD (the gateway's id and public key) and forwards only the
#      runner's port 7400 into the VM;
#   5. run mode: execs dockur's entry, so tini (PID 1) signals it directly and shutdown stays graceful;
#      prepare mode: runs dockur's entry as a child and writes /storage/p2p-prepared only when the VM shut
#      itself down cleanly (install.bat's last step) and no stop signal arrived. A volunteer's Ctrl-C, a
#      timeout or a crash leaves no marker, so a half-installed VM never starts in run mode.
#
# Inputs (environment from deploy/volunteer/compose.windows.yml, written by setup.sh; trusted configuration,
# still validated): P2P_WINDOWS_MODE (prepare | run), VERSION, RAM_SIZE, CPU_CORES, DISK_SIZE, USERNAME, KVM,
# in prepare mode https_proxy / http_proxy, in run mode P2P_WINDOWS_GATEWAY_ID and P2P_WINDOWS_GATEWAY_PUBKEY_FILE
# (a file in the read-only /keys volume or /gateway folder). The secret file /run/secrets/windows_password.
# Output: messages on stderr; exit 2 for a refused setting, 3 for a run without a prepared VM, 4 for a prepare
# step that did not finish.
# Security: no secret is ever printed (CWE-532); messages name the setting, never its value (CWE-117).
# Dependencies: bash, coreutils (`head`, `tr`, `env`) and genisoimage, all in the base image.
set -euo pipefail

# die CODE MESSAGE: print one fixed message and stop. Never includes a setting's value.
die() {
  echo "p2p-windows: $2" >&2
  exit "$1"
}

# --- 1. Mode -----------------------------------------------------------------------------------------------
mode="${P2P_WINDOWS_MODE:-}"
case "$mode" in
  prepare | run) ;;
  *) die 2 "P2P_WINDOWS_MODE must be prepare or run" ;;
esac

# --- 2. The admin password, from the Compose secret --------------------------------------------------------
secret=/run/secrets/windows_password
[ -r "$secret" ] || die 2 "the windows_password secret is missing (setup.sh --windows writes secrets/windows_password)"
# SECURITY: read at most 129 bytes, drop a trailing newline; setup writes 32 hex characters from the OS CSPRNG.
password="$(head -c 129 "$secret" | tr -d '\r\n')"
# SECURITY: allow-list, length 16-128 (NIST SP 800-63B: long, random). The value is never echoed (CWE-532).
[[ "$password" =~ ^[A-Za-z0-9._~-]{16,128}$ ]] || die 2 "secrets/windows_password must hold 16-128 characters from A-Z a-z 0-9 . _ ~ -"
export PASSWORD="$password"
unset password

# --- 3. Settings the volunteer may change (allow-lists) ----------------------------------------------------
# Windows 11 Pro (11, needs the volunteer's licence), Windows 11 Enterprise or LTSC evaluation (11e, 11l, 90 days),
# Windows Server 2025 evaluation (2025). All four come from Microsoft's own servers with a known SHA-256.
case "${VERSION:-}" in
  11 | 11e | 11l | 2025) ;;
  *) die 2 "VERSION must be 11, 11e, 11l or 2025" ;;
esac
# in_range VALUE LOW HIGH: true when VALUE is a decimal number from LOW to HIGH (no sign, no leading zero).
in_range() {
  [[ "$1" =~ ^[1-9][0-9]{0,3}$ ]] && (( $1 >= $2 && $1 <= $3 ))
}
[[ "${RAM_SIZE:-}" =~ ^([0-9]+)G$ ]] && in_range "${BASH_REMATCH[1]}" 4 256 || die 2 "RAM_SIZE must be 4G to 256G"
in_range "${CPU_CORES:-}" 1 64 || die 2 "CPU_CORES must be 1 to 64"
[[ "${DISK_SIZE:-}" =~ ^([0-9]+)G$ ]] && in_range "${BASH_REMATCH[1]}" 64 2048 || die 2 "DISK_SIZE must be 64G to 2048G"
[[ "${USERNAME:-}" =~ ^[A-Za-z][A-Za-z0-9_-]{0,19}$ ]] || die 2 "USERNAME must be a letter followed by up to 19 letters, digits, _ or -"
# Ports forwarded into the VM are fixed below (run mode: the Windows runner's port 7400 only; prepare mode: none).
# SECURITY: refused rather than merged, so no other port of the guest can be opened from the container's network.
[ -z "${USER_PORTS:-}" ] || die 2 "USER_PORTS is fixed by this stack (7400 for the Windows runner in run mode, none in prepare mode)"
case "${KVM:-Y}" in
  Y | y) ;;
  # KVM=N runs the VM without acceleration, about ten times slower. Not less isolated: QEMU's emulator still
  # separates the guest. Used only by the cloud test, which has no KVM (docs/features/volunteer-windows-vm.md).
  N | n) echo "p2p-windows: KVM=N, the VM runs without acceleration (test use only)" >&2 ;;
  *) die 2 "KVM must be Y or N" ;;
esac

# --- 4. Settings that must not be changed ------------------------------------------------------------------
# SECURITY: each of these would widen what the VM can reach or run (NIST SC-7, CM-7). They are refused, not
# silently replaced, so a volunteer who set one learns that it is not supported here.
# ARGUMENTS adds raw QEMU options (devices, host forwards), HOST_PORTS changes which ports stay in the container,
# COMMAND would run a second, unreviewed first-logon command next to our install.bat, and PASS would replace the
# console page's password with a second, unmanaged one.
for name in ARGUMENTS HOST_PORTS COMMAND PASS; do
  [ -z "${!name:-}" ] || die 2 "$name is not supported in this stack (it would change what the VM can reach or run)"
done
case "${DHCP:-N}" in N | n) ;; *) die 2 "DHCP is not supported in this stack (it puts the VM on the LAN)" ;; esac
case "${DEBUG:-N}" in N | n) ;; *) die 2 "DEBUG is not supported in this stack" ;; esac
case "${NETWORK:-passt}" in passt) ;; *) die 2 "NETWORK must stay passt (user-mode networking)" ;; esac
case "${SAMBA:-N}" in N | n) ;; *) die 2 "SAMBA must stay N (no share between the container and the VM)" ;; esac
# SECURITY: forced values, whatever the environment held (defence in depth for the checks above). LOG=Y makes
# dockur keep install.bat's output in C:\OEM\install.log inside the VM (NIST AU-2). PROTECT=Y puts HTTP basic
# authentication (USERNAME and the secret password) on dockur's status page on port 8006 (CWE-306).
# DISPLAY=disabled: no VNC server at all. dockur's default display ("web") starts QEMU with `-vnc :0`, a raw VNC
# server on every address of the container with no password, next to the protected page on 8006; any container on
# the VM's network, and the guest itself through passt's gateway address, could drive the VM's screen and keyboard
# (found 2026-11-12, HistoryTest run 2026-11-12_165915Z_windows-vm_c3d03b0; CWE-306, CWE-1188). The VM keeps its
# display adapter; nothing in this stack uses the console.
forced=(NETWORK=passt DHCP=N SAMBA=N VERIFY=Y DEBUG=N LOG=Y PROTECT=Y DISPLAY=disabled)

# SECURITY: deny by default (NIST CM-7, CWE-20). dockur reads about a hundred settings from its environment, and
# several of them reach QEMU's command line unquoted (MONITOR, QMP and SERIAL open control sockets, DISPLAY, VGA and
# GPU pass options through). Refusing them one by one would miss the next one dockur adds, so dockur's entry runs
# with a fresh environment that holds only the values checked or forced above (`env -i`). Anything else the
# container was given never reaches dockur.
clean_env=(
  PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin HOME=/root
  "VERSION=$VERSION" "RAM_SIZE=$RAM_SIZE" "CPU_CORES=$CPU_CORES" "DISK_SIZE=$DISK_SIZE"
  "USERNAME=$USERNAME" "PASSWORD=$PASSWORD" "KVM=${KVM:-Y}"
  "${forced[@]}"
)
unset PASSWORD

# --- 5. Mode rules -----------------------------------------------------------------------------------------
proxy_set=""
for name in https_proxy HTTPS_PROXY http_proxy HTTP_PROXY all_proxy ALL_PROXY; do
  [ -z "${!name:-}" ] || proxy_set=1
done
if [ "$mode" = run ]; then
  # SECURITY: the running VM has no way out: its only network is internal, and no proxy is configured (SC-7).
  [ -z "$proxy_set" ] || die 2 "run mode takes no proxy setting; the running VM has no internet access"
  # setup.sh writes this marker into the storage volume once the prepare step has finished cleanly.
  [ -f /storage/p2p-prepared ] || die 3 "the Windows VM is not prepared yet: run ./setup.sh --windows (it downloads and installs Windows once)"

  # --- 6. The runner's configuration CD (run mode) ---------------------------------------------------------
  # The Windows runner in the VM needs the gateway's id and node-command public key to check every job's signature
  # itself. They reach the VM as a small read-only CD that is built here at every start, so the VM needs no network
  # path to fetch them and no shared folder (NIST SC-7). config.ps1 in the VM reads it (docs/files/windows-vm-oem.md).
  # SECURITY: both values are public, still checked against the runner's own patterns before they are written
  # (CWE-20); the key file path is fixed to the stack's read-only key volume.
  gid="${P2P_WINDOWS_GATEWAY_ID:-}"
  [[ "$gid" =~ ^[A-Za-z0-9._-]{1,64}$ ]] || die 2 "P2P_WINDOWS_GATEWAY_ID must be the gateway's GATEWAY_ID (letters, digits, . _ -, at most 64)"
  keyfile="${P2P_WINDOWS_GATEWAY_PUBKEY_FILE:-/keys/gateway_public_key_hex}"
  # /keys: the own gateway's key volume; /gateway: the operator's public files for a remote gateway (both read-only,
  # the same two places the node reads). No '/' after the folder, so no traversal and no subfolder.
  [[ "$keyfile" =~ ^/(keys|gateway)/[A-Za-z0-9._-]{1,64}$ ]] || die 2 "P2P_WINDOWS_GATEWAY_PUBKEY_FILE must be a file in /keys or /gateway"
  [ -f "$keyfile" ] && [ -r "$keyfile" ] || die 2 "the gateway's public key file is missing (the gateway writes it into the gateway_pub volume)"
  # SECURITY: a symbolic link is refused, so the CD never carries another file of the container (CWE-59); the gateway
  # writes a plain file.
  [ ! -L "$keyfile" ] || die 2 "the gateway's public key file must be a plain file, not a link"
  key="$(head -c 130 "$keyfile" | tr -d '\r\n')"
  [[ "$key" =~ ^[0-9a-fA-F]{64}$ ]] || die 2 "the gateway's public key file must hold 64 hex characters"
  cfg_dir=/run/p2p-config
  rm -rf "$cfg_dir" "$cfg_dir.iso"
  mkdir -m 0700 "$cfg_dir"
  printf '%s\r\n' "$gid" > "$cfg_dir/gateway.id"
  printf '%s\r\n' "$key" > "$cfg_dir/gateway.pub"
  # ISO 9660 with Joliet names, volume label P2PCONFIG (config.ps1 looks for exactly that on a CD-ROM drive).
  genisoimage -quiet -input-charset utf-8 -V P2PCONFIG -J -r -o "$cfg_dir.iso" "$cfg_dir" ||
    die 2 "the runner's configuration CD could not be built"
  rm -rf "$cfg_dir"
  # SECURITY: a fixed QEMU option, set here and never taken from the environment (ARGUMENTS is refused above): the
  # CD is read-only to the guest.
  clean_env+=("ARGUMENTS=-drive file=$cfg_dir.iso,id=p2pconfig,format=raw,readonly=on,media=cdrom" "USER_PORTS=7400")
else
  # SECURITY: the first download goes through the stack's Microsoft-only egress proxy, never straight out.
  [[ "${https_proxy:-}" =~ ^http://windows-egress:3128/?$ ]] || die 2 "prepare mode needs https_proxy=http://windows-egress:3128 (the Microsoft-only egress proxy)"
  # http_proxy, when given, must be the same proxy; both are passed on in their fixed form only.
  [[ "${http_proxy:-http://windows-egress:3128}" =~ ^http://windows-egress:3128/?$ ]] || die 2 "prepare mode needs http_proxy unset or http://windows-egress:3128"
  clean_env+=(https_proxy=http://windows-egress:3128 http_proxy=http://windows-egress:3128 "USER_PORTS=")
fi

if [ "$mode" = run ]; then
  # SECURITY: env -i replaces the environment (see clean_env); exec keeps tini's signals going straight to dockur.
  exec env -i "${clean_env[@]}" /run/entry.sh
fi

# Prepare mode: download, install, and the VM's own shutdown at the end of install.bat.
rm -f /storage/p2p-prepared
interrupted=0 child=""
# Forward a stop to dockur's entry, which shuts the VM down gracefully, and remember it (no marker then). Set
# before the child starts, so a stop that arrives at once is not lost.
trap 'interrupted=1; [ -z "$child" ] || kill -TERM "$child" 2>/dev/null || true' TERM INT
env -i "${clean_env[@]}" /run/entry.sh &
child=$!
rc=0
wait "$child" || rc=$?
# A trapped signal ends `wait` early; keep waiting until the child has really finished its shutdown.
while kill -0 "$child" 2>/dev/null; do
  rc=0
  wait "$child" || rc=$?
done
if [ "$interrupted" = 0 ] && [ "$rc" = 0 ]; then
  touch /storage/p2p-prepared
  echo "p2p-windows: the Windows VM is prepared" >&2
  exit 0
fi
echo "p2p-windows: the prepare step did not finish (exit code $rc, stop signal $interrupted); run ./setup.sh --windows again to resume" >&2
exit 4
