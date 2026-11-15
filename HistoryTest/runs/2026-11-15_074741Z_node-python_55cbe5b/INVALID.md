# This run is marked INVALID: 2026-11-15_074741Z_node-python_55cbe5b

## 2026-11-15 07:53 UTC

Reason: Harness fault: the batch put MinGW's bin folder first on PATH (for the C++ build), so 'python' was MinGW's Python without pytest ('No module named pytest'). Nothing was tested; rerun with the system Python.

The files of the run are kept as they were recorded.
