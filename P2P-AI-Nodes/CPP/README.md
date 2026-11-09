# P2P node — C++17

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). Dependencies are fetched by CMake as **SHA-256-pinned tarballs**: nlohmann/json 3.11.3, cpp-httplib 0.62.0 (single header), zlib 1.3.1, Monocypher 4.0.2 (Ed25519). Needs network on first configure.

```
cmake -S . -B build -G Ninja
cmake --build build
ctest --test-dir build --output-on-failure       # or build/p2pnode_tests [name-filter]
build/p2pnode --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json). Tested with g++ (MinGW-w64) + Ninja on Windows; MinGW builds link statically.

TLS: with OpenSSL >= 3.0 (`libssl-dev`; CMake `-DP2PNODE_TLS=ON`, the default except on Windows) `gateway_url` may be `https://`, and `tls.ca_file`, `tls.client_cert_file`/`client_key_file` (mTLS) and `tls.pin_sha256` (SHA-256 of the leaf DER) work as in the Go/Python nodes. Chain and hostname verification are always on. See [docs/features/node-gateway-tls.md](../../docs/features/node-gateway-tls.md).

Limitations: Windows/MinGW builds are plain HTTP (`https`/`tls.*` rejected), so front the gateway link with a TLS-terminating sidecar there (commands are still Ed25519-signed). On Linux and macOS the identity key file (`identity_key_file`) is created with mode 0600 using `O_EXCL`, so a symlink planted at the path is never followed. On load it must be a regular file holding 64 hex characters; a file this user owns that group or others can access is tightened to 0600 with a warning, and one owned by another user is refused. On Windows the file is created with a protected owner-only ACL (the node's account and SYSTEM), links are never followed, and an unsafe ACL is tightened (if this account owns the file) or refused; see [docs/features/node-windows-hardening.md](../../docs/features/node-windows-hardening.md). `P2P_REAL_OLLAMA=1` enables the real-Ollama test.
