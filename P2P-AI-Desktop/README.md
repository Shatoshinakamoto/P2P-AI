# P2P-AI-Desktop

The P2P-AI desktop app (restructure step 6, [plan](../docs/restructure/desktop-app.md)).

| Folder | What it is | Docs |
|---|---|---|
| `core/` | Rust library: reads `deploy/volunteer/options.json`, checks choices, builds the setup command, imports join files. No GUI; tested everywhere (`cargo test`) | [features/desktop-app-core.md](../docs/features/desktop-app-core.md) |
| `app/` | Tauri app: the React + TypeScript view (Node and Gateway pages) and the Rust shell over `core/` | [features/desktop-app.md](../docs/features/desktop-app.md), [commands](../docs/commands/desktop-app.md), [configuration](../docs/configuration/desktop-app.md) |
