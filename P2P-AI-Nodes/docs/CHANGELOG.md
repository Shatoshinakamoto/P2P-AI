# Changelog

## 2026-11-02
### Fixed
- Rust, C++, Python and TypeScript node integration tests set `max_cpu_util_pct: 100` so a busy CI runner's real `/proc/loadavg` no longer trips the overload policy (same fix the Go node tests got on 2026-11-01). Test-only; node defaults and the policy are unchanged.

## 2026-11-01
### Added
- Node spec, conformance vectors, and complete node implementations in Python, TypeScript, Go, Rust, C++ (registration, signed-command loop, policy, model manager, Ollama client, compression, status server) with unit + mock-gateway integration tests.
- Per-language READMEs, universal README with parity matrix, docs, tkinter config GUI.
### Removed
- Legacy Python `src/*` stubs and the old C++ data-plane README/.env.example.
