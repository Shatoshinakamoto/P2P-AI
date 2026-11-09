# `build.ps1`: build the P2P-AI Node Windows installer

## Purpose
Tests, freezes, optionally signs and packages the Node Manager and the Python node into a Windows installer and a
portable zip, with notices, an SBOM and checksums. Feature page:
[features/node-windows-installer.md](../features/node-windows-installer.md).

## Synopsis
```
powershell -ExecutionPolicy Bypass -File P2P-AI-Nodes\Python\packaging\windows\build.ps1
    [-Version v1.2.3[-rc.N]] [-Python <python.exe>] [-SignThumbprint <40 hex>] [-TimestampUrl <url>]
    [-SignTool <signtool.exe>] [-Iscc <ISCC.exe>] [-NoInstaller] [-SkipTests]
```
`-ExecutionPolicy Bypass` applies to this one process only; it does not change the machine's policy. Alternatively
unblock the file (`Unblock-File`) and run it from a PowerShell session whose policy allows local scripts.

## Privileges
A normal user account. The script never needs or requests administrator rights. Prerequisites on the build PC:
Python 3.11+ (3.13 recommended), Inno Setup 6 (unless `-NoInstaller`), and the Windows SDK only when signing.
Internet access to PyPI (pip downloads the pinned files).

## Parameters
| Parameter | Type | Default | Allowed values | What it does | Security notes |
|---|---|---|---|---|---|
| `-Version` | string | `v` + `p2pmanager.VERSION` | `v1.2.3` or `v1.2.3-<pre>` (letters, digits, dots) | Release version: output folder `dist\<Version>`, file names, installer version (numeric part) | Validated by pattern; ends up in file names, so no spaces or other characters |
| `-Python` | path | `py -3`, else `python` on PATH | Python 3.11+ | Interpreter that creates the build venv | Use a Python from python.org or the Microsoft Store; the build venv isolates packages |
| `-SignThumbprint` | string | `$env:P2P_SIGN_CERT_SHA1` | 40 hex characters | Signs both programs and the installer with that code-signing certificate | The private key stays in the certificate store or token; nothing secret is passed on the command line |
| `-TimestampUrl` | URL | `$env:P2P_SIGN_TIMESTAMP_URL` | `http(s)://...` | RFC 3161 timestamp server (from your CA) | Required when signing, so signatures stay valid after the certificate expires |
| `-SignTool` | path | newest x64 `signtool.exe` in the Windows 10/11 SDK | | signtool to use | |
| `-Iscc` | path | Inno Setup 6 in Program Files (x86), Program Files, or `%LOCALAPPDATA%\Programs` | | Inno Setup compiler | |
| `-NoInstaller` | switch | off | | Build only the portable zip | |
| `-SkipTests` | switch | off | | Skip the test suite and the frozen-build smoke test | Never for builds you publish |

## Environment variables
| Variable | Read by | Meaning |
|---|---|---|
| `P2P_SIGN_CERT_SHA1` | build.ps1 | Default for `-SignThumbprint` |
| `P2P_SIGN_TIMESTAMP_URL` | build.ps1 | Default for `-TimestampUrl` |
| `P2P_BUILD_VERSION`, `P2P_BUILD_ICON` | p2p-node.spec | Set by build.ps1 for PyInstaller; removed afterwards |
| `P2P_NODE_GPU_PROBE=0` | tests, smoke test | Set during the test step and for the smoke test's node so they do not probe the build PC's GPU |

## Third-party commands used
| Command | Flags used | Why | Docs |
|---|---|---|---|
| `python -m venv` | | Fresh, isolated build environment | https://docs.python.org/3/library/venv.html |
| `pip install` | `--require-hashes`, `--only-binary :all:`, `--no-input`, `--disable-pip-version-check`, `-r` | Only the pinned, hash-checked wheels | https://pip.pypa.io/en/stable/cli/pip_install/ |
| `python -m pytest` | `-q`, `-p no:cacheprovider` | Test suite; no cache folder written | https://docs.pytest.org |
| `python -m PyInstaller` | `--noconfirm`, `--clean`, `--distpath`, `--workpath`, spec file | Freeze; clean cache each time | https://pyinstaller.org/en/stable/usage.html |
| `signtool sign` | `/sha1`, `/fd SHA256`, `/tr`, `/td SHA256`, `/d` | Authenticode with SHA-256 and an RFC 3161 timestamp | https://learn.microsoft.com/windows/win32/seccrypto/signtool |
| `ISCC.exe` | `/Q`, `/D<name>=<value>`, `/O<dir>` | Compile `installer.iss` | https://jrsoftware.org/ishelp/topic_compilercmdline.htm |
| `Get-AuthenticodeSignature`, `Get-FileHash`, `Compress-Archive` | | Check signatures, SHA-256, zip | PowerShell docs |

Dangerous options deliberately not used: PyInstaller `--onefile` (unpacks to `%TEMP%`), `--upx-dir`, `--uac-admin`;
pip `--trusted-host`, `--index-url` overrides, `--no-deps` without hashes; signtool `/f <pfx> /p <password>`.

## Output
| File | Contents |
|---|---|
| `dist\<Version>\windows\P2P-AI-Node-Setup-<Version>.exe` | Installer (signed if a thumbprint was given) |
| `dist\<Version>\windows\P2P-AI-Node-portable-<Version>.zip` | Same programs without an installer |
| `dist\<Version>\sbom\node-windows.cdx.json` | CycloneDX 1.6 SBOM |
| `build\node-windows\SHA256SUMS.txt` | SHA-256 of the three files above (`sha256sum` format) |
| `build\node-windows\dist\P2P-AI-Node\` | The frozen folder (for local testing) |
| `build\node-windows\THIRD-PARTY-NOTICES.txt` | Also inside the installer and zip |
`dist\` and `build\` are git-ignored. For a release, copy `dist\<Version>\windows\` and
`dist\<Version>\sbom\node-windows.cdx.json` into the release machine's `dist/<Version>/` and run
[`scripts/release.py sign`](release.md) there; it writes and signs `dist/<Version>/SHA256SUMS` over every file
([features/release-process.md](../features/release-process.md) section 4.5).

## Exit codes
0 success; 1 any failed step (PowerShell prints which). Unsigned builds succeed with a warning.

The frozen-build smoke test (`smoke_frozen.py`, after PyInstaller) prints one `PASS`/`FAIL` line per check and
`ALL PASS` at the end. It uses only 127.0.0.1 with ports the OS picks, a temporary folder it deletes, and a
throwaway mock gateway key; a failure there stops the build before anything is signed or packaged.

## Examples
Unsigned local build:
```
powershell -ExecutionPolicy Bypass -File P2P-AI-Nodes\Python\packaging\windows\build.ps1
```
Zip only, specific Python:
```
.\build.ps1 -NoInstaller -Python C:\Python313\python.exe
```
Signed release candidate:
```
$env:P2P_SIGN_CERT_SHA1 = "<thumbprint of your code-signing certificate>"
$env:P2P_SIGN_TIMESTAMP_URL = "<your CA's RFC 3161 URL>"
.\build.ps1 -Version v1.0.0-rc.1
python -I scripts\release.py sign --version v1.0.0-rc.1      # needs COSIGN_PASSWORD; see release.md
```
