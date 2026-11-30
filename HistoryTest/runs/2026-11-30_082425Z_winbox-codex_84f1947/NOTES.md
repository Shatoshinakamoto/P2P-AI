# Notes for 2026-11-30_082425Z_winbox-codex_84f1947

## 2026-11-30 10:35 UTC

2026-11-30 10:35Z correction: the checks elevated_loopback_blocked and elevated_outbound_blocked in this run are NOT valid evidence. The probe sent no SystemRoot in the job environment, so Winsock inside the sandbox failed to load (curl: 'The requested service provider could not be loaded or initialized'), and nothing could connect at all. Re-checked on the PC with wb8_net.py: with the old helper curl fails with that Winsock error; with the helper that sets SystemRoot, outbound to 1.1.1.1:443 is blocked by Codex's firewall rule ('Bad access') but a 127.0.0.1 listener IS reached. The other 17 checks stand. Fix and new evidence: P2P-AI's own WFP block (netblock.rs) and the next winbox-codex run.
