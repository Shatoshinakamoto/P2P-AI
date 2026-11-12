#!/usr/bin/env python3
"""scripts_same.py - check that the seven Windows PowerShell scripts of the gateway's OS tools (os-linux Windows builds and os-windows) (os_windows_tools.go) and
the copies the Windows runner test runs (sys_windows_test.go) are the same text, and write each script to a file in the
folder given as the third argument (for the PowerShell parser check). Scratch harness (archived in HistoryTest).
Standard library only; it reads two Go files and writes plain text files."""
import os
import re
import sys

NAMES = ["windowsOSInfoScript", "windowsDiskUsageScript", "windowsProcessesScript", "windowsToolchainsScript",
         "windowsProgramsScript", "windowsServicesScript", "windowsEventLogScript"]


def scripts(path: str) -> dict:
    text = open(path, encoding="utf-8").read()
    out = {}
    for name in NAMES:
        m = re.search(r"\n\t" + name + r" = ((?:`[^`]*`(?:\s*\+\s*)?)+)", text)
        if not m:
            sys.exit(f"FAIL: {name} not found in {path}")
        out[name] = "".join(re.findall(r"`([^`]*)`", m.group(1)))
    return out


gw, node = scripts(sys.argv[1]), scripts(sys.argv[2])
os.makedirs(sys.argv[3], exist_ok=True)
for name in NAMES:
    if gw[name] != node[name]:
        sys.exit(f"FAIL: {name} differs between the gateway and the Windows test")
    if '"' in gw[name]:
        sys.exit(f"FAIL: {name} holds a double quote")
    with open(os.path.join(sys.argv[3], name + ".ps1"), "w", encoding="utf-8") as f:
        f.write(gw[name] + "\n")
    print(f"PASS {name}: identical, {len(gw[name])} bytes")
