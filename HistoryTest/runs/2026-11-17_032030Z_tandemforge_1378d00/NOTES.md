# Notes for 2026-11-17_032030Z_tandemforge_1378d00

## 2026-11-17 03:21 UTC

Bandit: 0 high, 5 medium, 19 low; the tool exits 1 whenever it reports findings. Triage (by Claude, for review): 4 medium B108 are the /dev/shm references triaged in 2026-11-17_020441Z_tandemforge_2341627, at shifted lines. New medium B108 at macsandbox.py:74 is the string /tmp in ROOT_LINKS: the profile grants file-read-metadata on the /tmp symlink itself so paths resolve, not reads or writes in /private/tmp, and nothing is created there. New low: B404/B603 at confine.py for the fixed /bin/ps argument list that counts the user's processes on macOS before the sandbox (no shell, no job input); B606 at macsandbox.py:294 is the probe deliberately trying to execute /bin/sh to prove it is refused. The rest are the Windows/Linux findings triaged in 2026-11-17_031109Z_tandemforge_f940b5a. No code change was made. This is a triage record, not a verdict on the code.
