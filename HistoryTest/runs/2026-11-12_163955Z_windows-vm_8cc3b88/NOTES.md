# Notes for 2026-11-12_163955Z_windows-vm_8cc3b88

## 2026-11-12 16:40 UTC

Harness bug, not a product failure: the first check's expected text starts with '--windows', and kvm_stop.sh passed it to grep without '--', so grep read it as an option and the check failed although setup printed exactly that message with exit 2 (see the log line above the FAIL). Fixed in the harness (grep -qF -- TEXT) and re-run as the next windows-vm run.
