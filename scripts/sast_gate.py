#!/usr/bin/env python3
"""SAST gate: compare high-severity findings of Bandit, gosec and Semgrep with a reviewed baseline.

Purpose: the enterprise-release outline lists "SAST in the pipeline" as missing (CI ran only trivy, gitleaks and
dependency audits). The CI job ``sast`` (.github/workflows/ci-cd.yml) runs the three scanners and then this script.
A finding that is high severity and not in the baseline fails the job; every baseline entry was reviewed by a person
and carries the reason it is accepted. Lower-severity findings are only reported (the scanners' JSON reports are
uploaded as a CI artifact). Full reference: docs/commands/sast-gate.md; the baseline file: docs/files/sast-baseline.md.

Usage:
    python3 scripts/sast_gate.py check [--bandit FILE] [--gosec FILE]... [--semgrep FILE] [--baseline FILE]
                                       [--root DIR] [--out FILE]
    python3 scripts/sast_gate.py baseline [same report options] --reason TEXT --by TEXT   # print new entries

What counts as high severity (the gate):
    Bandit   issue_severity HIGH and issue_confidence MEDIUM or HIGH
    gosec    severity HIGH and confidence MEDIUM or HIGH
    Semgrep  severity ERROR

Fingerprint: tool, rule id, file (relative to the repository, forward slashes) and the SHA-256 of the flagged source
line with surrounding whitespace removed. Line numbers are left out, so an edit elsewhere in the file does not change
the fingerprint, while an edit of the flagged line itself makes it a new finding that needs a fresh review.

Inputs and trust boundaries: the scanners' JSON reports and the baseline are repository or CI files, but they are
parsed as untrusted data: size-capped (CWE-400), type-checked field by field (CWE-20), paths outside the repository
are refused rather than read (CWE-22), and only rule ids, paths, line numbers and hashes are printed, never the
source text itself (keeps secrets a scanner flags out of CI logs, CWE-532).

Exit codes: 0 no new high finding; 1 new high findings (listed); 2 bad usage or an unreadable report or baseline.
Dependencies: Python standard library only (no new package, CLAUDE.md section 2).
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import sys
from pathlib import Path

MAX_REPORT_BYTES = 64 << 20  # SECURITY: cap on one report or the baseline (CWE-400)
MAX_LINE_BYTES = 4096


class GateError(Exception):
    """A report or the baseline could not be used; exit 2."""


def load_json(path: str) -> object:
    """Read a JSON file with a size cap. Raises GateError."""
    try:
        size = os.path.getsize(path)
        if size > MAX_REPORT_BYTES:
            raise GateError(f"{path}: larger than {MAX_REPORT_BYTES} bytes")
        with open(path, encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError) as e:
        raise GateError(f"{path}: {e.__class__.__name__}") from None


def rel_path(root: Path, raw: object) -> str | None:
    """Repository-relative POSIX path of a scanner's file field, or None when it lies outside the repository.

    Security: resolves the path and refuses anything outside ``root`` (CWE-22), so a crafted report cannot make the
    gate read another file.
    """
    if not isinstance(raw, str) or not raw or len(raw) > 1024:
        return None
    p = Path(raw.replace("\\", "/"))
    full = (p if p.is_absolute() else root / p).resolve()
    try:
        return full.relative_to(root).as_posix()
    except ValueError:
        return None


def line_hash(root: Path, rel: str, line: object) -> str:
    """SHA-256 (first 16 hex) of the stripped source line, or of "" when it cannot be read."""
    text = ""
    if isinstance(line, int) and line > 0:
        try:
            with open(root / rel, encoding="utf-8", errors="replace") as f:
                for i, l in enumerate(f, 1):
                    if i == line:
                        text = l[:MAX_LINE_BYTES].strip()
                        break
        except OSError:
            pass
    return hashlib.sha256(text.encode("utf-8")).hexdigest()[:16]


def finding(tool: str, rule: object, rel: str, line: object, root: Path) -> dict:
    return {"tool": tool, "rule": str(rule)[:200], "file": rel, "line": line if isinstance(line, int) else 0,
            "line_sha256": line_hash(root, rel, line)}


def from_bandit(data: object, root: Path) -> list[dict]:
    out = []
    for r in (data.get("results") if isinstance(data, dict) else None) or []:
        if not isinstance(r, dict):
            continue
        if r.get("issue_severity") == "HIGH" and r.get("issue_confidence") in ("MEDIUM", "HIGH"):
            rel = rel_path(root, r.get("filename"))
            if rel:
                out.append(finding("bandit", r.get("test_id"), rel, r.get("line_number"), root))
    return out


def from_gosec(data: object, root: Path) -> list[dict]:
    out = []
    for r in (data.get("Issues") if isinstance(data, dict) else None) or []:
        if not isinstance(r, dict):
            continue
        if r.get("severity") == "HIGH" and r.get("confidence") in ("MEDIUM", "HIGH"):
            rel = rel_path(root, r.get("file"))
            try:
                line = int(str(r.get("line", "0")).split("-")[0])
            except ValueError:
                line = 0
            if rel:
                out.append(finding("gosec", r.get("rule_id"), rel, line, root))
    return out


def from_semgrep(data: object, root: Path) -> list[dict]:
    out = []
    for r in (data.get("results") if isinstance(data, dict) else None) or []:
        if not isinstance(r, dict) or not isinstance(r.get("extra"), dict):
            continue
        if r["extra"].get("severity") == "ERROR":
            rel = rel_path(root, r.get("path"))
            start = r.get("start") if isinstance(r.get("start"), dict) else {}
            if rel:
                out.append(finding("semgrep", r.get("check_id"), rel, start.get("line"), root))
    return out


def key(f: dict) -> tuple:
    return (f["tool"], f["rule"], f["file"], f["line_sha256"])


def collect(a, root: Path) -> list[dict]:
    found = []
    if a.bandit:
        found += from_bandit(load_json(a.bandit), root)
    for g in a.gosec or []:
        found += from_gosec(load_json(g), root)
    if a.semgrep:
        found += from_semgrep(load_json(a.semgrep), root)
    if not (a.bandit or a.gosec or a.semgrep):
        raise GateError("give at least one report (--bandit, --gosec, --semgrep)")
    return found


def load_baseline(path: str) -> list[dict]:
    if not os.path.exists(path):
        return []
    data = load_json(path)
    entries = data.get("entries") if isinstance(data, dict) else None
    if not isinstance(entries, list):
        raise GateError(f"{path}: no 'entries' list")
    for e in entries:
        # SECURITY: every accepted finding must say why and who reviewed it (docs/files/sast-baseline.md).
        if not (isinstance(e, dict) and all(isinstance(e.get(k), str) and e.get(k) for k in
                                            ("tool", "rule", "file", "line_sha256", "reason", "reviewed_by", "date"))):
            raise GateError(f"{path}: an entry lacks tool, rule, file, line_sha256, reason, reviewed_by or date")
    return entries


def main() -> int:
    ap = argparse.ArgumentParser(description="Compare high-severity SAST findings with the reviewed baseline.")
    ap.add_argument("command", choices=("check", "baseline"))
    ap.add_argument("--bandit")
    ap.add_argument("--gosec", action="append")
    ap.add_argument("--semgrep")
    ap.add_argument("--baseline", default=".sast-baseline.json")
    ap.add_argument("--root", default=str(Path(__file__).resolve().parents[1]))
    ap.add_argument("--out", help="write the comparison as JSON")
    ap.add_argument("--reason", default="", help="baseline: the reviewed reason for the printed entries")
    ap.add_argument("--by", default="", help="baseline: who reviewed them (a task or thread, not a person's name)")
    ap.add_argument("--date", default="", help="baseline: review date YYYY-MM-DD")
    a = ap.parse_args()
    root = Path(a.root).resolve()
    try:
        found = collect(a, root)
        base = load_baseline(a.baseline)
    except GateError as e:
        print("error: " + str(e), file=sys.stderr)
        return 2
    known = {key(e) for e in base}
    new = [f for f in found if key(f) not in known]
    seen = {key(f) for f in found}
    gone = [e for e in base if key(e) not in seen and e["tool"] in
            ({"bandit"} if a.bandit else set()) | ({"gosec"} if a.gosec else set()) | ({"semgrep"} if a.semgrep else set())]

    if a.command == "baseline":
        if not (a.reason and a.by and a.date):
            print("baseline needs --reason, --by and --date", file=sys.stderr)
            return 2
        print(json.dumps([dict(f, reason=a.reason, reviewed_by=a.by, date=a.date) for f in new], indent=2))
        return 0

    print(f"high-severity findings: {len(found)}  in baseline: {len(found) - len(new)}  new: {len(new)}  "
          f"baseline entries no longer found: {len(gone)}")
    for f in sorted(new, key=lambda x: (x["file"], x["line"])):
        print(f"NEW {f['tool']} {f['rule']} {f['file']}:{f['line']} (line sha256 {f['line_sha256']})")
    for e in gone:
        print(f"FIXED or moved (remove from the baseline): {e['tool']} {e['rule']} {e['file']}")
    if a.out:
        with open(a.out, "w", encoding="utf-8") as f:
            json.dump({"found": found, "new": new, "gone": gone}, f, indent=2)
    if new:
        print("SAST gate: FAIL. Fix each new finding, or review it and add it to the baseline with its reason "
              "(docs/files/sast-baseline.md).")
        return 1
    print("SAST gate: PASS")
    return 0


if __name__ == "__main__":
    sys.exit(main())
