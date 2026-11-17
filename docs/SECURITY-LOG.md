## 2026-11-17 — Account service: owner-only file checks on Windows (DACL)
- **Type:** patch
- **CVE / CWE / advisory:** CWE-732, CWE-276, CWE-367 (none assigned)
- **Severity:** no CVSS; availability defect (start-up refused) rather than an exposure, since the old check failed closed
- **Affected:** `P2P-AI-Gateways/Go/internal/accounts` (`perms.go`, `perms_unix.go`, `perms_windows.go`, `store.go`, `tokens.go`, `server.go`); `go.mod` (`golang.org/x/sys` v0.48.0 now direct)
- **What changed:** on Windows the checks of the data folder, `accounts.json`, `signing.key`, `pairwise.key`, the admin key and the hub key read the DACL: access may be allowed only to the running account, SYSTEM and Administrators (OpenSSH for Windows' rule for private keys); a NULL DACL is refused. Files are checked through the open handle. Files the service writes get a protected DACL (running account and SYSTEM) before any secret is written; a folder it creates gets the same, inherited by its files. POSIX keeps 0600/0700.
- **Why it is secure now:** least privilege on secret files on both platforms (NIST AC-3, AC-6; CWE-732); protected DACLs cannot be widened by the parent folder's inherited entries; handle-based checks avoid a check/use race (CWE-367).
- **Verification:** `go test -race ./internal/accounts`, `GOOS=windows go vet` and test build ([run](../HistoryTest/runs/2026-11-17_131158Z_accounts_2cf072d/RUN.md)); the Windows run is local-ci on the PC. `golang.org/x/sys` v0.48.0: OSV query 2026-11-17 returned no advisories (latest is v0.50.0; kept at the version already in go.sum).

