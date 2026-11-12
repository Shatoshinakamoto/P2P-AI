# Notes for 2026-11-12_162454Z_client-sdk-py_b6e0407

## 2026-11-12 16:25 UTC

Python client unit tests: 12 of 12 (loopback http and https test gateways; the TLS test uses openssl, including a TLS 1.1-only server). Mutation checks by hand before the run: TLS minimum lowered, unverified context, http off loopback, no response cap, no digest check, extra winning over typed fields, no id check, no SSE line cap and 3xx accepted each fail a test.
