#!/usr/bin/env bash
# kvm_stop.sh -- setup.sh --windows on a host without KVM must stop before writing any file, with exit 2 and a
# clear message; and with a /dev/kvm node that cannot be opened (a fake device node, TEST ONLY: mknod c 10 232 on
# this cloud container, which has no kvm module), with the "cannot write it" message. Uses --no-build (the images
# p2p-ai/windows-vm:dev and p2p-ai/ollama-guard:dev were built from this commit) and --no-start. The KVM check runs
# before the Windows VM image is needed: with that image absent, a host without KVM still gets the KVM message.
set -uo pipefail
cd /home/user/P2P-AI/deploy/volunteer
pass=0 fail=0
before="$(ls -A | sort | tr '\n' ' ')"
check() { # NAME WANT_TEXT
  local rc=0 out; out="$(bash ./setup.sh --windows --no-build --mock-ollama --no-start 2>&1)" || rc=$?
  echo "-- $1: exit $rc: $(printf '%s' "$out" | tail -1 | cut -c1-110)"
  if [ "$rc" = 2 ] && printf '%s' "$out" | grep -qF -- "$2"; then pass=$((pass+1)); echo "PASS $1"; else fail=$((fail+1)); echo "FAIL $1"; fi
  local after; after="$(ls -A | sort | tr '\n' ' ')"
  if [ "$before" = "$after" ]; then pass=$((pass+1)); echo "PASS $1: no file written"; else fail=$((fail+1)); echo "FAIL $1: files changed: $after"; fi
}
rm -f /dev/kvm
check "no /dev/kvm" "--windows needs KVM, and this Docker engine has none"
# The KVM check comes before the 1 GB Windows image (PC run rd29): hide that image for one run.
docker tag p2p-ai/windows-vm:dev p2p-ai/windows-vm:kvmtest-keep && docker rmi p2p-ai/windows-vm:dev >/dev/null
check "no /dev/kvm, no Windows image yet" "--windows needs KVM, and this Docker engine has none"
docker tag p2p-ai/windows-vm:kvmtest-keep p2p-ai/windows-vm:dev && docker rmi p2p-ai/windows-vm:kvmtest-keep >/dev/null
mknod /dev/kvm c 10 232 && chmod 660 /dev/kvm
check "unusable /dev/kvm" "/dev/kvm exists but containers cannot write it"
rm -f /dev/kvm
# Bad values stop before any Docker step.
for bad in "--windows-version xp" "--windows-ram 2" "--windows-cpus 0" "--windows-disk 32" "--windows-prepare-minutes 5"; do
  rc=0; bash ./setup.sh --windows $bad --no-build --mock-ollama --no-start >/dev/null 2>&1 || rc=$?
  if [ "$rc" = 2 ]; then pass=$((pass+1)); echo "PASS $bad refused (exit 2)"; else fail=$((fail+1)); echo "FAIL $bad: exit $rc"; fi
done
echo "kvm stop: $pass passed, $fail failed"
[ "$fail" = 0 ]
