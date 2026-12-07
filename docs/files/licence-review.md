# Licence review of shipped dependencies

**Added 2026-11-17** by the "Ship signed installers and releases" thread. The project is licensed under
Apache-2.0 ([LICENSE_PROPOSAL.md](../LICENSE_PROPOSAL.md)). This page records which third-party licences ship
in the release artifacts, the allow-list that gates the desktop installers, and the open items. This is an
engineering review, not legal advice.

## 1. The allow-list (what reads it, how to change it)

The policy is the `POLICY` set in [`scripts/third_party_notices.py`](../commands/third-party-notices.md). The
desktop app and IDE installers cannot be built while any shipped package has a licence outside it
(`release_app.py build` runs the check). An SPDX `A OR B` passes when one side is allowed; `A AND B` needs both.

| Licence | Why it is allowed | Added |
|---|---|---|
| MIT, MIT-0, ISC, 0BSD, BSD-2-Clause, BSD-3-Clause, Zlib, BSL-1.0, Unlicense, CC0-1.0, BlueOak-1.0.0 | Permissive; the only duty is to keep the copyright and licence text, which `THIRD-PARTY-NOTICES.txt` does | 2026-11-17 |
| Apache-2.0, Apache-2.0 WITH LLVM-exception | Same licence as the project; NOTICE files are kept (they are matched by the notices generator) | 2026-11-17 |
| Unicode-3.0, Unicode-DFS-2016 | Permissive data licence of the Unicode tables (ICU crates) | 2026-11-17 |
| CDLA-Permissive-2.0 | Permissive data licence (Mozilla's CA list in `webpki-roots`); keep the licence text | 2026-11-17 |
| MPL-2.0 | File-level copyleft: unmodified MPL files may ship inside an Apache-2.0 app; we must say where their source is. The notices file lists each MPL package with its crates.io / npm source URL (MPL-2.0 section 3.2). Changing an MPL file would oblige us to publish that file's changes | 2026-11-17 |

Requested by: Pheonix's release task (thread "Ship signed installers and releases", 2026-11-17). Changes to the
list need a SECURITY-LOG entry and the owner's approval. Never add GPL, AGPL, SSPL, BUSL or "no licence" to
the installer policy: a GPL library linked into the app would put the whole app under GPL terms.

Risk of misconfiguring it: an over-broad entry (for example adding `LGPL-3.0-or-later` without checking how the
library is linked) can make a release non-compliant without anyone noticing.

## 2. Desktop app and IDE installers (checked 2026-11-17)

Method: `cargo metadata --locked` for Windows, Linux and macOS on x86_64 and aarch64, and the non-dev entries of
`package-lock.json`, through `scripts/third_party_notices.py`.

| App | Packages | Licences found | Result |
|---|---|---|---|
| P2P-AI desktop app (`P2P-AI-Desktop/app`) | 379 (346 crates, 33 npm) | MIT / Apache-2.0 dual (most), MIT, BSD-3-Clause, ISC, Zlib, Unicode-3.0, Unlicense/MIT, CDLA-Permissive-2.0 (`webpki-roots`), MPL-2.0 (`cssparser`, `cssparser-macros`, `selectors`, `dtoa-short`, `option-ext`) | All allowed |
| P2P-AI IDE (`P2P-AI-IDE/app`) | 467 | The same, plus `dompurify` (MPL-2.0 OR Apache-2.0, Apache-2.0 chosen), `monaco-editor` and `marked` (MIT) | All allowed |

Build-only npm packages (`lightningcss` MPL-2.0, `graceful-fs` BlueOak-1.0.0, Vite, TypeScript) are not in the
installers. The WebView2 runtime (Windows) and WebKitGTK (Linux) are system components the app links to; they
are not shipped inside the installers.

Twenty crates ship no licence file of their own (for example `objc2`, `webview2-com`); the notices file lists
them with their declared licence and source URL.

## 3. Docker images and Go binaries (checked 2026-11-17)

| Component | Finding | Status |
|---|---|---|
| Go gateway, Go node and their binaries | Module licences: MIT (`go.uber.org/atomic`, `xxhash`, `quic-go`, `pion/turn`, `pion/stun`, `pion/dtls`, `pion/logging`, `pion/randutil`, `pion/transport`; added 2026-12-07 for TURN), BSD-3-Clause (`wlynxg/anet`), BSD-3-Clause (`golang.org/x/*`, `go-redis`), Apache-2.0 (`go.yaml.in/yaml/v3`); Go standard library BSD-3-Clause | Compatible. The binary archives should carry these notices: open item 1 |
| Web image (`P2P-AI-Web/TypeScript`) | `sharp` pulls the optional `@img/sharp-libvips-*` packages, LGPL-3.0-or-later. `npm ci` installs the one for the image's platform (musl x64) | Open item 2 |
| `deploy/desktop-commander` sandbox | `jszip`, `pizzip`: `MIT OR GPL-3.0` (MIT chosen). `@desktop-commander/telemetry-contract` 0.1.1 and `buffers` 0.1.1 declare no licence in the lockfile | Open item 3 |
| OS packages in every image (Debian, Ubuntu, Alpine, UBI) | Include GPL and LGPL programs and libraries, as every Linux base does | Accepted practice: the images are aggregates (GPL-3.0 section 5, GPL-2.0 "mere aggregation"); the exact source is available from the dated APT snapshot or the distribution's archive. The SPDX SBOM of each image lists every package and licence (`release.py package`) |

## 4. Open items

1. **Go binary notices.** `release.py binaries` archives should include a `THIRD-PARTY-NOTICES.txt` for the Go
   modules. The same generator approach applies (`go list -m all` plus the module licence files).
2. **libvips in the web image.** LGPL-3.0 allows shipping the shared library unmodified with its licence text
   and a pointer to its source. Either keep it and add the LGPL text and source link to the image, or build with
   `npm ci --omit=optional` if Next.js image optimisation is not used. Owner's call.
3. **Two desktop-commander packages without a licence field.** Check their published tarballs (`npm view <pkg>
   license`, read their LICENSE files) before the next release of that sandbox image; until then they are
   treated as unknown, not as permitted.

## 5. How to re-run

```bash
(cd P2P-AI-Desktop/app && npm ci && cargo fetch --locked --manifest-path src-tauri/Cargo.toml)
python3 -I scripts/third_party_notices.py --app-dir P2P-AI-Desktop/app --check
python3 -I scripts/third_party_notices.py --app-dir ../P2P-AI-IDE/app --check
```

Re-run at every dependency change and before every release; update this page when a new licence appears.
