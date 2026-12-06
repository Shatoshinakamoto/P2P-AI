# Setup options gated by hardware (desktop app)

Status: added 2026-12-06 (requested by Pheonix: "when a user launches it and sees the setup page it should only
properly show docker options and the other options if the user meets the minimum hardware requirements for it; if
not it should obscure it explaining hardware issues and why they don't meet it").

## 1. Overview

The desktop app's Setup page now reads what this computer has (processor threads, memory, free disk on the setup
folder's drive, hardware virtualization, GPUs) and compares it with the minimum hardware each choice needs:

- **Below the setup's minimum** (Docker or Podman cannot run here): the whole "Choices for this computer" form is
  greyed out and blurred, **Set up** and **Start** are disabled, and "This computer" explains which minimum fails
  (for example "Needs 4 GB of memory or more; this computer has 2 GB") and why. When virtualization is the cause the
  **Turn on virtualization** steps appear.
- **An option this computer cannot run** (for example the Windows VM on an 8 GB laptop): its control is disabled,
  with a note "Not available on this computer", the shortfall and the reason.
- **A choice value it cannot run** (for example the "GPU with 16 GB or more" profile on an 8 GB GPU): the value is
  disabled in the list with "(not on this computer)", and "Why N choices are greyed out" lists each reason.
- Recommended all-in-one values that do not fit are left out on a new setup, and named in the message bar.
- **Show anyway** (added the same day at Pheonix's request): a checkbox under "This computer", offered when anything
  is greyed out. After one confirmation every choice is usable again; the notes stay as warnings ("shown anyway"),
  nothing is put back to its default, and the shell skips only the minimum-hardware check for that request
  (`hardware_override`). It is not saved: the next start greys things out again.

## 2. How it works

```mermaid
flowchart LR
  P[core hardware::probe] -->|Facts| S[shell: hardware_facts, cached per folder]
  S --> V[Setup page: model.ts shortfalls]
  L[options.json hardware entries] --> V
  V -->|greyed out + reasons, toRequest drops| R[run_setup]
  L --> C[core hardware::check_request]
  S --> C
  R --> C -->|ok| setup.sh
```

- `P2P-AI-Desktop/core/src/hardware.rs`: `probe` (Windows: one fixed PowerShell script for memory, virtualization,
  free disk and display adapters from the registry; Linux: `/proc/meminfo`, `/proc/cpuinfo`, `/sys/class/drm`,
  `/dev/kfd`, `df -Pk`; macOS: `sysctl`, `df -Pk`; any OS: `nvidia-smi` when present). `shortfalls` and
  `check_request` compare facts with the entries.
- `deploy/volunteer/options.json`: `hardware` at the top level and on options and choice values. Format and every
  entry with its reason: [files/volunteer-options.md](../files/volunteer-options.md#hardware-objects-hardware).
- Shell (`main.rs`): `hardware_facts(dir, refresh)` probes once per setup folder (Check again re-reads);
  `run_setup` runs `check_request` before `setup.sh`.
- View: `model.ts` mirrors the rules (`baseShortfalls`, `optionShortfalls`, `choiceShortfalls`, `fitToHardware`,
  and `toRequest` drops greyed-out values); `components/HardwareCheck.tsx` draws the facts line and notes.

Unified memory (Apple Silicon) counts three quarters of the main memory as GPU memory. A Windows computer that already
runs a hypervisor (WSL 2, Hyper-V) counts as "virtualization on" even though Windows then reports the firmware flag
as off.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Command injection through the probe | Fixed programs with argument lists; the folder goes to `df` after `--`; only one checked drive letter reaches the PowerShell script | CWE-78, CWE-88 |
| Hostile or huge probe output | 16 KB cap, values reduced to digits or fixed vendor words, never echoed raw | CWE-20, CWE-400, CWE-117 |
| Markup in requirement texts | `why` is 1-300 plain-text characters (validated in Python and Rust), rendered as React text | CWE-79 |
| A changed webview setting up an unrunnable choice | `run_setup` re-checks with `check_request`; `hardware_override` (Show anyway, confirmed once, not saved) skips only this check, never the allow-lists or `opens` confirmations | NIST SI-10, CM-7 |
| A broken list locking everyone out | An option's default value may never need hardware (both checkers refuse it), and unknown facts never block | NIST CM-7 (least functionality without denial) |

Fail-open on unknown facts is deliberate: this is a usability gate, not an access control, and `setup.sh` still
makes its own checks (KVM, Docker's memory for the VM, `/dev/kfd`).

## 4. How to use it

Open the app. The Setup folder panel shows "This computer" with the facts and a badge. Greyed-out choices say what is
missing. After changing hardware or firmware (for example turning on virtualization), press **Check again**.

To add or change a requirement, edit `deploy/volunteer/options.json`, run `python3 -I scripts/volunteer_options.py
check` and `python3 -I scripts/setup_bundle.py update`, and add the reason to the entries table in
[files/volunteer-options.md](../files/volunteer-options.md).

## 5. Dependencies

None added (standard library and the existing serde crates in the core; React in the view).

## 6. Limitations and known risks

- GPU memory on Windows comes from the registry (`HardwareInformation.qwMemorySize`); some drivers store it in
  another form, which then reads as 0 GB and greys out GPU profiles. **Check again** does not help; choose `auto`.
- AMD Ryzen AI "Halo" style unified memory on Linux/Windows is not detected as unified; the unified profiles are gated
  by total memory only.
- The Windows VM's need uses the VM memory chosen at the time; at the default 8 GB it needs 12 GB of memory.
- With **Show anyway** a person can start a setup this computer cannot carry; setup.sh's own checks (KVM, Docker's
  memory for the VM) still stop the Windows VM, but other choices may fail late or run slowly.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| "virtualization off" on Windows though Docker runs | Press Check again; if it stays, report it (the probe reads `VirtualizationFirmwareEnabled` and `HypervisorPresent`) |
| Facts say "unknown" | The probe program failed (PowerShell blocked, `df` missing); nothing is greyed out for unknown facts |
| Set up says "this computer cannot run the container setup" | The baseline failed in the shell; see "This computer" for the reason |

## 8. Test evidence

- Cloud: [2026-12-06_111351Z_desktop_ef0e716](../../HistoryTest/runs/2026-12-06_111351Z_desktop_ef0e716/RUN.md), **pass**: core `cargo test`, `npm test` 39/39, tsc, shell clippy,
  options check.
- PC probe: [2026-12-06_111628Z_desktop_010dcc5](../../HistoryTest/runs/2026-12-06_111628Z_desktop_010dcc5/RUN.md), **pass**: the Windows script read 96 GB, virtualization on, AMD RX 7900 XT 20 GB + RX 580 8 GB. 
- PC click-through: [2026-12-06_114346Z_desktop_304fc6c](../../HistoryTest/runs/2026-12-06_114346Z_desktop_304fc6c/RUN.md),
  **pass** 6/6 (real facts, greyed values, faked small PC greys everything and disables Set up, Show anyway on and
  off). Two earlier attempts found and fixed bugs: every Windows fact read "unknown" (the PowerShell probe exited 1
  on an unreadable registry subkey; now `exit 0`) and free disk read from the app's own drive (the page now reads
  only for the setup folder, newest read wins).
