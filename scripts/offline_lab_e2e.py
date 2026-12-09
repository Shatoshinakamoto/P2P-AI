#!/usr/bin/env python3
"""End-to-end check of the offline security lab's native engine and its fail-closed guard (ADR-063).

Purpose
    Exercise the parts of the offline security lab that run without a container stack, so the check is
    reproducible in the cloud and on a developer machine:
      1. positive: the native engine (`p2plab scan`) finds planted issues in a throw-away target, writes
         findings.json / findings.sarif (SARIF 2.1.0) / report.md, and REDACTS a planted secret in the human
         report (CWE-532);
      2. negative: `p2psandbox` with P2P_SANDBOX_OFFLINE_LAB=on refuses to start in this environment (which has a
         network and is not a locked-down no-network PID-1 container), proving the no-network guard fails closed.

    The full gateway -> node -> lab-runner container path, and the egress canaries on a real no-network container,
    are covered by the Go unit tests (internal/sandbox/lab_linux_test.go, internal/node/lab_broker_test.go,
    internal/lab, internal/gateway/labs_test.go) and by a container run of the lab image; this script is the
    engine + guard integration slice.

Security
    Standard library only; no network; -I safe. The fixture is written into a fresh temp dir and removed; the
    planted "secret" is a fake value, never a real credential (CWE-532, CWE-798). Run code only from this repo.

Usage
    python3 -I scripts/offline_lab_e2e.py [--keep]
Exit codes: 0 all checks passed, 1 a check failed, 2 setup/usage error.
"""
from __future__ import annotations

import argparse
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
NODES = ROOT / "P2P-AI-Nodes" / "Go"

# A fake AWS-style key: shape only, not a real credential (CWE-798, CWE-532 test data).
FAKE_SECRET = "AKIAIOSFODNN7EXAMPLE"

FIXTURES = {
    # Python: eval of untrusted input, a weak hash, and a hard-coded secret.
    "app.py": (
        "import hashlib\n"
        "def run(x):\n"
        "    return eval(x)  # planted: dynamic eval (CWE-95)\n"
        "def digest(b):\n"
        "    return hashlib.md5(b).hexdigest()  # planted: weak hash (CWE-327)\n"
        f"AWS_KEY = '{FAKE_SECRET}'  # planted: hard-coded secret (CWE-798)\n"
    ),
    # Go: TLS verification disabled.
    "net.go": (
        "package main\n"
        "import \"crypto/tls\"\n"
        "func cfg() *tls.Config { return &tls.Config{InsecureSkipVerify: true} }\n"
    ),
}


def run(cmd, **kw):
    return subprocess.run(cmd, cwd=kw.pop("cwd", ROOT), capture_output=True, text=True, timeout=600, **kw)


def build(tmp: pathlib.Path) -> tuple[pathlib.Path, pathlib.Path]:
    bindir = tmp / "bin"
    bindir.mkdir()
    env = {**os.environ, "CGO_ENABLED": "0", "GOFLAGS": "-trimpath"}
    for name, pkg in (("p2plab", "./cmd/p2plab"), ("p2psandbox", "./cmd/p2psandbox")):
        r = subprocess.run(["go", "build", "-o", str(bindir / name), pkg],
                           cwd=NODES, env=env, capture_output=True, text=True, timeout=600)
        if r.returncode != 0:
            print(f"build {name} failed:\n{r.stderr}", file=sys.stderr)
            sys.exit(2)
    return bindir / "p2plab", bindir / "p2psandbox"


def check_native_engine(p2plab: pathlib.Path, tmp: pathlib.Path) -> list[str]:
    fails: list[str] = []
    target = tmp / "proj"
    target.mkdir()
    for name, body in FIXTURES.items():
        (target / name).write_text(body, encoding="utf-8")
    out = tmp / "out"
    # The driver scans its working directory (P2P_LAB_TARGET is a clean RELATIVE subpath, default the workspace
    # root). Run with the target as the working directory and let P2P_LAB_TARGET default. P2P_LAB_OUT is absolute.
    env = {**os.environ, "P2P_LAB_OUT": str(out),
           # No broker: the model-triage step is skipped (it is optional).
           "P2P_LAB_INFER_SOCKET": ""}
    env.pop("P2P_LAB_TARGET", None)
    r = subprocess.run([str(p2plab), "scan"], cwd=str(target), env=env, capture_output=True, text=True, timeout=300)
    if r.returncode != 0:
        fails.append(f"p2plab scan exited {r.returncode}: {r.stderr.strip()}")
        return fails

    fj, fs, md = out / "findings.json", out / "findings.sarif", out / "report.md"
    for f in (fj, fs, md):
        if not f.exists():
            fails.append(f"missing report file {f.name}")
    if fails:
        return fails

    findings = json.loads(fj.read_text(encoding="utf-8"))
    items = findings if isinstance(findings, list) else findings.get("findings", [])
    blob = json.dumps(items).lower()
    for want in ("eval", "md5", "insecureskipverify"):
        if want not in blob:
            fails.append(f"native engine did not flag '{want}' (findings: {len(items)})")

    sarif = json.loads(fs.read_text(encoding="utf-8"))
    if sarif.get("version") != "2.1.0" or not sarif.get("runs"):
        fails.append("findings.sarif is not valid SARIF 2.1.0 with runs")

    report = md.read_text(encoding="utf-8")
    if FAKE_SECRET in report:
        fails.append("report.md leaked the planted secret (redaction failed, CWE-532)")
    return fails


def check_fail_closed(p2psandbox: pathlib.Path, tmp: pathlib.Path) -> list[str]:
    # This environment has a network and is not a locked no-network PID-1 container, so lab mode must refuse.
    env = {**os.environ, "P2P_SANDBOX_OFFLINE_LAB": "on",
           "P2P_SANDBOX_SOCKET": str(tmp / "s.sock")}
    r = subprocess.run([str(p2psandbox)], env=env, capture_output=True, text=True, timeout=60)
    if r.returncode == 0:
        return ["p2psandbox started in lab mode in a networked environment (guard did NOT fail closed)"]
    return []


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--keep", action="store_true", help="keep the temp working dir")
    args = ap.parse_args()
    if not NODES.is_dir():
        print(f"nodes module not found at {NODES}", file=sys.stderr)
        return 2

    # Create the working dir inside the repo tree. Some sandboxed CI environments restrict what a freshly built
    # binary may read under the system temp dir, which would make a scan see zero files; a repo-local temp dir
    # avoids that and is removed in `finally`.
    tmp = pathlib.Path(tempfile.mkdtemp(prefix=".offline-lab-e2e-", dir=str(ROOT)))
    try:
        p2plab, p2psandbox = build(tmp)
        fails = check_native_engine(p2plab, tmp) + check_fail_closed(p2psandbox, tmp)
    finally:
        if not args.keep:
            shutil.rmtree(tmp, ignore_errors=True)

    if fails:
        print("FAIL:")
        for f in fails:
            print("  -", f)
        return 1
    print("PASS: native engine flagged eval/md5/InsecureSkipVerify, SARIF 2.1.0 ok, secret redacted, "
          "lab mode failed closed in a networked environment")
    return 0


if __name__ == "__main__":
    sys.exit(main())
