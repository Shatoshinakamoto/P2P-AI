#!/usr/bin/env bash
# wrapper_cases.sh -- checks deploy/volunteer/windows/p2p-windows-entry.sh inside p2p-ai/windows-vm:dev (version 2,
# Windows runner slice 2b: the runner's configuration CD and the fixed port 7400).
# Each case runs the image with one setting changed and expects an exit code and a fixed message; the good case
# must reach dockur's own entry ("Starting Windows for Docker"). Scratch test harness (archived in HistoryTest).
set -uo pipefail
IMG=p2p-ai/windows-vm:dev
dir="$(mktemp -d)"
trap 'rm -rf "$dir"; docker volume rm -f wrapcase_prepared wrapcase_empty wrapcase_keys wrapcase_badkey wrapcase_nokey wrapcase_linkkey >/dev/null 2>&1' EXIT
head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > "$dir/pw"; chmod 644 "$dir/pw"
printf 'short' > "$dir/pw_short"; chmod 644 "$dir/pw_short"
printf 'has space and $(x)xxxxxxxx' > "$dir/pw_bad"; chmod 644 "$dir/pw_bad"
docker volume create wrapcase_prepared >/dev/null; docker volume create wrapcase_empty >/dev/null
docker run --rm -v wrapcase_prepared:/storage --entrypoint touch "$IMG" /storage/p2p-prepared
# Key volumes: a good key (64 hex, as the gateway writes it), a bad one (63 hex and a letter g), none.
KEY=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
for v in wrapcase_keys wrapcase_badkey wrapcase_nokey wrapcase_linkkey; do docker volume create "$v" >/dev/null; done
docker run --rm -v wrapcase_keys:/keys --entrypoint sh "$IMG" -c "printf '%s\n' $KEY > /keys/gateway_public_key_hex"
docker run --rm -v wrapcase_badkey:/keys --entrypoint sh "$IMG" -c "printf '%s\n' ${KEY:0:62}g > /keys/gateway_public_key_hex"
# A link to another file of the container (a 64-hex file, so only the link check can refuse it).
docker run --rm -v wrapcase_linkkey:/keys --entrypoint sh "$IMG" -c "printf '%s\n' $KEY > /keys/real && ln -s /keys/real /keys/gateway_public_key_hex"
pass=0 fail=0
# run_case NAME WANT_EXIT WANT_TEXT PWFILE VOLUME [-e K=V ...]
run_case() {
  local name="$1" want="$2" text="$3" pw="$4" vol="$5"; shift 5
  local out rc=0
  local mount=(); [ "$pw" != none ] && mount=(-v "$dir/$pw:/run/secrets/windows_password:ro")
  out="$(timeout 40 docker run --rm --network none --cap-drop ALL --cap-add SETUID --cap-add SETGID \
      --security-opt no-new-privileges:true "${mount[@]}" -v "$vol:/storage" \
      -e P2P_WINDOWS_MODE=run -e VERSION=11 -e RAM_SIZE=4G -e CPU_CORES=1 -e DISK_SIZE=64G -e USERNAME=p2p -e KVM=N \
      -e NETWORK=passt -e SAMBA=N -e DHCP=N -e P2P_WINDOWS_GATEWAY_ID=gw-test -v "${KEYVOL:-wrapcase_keys}:/keys:ro" \
      "$@" "$IMG" 2>&1)" || rc=$?
  if [ "$want" = reach ]; then
    if printf '%s' "$out" | grep -q "Starting Windows for Docker"; then pass=$((pass+1)); echo "PASS $name (reached dockur)"; else fail=$((fail+1)); echo "FAIL $name rc=$rc: $(printf '%s' "$out" | tail -1)"; fi
    return
  fi
  if [ "$rc" = "$want" ] && printf '%s' "$out" | grep -qF "$text"; then
    pass=$((pass+1)); echo "PASS $name (exit $rc)"
  else
    fail=$((fail+1)); echo "FAIL $name: exit $rc (want $want): $(printf '%s' "$out" | tail -1)"
  fi
  # SECURITY: no case may print the password.
  if grep -qF "$(cat "$dir/pw")" <<<"$out"; then fail=$((fail+1)); echo "FAIL $name printed the password"; fi
}
run_case "no mode"            2 "P2P_WINDOWS_MODE must be"   pw  wrapcase_prepared -e P2P_WINDOWS_MODE=
run_case "bad mode"           2 "P2P_WINDOWS_MODE must be"   pw  wrapcase_prepared -e P2P_WINDOWS_MODE=debug
run_case "no secret"          2 "windows_password secret is missing" none wrapcase_prepared
run_case "short password"     2 "16-128 characters"          pw_short wrapcase_prepared
run_case "bad password chars" 2 "16-128 characters"          pw_bad wrapcase_prepared
run_case "version xp"         2 "VERSION must be"            pw  wrapcase_prepared -e VERSION=xp
run_case "version url"        2 "VERSION must be"            pw  wrapcase_prepared -e VERSION=https://example.org/x.iso
run_case "ram 2G"             2 "RAM_SIZE must be"           pw  wrapcase_prepared -e RAM_SIZE=2G
run_case "ram arith"          2 "RAM_SIZE must be"           pw  wrapcase_prepared -e 'RAM_SIZE=a[$(id)]G'
run_case "cpus 0"             2 "CPU_CORES must be"          pw  wrapcase_prepared -e CPU_CORES=0
run_case "cpus 65"            2 "CPU_CORES must be"          pw  wrapcase_prepared -e CPU_CORES=65
run_case "disk 32G"           2 "DISK_SIZE must be"          pw  wrapcase_prepared -e DISK_SIZE=32G
run_case "disk 08G"           2 "DISK_SIZE must be"          pw  wrapcase_prepared -e DISK_SIZE=0064G
run_case "username space"     2 "USERNAME must be"           pw  wrapcase_prepared -e "USERNAME=a b"
run_case "user ports list"    2 "USER_PORTS is fixed"        pw  wrapcase_prepared -e USER_PORTS=1-65535
run_case "user ports 3389"    2 "USER_PORTS is fixed"        pw  wrapcase_prepared -e USER_PORTS=3389
run_case "no gateway id"      2 "P2P_WINDOWS_GATEWAY_ID must be" pw wrapcase_prepared -e P2P_WINDOWS_GATEWAY_ID=
run_case "gateway id inject"  2 "P2P_WINDOWS_GATEWAY_ID must be" pw wrapcase_prepared -e 'P2P_WINDOWS_GATEWAY_ID=gw;$(id)'
run_case "gateway id long"    2 "P2P_WINDOWS_GATEWAY_ID must be" pw wrapcase_prepared -e "P2P_WINDOWS_GATEWAY_ID=$(printf 'g%.0s' {1..65})"
run_case "key path outside"   2 "must be a file in /keys or /gateway"    pw  wrapcase_prepared -e P2P_WINDOWS_GATEWAY_PUBKEY_FILE=/etc/passwd
run_case "key path traversal" 2 "must be a file in /keys or /gateway"    pw  wrapcase_prepared -e P2P_WINDOWS_GATEWAY_PUBKEY_FILE=/keys/../etc/passwd
KEYVOL=wrapcase_nokey run_case "key missing" 2 "public key file is missing" pw wrapcase_prepared
KEYVOL=wrapcase_badkey run_case "key not hex" 2 "must hold 64 hex characters" pw wrapcase_prepared
KEYVOL=wrapcase_linkkey run_case "key is a link" 2 "must be a plain file, not a link" pw wrapcase_prepared
run_case "key path in /gateway/sub" 2 "must be a file in /keys or /gateway" pw wrapcase_prepared -e P2P_WINDOWS_GATEWAY_PUBKEY_FILE=/gateway/sub/key
# A remote gateway: the key in the operator's public folder, mounted at /gateway (the /keys volume is then empty).
KEYVOL=wrapcase_nokey run_case "remote gateway key in /gateway" reach "" pw wrapcase_prepared -v wrapcase_keys:[REDACTED:secret] -e P2P_WINDOWS_GATEWAY_PUBKEY_FILE=/gateway/gateway_public_key_hex
run_case "kvm maybe"          2 "KVM must be Y or N"         pw  wrapcase_prepared -e KVM=maybe
run_case "arguments"          2 "ARGUMENTS is not supported" pw  wrapcase_prepared -e "ARGUMENTS=-device usb-host"
run_case "host ports"         2 "HOST_PORTS is not supported" pw wrapcase_prepared -e HOST_PORTS=8006
run_case "command"            2 "COMMAND is not supported"   pw  wrapcase_prepared -e "COMMAND=net user x y /add"
run_case "legacy web pass"    2 "PASS is not supported"      pw  wrapcase_prepared -e "PASS=admin"
run_case "dhcp"               2 "DHCP is not supported"      pw  wrapcase_prepared -e DHCP=Y
run_case "debug"              2 "DEBUG is not supported"     pw  wrapcase_prepared -e DEBUG=Y
run_case "network nat"        2 "NETWORK must stay passt"    pw  wrapcase_prepared -e NETWORK=Y
run_case "samba on"           2 "SAMBA must stay N"          pw  wrapcase_prepared -e SAMBA=Y
run_case "run with proxy"     2 "run mode takes no proxy"    pw  wrapcase_prepared -e https_proxy=http://windows-egress:3128
run_case "run not prepared"   3 "not prepared yet"           pw  wrapcase_empty
run_case "prepare no proxy"   2 "prepare mode needs https_proxy" pw wrapcase_empty -e P2P_WINDOWS_MODE=prepare
run_case "prepare other proxy" 2 "prepare mode needs https_proxy" pw wrapcase_empty -e P2P_WINDOWS_MODE=prepare -e https_proxy=http://egress:3128
run_case "run good"           reach ""                       pw  wrapcase_prepared

# Prepare mode with a stub in place of dockur's entry (TEST ONLY bind mount): the marker appears only after a clean,
# unprompted exit 0; an error or a stop signal leaves none.
printf '#!/usr/bin/env bash\nexit 0\n' > "$dir/stub_ok"; printf '#!/usr/bin/env bash\nexit 68\n' > "$dir/stub_fail"
printf '#!/usr/bin/env bash\ntrap "sleep 1; exit 0" TERM\nsleep 300 &\nwait\n' > "$dir/stub_wait"
chmod 755 "$dir"/stub_*
# prep_case NAME STUB WANT_EXIT WANT_MARKER(yes|no) [stop]
prep_case() {
  local name="$1" stub="$2" want="$3" marker="$4" stop="${5:-}" rc=0 vol=wrapcase_prep
  docker volume rm -f "$vol" >/dev/null 2>&1; docker volume create "$vol" >/dev/null
  docker run -d --name wrapcase_p --network none --cap-drop ALL --security-opt no-new-privileges:true \
    -v "$dir/pw:/run/secrets/windows_password:ro" -v "$dir/$stub:/run/entry.sh:ro" -v "$vol:/storage" \
    -e P2P_WINDOWS_MODE=prepare -e https_proxy=http://windows-egress:3128 -e VERSION=11 -e RAM_SIZE=4G -e CPU_CORES=1 \
    -e DISK_SIZE=64G -e USERNAME=p2p "$IMG" >/dev/null
  if [ -n "$stop" ]; then sleep 3; docker stop -t 20 wrapcase_p >/dev/null; fi
  rc=$(docker wait wrapcase_p); local log; log="$(docker logs wrapcase_p 2>&1 | tail -1)"; docker rm -f wrapcase_p >/dev/null
  local has=no
  docker run --rm --network none -v "$vol:/storage:ro" --entrypoint /bin/test "$IMG" -f /storage/p2p-prepared && has=yes
  docker volume rm -f "$vol" >/dev/null
  if [ "$rc" = "$want" ] && [ "$has" = "$marker" ]; then pass=$((pass+1)); echo "PASS $name (exit $rc, marker $has)"
  else fail=$((fail+1)); echo "FAIL $name: exit $rc (want $want), marker $has (want $marker): $log"; fi
}
prep_case "prepare clean shutdown writes the marker" stub_ok 0 yes
prep_case "prepare error leaves no marker"           stub_fail 4 no
prep_case "prepare stopped leaves no marker"         stub_wait 4 no stop

# Environment cases (deny by default): a stub in place of dockur's entry (TEST ONLY bind mount) prints the names of
# the variables it was given. Only the allow-listed names may arrive, with the forced values; settings such as
# MONITOR, QMP, SERIAL, DISPLAY, VGA or GPU that the container was given must not. PWD and SHLVL are set by the
# stub's own bash and not counted.
printf '#!/usr/bin/env bash\nfor n in $(compgen -e | sort); do case "$n" in PWD|SHLVL|OLDPWD|_) ;; PASSWORD) echo "PASSWORD=<set>";; *) echo "$n=${!n}";; esac; done\nif [ -f /run/p2p-config.iso ]; then echo "iso label: $(isoinfo -d -i /run/p2p-config.iso | sed -n \"s/^Volume id: //p\")"; echo "iso files: $(isoinfo -J -f -i /run/p2p-config.iso | sort | tr \"\\n\" \" \")"; echo "iso gateway.id: $(isoinfo -J -x /gateway.id -i /run/p2p-config.iso | od -An -c | tr -s \" \")"; echo "iso gateway.pub: $(isoinfo -J -x /gateway.pub -i /run/p2p-config.iso | tr -d \"\\r\\n\")"; echo "iso staging left: $(ls -d /run/p2p-config 2>/dev/null || echo none)"; fi\n' > "$dir/stub_env"
chmod 755 "$dir/stub_env"
want_names="CPU_CORES DEBUG DHCP DISK_SIZE DISPLAY HOME KVM LOG NETWORK PASSWORD PATH PROTECT RAM_SIZE SAMBA USERNAME USER_PORTS VERIFY VERSION"
# What the run-mode stub must see besides the names: the fixed CD option and port, and the CD's content.
run_lines=("ARGUMENTS=-drive file=/run/p2p-config.iso,id=p2pconfig,format=raw,readonly=on,media=cdrom" "USER_PORTS=7400"
  "iso label: P2PCONFIG" "iso files: /gateway.id /gateway.pub " "iso gateway.id:  g w - t e s t \\r \\n" "iso gateway.pub: $KEY" "iso staging left: none")
# env_case NAME MODE EXTRA_NAMES [-e K=V ...]: the stub's variable names must be exactly want_names plus EXTRA_NAMES.
env_case() {
  local name="$1" mode="$2" extra="$3"; shift 3
  local vol=wrapcase_prepared; [ "$mode" = prepare ] && vol=wrapcase_empty
  local out names want
  out="$(timeout 40 docker run --rm --network none --cap-drop ALL --security-opt no-new-privileges:true \
      -v "$dir/pw:/run/secrets/windows_password:ro" -v "$dir/stub_env:/run/entry.sh:ro" -v "$vol:/storage" \
      -e P2P_WINDOWS_MODE="$mode" -e VERSION=11 -e RAM_SIZE=4G -e CPU_CORES=1 -e DISK_SIZE=64G -e USERNAME=p2p \
      -e MONITOR=telnet:0.0.0.0:7100,server=on,wait=off -e QMP=7101 -e SERIAL=telnet:0.0.0.0:7102 -e DISPLAY=vnc \
      -e VGA=std -e GPU=Y -e P2P_SECRET_LIKE=x -e LANGUAGE=en -e P2P_WINDOWS_GATEWAY_ID=gw-test -v wrapcase_keys:[REDACTED:secret] \
      "$@" "$IMG" 2>&1)"
  names="$(printf '%s\n' "$out" | sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' | sort | tr '\n' ' ' | sed 's/ $//')"
  want="$(printf '%s\n' $want_names $extra | sort | tr '\n' ' ' | sed 's/ $//')"
  if [ "$names" = "$want" ] && printf '%s\n' "$out" | grep -qx "DISPLAY=disabled" && printf '%s\n' "$out" | grep -qx "PROTECT=Y" \
      && printf '%s\n' "$out" | grep -qx "NETWORK=passt"; then
    pass=$((pass+1)); echo "PASS $name (only: $names)"
  else
    fail=$((fail+1)); echo "FAIL $name: got [$names] want [$want]"
  fi
  if grep -qF "$(cat "$dir/pw")" <<<"$out"; then fail=$((fail+1)); echo "FAIL $name printed the password"; fi
  local l
  if [ "$mode" = run ]; then
    for l in "${run_lines[@]}"; do
      if printf '%s\n' "$out" | grep -qxF -- "$l"; then pass=$((pass+1)); echo "PASS $name: $l"; else fail=$((fail+1)); echo "FAIL $name: missing [$l]"; printf '%s\n' "$out" | grep "^iso\|^ARGUMENTS\|^USER_PORTS" ; fi
    done
  else
    for l in "USER_PORTS=" ; do
      if printf '%s\n' "$out" | grep -qxF -- "$l"; then pass=$((pass+1)); echo "PASS $name: $l"; else fail=$((fail+1)); echo "FAIL $name: missing [$l]"; fi
    done
    if printf '%s\n' "$out" | grep -q "^ARGUMENTS=\|^iso "; then fail=$((fail+1)); echo "FAIL $name: a CD in prepare mode"; else pass=$((pass+1)); echo "PASS $name: no CD in prepare mode"; fi
  fi
}
env_case "run: only allow-listed settings reach dockur"     run "ARGUMENTS"
env_case "prepare: only allow-listed settings and the proxy" prepare "http_proxy https_proxy" -e https_proxy=http://windows-egress:3128
run_case "prepare other http proxy" 2 "http_proxy unset or" pw wrapcase_empty -e P2P_WINDOWS_MODE=prepare -e https_proxy=http://windows-egress:3128 -e http_proxy=http://evil:3128
echo "wrapper cases: $pass passed, $fail failed"
[ "$fail" = 0 ]
