# `.gitleaks.toml` (secret-scanner allowlist)

## What it is
The configuration for gitleaks, the secret scanner. It lives at the repository root and is read by the CI `secret-scan` job (`gitleaks git --config .gitleaks.toml`) and by anyone running gitleaks locally. It extends the upstream default rule set (`[extend] useDefault = true`), so every built-in rule stays active. The only thing this file adds is an allowlist.

## Format
TOML. The keys used:
```toml
[extend]
useDefault = true            # keep all upstream gitleaks rules

[allowlist]
description = "why these are safe"
paths = ['''regex-for-a-file-path''']        # files never reported
# regexes = ['''regex-for-a-value''']         # matched secrets never reported (not used)
# commits = ['commit-sha']                    # whole commits skipped (not used)
```
Path entries are Go regular expressions matched against the repo-relative path. Anchor and escape them (`\.`) so they cover exactly one file.

## Entries
| Entry | Why it is there | Requested by | Date added |
|---|---|---|---|
| `paths`: `decentralized/gateway-core/tests/fixtures/tls-test-key\.pem` | Deliberately public, self-signed TLS key used only by the gateway-core TLS test (moved from `P2P-AI-Gateways/Rust/tests/fixtures/` on 2026-11-17 when the Rust gateway was removed, ADR-030). It is never referenced by any config, `.env.example` or runtime code path. | Release-gate hardening for the Rust gateway TLS tests (commit 765c775) | 2026-11-01 (documented here 2026-11-02) |

## Changing it safely
1. Prefer fixing the source. Use an obviously fake value in tests (for example `example-not-a-secret`), or generate fixtures at test time as `runtime/tests/test_mtls.cpp` and `P2P-AI-Nodes/CPP/tests/tls.cpp` do.
2. If an entry is truly needed, make it as narrow as possible: one anchored file path, or one value regex. Never use a directory wildcard such as `tests/.*` or a broad value regex.
3. Add a row to the table above with the reason, the requester and the date. Add a `docs/SECURITY-LOG.md` entry of type "accepted risk".
4. A maintainer other than the author approves the change in review.
5. If the finding was a real credential, **rotate it first**. An allowlist entry never makes a leaked secret safe, and the old commit stays in history.

## Risks of misconfiguring it
* An over-broad path or regex hides real secrets in the matched files. This is the main risk.
* Setting `useDefault = false`, or removing `[extend]`, silently drops the upstream rules.
* An allowlisted `commits` entry hides every secret in that commit, now and later. Avoid it.
