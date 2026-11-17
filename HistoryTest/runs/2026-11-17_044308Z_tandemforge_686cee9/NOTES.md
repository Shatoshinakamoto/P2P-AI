# Notes for 2026-11-17_044308Z_tandemforge_686cee9

## 2026-11-17 04:43 UTC

Bandit -ll: 2 medium findings, both B108 at hostrun/runner.py lines 988-989, the self-test's mkstemp probe file in /dev/shm (unchanged code; the probe checks that a job cannot read it). Same finding as in 2026-11-17_034127Z_tandemforge_06bc376, which triaged it. None in the phase 5b changes (spec.py supply_workspace, server.py, session.py, p2pai_node.py copy settings). The tool exits 1 whenever it reports findings. No code change. This is a triage record, not a verdict on the code.
