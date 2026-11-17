# This run is marked INVALID: 2026-11-17_084058Z_tandemforge_45b0c36

## 2026-11-17 08:41 UTC

Reason: Test setup fault: --env only records a variable, it does not set it, so PYTHONPATH was missing and every test module failed to import (ModuleNotFoundError: tandemforge). Re-run with env PYTHONPATH=src:. in the command.

The files of the run are kept as they were recorded.
