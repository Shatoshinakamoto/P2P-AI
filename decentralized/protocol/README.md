# decentralized/protocol

The shared rules every implementation follows: signed gateway adverts, signed latency probes, canonical JSON and endpoint
checks. `vectors/vectors.json` is the cross-language test vector: the Go gateway and all five nodes build or verify the same bytes.

* `npm ci && npm test`; `npm run vectors` regenerates the vectors (only when the format changes on purpose).
* Format and security: [docs/features/decentralized-protocol.md](../../docs/features/decentralized-protocol.md).
