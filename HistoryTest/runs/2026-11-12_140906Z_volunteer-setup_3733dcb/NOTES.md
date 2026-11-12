# Notes for 2026-11-12_140906Z_volunteer-setup_3733dcb

## 2026-11-12 14:09 UTC

The helper script in command.txt was a scratch file of the cloud session (not kept). It ran two steps: (1) python3 -I scripts/test_shell_regex_bounds.py -v; (2) docker run --rm --network none --cap-drop ALL --read-only --entrypoint sh p2p-ai/node:go -c 'echo abcdefghijklmnopq | grep -E "^[!-~]{16,512}$"; echo rc=$?; echo abcdefghijklmnopq | grep -E "^[!-~]+$"; echo rc=$?'. The same test run on the old setup.sh (before the fix) failed: the bound scan reported deploy/volunteer/setup.sh:56 {16,512} and token_ok did not exist. Git Bash itself was not run in the cloud; the PC thread re-runs rd20 on Windows.
