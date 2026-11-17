## 2026-11-17 - Account service runs on Windows; release test knows setup-only runners

### Fixed
- The account service (`p2p-accounts`) refused its own data folder on Windows, where Go reports every file as 0666 and every folder as 0777 (found by local-ci on the PC, `TestStoreFiles`). Its owner-only checks now read the access list (DACL) on Windows, and the folder and files it creates get a protected owner-only DACL ([data files](files/account-service-data.md)). POSIX behaviour is unchanged.
- `scripts/test_release.py` failed on main because `setup.sh --sandbox desktop-commander-debian12` has no release image. That runner is deliberately built on the volunteer's machine; `release.py` now names it in `SETUP_ONLY_SANDBOXES` and the test checks that it is not published.

### Tests
- Account service tests with the race detector, Windows vet and test build ([run](../HistoryTest/runs/2026-11-17_131158Z_accounts_2cf072d/RUN.md)); the Windows run itself is the PC's local-ci. Release tests 39 of 39 ([run](../HistoryTest/runs/2026-11-17_131202Z_release_2cf072d/RUN.md)).

