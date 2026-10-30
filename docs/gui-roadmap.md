# GUI Roadmap

Goal: visual tools that simplify configuration for both sides. The web app already serves chat and admin; these are **desktop/local** GUIs.

## P2P-AI-Nodes GUI (for people supplying compute)

Today: Tkinter prototype `P2P-AI-Nodes/Python/gui/worker_gui.py` (peer info, 2 model slots, performance panel, log).

| Phase | Features |
|---|---|
| 1 | First-run wizard: detect GPU/VRAM/CPU/RAM, enter gateway URL, show and confirm TLS pin, choose CPU/GPU/hybrid, set max models (<= 2), bandwidth and schedule limits. |
| 2 | Live dashboard: status, jobs served, tokens, temperature, earnings/credit (if added), log viewer, pause/resume, start on boot. |
| 3 | Tray app and auto-update; packaged installers (Windows/macOS/Linux). |
| Tech | Phase 1 Tkinter/Qt; later a Tauri shell over the local node API so one GUI works for every node language. |

## P2P-AI-Gateways GUI (for operators)

Today: `P2P-AI-Gateways/Python/gui/admin_dashboard.py` (dashboard, peers, models, settings tabs).

| Phase | Features |
|---|---|
| 1 | Config editor with validation for every `GATEWAY_*` setting (ranges shown), TLS certificate setup helper. |
| 2 | Fleet view: clusters/tiers, peers, model-per-peer assignment, rebalance, apex threshold slider. |
| 3 | Users, API keys, rate limits and caps, usage charts, audit log. |
| Tech | Reuse the web admin pages (`web/src/app/app/*`) where possible; avoid duplicating logic. |

## Cross-cutting

Every GUI talks to a documented local/admin API (no private back doors), never stores secrets in plain text, and surfaces the same validation as the CLI. Prototypes need verification against a live gateway ([traceability](REQUIREMENTS_TRACEABILITY.md) R-066).
