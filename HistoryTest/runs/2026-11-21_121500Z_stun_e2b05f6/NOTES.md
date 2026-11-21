# Notes for 2026-11-21_121500Z_stun_e2b05f6

## 2026-11-21 12:16 UTC

Counts: volunteer_options 17/17, volunteer_reach 12/12 (incl. compose overlay render with Compose v5.7.1), desktop core lib 61/61 + options_list 11/11, app node tests 18/18, ui-smoke 68/68 (light+dark), Go p2preach+p2pegress ok. Total 187 passed, 0 failed. The driver script (stun-tests.sh, args: repo root, screenshot folder) ran: volunteer_options.py check + render --check; cd scripts && python3 -m unittest test_volunteer_options; python3 -I scripts/test_volunteer_reach.py; bash -n deploy/volunteer/setup.sh; in P2P-AI-Desktop/core cargo test --lib and cargo test --test options_list; in P2P-AI-Desktop/app npm run check, npm test, npm run build, node tests/ui-smoke.mjs SHOTS; in P2P-AI-Nodes/Go go test ./cmd/p2preach/ ./cmd/p2pegress/. Reproduce by running those commands in order at commit e2b05f6.
