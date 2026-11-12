# Notes for 2026-11-12_185511Z_windows-bridge-stack_3af3362

## 2026-11-12 18:56 UTC

Harness faults, not product faults: (1) R4 and R9 looked for the names bt and bt-windows, but the gateway lists each node with a short suffix of its id (bt-<id>, bt-windows-<id>), so both checks found nothing (R9's 'gone' is the same mismatch); (2) R3 counted the stand-in's own health check requests (from its own address) as a second source. The listing printed in the log shows the expected result (bt-windows-<id>: no models, sandbox runner_version 0.4.0, platform windows amd64; bt-<id>: mock-model:1b, no sandbox). Fixed in the harness (prefix match, /healthz for the health check, POST logging) and re-run as the next windows-bridge-stack run.
