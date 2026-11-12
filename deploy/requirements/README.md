# deploy/requirements: hash-pinned Python packages for the images

Each `.in` file lists the direct packages an image needs. Each `.txt` file is the full lock, with every package pinned
to an exact version and its SHA-256 hashes. The Dockerfiles install with `pip install --require-hashes`, so a changed or
substituted package fails the build. Every entry and how to update: [deploy-requirements](../../docs/files/deploy-requirements.md).

| Lock | Image |
|---|---|
| `gateway.txt` | the Python gateway |
| `node.in` / `node.txt` | the Python node |
| `bridge.in` / `bridge.txt` | NodeBridge |
| `sandbox-dev-core.in` / `.txt` | the dev-core sandbox images |
| `sandbox-dev-data.in` / `.txt` | the dev-data sandbox images |
