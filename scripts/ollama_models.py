#!/usr/bin/env python3
"""ollama_models.py -- detect this machine's specs and pick (and optionally pull) the Ollama models it can run.

Purpose: development environments should start with a few capable models already downloaded, without the
operator guessing which fit. The script reads RAM, GPU vendor and VRAM, and free disk, takes the candidate
list deploy/ollama-models.json, and chooses per role (embedding, fast, general, coder) the largest model
that fits, within a disk budget. It prints the plan; with --pull it downloads through the real Ollama of the
Docker dev stack (deploy/compose.ollama.yml, job ollama-pull).

Inputs: the candidate JSON, local hardware (nvidia-smi, /sys/class/drm, /proc/meminfo, sysctl, Windows API) or
the --ram-gb/--vram-gb/--disk-gb overrides. Output: a plan on stdout (text or --json), and with --pull a
`docker compose` run. Exit codes: 0 ok, 2 bad arguments or candidate file, 3 docker/pull failed.

Security: stdlib only. Subprocesses are fixed argument lists (never a shell, CWE-78); model tags from the
candidate file are checked against an allow-list before they reach a command line (CWE-88); only tags from
that reviewed file can be pulled. Cloud models (prompts leave the machine) are never chosen without
--allow-cloud. No secrets are read, written or logged.
"""
import argparse
import ctypes
import json
import os
import platform
import re
import shutil
import subprocess
import sys

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
CANDIDATES = os.path.join(ROOT, "deploy", "ollama-models.json")
TAG_RE = re.compile(r"^[a-z0-9][a-z0-9._-]{0,63}(:[A-Za-z0-9._-]{1,64})?$")
HEADROOM = 1.3  # weights plus context need about this factor of the download size


def run(argv, timeout=10):
    """Run a fixed argv; return stdout or '' on any failure (SECURITY: no shell, bounded time)."""
    try:
        return subprocess.run(argv, capture_output=True, text=True, timeout=timeout, check=False).stdout
    except (OSError, subprocess.SubprocessError):
        return ""


def detect_ram_gb():
    """Total RAM in GB on Linux, macOS or Windows; 0 when unknown."""
    try:
        if sys.platform.startswith("linux"):
            with open("/proc/meminfo") as f:
                return int(f.readline().split()[1]) / 1048576
        if sys.platform == "darwin":
            return int(run(["sysctl", "-n", "hw.memsize"]).strip() or 0) / 2**30
        if sys.platform == "win32":
            class MS(ctypes.Structure):
                _fields_ = [("l", ctypes.c_ulong), ("m", ctypes.c_ulong), ("total", ctypes.c_ulonglong), ("a", ctypes.c_ulonglong),
                            ("b", ctypes.c_ulonglong), ("c", ctypes.c_ulonglong), ("d", ctypes.c_ulonglong), ("e", ctypes.c_ulonglong), ("f", ctypes.c_ulonglong)]
            ms = MS()
            ms.l = ctypes.sizeof(MS)
            ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(ms))  # type: ignore[attr-defined]
            return ms.total / 2**30
    except (OSError, ValueError, AttributeError):
        pass
    return 0.0


# DETECT_LOG collects what GPU detection tried, for --debug-detect. It holds key names, counts and error class names
# only: no user names, serial numbers or other machine identifiers.
DETECT_LOG = []

WIN_CLASS_KEY = r"SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11cd-bfc1-08002be10318}"
WIN_VIDEO_KEY = r"SYSTEM\CurrentControlSet\Control\Video"


def _win_vendor(name):
    low = name.lower()
    return "nvidia" if "nvidia" in low else "amd" if ("amd" in low or "radeon" in low) else "intel" if "intel" in low else "other"


def _win_adapter(reg, key):
    """Read one adapter key: (name, vram bytes) or None. qwMemorySize is the real 64-bit VRAM; MemorySize is a
    32-bit fallback that caps at 4 GB (as WMI AdapterRAM does), so it is used only when the 64-bit value is absent."""
    name = ""
    for value in ("DriverDesc", "HardwareInformation.AdapterString", "Device Description"):
        try:
            v = reg.QueryValueEx(key, value)[0]
        except OSError:
            continue
        if isinstance(v, bytes):  # REG_BINARY UTF-16 text in some drivers
            v = v.decode("utf-16-le", "replace").rstrip("\x00")
        if isinstance(v, str) and v.strip():
            name = v.strip()
            break
    if not name:
        return None
    mem = 0
    for value in ("HardwareInformation.qwMemorySize", "HardwareInformation.MemorySize"):
        try:
            v = reg.QueryValueEx(key, value)[0]
        except OSError:
            continue
        if isinstance(v, bytes):
            v = int.from_bytes(v[:8], "little")
        if isinstance(v, int) and v > 0:
            mem = v
            break
    return name[:64], mem


def windows_gpus(reg):
    """Display adapters from the Windows registry, as [{vendor, name, vram_gb}].

    Two places are read, because drivers differ in where they write the memory size: the display-adapter class key
    (one numbered subkey per adapter) and Control\\Video (one GUID per adapter, with numbered subkeys). Adapters
    without a known vendor or without a memory size are left out. Read-only registry access, no subprocess.
    `reg` is the winreg module (a fake in tests).
    """
    seen = {}

    def note(name, mem, where):
        vendor = _win_vendor(name)
        if vendor == "other" or mem <= 0:
            DETECT_LOG.append("%s: skipped an adapter (vendor %s, memory %s)" % (where, vendor, "known" if mem > 0 else "unknown"))
            return
        # The same card shows up in both places (and once per output): keep one entry per name, the largest size.
        seen[name] = max(seen.get(name, 0), mem)

    def subkeys(key, limit):
        for i in range(limit):
            try:
                yield reg.EnumKey(key, i)
            except OSError:
                return

    try:
        with reg.OpenKey(reg.HKEY_LOCAL_MACHINE, WIN_CLASS_KEY) as root:
            names = list(subkeys(root, 64))
            DETECT_LOG.append("registry class key: %d subkeys" % len(names))
            for sub in names:
                if not sub.isdigit():
                    continue
                try:
                    with reg.OpenKey(root, sub) as k:
                        got = _win_adapter(reg, k)
                except OSError as e:
                    DETECT_LOG.append("registry class key: a subkey could not be opened (%s)" % type(e).__name__)
                    continue
                if got:
                    note(got[0], got[1], "registry class key")
    except OSError as e:
        DETECT_LOG.append("registry class key not readable (%s)" % type(e).__name__)
    try:
        with reg.OpenKey(reg.HKEY_LOCAL_MACHINE, WIN_VIDEO_KEY) as root:
            guids = list(subkeys(root, 128))
            DETECT_LOG.append("registry video key: %d subkeys" % len(guids))
            for guid in guids:
                try:
                    with reg.OpenKey(root, guid) as gk:
                        for sub in list(subkeys(gk, 16)):
                            if not sub.isdigit():
                                continue
                            try:
                                with reg.OpenKey(gk, sub) as k:
                                    got = _win_adapter(reg, k)
                            except OSError:
                                continue
                            if got:
                                note(got[0], got[1], "registry video key")
                except OSError:
                    continue
    except OSError as e:
        DETECT_LOG.append("registry video key not readable (%s)" % type(e).__name__)
    out = [{"vendor": _win_vendor(n), "name": n, "vram_gb": m / 2**30} for n, m in sorted(seen.items())]
    DETECT_LOG.append("windows registry: %d usable adapter(s)" % len(out))
    return out


def detect_gpus():
    """List of {vendor, name, vram_gb}: NVIDIA via nvidia-smi, AMD via sysfs (Linux) or rocm-smi, Apple unified memory."""
    gpus = []
    for line in run(["nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits"]).splitlines():
        parts = [p.strip() for p in line.split(",")]
        if len(parts) == 2 and parts[1].isdigit():
            gpus.append({"vendor": "nvidia", "name": parts[0][:64], "vram_gb": int(parts[1]) / 1024})
    if sys.platform.startswith("linux"):
        base = "/sys/class/drm"
        try:
            for card in sorted(os.listdir(base)):
                dev = os.path.join(base, card, "device")
                if re.fullmatch(r"card\d+", card) and os.path.exists(os.path.join(dev, "mem_info_vram_total")):
                    vendor = open(os.path.join(dev, "vendor")).read().strip()
                    if vendor == "0x1002":  # AMD
                        vram = int(open(os.path.join(dev, "mem_info_vram_total")).read().strip())
                        gpus.append({"vendor": "amd", "name": card, "vram_gb": vram / 2**30})
        except (OSError, ValueError):
            pass
    if sys.platform == "win32":
        try:
            import winreg  # type: ignore[import-not-found]
            found = windows_gpus(winreg)
        except ImportError:
            DETECT_LOG.append("windows: no winreg module in this Python (is it a WSL or MSYS Python?)")
            found = []
        for g in found:
            # nvidia-smi already listed NVIDIA cards with exact numbers; do not list them twice.
            if g["vendor"] != "nvidia" or not any(x["vendor"] == "nvidia" for x in gpus):
                gpus.append(g)
    else:
        DETECT_LOG.append("platform %s: Windows registry not read" % sys.platform)
    if sys.platform == "darwin" and platform.machine() == "arm64":
        gpus.append({"vendor": "apple", "name": "unified memory", "vram_gb": detect_ram_gb() * 0.7})
    return gpus


CPU_CAP_GB = 16.0


def usable_in_docker(g):
    """Can the Docker Ollama use this GPU? NVIDIA yes (Linux, or Windows with WSL 2); AMD only on Linux
    (ROCm device nodes); Apple unified memory counts for a native Ollama only, Docker Desktop has no GPU there."""
    if g["vendor"] == "nvidia" or g["vendor"] == "override":
        return True
    return g["vendor"] == "amd" and sys.platform.startswith("linux")


# ADR-056 L-F1: licence registry ids whose terms forbid commercial use. --commercial-only leaves these models out.
NON_COMMERCIAL = frozenset({"qwen-research", "cc-by-nc-4.0", "cc-by-nc-sa-4.0", "mnpl-0.1", "mrl",
                            "flux-1-dev-non-commercial-license"})
LICENCE_RE = re.compile(r"\A[a-z0-9][a-z0-9.+-]{0,63}\Z")  # anchored, linear (CWE-1333)


def commercial_ok(models):
    """Drop models whose declared licence forbids commercial use (ADR-056 L-F1). Returns (kept, notes)."""
    kept, notes = [], []
    for m in models:
        if m.get("licence") in NON_COMMERCIAL:
            notes.append(f"{m['tag']} skipped: {m['licence']} licence is non-commercial (--commercial-only)")
        else:
            kept.append(m)
    return kept, notes


def plan(models, ram_gb, gpus, disk_gb, allow_cloud, cloud, max_models, host_mode=False):
    """Choose models. Fast memory = largest single GPU (or 60% of RAM on CPU). Returns (chosen list, notes)."""
    notes_skip = []
    # Host mode: the native Ollama on the host uses any GPU it supports, so none is left out.
    usable = [g for g in gpus if host_mode or usable_in_docker(g)]
    for g in gpus:
        if g not in usable:
            hint = " Re-run with --host-ollama to plan for the Ollama installed on this host (it can use this GPU; see docs/tutorials/host-ollama-amd.md)." if g["vendor"] == "amd" else ""
            notes_skip.append("%s %s (%.0f GB) cannot be passed into Docker on this system; planning without it.%s" % (g["vendor"], g["name"], g["vram_gb"], hint))
    vram = max([g["vram_gb"] for g in usable], default=0.0)
    # CPU inference is slow: cap the CPU plan at 16 GB so a big-RAM machine is not sent a 70B model.
    fast = vram if vram >= 4 else min(ram_gb * 0.6, CPU_CAP_GB)
    mode = "gpu" if vram >= 4 else "cpu"
    budget = max(disk_gb * 0.5, 0)  # never plan more than half the free disk
    notes = list(notes_skip) + [f"fast memory {fast:.1f} GB ({mode}), free disk {disk_gb:.0f} GB, download budget {budget:.0f} GB"]
    chosen, used = [], 0.0
    for role in ("embed", "fast", "general", "coder"):
        fits = [m for m in models if m["role"] == role and m["size_gb"] * HEADROOM <= fast and used + m["size_gb"] <= budget]
        if role == "fast":  # a tiny model for smoke tests, but not on a machine that can only run it
            fits = [m for m in fits if m["size_gb"] <= 2.0]
        if fits:
            best = max(fits, key=lambda m: m["size_gb"]) if role not in ("fast", "embed") else min(fits, key=lambda m: m["size_gb"])
            chosen.append(best)
            used += best["size_gb"]
        else:
            notes.append(f"no {role} model fits")
    chosen = chosen[:max_models]
    if allow_cloud:
        chosen += [dict(c, size_gb=0.0) for c in cloud]
        notes.append("cloud models included: their prompts leave this machine and need `ollama signin`")
    return chosen, notes


def gpu_file(gpus):
    """The compose GPU override for the strongest GPU, or ''."""
    best = max([g for g in gpus if usable_in_docker(g)], key=lambda g: g["vram_gb"], default=None)
    if best and best["vendor"] == "nvidia":
        return "deploy/gpu/nvidia.yml"
    if best and best["vendor"] == "amd" and sys.platform.startswith("linux"):
        return "deploy/gpu/amd.yml"
    return ""


def main():
    ap = argparse.ArgumentParser(description="Pick (and optionally pull) the Ollama models this machine can run.")
    ap.add_argument("--candidates", default=CANDIDATES, help="candidate JSON (default deploy/ollama-models.json)")
    ap.add_argument("--ram-gb", type=float, help="override detected RAM")
    ap.add_argument("--vram-gb", type=float, help="override detected VRAM (one device)")
    ap.add_argument("--disk-gb", type=float, help="override detected free disk")
    ap.add_argument("--max-models", type=int, default=4, help="most local models to choose (default 4)")
    ap.add_argument("--allow-cloud", action="store_true", help="also include the cloud models (prompts leave the machine)")
    ap.add_argument("--host-ollama", action="store_true", help="plan for the Ollama installed on the host (uses any GPU, e.g. AMD on Windows); prints host pull commands instead of pulling in Docker")
    ap.add_argument("--json", action="store_true", help="print the plan as JSON")
    ap.add_argument("--commercial-only", action="store_true", help="skip models whose licence forbids commercial use (ADR-056 L-F1, e.g. the Qwen Research 3B models)")
    ap.add_argument("--debug-detect", action="store_true", help="also print what GPU detection tried (key names, counts, error types; no machine identifiers)")
    ap.add_argument("--pull", action="store_true", help="download the chosen models through the dev stack's ollama-pull job")
    args = ap.parse_args()
    try:
        with open(args.candidates, encoding="utf-8") as f:
            cand = json.load(f)
        models, cloud = cand["local"], cand.get("cloud", [])
        for m in models + cloud:
            if not TAG_RE.match(m["tag"]) or m["role"] not in ("embed", "fast", "general", "coder"):
                raise ValueError("bad entry " + str(m.get("tag")))
            # SECURITY: the optional licence id is validated like the tag (CWE-20); it only ever removes models.
            if "licence" in m and not (isinstance(m["licence"], str) and LICENCE_RE.match(m["licence"])):
                raise ValueError("bad licence on " + str(m.get("tag")))
    except (OSError, ValueError, KeyError, TypeError) as e:
        print("ollama_models: bad candidate file:", e, file=sys.stderr)
        return 2
    ram = args.ram_gb if args.ram_gb is not None else detect_ram_gb()
    gpus = detect_gpus()
    if args.vram_gb is not None:
        gpus = [{"vendor": "override", "name": "override", "vram_gb": args.vram_gb}]
    disk = args.disk_gb if args.disk_gb is not None else shutil.disk_usage(ROOT).free / 2**30
    lic_notes = []
    if args.commercial_only:
        models, lic_notes = commercial_ok(models)
        cloud, more = commercial_ok(cloud)
        lic_notes += more
    chosen, notes = plan(models, ram, gpus, disk, args.allow_cloud, cloud, args.max_models, args.host_ollama)
    notes = lic_notes + notes
    tags = [m["tag"] for m in chosen if not m["tag"].endswith("-cloud")]  # cloud tags are not pulled
    gf = gpu_file(gpus)
    result = {"ram_gb": round(ram, 1), "gpus": gpus, "disk_gb": round(disk), "models": chosen, "notes": notes, "gpu_file": gf,
              "serve_model": next((m["tag"] for m in chosen if m["role"] == "general" and m["tag"] in tags), tags[0] if tags else "")}
    if args.debug_detect:
        result["detect"] = list(DETECT_LOG)
    if args.json:
        print(json.dumps(result, indent=2))
    else:
        gtxt = ", ".join("%s %s %.0fGB%s" % (g["vendor"], g["name"], g["vram_gb"], "" if (args.host_ollama or usable_in_docker(g)) else " (not usable in Docker)") for g in gpus) or "none"
        print("RAM %.0f GB, GPUs: %s, free disk %.0f GB" % (ram, gtxt, disk))
        for n in notes:
            print("  note:", n)
        if args.debug_detect:
            for line in DETECT_LOG:
                print("  detect:", line)
        for m in chosen:
            print(f"  {m['tag']:<24} {m['role']:<8} ~{m['size_gb']:.1f} GB  {m.get('note', '')}")
        if args.host_ollama:
            print("\nHost Ollama mode: pull on the host, then start the stack with the guard proxy:")
            for m in chosen:
                print("  ollama pull " + m["tag"])
            gp = max((g for g in gpus), key=lambda g: g["vram_gb"], default=None)
            gspec = ('amd:%s:%d' % (gp["name"], round(gp["vram_gb"]))) if gp and gp["vendor"] == "amd" else ""
            print('  deploy/peer-node/setup.ps1 ... -HostOllama -Gpus "%s"   (Windows)   |   setup.sh ... --host-ollama --gpus "%s"' % (gspec, gspec))
            print("  dev stack: docker compose -f deploy/compose.yml -f deploy/compose.host-ollama.yml --env-file deploy/.env up --build --wait")
            return 0
        print("\nStack command (from the repo root):")
        files = "-f deploy/compose.yml -f deploy/compose.ollama.yml" + (f" -f {gf}" if gf else "")
        local = ",".join(m["tag"] for m in chosen if not m["tag"].endswith("-cloud"))
        print(f"  P2P_MODEL={local} docker compose {files} --env-file deploy/.env up --build --wait")
        print(f"  (smoke tests: SMOKE_MODEL={result['serve_model']}; cloud tags need `ollama signin` and are not pulled by --pull)")
    if not args.pull:
        return 0
    if not tags:
        print("ollama_models: nothing to pull", file=sys.stderr)
        return 3
    env = dict(os.environ, P2P_MODEL=",".join(tags))
    argv = [ctr(), "compose", "-f", "deploy/compose.yml", "-f", "deploy/compose.ollama.yml"] + (["-f", gf] if gf else []) + [
        "--env-file", "deploy/.env", "--profile", "init", "run", "--rm", "ollama-pull"]
    print("pulling:", ",".join(tags), flush=True)
    return 0 if subprocess.run(argv, cwd=ROOT, env=env, check=False).returncode == 0 else 3


if __name__ == "__main__":
    sys.exit(main())
