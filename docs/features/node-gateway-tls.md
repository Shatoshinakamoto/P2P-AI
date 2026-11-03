# Node to gateway TLS (C++ node)

## 1. Overview
The C++ node (`P2P-AI-Nodes/CPP`) was the only node limited to plain HTTP to the gateway: it rejected `https://` and every `tls.*` key. It now speaks **https with chain and hostname verification always on**, plus the same optional `tls{...}` settings as the Python and Go nodes: a CA file, a client certificate (mTLS) and a leaf certificate pin. Signed commands (Ed25519 envelopes) are unchanged and still verified on top of TLS.

## 2. How it works
```mermaid
flowchart LR
  cfg[node.json tls{...}] --> parse[parse_config: validate + normalise pin]
  parse --> client[HttpClient: httplib::Client + OpenSSL]
  client -->|TLS >= 1.2, SNI| gw[Gateway https]
  gw --> verify{verify_server}
  verify -->|chain OK, SAN matches host, pin matches| ok[request proceeds]
  verify -->|any check fails| fail[HttpErr status 0, request never sent]
```
* `src/config.cpp` parses `tls`, normalises `pin_sha256` (`AB:CD:..` becomes lowercase hex) and resolves relative paths next to the config file.
* `src/http.cpp` builds the client. When a client certificate is configured, it loads that certificate and key, and the CA file replaces the system store when one is set. It installs a session verifier that checks only the pin. That verifier returns `NoDecisionMade` (or `CertificateRejected` on a pin mismatch), so httplib's built-in chain and hostname/IP verification always run as well (cpp-httplib 0.62 semantics).
* CMake option `P2PNODE_TLS` (default ON, OFF on Windows) compiles this in with `CPPHTTPLIB_OPENSSL_SUPPORT`.

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Eavesdropping or tampering | https, TLS 1.2 minimum (httplib default) | CWE-319, NIST SC-8, SP 800-52r2 |
| Fake gateway, untrusted issuer | `SSL_get_verify_result == X509_V_OK` against the CA file or system store | CWE-295 |
| Valid certificate for another host | `X509_check_host` (no partial wildcards) or `X509_check_ip_asc` for IP literals | CWE-297 |
| Compromised or misissued CA | Optional `pin_sha256` over the leaf DER, compared in constant time. It is checked in addition to the chain, never instead | CWE-295, CWE-208 |
| Node impersonation at the gateway | Optional client certificate (mTLS) | CWE-287, NIST IA-3 |
| Silent misconfiguration | `tls.*` with an `http://` gateway is rejected, as are a bad pin, a key without a certificate, unreadable files, and https on a no-TLS build | fail closed, ASVS V1.14 |
| Redirect to another host | `set_follow_location(false)` | CWE-601 |
| Disabling verification | No insecure option exists | CWE-295 |

## 4. How to use it
Build (Linux and macOS have TLS by default):
```
sudo apt-get install -y libssl-dev            # or: dnf install openssl-devel
cmake -S P2P-AI-Nodes/CPP -B build -G Ninja   # -DP2PNODE_TLS=OFF for a plain-HTTP build
cmake --build build && ctest --test-dir build --output-on-failure
```
Config (`node.json`, see `P2P-AI-Nodes/spec/NODE-SPEC.md` section 10):
```json
{
  "gateway_url": "https://gateway.example:8443"  # Example production TLS URL; for local testing without TLS, use "http://127.0.0.1:8080",
  "tls": {
    "ca_file": "gateway-ca.pem",
    "client_cert_file": "node-1.pem",
    "client_key_file": "node-1.key",
    "pin_sha256": ""
  }
}
```
Get a pin value with `openssl x509 -in gateway.pem -outform DER | openssl dgst -sha256`. That gives the leaf certificate hash, the same value the Go and Python nodes use. Rotate the pin together with the gateway certificate.

## 5. Dependencies
| Name | Version | Purpose | CVE status |
|---|---|---|---|
| cpp-httplib | 0.62.0 (2026-10-18), single `httplib.h` pinned by SHA-256 in CMakeLists.txt | HTTP(S) client, loopback status server, test server | Upgraded from 0.18.3 on 2026-11-02. Upstream commits since 0.18.3 include fixes for HTTP response splitting, request smuggling, CRLF injection, and stack and arithmetic overflows. No live OSV or NVD lookup was possible from the sandbox. Verify with `osv-scanner` or the GitHub advisory database. |
| OpenSSL | system, >= 3.0 | TLS, X.509 | OS-managed. Keep it patched via RHSA or USN. |

## 6. Limitations and known risks
* Windows/MinGW builds default to `P2PNODE_TLS=OFF` (no static MinGW OpenSSL on the runners), so use a TLS sidecar there.
* No CRL or OCSP checking for the gateway certificate. Use short-lived certificates or the pin.
* The pin is a single value with no backup pin, so rotation needs a config change at the same time.
* Ollama stays on loopback `http://` by design.

## 7. Troubleshooting
| Error | Fix |
|---|---|
| `gateway_url is https:// but this build has no TLS` | Install the OpenSSL dev package and reconfigure with `-DP2PNODE_TLS=ON`. |
| `tls.* is set but gateway_url is not https://` | Use an `https://` URL, or remove the `tls` block. |
| `cannot read TLS file: ...` | Check the path. Relative paths resolve next to `node.json`. |
| `SSL server verification failed` at register | The CA does not issue the gateway certificate, the hostname or IP is not in its SAN, the certificate has expired, or the pin differs. |
