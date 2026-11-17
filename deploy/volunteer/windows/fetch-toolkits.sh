#!/bin/sh
# deploy/volunteer/windows/fetch-toolkits.sh -- download the chosen Windows VM toolkits and check their SHA-256.
#
# Purpose: runs in a build stage of deploy/Dockerfile.windows-vm (BuildKit, the build machine's network). It reads
# toolkits.lock and downloads only the toolkits named in LIST into OUT, together with a copy of the chosen lock lines
# (OUT/toolkits.lock), which the VM's first logon (oem/p2p/install-toolkits.ps1) checks again. An empty LIST makes an
# empty OUT, so the image is the same as before this feature.
#
# Usage: fetch-toolkits.sh LIST LOCK OUT
#   LIST  "" or comma-separated names from git, python, node, pwsh (each at most once), e.g. "git,python"
#   LOCK  path of toolkits.lock
#   OUT   folder to create (must not exist yet)
# Exit codes: 0 done; 2 bad LIST, bad lock line or a name missing from the lock; 3 download failed; 4 hash mismatch.
#
# Trust boundaries: LIST comes from setup.sh (operator, allow-listed again here); the lock is reviewed repository
# content; the downloads are untrusted until their SHA-256 matches.
# Security controls:
#   - LIST and every lock field are allow-listed (CWE-20); the url must be https (CWE-319);
#   - each file is checked against its pinned SHA-256 before it is kept; a mismatch deletes it and fails the build
#     (CWE-494, NIST SP 800-218 PS.3, SLSA);
#   - no shell evaluation of any field: fields are only passed as quoted arguments (CWE-78);
#   - nothing is run: the installers are only copied into the image; they run inside the VM.
# Dependencies: POSIX sh, wget and sha256sum (BusyBox in the pinned Alpine-based Go image).
set -eu
# SECURITY: no filename globbing when lock fields are split (CWE-78)
set -f

list="${1-}" lock="${2:?lock file}" out="${3:?output folder}"

# SECURITY: allow-list of the whole list, so no other text reaches the loop (CWE-20).
case "$list" in
    "") ;;
    *) printf '%s\n' "$list" | grep -Eq '^(git|python|node|pwsh)(,(git|python|node|pwsh)){0,3}$' \
           || { echo "fetch-toolkits: LIST must be names from git, python, node, pwsh separated by commas" >&2; exit 2; } ;;
esac

# The parent may not exist yet (/out in the build stage; PC run dk17 found the build failing without this).
mkdir -p -- "$(dirname -- "$out")"
mkdir -- "$out"
: > "$out/toolkits.lock"
[ -n "$list" ] || { echo "fetch-toolkits: no Windows toolkits chosen"; exit 0; }

# Each name once only.
seen=""
for name in $(printf '%s' "$list" | tr ',' ' '); do
    case " $seen " in *" $name "*) echo "fetch-toolkits: $name is listed twice" >&2; exit 2 ;; esac
    seen="$seen $name"
    line=$(grep -E "^$name " "$lock" || true)
    [ -n "$line" ] || { echo "fetch-toolkits: $name is not in the lock file" >&2; exit 2; }
    # shellcheck disable=SC2086 # split the five fields on purpose; each is checked below
    set -- $line
    [ "$#" = 5 ] || { echo "fetch-toolkits: the lock line of $name needs five fields" >&2; exit 2; }
    ver="$2" file="$3" sum="$4" url="$5"
    # SECURITY: strict shapes for every field (CWE-20): a file name with no path, a hex hash, an https URL.
    printf '%s\n' "$ver" | grep -Eq '^[0-9][0-9A-Za-z.+-]{0,31}$' || { echo "fetch-toolkits: bad version for $name" >&2; exit 2; }
    printf '%s\n' "$file" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$' || { echo "fetch-toolkits: bad file name for $name" >&2; exit 2; }
    printf '%s\n' "$sum" | grep -Eq '^[0-9a-f]{64}$' || { echo "fetch-toolkits: bad sha256 for $name" >&2; exit 2; }
    printf '%s\n' "$url" | grep -Eq '^https://[A-Za-z0-9.-]+/[A-Za-z0-9._~/%+-]+$' || { echo "fetch-toolkits: the url of $name must be https" >&2; exit 2; }
    echo "fetch-toolkits: $name $ver"
    wget -q -T 120 -O "$out/$file" "$url" || { rm -f "$out/$file"; echo "fetch-toolkits: downloading $name failed" >&2; exit 3; }
    # SECURITY: the pinned hash decides; a changed or swapped file never reaches the image (CWE-494).
    if ! printf '%s  %s\n' "$sum" "$out/$file" | sha256sum -c - >/dev/null 2>&1; then
        rm -f "$out/$file"
        echo "fetch-toolkits: $file does not have the pinned SHA-256; nothing was kept" >&2
        exit 4
    fi
    printf '%s\n' "$line" >> "$out/toolkits.lock"
done
echo "fetch-toolkits: done"
