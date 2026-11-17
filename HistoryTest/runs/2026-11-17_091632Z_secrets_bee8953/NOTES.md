# Notes for 2026-11-17_091632Z_secrets_bee8953

## 2026-11-17 12:44 UTC

45 findings in history, none from this change: the five rotated .env values of 3a6d2fd are ignored as intended. Sampled findings are test fixtures and placeholders (e.g. p2p-test-0123..., AAAA PEM bodies, token=[REDACTED:secret] in sanitiser tests) plus copies of them in older HistoryTest inputs; the working-tree scan shows 42 of the same kind. Triage of these fixtures (allowlist or rewrite) is handed to the security thread.
