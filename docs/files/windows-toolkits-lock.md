# `deploy/volunteer/windows/toolkits.lock`: the Windows VM's optional toolkits

Added 2026-11-17. Pheonix asked for checkboxes for "toolkits to be installed to the windows os environment" and, on the
decision card "Get the Windows toolkits into the VM how?", chose **Setup downloads them**.

## What it is and who reads it

| | |
|---|---|
| Location | `deploy/volunteer/windows/toolkits.lock` |
| Read by | `deploy/volunteer/windows/fetch-toolkits.sh` (build stage `toolkits` of `deploy/Dockerfile.windows-vm`), then, for the chosen lines only, `oem/p2p/install-toolkits.ps1` inside the VM (as `C:\OEM\toolkits\toolkits.lock`) |
| Chosen by | `setup.sh --windows-git`, `--windows-python`, `--windows-node`, `--windows-pwsh` (the Setup page's four checkboxes in the Windows VM group, with **Select all**), passed to the image build as `WINDOWS_TOOLKITS` (for example `git,python`) and recorded in `.env` as `P2P_WINDOWS_TOOLKITS` |
| Approve changes | the project owner (Pheonix), with a SECURITY-LOG entry |

## Format

`#` comment lines, then one line per toolkit with five fields separated by single spaces:

```
name version file sha256 url
git 2.56.1 Git-2.56.1-64-bit.exe c330c72e…a559 https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.1/Git-2.56.1-64-bit.exe
```

| Field | Allowed | Checked by |
|---|---|---|
| name | `git`, `python`, `node`, `pwsh` | both scripts |
| version | `^[0-9][0-9A-Za-z.+-]{0,31}$` | fetch-toolkits.sh |
| file | `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` (no path) | both scripts |
| sha256 | 64 lowercase hex | both scripts: the file must match before it is kept (build) and before it runs (VM) |
| url | `https://` only | fetch-toolkits.sh |

## Entries

| Name | Version | Source of the hash (checked 2026-11-17) | Installed to | How it installs |
|---|---|---|---|---|
| git | Git for Windows 2.56.1 (release of 2026-11-10) | GitHub's asset digest on the official `git-for-windows/git` release | `C:\Program Files\Git` | `/VERYSILENT /NORESTART /NOCANCEL /SP- /SUPPRESSMSGBOXES /NOICONS /ALLUSERS` |
| python | Python 3.14.10 (2026-10-26) | SHA-256 of the file downloaded over TLS from python.org on 2026-11-17 (python.org publishes Sigstore bundles, not a hash list) | `C:\Program Files\Python314` | `/quiet InstallAllUsers=1 PrependPath=0 Include_test=0 Include_launcher=0 Shortcuts=0 AssociateFiles=0` |
| node | Node.js 26.13.1 LTS "Lithium" (security release of 2026-11-10) | `https://nodejs.org/dist/v26.13.1/SHASUMS256.txt`; the cloud download matched it | `C:\Program Files\nodejs` | `msiexec /i … /qn /norestart ADDLOCAL=NodeRuntime,npm` |
| pwsh | PowerShell 7.7.0 (2026-11-10) | GitHub's asset digest on the official `PowerShell/PowerShell` release; 7.7 ships a zip for x64, no MSI | `C:\Program Files\PowerShell\7` | `Expand-Archive` |

Each line was added on 2026-11-17 at Pheonix's request, for jobs that need these tools on the Windows node.

## How the runner finds them

`config.ps1` adds each of these folders to the runner's `P2P_SANDBOX_PATH` when it exists, at every VM start:
`Git\cmd`, `Python314`, `Python314\Scripts`, `nodejs`, `PowerShell\7` under `C:\Program Files`. The list is fixed
in the script, never read from a file or the configuration CD (CWE-426), and only administrators can write there.

## How to change an entry

1. Take the new version's SHA-256 from the publisher (release digest, SHASUMS256, or the Sigstore-verified file).
2. Change version, file, hash and URL on the one line together; keep the name.
3. If the install folder changes (a new Python minor version), change `install-toolkits.ps1` and the fixed list in
   `config.ps1` in the same commit.
4. Run `python3 scripts/test_volunteer_roles.py` and rebuild the VM image on a machine with KVM; log the change in
   `docs/SECURITY-LOG.md`.

To check the Python file yourself: `python -m pip install sigstore` then
`python -m sigstore verify identity --bundle python-3.14.10-amd64.exe.sigstore --cert-identity hugo@python.org
--cert-oidc-issuer https://github.com/login/oauth python-3.14.10-amd64.exe` (the release manager's identity is listed
on python.org's Sigstore page).

## Risks of misconfiguring it

* A wrong hash fails the image build (safe). A hash taken from an untrusted copy defeats the check: only take it from
  the publisher.
* The toolkits install once, at the VM's first install. Ticking one later and rebuilding the image does not add it to
  an installed VM: remove the VM's disk (`docker volume rm` of the Windows volume, see
  [features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)) and prepare again.
* The VM gets no updates in run mode, so these versions age: bump them here when the publisher ships a security fix.
* The runner's capability record (`P2P_SANDBOX_PLATFORM=auto`) reports the OS and CPU only, not these toolkits yet
  (TODO: report them like the Linux probe does).

## Test evidence

* Cloud: list refusals, lock shape and a real Node.js download against its pin: [run](../../HistoryTest/runs/2026-11-17_030423Z_volunteer_16e1629/RUN.md).
* PC dk17 found the build failing on a missing parent folder: [run](../../HistoryTest/runs/2026-11-17_030930Z_volunteer_ceb78be/RUN.md); after the fix dk18 downloaded all four and matched every pin: [run](../../HistoryTest/runs/2026-11-17_031400Z_volunteer_e6f6814/RUN.md).
* Not yet: installing them in a real VM (the prepare step takes hours).
