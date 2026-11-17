# Notes for 2026-11-17_020441Z_tandemforge_2341627-2

## 2026-11-17 02:05 UTC

Semgrep 1.185.0, 200 rules on 8 files: 4 findings, all python.lang.security.audit.insecure-file-permissions on os.chmod(..., 0o700). Triage (by Claude, for review): 0o700 is owner-only, which is stricter than the 0o644 the rule suggests; these are the runner's and node's private folders. No code change was made.
