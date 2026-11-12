# decentralized/directory

A discovery directory: gateways POST signed adverts, anyone GETs `/v1/adverts`. It verifies every advert (signature, expiry,
public https endpoints, replay by sequence number) and caps records per source. It gives no trust: readers verify again.

* Quick start: `node decentralized/run.mjs directory` (127.0.0.1:8787).
* By hand: `npm ci && npm test`, then `DIRECTORY_LISTEN=127.0.0.1:8787 npm start`.
* Settings (`DIRECTORY_*`), limits and how to run it in public: [docs/features/decentralized-directory.md](../../docs/features/decentralized-directory.md).
* Adverts from the original Go gateway are accepted (test "store accepts the advert the original Go gateway signs").
