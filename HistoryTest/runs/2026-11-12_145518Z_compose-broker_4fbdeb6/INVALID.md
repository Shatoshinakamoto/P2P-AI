# This run is marked INVALID: 2026-11-12_145518Z_compose-broker_4fbdeb6

## 2026-11-12 14:56 UTC

Reason: Stopped at the first image build, before any check: inside docker build the Go module download for the gateway failed certificate verification behind the cloud's TLS-inspecting proxy (x509: certificate signed by unknown authority, proxy.golang.org). An environment fault, not a result about the change. Repeated in the next compose-broker run with the gateway's modules vendored on the host from the same commit (TLS verification stays on).

The files of the run are kept as they were recorded.
