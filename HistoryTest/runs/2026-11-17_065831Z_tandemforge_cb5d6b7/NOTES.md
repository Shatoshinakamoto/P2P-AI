# Notes for 2026-11-17_065831Z_tandemforge_cb5d6b7

## 2026-11-17 06:58 UTC

Triage: the one finding (B108) is the --tmpfs /tmp option of docker run at line 279: it mounts a private 16 MB tmpfs (noexec, nosuid, mode 0700, owned by the runner user) inside the runner container; no host /tmp path is used. The script's own files use tempfile.mkdtemp. False positive; verdict stays fail as recorded. The same option is in scripts/shell_session_stack_e2e.py.
