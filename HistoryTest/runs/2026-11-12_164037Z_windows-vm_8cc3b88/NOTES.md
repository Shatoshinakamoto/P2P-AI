# Notes for 2026-11-12_164037Z_windows-vm_8cc3b88

## 2026-11-12 16:42 UTC

Why no Microsoft download succeeded here: the proxy let the CONNECT tunnels to www.microsoft.com, vlscppe.microsoft.com, go.microsoft.com and software-static.download.prss.microsoft.com through (outcome=ok, about 3 KB each), and dockur's curl/aria2c then refused the cloud's TLS-intercepting certificate ('SSL certificate problem: self-signed certificate in certificate chain'). TLS verification stays on, so that is the expected result in this sandbox; a real download needs a host without TLS interception (the PC run). dockur then tried worproject.com, dl.bobpony.com, download.testip.xyz and archive.org, and the proxy refused all four (outcome=refused).
