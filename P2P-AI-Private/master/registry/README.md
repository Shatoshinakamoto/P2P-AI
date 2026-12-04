# master/registry

The master registry (ADR-032 phase 3). Copied from P2P-AI `decentralized/directory` ([../SOURCE.md](../SOURCE.md)),
so it still takes signed gateway adverts (`POST /v1/adverts`, `GET /v1/adverts`); added for the master:

* `POST /v1/stuns/register`: a P2P-AI-Stuns server signs up; it is listed only after it answers a STUN probe.
* `GET /v1/stuns` and `GET /v1/gateways`: lists signed by the master's online key, whose certificate the offline root
  key signs. Apps pin the root public key.
* `keytool`: make keys, sign the online key's certificate, sign a Stuns registration, verify a list.

Build: `../scripts/sync_protocol.sh <P2P-AI checkout>`, then `npm ci && npm test`. Settings, formats and security:
[../../docs/master-registry.md](../../docs/master-registry.md).
