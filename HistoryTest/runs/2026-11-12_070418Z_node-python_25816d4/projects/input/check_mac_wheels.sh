#!/bin/bash
# Checks that every darwin/unmarked entry of requirements-build.txt has a hash-matching wheel for macOS arm64
# (Python 3.12 and 3.13), by flattening the markers and using pip download --platform (no install, no code run).
set -euo pipefail
req="$1"; venv_py="$2"; out="$(mktemp -d)"
python3 -I - "$req" > "$out/req-mac.txt" <<'PY'
import re,sys
s=open(sys.argv[1]).read()
for e in re.sub(r"\\\n\s*"," ",s).splitlines():
    if not e.strip() or e.startswith("#"): continue
    m=re.match(r"(\S+)\s*(;\s*sys_platform == \"(\w+)\")?\s*(.*)",e)
    if m.group(3) and m.group(3)!="darwin": continue
    print(m.group(1)+" "+m.group(4))
PY
for py in 3.12 3.13; do
  "$venv_py" -m pip download -q --disable-pip-version-check --no-deps --require-hashes --only-binary :all: \
    --platform macosx_11_0_arm64 --python-version "$py" --implementation cp -d "$out/$py" -r "$out/req-mac.txt"
  echo "python $py macOS arm64: $(ls "$out/$py" | wc -l) wheels, hashes ok"; ls "$out/$py" | grep -E 'pyobjc|macholib'
done
rm -rf "$out"
