# Windows installer for the P2P-AI Node

## 1. Overview
People who supply compute on Windows should not need Python, a terminal or a git checkout. The Windows installer
(`P2P-AI-Node-Setup-<version>.exe`) installs the [Node Manager](node-manager.md) and the Python node as two
ready-to-run programs, adds a Start menu entry that opens the dashboard and tray icon, and can start the node when
the user signs in. A portable `.zip` of the same files is built next to it.

It is phase 3 of `P2P-AI-Nodes/docs/GUI-PLAN.md` and [gui-roadmap.md](../gui-roadmap.md) ("packaged installers"),
REQUIREMENTS R-066, and the Windows part of R-001 (installer for compute suppliers). Added 2026-11-08.

## 2. How it works
```mermaid
flowchart TB
  R[requirements-build.txt<br/>exact versions + SHA-256] --> V[fresh venv<br/>pip --require-hashes --only-binary]
  V --> T[pytest: node + manager]
  T --> P[PyInstaller p2p-node.spec<br/>one folder]
  P --> M[p2p-node-manager.exe<br/>windowed]
  P --> N[p2pnode.exe<br/>console]
  M & N --> K[smoke_frozen.py<br/>frozen manager + node vs mock gateway]
  K --> S{thumbprint set?}
  S -- yes --> A[signtool: Authenticode SHA-256 + timestamp]
  S -- no --> U[unsigned, warning]
  A & U --> C[collect_notices.py<br/>notices + CycloneDX SBOM]
  C --> I[Inno Setup installer.iss] --> SI[sign setup.exe if thumbprint]
  C --> Z[portable .zip]
  SI & Z --> H[SHA-256 checksums]
```
Build (on Windows, by `packaging\windows\build.ps1`, see [commands/build-node-windows.md](../commands/build-node-windows.md)):
1. A fresh virtual environment gets exactly the packages in `requirements-build.txt`, hash-checked, wheels only.
2. The node and manager test suite runs.
3. PyInstaller builds one folder with two programs:
   * `p2p-node-manager.exe` (no console window): dashboard server, tray icon, start/stop;
   * `p2pnode.exe` (console program): the Python node. The manager starts it with a hidden console so the tools the
     node runs for hardware detection (`nvidia-smi`, PowerShell) do not flash windows.
4. A smoke test runs the frozen programs: the manager starts `p2pnode.exe`, which must register with a mock gateway
   on 127.0.0.1; sign-in, the page, the node log and Stop are checked too. This catches anything PyInstaller did not
   collect before it is signed or shipped.
5. Both are Authenticode-signed when a certificate thumbprint is given.
6. `THIRD-PARTY-NOTICES.txt` (licences and source locations of everything bundled) and a CycloneDX 1.6 SBOM
   (`node-windows.cdx.json`, with the SHA-256 of both programs) are written.
7. Inno Setup builds the installer; it is signed too when a thumbprint is given. A portable `.zip` is also made.
8. SHA-256 checksums are written.

Output follows the release layout of [release-process.md](release-process.md):
`dist\<version>\windows\P2P-AI-Node-Setup-<version>.exe`, `dist\<version>\windows\P2P-AI-Node-portable-<version>.zip`,
`dist\<version>\sbom\node-windows.cdx.json`. The release step ([`scripts/release.py sign`](../commands/release.md)) then
writes `dist\<version>\SHA256SUMS` over all of them and signs it with cosign (`SHA256SUMS.sigstore.json`). A stand-alone build also gets
`build\node-windows\SHA256SUMS.txt`.

What the installer does on the user's PC:
* installs for the current user only into `%LOCALAPPDATA%\Programs\P2P-AI Node` (no administrator prompt);
* creates the data folder `%LOCALAPPDATA%\P2P-AI-Node` (config, identity key, enrollment token, logs);
* adds Start menu entries "P2P-AI Node" (runs `p2p-node-manager.exe --config "%LOCALAPPDATA%\P2P-AI-Node\node.json"
  --tray`) and "P2P-AI Node - third-party notices";
* optionally (unchecked by default) adds a per-user sign-in entry that also starts the node (`--start-node
  --no-browser`);
* tells the user if Ollama is not installed (it is not bundled);
* offers to open the dashboard when it finishes, where the first-run settings form and token field are.

Uninstalling stops the manager and the node it started, removes the program files, the Start menu entries and the
sign-in entry, and **keeps** `%LOCALAPPDATA%\P2P-AI-Node` (the node's identity), saying where it is.

## 3. How it is secure
| Threat | Control | Standard |
|---|---|---|
| Tampered or substituted build dependency | Every package and sub-dependency pinned to an exact version with the SHA-256 of every published file; `--require-hashes --only-binary :all:` (no source builds running setup code); fresh venv per build; scripts that read build data run with `python -I` | SLSA build integrity, NIST SP 800-161, SSDF PS.2/PW.4, CWE-494, CWE-427 |
| Known-vulnerable dependency | `pip-audit` on `requirements-build.txt` before each change (2026-11-08: none; pytest moved to 9.2.0 because 8.4.2 has CVE-2025-71176) | SSDF RV.1, NIST RA-5 |
| Tampered download | Authenticode signature on both programs and the installer when a certificate is available; SHA-256 checksums always; release checksums signed with cosign by the release step | SSDF PS.2, NIST SI-7, CWE-345 |
| Installer or app running with too many rights | Per-user install (`PrivilegesRequired=lowest`), never elevated; `uac_admin` off; autostart via the per-user Run key only | NIST AC-6, CIS |
| Other local users reading the node's key or token | Data folder under the user's profile (default ACL: that user, SYSTEM, Administrators); the manager writes files owner-only | NIST SC-28, CWE-732 |
| DLL/program planting or swapped files at start | One-folder build run from the user-owned install folder (a one-file build would unpack to `%TEMP%` on each start); the manager finds `p2pnode.exe` by its own path, `taskkill` by full System32 path | CWE-377, CWE-426, CWE-427 |
| Hidden or unknown components | CycloneDX SBOM with versions, purls, licences and the programs' SHA-256; unused toolkits and Pillow codecs excluded from the bundle | SSDF PS.3.2, CISA SBOM minimum elements |
| Licence non-compliance (LGPL) | pystray and python-xlib shipped as replaceable `.py` files; all licence texts and source locations in `THIRD-PARTY-NOTICES.txt` | LGPL-3.0 section 4 |
| Lost audit trail in a windowed app | The manager's log goes to `%LOCALAPPDATA%\P2P-AI-Node\logs\manager.log` (rotated, 5 x 1 MiB) when there is no console | NIST AU-9, AU-12 |
| Antivirus false positives masking real problems | No UPX packing | - |
| Secrets in the build script | The signing certificate is chosen by thumbprint from the Windows certificate store or a token; no key file or password on the command line | CWE-798, CWE-214 |

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it
**Install (compute supplier):**
1. Install Ollama from https://ollama.com/download.
2. Download `P2P-AI-Node-Setup-<version>.exe` and the `SHA256SUMS` file (and `SHA256SUMS.sigstore.json` for a
   release) from the same place.
3. Check the download (section "Verify a download" below).
4. Run the installer. No administrator rights are needed. Leave "Start when I sign in" off unless you want the node
   to run whenever you are signed in.
5. The dashboard opens. Fill in **Change settings** with what the gateway operator gave you, save, paste the
   enrollment token, then press **Start node**.

**Verify a download** (PowerShell):
```
Get-FileHash -Algorithm SHA256 .\P2P-AI-Node-Setup-v0.1.0.exe
Select-String -Path .\SHA256SUMS -Pattern "P2P-AI-Node-Setup-v0.1.0.exe"
```
The two hashes must be identical. For a release, first check that `SHA256SUMS` itself is genuine, with the
project's public key `release-signing-key.pub` from a trusted place (see [commands/release.md](../commands/release.md)):
`python -I scripts/release.py verify --version v0.1.0 --dir <download folder> --public-key release-signing-key.pub`,
or without a checkout `cosign verify-blob --key release-signing-key.pub --bundle SHA256SUMS.sigstore.json
--insecure-ignore-tlog=true SHA256SUMS`. For a signed build, also check the publisher:
```
Get-AuthenticodeSignature .\P2P-AI-Node-Setup-v0.1.0.exe | Format-List Status, SignerCertificate
```
`Status` must be `Valid` and the signer the expected publisher. An unsigned build shows "Windows protected your PC"
(SmartScreen); only continue after the SHA-256 check passed.

**Build (maintainer):** see [commands/build-node-windows.md](../commands/build-node-windows.md).

## 5. Dependencies
All pinned with hashes in `P2P-AI-Nodes/Python/packaging/windows/requirements-build.txt`; details and licences in
[files/windows-installer-files.md](../files/windows-installer-files.md). Checked with `pip-audit 2.10.1` against
PyPI's advisory data on 2026-11-08: no known vulnerabilities (the OSV.dev API was not reachable from the build
environment).

| Name | Version | Shipped? | Purpose |
|---|---|---|---|
| Python | 3.11+ (built with the build machine's Python; 3.13 recommended) | yes (embedded runtime) | Runs both programs |
| cryptography (+ cffi, pycparser) | 50.0.2 (2.1.1, 3.12) | yes | Node's Ed25519 signatures |
| pystray, Pillow, six | 0.19.5, 13.0.0, 1.17.0 | yes | Tray icon |
| PyInstaller (+ hooks-contrib, altgraph, pefile, pywin32-ctypes, packaging, setuptools) | 6.22.3 | bootloader only | Freezing |
| pytest (+ iniconfig, pluggy, pygments, colorama) | 9.2.0 | no | Tests before packaging |
| Inno Setup | 6.x (installed on the build PC; version recorded in the build log) | no | Installer |
| Windows SDK signtool | from the SDK on the build PC | no | Authenticode (optional) |

## 6. Limitations and known risks
* **Unsigned until a code-signing certificate exists.** SmartScreen warns on unsigned installers; users must check
  the SHA-256 (and the cosign signature of `SHA256SUMS` for releases). Buying an OV/EV certificate (or using Azure
  Trusted Signing) is a project decision.
* **No automatic updates yet.** A new version is installed over the old one (same AppId); settings and identity stay.
* **Ollama is not bundled or managed.** The installer only checks that it is present.
* **Windows 10/11 x64 only.** No ARM64 build yet; macOS and Linux packages are later work.
* **Uninstall stops the node hard** (`taskkill /F /T`); jobs it was running fail over when the gateway notices.
  Stop in the dashboard or tray asks the node to shut down gracefully first (see [node-manager.md](node-manager.md)).
* **Checked on one Windows PC so far.** On 2026-11-09 the maintainer's PC (Python 3.12.0, Inno Setup 6.7.3) built the
  installer, installed it silently per user, ran the frozen smoke test on the installed copy (9/9 pass), and
  uninstalled it cleanly with the data folder kept. The tray icon has not yet been looked at on a real desktop, and
  the interactive wizard pages were not clicked through (the test used `/VERYSILENT`). The recipe also builds and
  passes the smoke test on Linux.
* **Build reproducibility:** builds are pinned but not bit-for-bit reproducible (timestamps, PyInstaller
  bootloader). No SLSA provenance attestation yet (tracked in MASTER-TODO).

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| "Windows protected your PC" when starting the installer | The build is unsigned. Check the SHA-256 first; then "More info" -> "Run anyway". |
| Installer says Ollama was not found | Install Ollama, then start the node from the dashboard. |
| Nothing happens when starting "P2P-AI Node" again | It is already running: use its tray icon (bottom right, maybe under the ^ arrow). |
| Dashboard shows "Node not running" and the log says `config error` | Fill in **Change settings** and save; the node needs a complete `node.json`. |
| Where are the logs? | Manager: `%LOCALAPPDATA%\P2P-AI-Node\logs\manager.log`. Node: the dashboard's "Node log". |
| `build.ps1`: "Inno Setup 6 (ISCC.exe) not found" | Install Inno Setup 6, pass `-Iscc`, or build the zip only with `-NoInstaller`. |
| `build.ps1`: pip "THESE PACKAGES DO NOT MATCH THE HASHES" | A download differs from the pinned file. Do not work around it; investigate (proxy, mirror, tampering). |
| `build.ps1`: "signing needs -TimestampUrl" | Pass your CA's RFC 3161 timestamp URL, or build unsigned. |
| Uninstall left `%LOCALAPPDATA%\P2P-AI-Node` | On purpose (node identity). Delete it yourself if you will not use the node again. |
