# Notes for 2026-11-17_031109Z_tandemforge_f940b5a

## 2026-11-17 03:11 UTC

Bandit: 0 high, 4 medium, 16 low; the tool exits 1 whenever it reports findings. Triage (by Claude, for review): the 4 medium B108 are the same intended /dev/shm references triaged in 2026-11-17_020441Z_tandemforge_2341627 (private tmpfs grant, isdir check, mkstemp canary in the Linux self-test), at shifted line numbers. The 7 new low findings are in winsandbox.py and the Windows runner paths: B404/B603 for subprocess with argument lists and no shell (icacls with the container SID, the policy-only start of an allow-listed .exe whose argv the execution policy already checked, the self-test probe) - intended. No code change was made for these. This is a triage record, not a verdict on the code.
