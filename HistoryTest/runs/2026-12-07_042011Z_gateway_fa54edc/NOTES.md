# Notes for 2026-12-07_042011Z_gateway_fa54edc

## 2026-12-07 04:20 UTC

Analysis: below about 100 models a full resend (raw) is smaller than the 256-bucket table alone (17,408 B hex); at the 256-model cap a bucket exchange with one changed entry moves 17,653 B against 41,828 B raw, but with gzip the full record is 11.7 KB against about 10 KB for the table, plus one extra round trip. Inventories are capped at 256 models (fedMaxModels), so bucket-level anti-entropy for member to hub/master is not built: no real improvement (owner rule 2026-12-06). Revisit only if the cap rises above about 1,000 entries.
