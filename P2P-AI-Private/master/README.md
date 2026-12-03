# master/: the P2P-AI master gateway

* `registry/`: the master registry (adverts, P2P-AI-Stuns sign-up with a live STUN probe, master-signed lists).
  Settings and API: [../docs/master-registry.md](../docs/master-registry.md).
* `local/master_local.py`: the whole master on one machine, for local test runs:
  [../docs/local-test-run.md](../docs/local-test-run.md).
* `web/`: copy of the public decentralized web app, the future master website (not wired yet).
* `scripts/sync_protocol.sh`, `PROTOCOL_PIN`: build against the public protocol at a pinned commit.
* Provenance: [SOURCE.md](SOURCE.md).
