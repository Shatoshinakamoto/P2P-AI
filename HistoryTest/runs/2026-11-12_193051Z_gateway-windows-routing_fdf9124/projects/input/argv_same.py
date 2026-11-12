#!/usr/bin/env python3
"""argv_same.py - check that the gateway's PowerShell probe argv (probe.go, probeWindowsOS) and the copy that the
Windows runner test runs (sys_windows_test.go, gatewayProbeOS) are the same list, so the PC test checks the very
command the gateway sends. Scratch harness (archived in HistoryTest). Standard library only; reads two files."""
import re
import sys

def argv(path: str, name: str) -> list[str]:
    text = open(path, encoding="utf-8").read()
    m = re.search(r"var " + re.escape(name) + r" = \[\]string\{(.*?)\}\n", text, re.S)
    if not m:
        sys.exit(f"FAIL: {name} not found in {path}")
    return re.findall(r'"((?:[^"\\]|\\.)*)"', m.group(1))

gw = argv(sys.argv[1], "probeWindowsOS")
node = argv(sys.argv[2], "gatewayProbeOS")
print("gateway:", gw)
print("runner test:", node)
if gw != node or len(gw) < 5:
    sys.exit("FAIL: the two argv lists differ")
print("PASS: identical")
