# `scripts/license_policy.py`: reference rules for license-aware routing

**Purpose.** This script is the executable specification of license-aware routing
([brainstorm/14](../brainstorm/20-license-aware-routing.md), ADR-056). It does four things:
- records each catalog model's license as a bit mask of restrictions, with a source link;
- turns a project's policy into a forbidden mask. The policy is made of the project's SPDX license, how the work is
  used, and the license groups the user ticked;
- decides which models, and which multi-stage jobs, a request may reach;
- detects a project's license from its files.

It also generates the golden tables in [license-matrix.md](../brainstorm/license-matrix.md), which the proposed Go
gateway code must reproduce.

The script was added 2026-12-04 (Pass 10). It is a test and design tool only, and is not shipped in an image or
package. **It is not legal advice.** The facts table records what license texts say, and maintainers must review it.

It is not the same tool as [licence-review](licence-review.md), which checks the licenses of the project's own
*dependencies* (R-017). Both read SPDX expressions the same way: `OR` takes the better option, `AND` the worse.

**Synopsis.**

```
python3 -I scripts/license_policy.py COMMAND [DIR] [--templates DIR] [--repo DIR] [--out FILE]
```

**Privileges.** None. There is no network access and no subprocess. Files are read only by `detect`, by `--templates`
and by `--repo`. A file is written only with `--out`.

## Commands

| Command | Uses | Prints |
|---|---|---|
| `models` | — | The model license table: SPDX id or `LicenseRef-*`, group, restriction bits, whether the text was read in Pass 10, and the source |
| `matrix` | — | Presets × models (allowed, or refused with reasons), then multi-stage jobs where every stage must pass |
| `detect DIR` | `--templates` (optional) | License signals in `DIR` (manifests, SPDX headers, LICENSE text) and one decision. Conflicting signals or none at all give `proprietary` plus "ask the user" |
| `separation` | `--templates` (required) | The 10 most similar template pairs (word-set and bigram Dice), and a self-test that classifies every template against all of them |
| `capacity` | — | Share of models each preset may use, and the M/M/1 wait per service time at ρ 0.5 and 0.7 |
| `report` | `--templates`, `--repo` (optional) | Everything as one Markdown page |
| `facts` | `--out` (optional) | The gateway licence facts file (JSON) for `GATEWAY_MODEL_LICENCES_FILE`; `deploy/model-licenses.json` is generated with `facts --out deploy/model-licenses.json`. Licences with no Go registry id are left out, so those models stay unknown ([configuration/model-licenses.md](../configuration/model-licenses.md)) |

Regenerate the golden page with a checkout of `github/choosealicense.com`:

```
git clone --depth 1 https://github.com/github/choosealicense.com /tmp/cal
python3 -I scripts/license_policy.py report --templates /tmp/cal/_licenses --repo . --out docs/brainstorm/license-matrix.md
python3 -I scripts/test_license_policy.py
```

## Options

| Flag | Type | Default | Effect |
|---|---|---|---|
| `DIR` | path | none | Project directory for `detect`. Only top-level files with fixed names are read |
| `--templates` | path | none | choosealicense.com `_licenses` directory: at most 200 `.txt` files, each at most 256 KiB |
| `--repo` | path | none | Also detect this directory's license in `report` |
| `--out` | path | none | Write the output there instead of stdout |

The model table (`MODELS`), the restriction bits (`BITS`), the project rules (`PROJECT_LICENSES`, from
choosealicense.com `rules.yml` tags), the phrase rules (`PHRASES`), `THRESHOLD` (98) and `MARGIN` (2) are constants
at the top of the script. Change them there, then regenerate the matrix and rerun the tests (25 tests).

## Security

- Standard library only, with no network, no `subprocess` and no `eval` (NIST SI-10, CM-7; SSDF PW.4).
- `detect` treats project files as untrusted text:
  - only top-level files with fixed names are read;
  - `lstat` refuses symlinks and special files (CWE-59, CWE-22);
  - each file is at most 256 KiB (CWE-400);
  - parsing is linear, and the two regular expressions are anchored and bounded (CWE-1333).
- The LICENSE text is never printed. Only the SPDX id is (data minimisation).
- SPDX expressions are limited to 256 characters and 32 tokens, so the recursive parser has a bounded depth
  (CWE-674). Anything malformed raises `SPDXError` (CWE-20).
- `--out` is written with a plain `open()`. The path is the operator's own choice. Do not run the script with
  elevated rights.

## Environment variables, exit codes

The script reads no environment variables. It exits 0 on success and 2 on a usage error.
