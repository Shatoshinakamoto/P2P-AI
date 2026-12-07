# Notes for 2026-12-07_093027Z_volunteer_781193c

## 2026-12-07 09:31 UTC

Verdict context: the 3 failures are in test_volunteer_options.py (setup.sh --offer-relay from main PR 683 has no options.json entry). They fail on origin/main f26f66dc too; this change touches neither setup.sh nor options.json. All other suites passed (dev_orchestrator, upstreams, roles, gateway_sandbox, join, reach). Reported to the network reach thread.
