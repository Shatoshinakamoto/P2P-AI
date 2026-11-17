# This run is marked INVALID: 2026-11-17_084119Z_tandemforge_45b0c36

## 2026-11-17 08:43 UTC

Reason: Test setup fault: the 9 hostrun tests start a confined child with a clean environment, so PYTHONPATH does not reach it (ModuleNotFoundError: tandemforge.hostrun.confine). The package must be installed in the venv (pip install -e packages/python). Re-run follows.

The files of the run are kept as they were recorded.
