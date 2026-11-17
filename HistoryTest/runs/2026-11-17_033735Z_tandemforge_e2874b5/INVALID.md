# This run is marked INVALID: 2026-11-17_033735Z_tandemforge_e2874b5

## 2026-11-17 03:37 UTC

Reason: Mislabelled and not a test of the intended code: the commit field is the P2P-AI commit e2874b5, not a TandemForge commit, because the step that committed the TandemForge change did not run (a shell sed error stopped the command chain), so the run tested uncommitted work. The script's allow entry also used the resolved interpreter path, whose bare name is python3.13, so starting 'python3' was refused as not_allowed (a harness bug, the same failure as an unrecorded dry run just before). Kept for the record; superseded by the next tandemforge e2e run.

The files of the run are kept as they were recorded.
