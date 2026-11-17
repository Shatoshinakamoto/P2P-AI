# Notes for 2026-11-17_082158Z_tandemforge_73a7764

## 2026-11-17 08:24 UTC

Real failure, kept as is. Stop was pressed while the follow-up step was still uploading, before a gateway run existed: TandemForge at 73a7764 then recorded no 'stopped' event (only project, uploaded), and a Stop during the start request could have left a run working on the node. Fixed in TandemForge 2a94c32 (Stop covers the whole mission from the upload on; the start is shielded so its run id is learned and the run cancelled) with two new unit tests; the UI check now presses Stop once the run exists so the gateway cancel is checked (P2P-AI 44499a8b). See the next tandemforge run.
