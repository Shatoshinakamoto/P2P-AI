# Notes for 2026-11-11_191136Z_toolkits_85c53d7

## 2026-11-11 19:11 UTC

Not a run inside a sandbox image on a real stack. deploy/smoke_toolkits.py now checks every checker through a real runner container; that run is requested from the PC queue.

## 2026-11-11 19:14 UTC

Correction: the 'how' text names Go 1.24.7 for both modules. The gateway half ran with go1.26.0 (selected by the gateway module's go.mod), the node half with go1.24.7.
