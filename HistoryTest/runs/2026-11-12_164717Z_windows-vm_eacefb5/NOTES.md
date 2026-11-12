# Notes for 2026-11-12_164717Z_windows-vm_eacefb5

## 2026-11-12 16:48 UTC

Same proxy result as 2026-11-12_164037Z: the CONNECT tunnels to www.microsoft.com, vlscppe.microsoft.com, go.microsoft.com and software-static.download.prss.microsoft.com were let through (outcome=ok) and dockur's downloader then refused this cloud's TLS-intercepting certificate, so no Windows media arrived; TLS verification stays on, so that is expected here. worproject.com, dl.bobpony.com, download.testip.xyz and archive.org were refused. New in this run: B8, the console page on port 8006 answered 401 with no password, 401 with a wrong one and 200 with the VM's password (PROTECT=Y forced by the entry wrapper). A real Windows download and install needs a KVM host without TLS interception: requested as a PC run.
