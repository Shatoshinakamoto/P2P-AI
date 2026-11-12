# Notes for 2026-11-12_165915Z_windows-vm_c3d03b0

## 2026-11-12 17:05 UTC

Read this run as a finding, not as a pass of the frame: the harness only listed ports then (no assertions), so exit 0 means the listing ran. It showed QEMU's raw VNC server on 0.0.0.0:5900 answering 'RFB 003.008' from another container on win_internal with no password, next to the password-protected page on 8006. Fixed in 4924f43 and 87282cc (DISPLAY=disabled, deny-by-default environment for dockur); the re-check with assertions is 2026-11-12_170445Z_windows-vm_87282cc.
