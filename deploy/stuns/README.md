# P2P-AI-Stuns server

A public STUN server that registers itself with the P2P-AI master, so the desktop app and setup can offer it next to
the TandemForge preset. Full guide: [docs/features/p2p-ai-stuns.md](../../docs/features/p2p-ai-stuns.md); every
setting: [docs/configuration/stuns-compose.md](../../docs/configuration/stuns-compose.md).

```bash
cp deploy/stuns/.env.example deploy/stuns/.env   # set STUNS_PUBLIC_HOST
docker compose -f deploy/stuns/compose.yml up -d --build
docker compose -f deploy/stuns/compose.yml logs stuns
```

The host needs its own public IP with UDP 3478 open and a DNS-only record. Until the master is live (and a release
ships its address) the server answers STUN without registering anywhere.
