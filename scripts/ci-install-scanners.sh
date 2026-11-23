#!/usr/bin/env bash
# ci-install-scanners.sh: install the pinned security scanners used by CI.
#
# Purpose:   download gitleaks (secret scanner) and/or trivy (image, filesystem and
#            IaC scanner) release binaries, verify each archive against a SHA-256
#            hash pinned in this file, and unpack only the binary into DEST_DIR.
# Inputs:    DEST_DIR (first argument) and the tool names to install. The only
#            network input is the release archive, an untrusted download until its
#            hash matches.
# Outputs:   DEST_DIR/gitleaks and/or DEST_DIR/trivy (mode 0755). Nothing else is
#            written outside a private mktemp directory that is removed on exit.
# Security:  * Exact versions plus pinned SHA-256 hashes: a re-tagged, replaced or
#              tampered release asset fails the check and nothing is installed
#              (SLSA source and build integrity, NIST SP 800-218 PW.4.1, SP 800-161,
#              CWE-494 download of code without integrity check).
#            * HTTPS only, TLS 1.2 minimum, redirects stay on HTTPS (CWE-319, CWE-757).
#            * No `curl | bash`, no sudo, no PATH changes: the caller adds DEST_DIR to
#              PATH itself (CIS, CLAUDE.md section 3).
#            * Only the named binary is extracted, so a hostile archive member cannot
#              write elsewhere (path traversal, CWE-22).
#            * trivy (since 2026-11-23): besides the pinned hash, the archive's Sigstore
#              bundle must verify with cosign against trivy's own release workflow
#              identity for exactly this tag (keyless signature, Fulcio certificate,
#              Rekor entry). This proves who built the archive, not only that it is
#              unchanged since the hash was pinned (SLSA build provenance, NIST SP
#              800-218 PS.2, PW.4.4; CWE-345, CWE-494). cosign itself is a pinned
#              release checked by SHA-256 (trust on first use, same version as
#              scripts/release.py).
#            * gitleaks publishes no signature or Sigstore bundle for its releases
#              (checked 2026-11-23), so it stays hash-pinned only; see
#              docs/features/ci-security-scanning.md "Limitations".
# Platform:  Linux x86_64 (GitHub-hosted ubuntu runners). Other platforms exit 2.
# Updating:  bump *_VERSION, copy the matching line from the release's checksums
#            file into *_SHA256, and note the change in docs/SECURITY-LOG.md.
#            See docs/commands/ci-install-scanners.md.
set -euo pipefail

# Pinned releases. Hashes were copied from each release's published checksums file
# on 2026-11-02 (gitleaks_8.30.1_checksums.txt, trivy_0.76.1_checksums.txt).
readonly GITLEAKS_VERSION="8.30.1"
readonly GITLEAKS_SHA256="551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb"
readonly TRIVY_VERSION="0.76.1"
readonly TRIVY_SHA256="c7cbe3137fb8a48a17574bede3dd6beb16742d1e9772929940fc90082c39d9c0"
# cosign verifies trivy's Sigstore bundle. Hash from cosign_checksums.txt of v3.1.3
# (copied 2026-11-23; the same release as the cosign image pinned in scripts/release.py).
readonly COSIGN_VERSION="3.1.3"
readonly COSIGN_SHA256="4629c757b7618056f8ddd7e2625ae9fdd94c0372a65049520bc7d9df9efc7f71"
# SECURITY: the exact signer allowed for trivy archives: trivy's release workflow, at the
# pinned tag only, with GitHub Actions as the OIDC issuer (no regular expression, so no
# other repository, workflow or tag can match; CWE-345).
readonly TRIVY_SIGNER="https://github.com/aquasecurity/trivy/.github/workflows/reusable-release.yaml@refs/tags/v${TRIVY_VERSION}"
readonly SIGSTORE_ISSUER="https://token.actions.githubusercontent.com"

usage() {
  echo "usage: $0 DEST_DIR {gitleaks|trivy}..." >&2
  exit 2
}

[[ $# -ge 2 ]] || usage
dest=$1
shift

# SECURITY: refuse to run on a platform the pinned hashes do not cover, rather than
# fetching an unverified asset for it (fail closed).
if [[ "$(uname -s)" != "Linux" || "$(uname -m)" != "x86_64" ]]; then
  echo "error: only Linux x86_64 is supported (pinned hashes cover that asset only)" >&2
  exit 2
fi

# SECURITY: allow-list the tool names before downloading anything (input validation).
for tool in "$@"; do
  case "$tool" in
    gitleaks | trivy) ;;
    *)
      echo "error: unknown tool '$tool'" >&2
      usage
      ;;
  esac
done

mkdir -p -- "$dest"
# SECURITY: private scratch directory (mode 0700), removed on any exit.
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT

# fetch_verified URL SHA256 FILE: download URL to FILE, then require the hash to match.
fetch_verified() {
  local url=$1 sha=$2 file=$3
  # SECURITY: --proto '=https' and --proto-redir '=https' forbid any downgrade to
  # plain HTTP, including on the redirect to the release CDN; -f fails on HTTP errors.
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL --retry 3 \
    -o "$file" -- "$url"
  # SECURITY: integrity gate. sha256sum -c exits non-zero on mismatch, and set -e
  # stops the script before anything is unpacked (CWE-494).
  printf '%s  %s\n' "$sha" "$file" | sha256sum -c --quiet -
}

# cosign_tool: sets cosign_bin to a hash-checked cosign, downloaded once into the scratch
# directory. Called directly (not in $(...)), so the variable survives.
cosign_bin=""
cosign_tool() {
  if [[ -z "$cosign_bin" ]]; then
    fetch_verified \
      "https://github.com/sigstore/cosign/releases/download/v${COSIGN_VERSION}/cosign-linux-amd64" \
      "$COSIGN_SHA256" "$work/cosign"
    chmod 0700 -- "$work/cosign"
    cosign_bin="$work/cosign"
  fi
}

# verify_bundle FILE BUNDLE_URL SIGNER: require FILE to carry a valid Sigstore signature
# by SIGNER (the certificate's exact identity) from SIGSTORE_ISSUER.
verify_bundle() {
  local file=$1 url=$2 signer=$3 bundle
  bundle="$work/$(basename -- "$file").sigstore.json"
  curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL --retry 3 \
    -o "$bundle" -- "$url"
  # SECURITY: signature gate. cosign checks the certificate chain to the Sigstore root,
  # the signer identity and issuer, the signature over FILE and the transparency-log
  # inclusion; any failure exits non-zero and set -e stops before unpacking (CWE-345).
  cosign_tool
  "$cosign_bin" verify-blob --bundle "$bundle" \
    --certificate-identity "$signer" --certificate-oidc-issuer "$SIGSTORE_ISSUER" \
    -- "$file" >/dev/null 2>"$work/cosign.log" || {
      echo "error: signature check failed for $(basename -- "$file")" >&2
      cat -- "$work/cosign.log" >&2
      exit 1
    }
  echo "signature verified: $(basename -- "$file") signed by $signer"
}

for tool in "$@"; do
  case "$tool" in
    gitleaks)
      archive="$work/gitleaks.tar.gz"
      fetch_verified \
        "https://github.com/gitleaks/gitleaks/releases/download/v${GITLEAKS_VERSION}/gitleaks_${GITLEAKS_VERSION}_linux_x64.tar.gz" \
        "$GITLEAKS_SHA256" "$archive"
      # SECURITY: extract only the named member (no README/LICENSE, no traversal).
      tar -xzf "$archive" -C "$work" gitleaks
      ;;
    trivy)
      archive="$work/trivy.tar.gz"
      fetch_verified \
        "https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}/trivy_${TRIVY_VERSION}_Linux-64bit.tar.gz" \
        "$TRIVY_SHA256" "$archive"
      verify_bundle "$archive" \
        "https://github.com/aquasecurity/trivy/releases/download/v${TRIVY_VERSION}/trivy_${TRIVY_VERSION}_Linux-64bit.tar.gz.sigstore.json" \
        "$TRIVY_SIGNER"
      tar -xzf "$archive" -C "$work" trivy
      ;;
    *)
      echo "error: unknown tool '$tool'" >&2
      usage
      ;;
  esac
  install -m 0755 -- "$work/$tool" "$dest/$tool"
  echo "installed $tool to $dest/$tool"
done
