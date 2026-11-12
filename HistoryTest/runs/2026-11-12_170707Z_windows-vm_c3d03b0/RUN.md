# 2026-11-12_170707Z_windows-vm_c3d03b0 — setup.sh --windows --windows-version 11e: KVM check on Docker Desktop (PC)

- **Date (UTC) / duration:** 2026-11-12T17:07:07Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c3d03b0 / not recorded
- **Area / components under test:** windows-vm (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Step 1 of the Windows VM release test: setup.sh --windows on the PC's Docker Desktop 29.9.2 (WSL2 kernel 6.18.58.1). Question: does setup detect missing KVM and stop cleanly.

## How it was run

bash deploy/volunteer/setup.sh --windows --windows-version 11e --mock-ollama --models mock-model:1b --force in Git Bash, capped at 5 minutes, then compose down and cleanup. Pre-check: docker run --device /dev/kvm busybox.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd29-c3d03b0` on 2026-11-12T17:07:07Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup built the p2p-ai/windows-vm:dev image (971 MB) and stopped with exit 2 at the KVM check: '--windows needs KVM, and this Docker engine has none (/dev/kvm is missing)...' with the hints for firmware virtualization and nestedVirtualization in .wslconfig. docker run --device /dev/kvm fails: no such file or directory. Host: firmware virtualization True, hypervisor present True, D: free 1027 GB. No Windows volume, no compose project and no container left; no Windows ISO downloaded.

passed 0, failed 0, skipped not counted.

## Failures and analysis

Steps 2 to 6 (install, VM boot, hardening check, trivy, cleanup) were not run: Docker Desktop's WSL2 VM exposes no /dev/kvm here, and the 4-hour download needs the user's go-ahead for Microsoft's evaluation terms. The setup behaved as designed; this is not a product fault. Observation: the image build (about 1 GB) happens before the KVM check, so a machine without KVM still pulls it.

## Verdict: partial

The KVM-missing stop is the tested result of step 1; the install itself is untested on this machine.

## How to reproduce

bash deploy/volunteer/setup.sh --windows --windows-version 11e --mock-ollama --models mock-model:1b --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd29-composels-after.log`: log of the run
- `logs/rd29-composels-before.log`: log of the run
- `logs/rd29-env.log`: log of the run
- `logs/rd29-freeD-gb.log`: log of the run
- `logs/rd29-images-windows-vm.log`: log of the run
- `logs/rd29-kernel.log`: log of the run
- `logs/rd29-kvm-device.log`: log of the run
- `logs/rd29-setup.log`: log of the run
- `logs/rd29-sha.txt`: log of the run
- `logs/rd29-virt.log`: log of the run
- `logs/rd29-volumes.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_170707Z_windows-vm_c3d03b0`
