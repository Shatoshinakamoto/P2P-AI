# RS-5: full-history secret scan of the public repositories (2026-12-05)

**Why.** MASTER-TODO RS-5 asked for a history and secrets scan "before P2P-AI goes public". Both P2P-AI and
P2P-AI-IDE are already public, so anything ever committed is readable by anyone; this scan finds what is there so it
can be rotated (NIST SP 800-53 IA-5(7), SC-28; CWE-312, CWE-540, CWE-798).

**How.** Full, non-shallow clones (the working clones in the cloud are shallow and would miss history). gitleaks 8.30.1
in `git` mode with `--redact`: P2P-AI with its own `.gitleaks.toml` (2,143 commits reachable from `main`),
P2P-AI-IDE with the default rules (159 commits). Every finding was read in context by hand; no secret value is
written here or in the archived run. Evidence: [`HistoryTest/runs/2026-12-05_152441Z_security-scan_3a59857`](../../HistoryTest/runs/2026-12-05_152441Z_security-scan_3a59857/RUN.md).

## Results

| Id | Repo | Where (first commit) | What it is | Severity | Status |
|---|---|---|---|---|---|
| HS-01 | P2P-AI | `.env` (3a6d2fd0, 2026-11-03) | Development gateway and web admin keys committed in a `.env` file | High when committed | Done: rotated on the maintainer's PC 2026-11-17 (MASTER-TODO "Where we are"); the values in history are dead |
| HS-02 | P2P-AI | `HistoryTest/runs/2026-11-10_003128Z_release_bc04073/logs/b2/b2-fed-*.log` (23c84899, 2026-11-11) | `FED_HUB_KEY` admin keys of the throwaway federation hubs that the PC batch test started in its own Compose projects; redacted in today's files but present in that commit | Low (test-only hubs, torn down after the run) | Open: maintainer to confirm no long-lived hub reused these keys; if one did, rotate it |
| HS-03 | P2P-AI | `P2P-AI-Private-main.zip` (bcbec64c) | Private master gateway source in the public repo; no secrets inside (audit AUD-P2P-06) | High (confidentiality of private code) | Open: waiting for the maintainer's decision |
| HS-04 | P2P-AI | `pins-trivy-bridge.json` in a 2026-11-10 scan run | `GPG_KEY` = the public signing-key fingerprint baked into the upstream Python image | None (public value) | Done: false positive |
| HS-05 | P2P-AI | 60+ hits in `*_test.go`, `tests/`, `test_*.py`, fixtures, docs examples and the generated `DOCUMENTATION.md` | Fixed test keys (`test-key-...`, `AKIA...EXAMPLE`-style), placeholders, the public TLS test pair | None | Done: false positives (already allow-listed for the working tree) |
| HS-06 | P2P-AI-IDE | 9 hits in `core/tests/vectors`, `vscode-extension/tests`, `core/src/store.rs` | Test keys (`test-key-0123456789`, `sk-abcdefgh1234`) and a path-traversal test string | None | Done: false positives |

## Open findings

- [ ] HS-02 Confirm the 2026-11-10 federation test hubs were throwaway; rotate any hub that reused those keys
- [ ] HS-03 Decide on `P2P-AI-Private-main.zip` (same as AUD-P2P-06)
- [x] HS-01 Dev `.env` keys of 2026-11-03 rotated (2026-11-17)
- [x] HS-04 / HS-05 / HS-06 triaged as false positives

## Recommendations

- Keep `gitleaks protect --staged` as a pre-commit hook (CLAUDE.md section 3) so new secrets never reach history.
- History rewriting is **not** recommended for HS-01/HS-02: the values are rotated or throwaway, and a rewrite breaks
  every clone. HS-03 is the maintainer's call (decision card in the roadmap thread).

## Verify with

```sh
git clone https://github.com/Shatoshinakamoto/P2P-AI.git && cd P2P-AI
gitleaks git --config .gitleaks.toml --redact .
```
