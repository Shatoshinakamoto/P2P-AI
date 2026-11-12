# Notes for 2026-11-12_161654Z_client-sdk-ts_414f8ec

## 2026-11-12 16:17 UTC

TypeScript client unit tests: 12 of 12 (loopback http and https test gateways; the TLS test uses openssl). Mutation checks by hand before the run: no certificate verification, http off loopback, no response cap, no digest check, extra overriding typed fields, no id check, no SSE line cap and 3xx accepted each fail a test; minVersion TLSv1 does not (Node's OpenSSL refuses TLS 1.1 by itself).
