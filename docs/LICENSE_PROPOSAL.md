# Open-source license decision (R-017)

**Decision (2026-11-02): Apache License 2.0, copyright holder Johnathan Edward Brown**, chosen by the project owner. `LICENSE` (verbatim text from apache.org), `NOTICE`, and `license = "Apache-2.0"` in every `Cargo.toml` / `package.json` were added. The rest of this page is the original proposal, kept for history.

**Original status:** no license had been chosen. The repository is currently private and has no license metadata (GitHub API `license: null`, checked 2026-11-01). Without a license, all rights are reserved and nobody else may legally use, modify or redistribute the code. Only the copyright holder(s) can pick one.

## Options (owner decides)

| License | Fit | Notes |
|---|---|---|
| **Apache-2.0** (suggested default) | Permissive, explicit patent grant and patent-retaliation clause, widely accepted by enterprises | Good for a multi-language networking project with third-party contributors; requires NOTICE/attribution; compatible with MIT/BSD deps and (one-way) with GPL-3.0 |
| MIT | Simplest permissive | No patent grant |
| AGPL-3.0 | Strong copyleft that also covers network use | Relevant for a hosted gateway/web service; deters closed forks; restrictive for adopters |
| MPL-2.0 | File-level copyleft | Middle ground |

## Prerequisites before choosing

1. Confirm who holds copyright (individual, org, contributors) and whether contributions (including AI-generated) need a CLA or DCO.
2. Check that dependency licenses are compatible. Generate the inventory with the SBOM job (`security-scans` in `.github/workflows/ci-cd.yml`) and review copyleft or unknown entries. Known inputs: llama.cpp (MIT), Go/Rust/npm/Python deps (mostly MIT/Apache-2.0/BSD; not yet audited per package).
3. Check the licence of any model weights used in demos (e.g. the optional GGUF smoke-test model) — model licences are separate from code licences and must not be implied by the code licence.

## Once decided

Add `LICENSE` (verbatim text), `NOTICE` if Apache-2.0, SPDX headers/`license` fields in `package.json`, `Cargo.toml`, `pyproject`/`setup`, and update R-017 and `docs/production-readiness.md`.
