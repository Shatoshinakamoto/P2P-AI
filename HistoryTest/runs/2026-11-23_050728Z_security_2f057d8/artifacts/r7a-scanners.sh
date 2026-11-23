#!/usr/bin/env bash
# TEST HARNESS ONLY (r7a): runs scripts/ci-install-scanners.sh in a throwaway Linux container on the PC.
# 1) the real script must install gitleaks and trivy (hash + trivy Sigstore signature);
# 2) a copy whose allowed signer names another tag must refuse trivy (exit 1) and install nothing.
set -euo pipefail
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
echo "== good run"
bash /s/ci-install-scanners.sh "$work/good" gitleaks trivy
"$work/good/trivy" --version | head -1
"$work/good/gitleaks" version
echo "== wrong signer"
sed 's#refs/tags/v${TRIVY_VERSION}"#refs/tags/v0.0.1"#' /s/ci-install-scanners.sh > "$work/bad.sh"
grep -c 'refs/tags/v0.0.1' "$work/bad.sh"
set +e
bash "$work/bad.sh" "$work/bad" trivy
rc=$?
set -e
echo "wrong-signer rc=$rc"
if [[ $rc -ne 1 || -e "$work/bad/trivy" ]]; then echo "FAIL: wrong signer was accepted"; exit 1; fi
echo "PASS: wrong signer refused, nothing installed"
