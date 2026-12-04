# Where the code in `master/` comes from

Copied on 2026-11-21 from the public P2P-AI repository (Apache-2.0, `LICENSE` and `NOTICE` here are its files), at
commit `29eced744d6e45dc38270bdcfc7875268e0fbe9a` (P2P-AI `main`), by ADR-032 decision M4 ("copy, the protocol stays
public").

| Here | From (public) | Changed here |
|---|---|---|
| `registry/` | `decentralized/directory` | renamed package `p2p-master-registry`; new `src/stuns.ts`, `src/signed.ts`, `src/keytool.ts`, `tests/master.test.ts`; `server.ts` and `main.ts` gained the ADR-032 routes and settings (marked in their headers) |
| `web/` | `decentralized/web` | nothing yet; it is the starting point of the master's website (later phase) |
| `protocol/` | `decentralized/protocol` | **not copied**: `scripts/sync_protocol.sh` puts the pinned commit (`PROTOCOL_PIN`) here for builds; git-ignored |

Not copied: `decentralized/gateway` and `gateway-core`. Decision M3 made the master the public **Go** gateway as an
open root hub (`federation-hub` command), so the TypeScript gateway is not needed here.

**Protocol pin history.** `29eced7` (2026-11-21, the first copy), then `0a0ef43` (2026-12-03, P2P-AI Pass 7). The old
pin refused the 2026-12-01 advert fields (`offers`, `tls_pin_sha256`, `role`, `open_slots`); `registry/tests/protocol_pin.test.ts`
now fails if the pin falls behind those fields again.

**Registry changes since the copy (2026-12-03).** New `registry/src/client_ip.ts` and `tests/client_ip.test.ts`: the same
files were added to the public `decentralized/directory` in the same change, so the two stay identical.

To take a newer public commit: change `PROTOCOL_PIN`, run `scripts/sync_protocol.sh <P2P-AI checkout>`, run
`npm test` in `registry/` and the local run (`local/master_local.py`), and note the new commit in this table.
