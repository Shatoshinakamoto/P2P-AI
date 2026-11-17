# Notes for 2026-11-17_032031Z_tandemforge_1378d00

## 2026-11-17 03:21 UTC

Semgrep, 200 rules on 9 files: 5 findings, the same as 2026-11-17_031111Z_tandemforge_f940b5a (four os.chmod 0o700 owner-only folders; tainted-env-args on the Windows self-test, whose argv and environment the runner builds itself). macsandbox.py added no finding. No code change was made. This is a triage record, not a verdict on the code.
