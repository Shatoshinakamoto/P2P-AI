# Notes for 2026-11-12_160248Z_client-sdk_f862228

## 2026-11-12 16:03 UTC

Go client library and p2pai CLI unit tests with -race: 14 tests pass (fake gateways, plain and TLS). Mutation checks done by hand before the run: following redirects, allowing TLS 1.0, http off loopback, no response cap, no digest check, no O_EXCL, no output sanitizing, Extra overriding typed fields, and skipping the id check each fail a test.
