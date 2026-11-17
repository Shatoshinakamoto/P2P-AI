# Notes for 2026-11-17_130817Z_reach_dc65c3c

## 2026-11-17 13:12 UTC

Totals: Go TestPythonDialerInterop pass (relay echo, then 3 of 3 over QUIC), Go reach and p2preach packages pass with -race, gofmt and vet clean; Python reach tests with aioquic 37 of 37 (incl. the part 1 Go interop); whole Python node suite without aioquic 978 passed, 8 skipped, 0 failed. Dependency check for aioquic 1.8.0 and its tree (attrs 26.1.0, certifi 2026.10.23, cffi 2.1.1, cryptography 50.0.2, pycparser 3.12, pylsqpack 1.1.1, pyOpenSSL 26.4.0, service-identity 26.1.0): OSV.dev querybatch 2026-11-17 no advisory for any; aioquic has no OSV advisory at all; CISA KEV catalog 2026.11.13 no entry.
