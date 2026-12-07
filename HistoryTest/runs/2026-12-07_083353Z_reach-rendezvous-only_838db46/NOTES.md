# Notes for 2026-12-07_083353Z_reach-rendezvous-only_838db46

## 2026-12-07 08:37 UTC

Counts: TS protocol 18/18, TS directory 34/34, Go node package ok (2 named rendezvous-only tests), Go gateway package ok (4 named reach tests). The recorder's 'passed 6' counts only the verbose --- PASS lines. Script /tmp/rn/run-rv.sh, kept verbatim: #!/usr/bin/env bash ;; # Rendezvous-only adverts (ADR-026 option C): TypeScript protocol vectors and tests, the whole Go node package and ;; # command, and the whole Go gateway package (shared-vector byte match + refusals). Run from the repository root. ;; set -euo pipefail ;; echo "== ts: decentralized/protocol" ;; (cd decentralized/protocol && npm test 2>&1 | grep -E '^# (tests|pass|fail)|^not ok') ;; echo "== ts: decentralized/directory (reads adverts through the protocol library)" ;; (cd decentralized/directory && npm test 2>&1 | grep -E "^# (tests|pass|fail)|^not ok") ;; echo "== go: node package + command" ;; (cd P2P-AI-Nodes/Go && go vet ./internal/node/ ./cmd/p2pnode/ && go test -count=1 ./internal/node/ ./cmd/p2pnode/ && go test -count=1 -v -run 'Rendezvous|PunchOnly' ./internal/node/ 2>&1 | grep -E '^(--- |ok|FAIL)') ;; echo "== go: gateway package" ;; (cd P2P-AI-Gateways/Go && go vet ./internal/gateway/ && go test -count=1 ./internal/gateway/ && go test -count=1 -v -run 'RendezvousOnly|DiscoveryReach' ./internal/gateway/ 2>&1 | grep -E '^(--- |ok|FAIL)') ;;

## 2026-12-07 08:43 UTC

After merging origin/main into the branch (merge commit 911914bd): go vet + go test -count=1 on the gateway package (ok, 134.7 s), node package and lanfind (ok) re-run by hand, not through the recorder; output not captured beyond the ok lines.
