#!/usr/bin/env bash
# test_setup_modes.sh -- unit test of deploy/volunteer/setup.sh set_mode and make_dir (TEST HARNESS ONLY).
# Extracts the two functions from setup.sh and runs them with stand-ins for mkdir and chmod that fail the way
# Git Bash on NTFS does ("cannot change permissions"): on Windows (win=1) setup must go on, on Linux (win=0)
# it must stop (fail closed, CWE-732). Usage (repo root): bash test_setup_modes.sh
set -euo pipefail
src="deploy/volunteer/setup.sh"
fns="$(sed -n '/^set_mode() {/,/^}/p; /^make_dir() {/,/^}/p' "$src")"
[ "$(printf '%s\n' "$fns" | grep -c '() {')" = 2 ] || { echo "FAIL functions not found"; exit 1; }
t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1 (got $2, want $3)"; fails=$((fails + 1)); fi; }
run() {  # run WIN: make_dir and set_mode under NTFS-like stand-ins; prints the exit status
    (cd "$t" && rm -rf d && bash -c '
        set -euo pipefail
        win="$1"
        mkdir() { if [ "$1" = -m ]; then echo "mkdir: cannot change permissions of '"'"'$3'"'"': Permission denied" >&2; return 1; fi; command mkdir "$@"; }
        chmod() { echo "chmod: changing permissions: Operation not permitted" >&2; return 1; }
        eval "$2"
        make_dir 700 d
        set_mode 644 d
        [ -d d ]
    ' _ "$1" "$fns" 2>/dev/null && echo 0 || echo 1)
}
check "Windows: folders are made although NTFS takes no mode" "$(run 1)" 0
check "Linux: a mode that cannot be set stops setup" "$(run 0)" 1
# Without stand-ins on Linux the real mode is applied at creation.
(cd "$t" && rm -rf d && win=0 && eval "$fns" && make_dir 700 d && set_mode 700 d)
check "Linux: the folder is mode 700" "$(stat -c '%a' "$t/d")" 700
echo "$((3 - fails))/3 checks passed"
[ "$fails" = 0 ]
