#!/usr/bin/env bash
# wrapper_cases.sh -- checks deploy/volunteer/windows/p2p-windows-entry.sh inside p2p-ai/windows-vm:dev.
# Each case runs the image with one setting changed and expects an exit code and a fixed message; the good case
# must reach dockur's own entry ("Starting Windows for Docker"). Scratch test harness (archived in HistoryTest).
set -uo pipefail
IMG=p2p-ai/windows-vm:dev
dir="$(mktemp -d)"
trap 'rm -rf "$dir"; docker volume rm -f wrapcase_prepared wrapcase_empty >/dev/null 2>&1' EXIT
head -c 32 /dev/urandom | base64 | tr '+/' '-_' | tr -d '=\n' > "$dir/pw"; chmod 644 "$dir/pw"
printf 'short' > "$dir/pw_short"; chmod 644 "$dir/pw_short"
printf 'has space and $(x)xxxxxxxx' > "$dir/pw_bad"; chmod 644 "$dir/pw_bad"
docker volume create wrapcase_prepared >/dev/null; docker volume create wrapcase_empty >/dev/null
docker run --rm -v wrapcase_prepared:/storage --entrypoint touch "$IMG" /storage/p2p-prepared
pass=0 fail=0
# run_case NAME WANT_EXIT WANT_TEXT PWFILE VOLUME [-e K=V ...]
run_case() {
  local name="$1" want="$2" text="$3" pw="$4" vol="$5"; shift 5
  local out rc=0
  local mount=(); [ "$pw" != none ] && mount=(-v "$dir/$pw:/run/secrets/windows_password:ro")
  out="$(timeout 40 docker run --rm --network none --cap-drop ALL --cap-add SETUID --cap-add SETGID \
      --security-opt no-new-privileges:true "${mount[@]}" -v "$vol:/storage" \
      -e P2P_WINDOWS_MODE=run -e VERSION=11 -e RAM_SIZE=4G -e CPU_CORES=1 -e DISK_SIZE=64G -e USERNAME=p2p -e KVM=N \
      -e NETWORK=passt -e SAMBA=N -e DHCP=N "$@" "$IMG" 2>&1)" || rc=$?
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
run_case "user ports list"    2 "USER_PORTS must be"         pw  wrapcase_prepared -e USER_PORTS=1-65535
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
echo "wrapper cases: $pass passed, $fail failed"
[ "$fail" = 0 ]
