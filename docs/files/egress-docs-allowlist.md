# The built-in allow-list of the egress proxy's `docs` mode

- **What:** the hosts a volunteer node's internet tools may reach when the volunteer chose mode `docs`
  ([features/egress-proxy.md](../features/egress-proxy.md)).
- **Where:** the constant `DefaultDocsHosts` in `P2P-AI-Nodes/Go/internal/egress/policy.go`. It is compiled into
  `p2pegress`; `P2P_EGRESS_ALLOW_HOSTS` adds to it and `P2P_EGRESS_ALLOW_DEFAULTS=0` drops it.
- **Read by:** `cmd/p2pegress` at start-up (`ParseHostList`).
- **Format:** host names separated by spaces or line breaks. An entry is exact: `docs.python.org` does not cover
  `evil.docs.python.org`. A leading dot (`.example.org`) covers the name and everything below it; the built-in list
  uses no such entry.

## Rule for an entry

A host belongs here when it is the official documentation or the official package index of a language or tool that a
sandbox image carries, and when it does **not** serve arbitrary user content. Code hosting, pastebins, forums and
question sites are out: a model would read attacker-written text there (OWASP LLM01), and the test
`TestHostList` fails when `github.com`, `raw.githubusercontent.com`, `gist.github.com` or `pastebin.com` is added.

## Entries

All entries were added on 2026-11-11 for the request of Pheonix (volunteer nodes that can browse and look up
documentation, public internet only).

| Host | Why it is there |
|---|---|
| `docs.python.org` | Python language and standard library reference (sandbox images carry Python 3.13). |
| `pypi.org` | Python package index pages and JSON metadata: versions, licences. |
| `files.pythonhosted.org` | Where `pypi.org` serves package files from; needed to read a package's metadata. |
| `developer.mozilla.org` | MDN: JavaScript, HTML, CSS and Web API reference. |
| `nodejs.org` | Node.js API documentation (dev-core and dev-web images carry Node.js). |
| `registry.npmjs.org` | npm package metadata: versions, dependencies. |
| `docs.npmjs.com` | npm CLI and `package.json` documentation. |
| `www.typescriptlang.org` | TypeScript handbook and compiler options. |
| `go.dev` | Go language documentation and release notes. |
| `pkg.go.dev` | Go package documentation. |
| `proxy.golang.org` | Go module proxy: module versions and `go.mod` files. |
| `sum.golang.org` | Go checksum database: verifies module hashes. |
| `doc.rust-lang.org` | Rust book, standard library and Cargo reference. |
| `docs.rs` | Documentation of Rust crates. |
| `crates.io` | Rust crate index pages. |
| `static.crates.io` | Where `crates.io` serves crate files from. |
| `index.crates.io` | Cargo's sparse index: crate versions and dependencies. |
| `en.cppreference.com` | C and C++ language and library reference. |
| `cmake.org` | CMake documentation (dev-systems images carry cmake). |
| `www.gnu.org` | GNU manuals: make, bash, coreutils, gcc. |
| `man7.org` | Linux manual pages. |
| `learn.microsoft.com` | Windows, PowerShell and .NET documentation, for multi-OS work. |
| `docs.docker.com` | Docker and Compose reference, for the compose-lab toolkit. |
| `docs.github.com` | GitHub documentation only (not `github.com`, which serves user content). |
| `www.postgresql.org` | PostgreSQL manual. |
| `www.sqlite.org` | SQLite documentation. |

Package index hosts are here so a model can read versions and metadata. The sandbox that runs code still has no
network, so nothing can be installed through this list.

## Changing the list

1. Add or remove the host in `DefaultDocsHosts` and a row here with the reason, who asked and the date.
2. Run `go test ./internal/egress` in `P2P-AI-Nodes/Go` (the list must parse; user-content hosts are refused).
3. A maintainer reviews the change like any security control (NIST CM-3). A volunteer who wants a host only on their
   own node sets `P2P_EGRESS_ALLOW_HOSTS` and needs no code change.

## Risks of getting it wrong

- A host with user content turns `docs` mode into a way to feed a model attacker text and to fetch attacker files.
- A leading-dot entry for a shared domain (`.github.io`, `.readthedocs.io`, `.web.app`) allows every site anyone hosts
  there. Volunteers may choose that for their node; the built-in list does not.
- An entry does not pin the site's content or certificate: see the limits in the feature page, section 6.
