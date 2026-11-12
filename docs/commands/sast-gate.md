# `scripts/sast_gate.py` - SAST gate (Bandit, gosec, Semgrep)

## Purpose

Static analysis of the project's own code, as NIST SP 800-218 PW.7.2 and SP 800-53 SA-11(1) ask. The CI job `sast`
(`.github/workflows/ci-cd.yml`) runs three scanners, and this script decides: a **high-severity finding that the
reviewed baseline does not accept fails the job**. Lower severities are reported only, in the uploaded `sast-reports`
artifact. The baseline file is described in [files/sast-baseline.md](../files/sast-baseline.md).

```
python3 scripts/sast_gate.py check    [--bandit FILE] [--gosec FILE]... [--semgrep FILE] [--baseline FILE] [--root DIR] [--out FILE]
python3 scripts/sast_gate.py baseline [same report options] --reason TEXT --by TEXT --date YYYY-MM-DD
```

**Privileges.** An ordinary user; it only reads files. No network.

## How it works

| Scanner | Version (CI) | What it covers | Counted as high severity |
|---|---|---|---|
| Bandit | 1.9.4 | Python: nodes, gateways, NodeBridge, conformance runner, `scripts/`, `deploy/` (tests excluded) | `issue_severity` HIGH with confidence MEDIUM or HIGH |
| gosec | v2.30.0 | Both Go modules (`P2P-AI-Gateways/Go`, `P2P-AI-Nodes/Go`) | `severity` HIGH with confidence MEDIUM or HIGH |
| Semgrep | 1.184.0, rules `p/default` | All languages (tests, `HistoryTest`, `node_modules` excluded) | `severity` ERROR |

Each high finding gets a fingerprint: tool, rule, file and the SHA-256 of the flagged source line with spaces trimmed.
Line numbers are left out, so code moving in the file keeps the fingerprint; editing the flagged line makes it new and
it needs a fresh review. `check` prints every new finding and every baseline entry no longer found (fixed or moved).

## Options

| Option | Type, default | What it does |
|---|---|---|
| `check` / `baseline` | command | `check` compares; `baseline` prints new findings as baseline entries with the given reason (it writes nothing). |
| `--bandit` | file | Bandit JSON report (`bandit -f json`). |
| `--gosec` | file, repeatable | gosec JSON report, one per module (and per target OS). |
| `--semgrep` | file | Semgrep JSON report. |
| `--baseline` | file, `.sast-baseline.json` | The reviewed baseline. |
| `--root` | folder, the repository | Paths in reports are made relative to it; paths outside it are ignored (CWE-22). |
| `--out` | file | Comparison as JSON (`found`, `new`, `gone`). |
| `--reason`, `--by`, `--date` | text | For `baseline`: the review reason, who reviewed (a task or thread, never a person's name), the date. All required. |

**Exit codes.** 0 no new high finding; 1 new high findings; 2 bad usage, an unreadable report, or a baseline entry
without `reason`, `reviewed_by` or `date`.

## How it is secure

* Reports and the baseline are parsed as untrusted data: 64 MiB cap (CWE-400), field types checked (CWE-20), report
  paths outside the repository ignored rather than read (CWE-22).
* Only rule ids, paths, line numbers and hashes are printed, never source text, so a secret a scanner flags is not
  repeated in the CI log (CWE-532).
* Scanner versions are exact (CWE-1357); gosec is checked against sum.golang.org. `TODO(security)`: hash-lock Bandit
  and Semgrep like `deploy/requirements/`.
* A baseline entry cannot be added without a reason and a reviewer (accepted-risk record, NIST CA-5, RA-7).

## Examples

```
# Basic: what CI does, after the scanners wrote their reports to sast-reports/.
python3 scripts/sast_gate.py check --bandit sast-reports/bandit.json \
    --gosec sast-reports/gosec-P2P-AI-Gateways.json --gosec sast-reports/gosec-P2P-AI-Nodes.json \
    --semgrep sast-reports/semgrep.json

# Common: run the scanners locally (Windows PC: Semgrep through Docker), then the gate.
bandit -r P2P-AI-Nodes/Python P2P-AI-Gateways/Python scripts deploy -x '*/tests/*,*/test_*.py' -f json -o b.json -q
(cd P2P-AI-Gateways/Go && gosec -quiet -fmt json -out ../../g1.json ./...)
(cd P2P-AI-Gateways/Go && GOOS=linux gosec -quiet -fmt json -out ../../g1-linux.json ./...)   # Linux-only files too
docker run --rm -v "$PWD:/src:ro" -w /src semgrep/semgrep:1.184.0 semgrep scan --config p/default --metrics off --json -o s.json
python3 scripts/sast_gate.py check --bandit b.json --gosec g1.json --gosec g1-linux.json --semgrep s.json

# Advanced: a new finding was reviewed and accepted; print its entry, then paste it into .sast-baseline.json.
python3 scripts/sast_gate.py baseline --gosec g1.json --reason "fixed argv, no shell" --by "Harden X thread" --date 2026-11-12
```

## Results

| Date | Run | Result |
|---|---|---|
| 2026-11-12 | [2026-11-12_071540Z_security-scan_8a51738](../../HistoryTest/runs/2026-11-12_071540Z_security-scan_8a51738/RUN.md) | First scan. 2 real findings fixed (workspace search followed symlinks, gosec G122; npm through cmd.exe, Bandit B602). The other 58 distinct high findings reviewed and baselined; gate PASS. Self-tests: [2026-11-12_071542Z_security-scan_8a51738](../../HistoryTest/runs/2026-11-12_071542Z_security-scan_8a51738/RUN.md) (7/7). |

## Limitations

* The CI job has not run on GitHub yet (Actions minutes are used up); it was checked by running the same commands on the
  PC.
* Rust, C++ and TypeScript are covered only by Semgrep's generic rules. Follow-ups: `cargo clippy -D warnings` with
  security lints, CodeQL for C++ and TypeScript.
* gosec analyses one target OS per run; CI runs it for Linux. Windows-only files were checked on the PC.
* A baseline accepts a finding at one line; it does not prove the code safe. Reviews are recorded in the baseline.

## Troubleshooting

| Message | Cause and fix |
|---|---|
| `NEW gosec G... file:line` | Fix it, or review it and add the entry printed by `baseline` with a real reason. |
| `FIXED or moved (remove from the baseline)` | The finding is gone, or its line changed. Remove the entry; if the line only changed, review it again. |
| `an entry lacks ... reason` | Every entry needs `reason`, `reviewed_by` and `date`. |
| Many `NEW` lines for `*_linux.go` | The baseline was made from a Windows-only gosec run; add a `GOOS=linux` run. |
