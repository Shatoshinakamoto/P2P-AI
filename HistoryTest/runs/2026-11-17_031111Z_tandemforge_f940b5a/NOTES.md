# Notes for 2026-11-17_031111Z_tandemforge_f940b5a

## 2026-11-17 03:11 UTC

Semgrep, 200 rules on 8 files: 5 findings. Four are python.lang.security.audit.insecure-file-permissions on os.chmod(..., 0o700), as triaged in 2026-11-17_020441Z_tandemforge_2341627-2 (owner-only, stricter than the rule's suggestion). New: dangerous-subprocess-use-tainted-env-args at runner.py (Windows self-test, subprocess.run of the trampoline). Triage (by Claude, for review): the argv is the runner's own interpreter, a fixed probe program and JSON the runner built itself; the environment is the fixed trampoline environment; nothing comes from a job or the network, and there is no shell. No code change was made. This is a triage record, not a verdict on the code.
