# Notes for 2026-11-17_082913Z_tandemforge_2a94c32

## 2026-11-17 08:29 UTC

Triage: the key is out of argv now (the flagged line passes the key FILE path). Semgrep still reports dangerous-subprocess-use-tainted-env-args on that line because the interpreter comes from the --python option. That is the intended input of this developer script (the person running it names their own Python), passed as an argument list with no shell (CWE-78 not reachable). Accepted as a false positive; no other finding in the five files.
