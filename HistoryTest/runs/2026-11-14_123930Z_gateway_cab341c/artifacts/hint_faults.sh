#!/usr/bin/env bash
# Deliberate-fault check of the S1b hint line: each fault must make the hint tests fail. The file is restored after
# every fault (trap), so the checkout ends unchanged.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)/P2P-AI-Gateways/Go"
f=internal/gateway/experience_hints.go
bak=$(mktemp)
cp "$f" "$bak"
trap 'cp "$bak" "$f"; rm -f "$bak"' EXIT
caught=0; total=0
while IFS='|' read -r label expr; do
  total=$((total+1)); cp "$bak" "$f"; sed -i "$expr" "$f"
  if cmp -s "$f" "$bak"; then echo "NOT APPLIED: $label"; continue; fi
  if go test ./internal/gateway -run 'ExperienceHints' -count=1 >/dev/null 2>&1; then echo "SURVIVED: $label"; else echo "caught: $label"; caught=$((caught+1)); fi
done <<'LIST'
the setting is ignored (hints always on)|s/|| !s.g.Cfg.ExperienceHints //
the origin-trust check is dropped|s/trustRank(r.OriginTrust) < need/false/
the evidence threshold is dropped|s/e.Passed >= expHintMinEvidence \&\& //
the tool allow-list is dropped|s/if !isStr || !ok\[n\]/if !isStr/
foreign records are read too|s/for _, r := range s.f.Records {/for _, r := range append(append([]*expRecord{}, s.f.Records...), s.ff.Records...) {/
LIST
echo "faults caught: $caught of $total"
[ "$caught" = "$total" ]
