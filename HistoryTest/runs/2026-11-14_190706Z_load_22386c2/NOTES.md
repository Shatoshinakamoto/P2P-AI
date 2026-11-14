# Notes for 2026-11-14_190706Z_load_22386c2

## 2026-11-14 19:17 UTC

Imported: the recorder's own capture failed on Windows (WinError 32: load-soak.sh's background sampler still held the output pipe; fixed in load-soak.sh afterwards). The logs are load-soak.sh's own files.

## 2026-11-14 19:28 UTC

Correction to the failures text: the 5 s connect bound added afterwards did not remove the 30 s wait (rerun 2026-11-14_192101Z_load_fdf2ab9 still shows 10 s and 30 s). The cause is still open; see that run's NOTES.md.
