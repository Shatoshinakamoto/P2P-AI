# `scripts/ci-install-scanners.sh`

## Purpose
Installs the exact gitleaks and trivy releases used by CI. Each archive is checked against a SHA-256 hash pinned in the script before it is unpacked. Since 2026-11-23 the trivy archive must also carry a valid Sigstore signature from trivy's own release workflow for that exact tag (checked with a hash-pinned cosign). Used by the `secret-scan`, `security-scans`, `component-stack` and `build-images` CI jobs. Developers can also run it.

## Synopsis
```
scripts/ci-install-scanners.sh DEST_DIR {gitleaks|trivy}...
```

## Privileges
Runs as an ordinary user. It needs write access to `DEST_DIR` and network access to `github.com` over HTTPS; for trivy, cosign also reads the Sigstore trust root (`tuf-repo-cdn.sigstore.dev`) over HTTPS. It never uses `sudo`, never edits `PATH`, and never writes outside `DEST_DIR` and a private `mktemp -d` directory, which is removed on exit.

## Arguments
| Argument | Type | Default | Allowed values | Description |
|---|---|---|---|---|
| `DEST_DIR` | path | required | any writable directory; created if missing | Where the binaries are installed (mode 0755). |
| tool names | one or more words | required | `gitleaks`, `trivy` | Which scanners to install. Every name is validated before anything is downloaded. |

The script has no flags. Versions and hashes are constants in the script, so they change only through a reviewed commit:

| Constant | Current value | Meaning |
|---|---|---|
| `GITLEAKS_VERSION` / `GITLEAKS_SHA256` | `8.30.1` / `551f6fc8…f2470eb` | `gitleaks_8.30.1_linux_x64.tar.gz` |
| `TRIVY_VERSION` / `TRIVY_SHA256` | `0.76.1` / `c7cbe313…c39d9c0` | `trivy_0.76.1_Linux-64bit.tar.gz` |
| `COSIGN_VERSION` / `COSIGN_SHA256` | `3.1.3` / `4629c757…efc7f71` | `cosign-linux-amd64`, used only to check trivy's signature (added 2026-11-23; the same release as the cosign image in `scripts/release.py`) |
| `TRIVY_SIGNER` | `https://github.com/aquasecurity/trivy/.github/workflows/reusable-release.yaml@refs/tags/v${TRIVY_VERSION}` | the only certificate identity accepted on the trivy bundle (exact match, no regular expression) |
| `SIGSTORE_ISSUER` | `https://token.actions.githubusercontent.com` | the OIDC issuer the signing certificate must name |

## Environment variables
None are read. `RUNNER_TEMP` is used only by the CI steps that call the script, as `DEST_DIR`.

## Exit codes
| Code | Meaning |
|---|---|
| 0 | All requested tools installed. |
| 1 | A download failed, a hash did not match, or trivy's signature did not verify. Nothing was installed for that tool. |
| 2 | Usage error: missing arguments, an unknown tool name, or an unsupported platform (only Linux x86_64 is supported). |

## Output
One `installed <tool> to <path>` line per tool on stdout, and for trivy first a `signature verified: … signed by …` line. Errors go to stderr.

## Security notes
* Integrity: a pinned SHA-256 for each archive (`sha256sum -c`) defends against re-tagged or tampered release assets (CWE-494, SLSA, NIST SP 800-161).
* Transport: `curl --proto '=https' --proto-redir '=https' --tlsv1.2 -f` blocks any downgrade to HTTP, including on redirects (CWE-319, CWE-757). Never add `-k` or `--insecure`.
* Provenance (trivy, 2026-11-23): `cosign verify-blob --bundle` checks the Fulcio certificate chain to the Sigstore root, the exact signer identity and issuer, the signature over the archive and its Rekor inclusion, before anything is unpacked (CWE-345, SLSA build provenance, NIST SP 800-218 PS.2). gitleaks publishes no signature, so it stays hash-pinned only.
* Extraction: only the named binary member is extracted (CWE-22).
* Fail closed: `set -euo pipefail`, and the script refuses platforms whose asset hash is not pinned.

## Third-party commands used
| Command | Flags used | Notes |
|---|---|---|
| `curl` | `--proto '=https'`, `--proto-redir '=https'`, `--tlsv1.2`, `-f` (fail on HTTP error), `-s` / `-S` (quiet, but show errors), `-L` (follow redirects to the release CDN, HTTPS only), `--retry 3`, `-o FILE` | Dangerous flags that must not be added: `-k`/`--insecure`, `--proto-default http`. Docs: https://curl.se/docs/manpage.html |
| `sha256sum` | `-c` (check), `--quiet` | https://man7.org/linux/man-pages/man1/sha256sum.1.html |
| `tar` | `-x -z -f ARCHIVE -C DIR MEMBER` | Extracting a named member only. https://www.gnu.org/software/tar/manual/ |
| `install` | `-m 0755` | https://man7.org/linux/man-pages/man1/install.1.html |
| `cosign` | `verify-blob`, `--bundle FILE` (Sigstore bundle with certificate, signature and transparency-log entry), `--certificate-identity` (exact signer), `--certificate-oidc-issuer` | Do not replace `--certificate-identity` with `--certificate-identity-regexp`, and never add `--insecure-ignore-tlog` or `--insecure-ignore-sct`. Docs: https://docs.sigstore.dev/cosign/verifying/verify/ |

## Examples
```bash
# Basic: install both scanners into a user directory and use them
scripts/ci-install-scanners.sh "$HOME/.local/p2p-scanners" gitleaks trivy
"$HOME/.local/p2p-scanners/gitleaks" git --config .gitleaks.toml --redact --verbose .

# CI usage (what the workflow does)
scripts/ci-install-scanners.sh "$RUNNER_TEMP/scanners" trivy
"$RUNNER_TEMP/scanners/trivy" config --severity HIGH,CRITICAL --exit-code 1 .

# Advanced: scan a locally built image with the pinned trivy
docker compose -f deploy/compose.yml build gateway
"$HOME/.local/p2p-scanners/trivy" image --severity HIGH,CRITICAL --ignore-unfixed p2p-ai/gateway:dev
```

## Updating a scanner
1. Pick the new release and download its `*_checksums.txt` from the official release page.
2. Copy the line for the Linux x86_64 `.tar.gz` into the `*_SHA256` constant, and set the matching `*_VERSION`.
3. Read the release notes for CLI changes (gitleaks `git` subcommand flags, trivy `image` and `config` flags).
4. Add a `docs/SECURITY-LOG.md` entry and update the table above and [features/ci-security-scanning.md](../features/ci-security-scanning.md).
