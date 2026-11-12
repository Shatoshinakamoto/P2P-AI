# Notes for 2026-11-12_165904Z_windows-vm_c3d03b0

## 2026-11-12 16:59 UTC

Harness fault, not a product result: 'timeout' cannot run the shell function dcw ('failed to run command dcw'), so the VM never started and nothing was measured. Fixed by calling docker compose directly under timeout; re-run follows.
