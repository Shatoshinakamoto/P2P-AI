# Notes for 2026-11-12_185902Z_backup-pins_2c91c6b

## 2026-11-12 18:59 UTC

NEGATIVE CONTROL (expected exit 1): TypeScript pin check reverted to the pre-fix secureConnect-only form; test/pins.test.ts then fails 'leaf not listed' because a reused keep-alive socket skips the pin. Reverted before commit.
