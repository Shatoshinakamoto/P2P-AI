#!/usr/bin/env python3
"""Fault injection for the per-project share_experience switch (ADR-023 S3b, Go gateway).

Each fault edits one spot of the product code and runs only the S3b tests (go test -run TestExperienceProject); the
fault counts as caught when they fail. The file is restored after every fault. Usage:
    python3 -I s3b_mutate.py <repo root>
"""
import subprocess, sys
from pathlib import Path

root = Path(sys.argv[1]); gw = root / "P2P-AI-Gateways/Go/internal/gateway"
FAULTS = [
    ("run guard removed", "missions_autopilot.go", "if err == nil && s.experienceOnLocked(m.ProjectID) {", "if err == nil {"),
    ("mission-passed guard removed", "missions_autopilot.go", "if s.experienceOnLocked(m.ProjectID) { // S3b", "if true { // S3b"),
    ("helper ignores the flag", "missions.go", "return fl == nil || !fl.NoExperience", "return true"),
    ("default off", "missions.go", "return fl == nil || !fl.NoExperience", "return fl != nil && !fl.NoExperience"),
    ("API accepts any type", "missions_api.go", '''				b, isBool := v.(bool)
				if !isBool {
					return newErr(400, "share_experience must be true or false", "invalid_request")
				}
				fl.NoExperience = !b''', '''				b, _ := v.(bool)
				fl.NoExperience = !b'''),
    ("API not inverted", "missions_api.go", "fl.NoExperience = !b", "fl.NoExperience = b"),
    ("view not inverted", "missions_api.go", '"share_experience": !fl.NoExperience', '"share_experience": fl.NoExperience'),
]
caught = 0
for name, fname, old, new in FAULTS:
    f = gw / fname
    text = f.read_text()
    assert text.count(old) == 1, name
    try:
        f.write_text(text.replace(old, new))
        r = subprocess.run(["go", "test", "./internal/gateway", "-count=1", "-run", "TestExperienceProject"],
                           cwd=root / "P2P-AI-Gateways/Go", capture_output=True, text=True, timeout=300)
        ok = r.returncode != 0
    finally:
        f.write_text(text)
    caught += ok
    print(f"{'CAUGHT' if ok else 'MISSED'}: {name}", flush=True)
print(f"s3b faults: {caught} of {len(FAULTS)} caught")
sys.exit(0 if caught == len(FAULTS) else 1)
