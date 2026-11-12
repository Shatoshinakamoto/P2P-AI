# Notes for 2026-11-12_185927Z_backup-pins_2c91c6b

## 2026-11-12 18:59 UTC

deploy/peer-node/setup.sh refuses malformed --pin lists (bad entry, 5 pins, trailing comma, non-hex) with exit 2; --help lists HEX[,HEX...].
