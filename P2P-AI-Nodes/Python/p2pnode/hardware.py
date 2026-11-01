"""Hardware detection (NODE-SPEC section 8). SECURITY: subprocess uses a fixed argv list, no shell (CWE-78)."""
import ctypes
import os
import subprocess


def _ram_gb():
    try:
        if os.name == "nt":
            class MS(ctypes.Structure):
                _fields_ = [("l", ctypes.c_ulong), ("load", ctypes.c_ulong), ("total", ctypes.c_ulonglong),
                            ("avail", ctypes.c_ulonglong), ("tp", ctypes.c_ulonglong), ("ap", ctypes.c_ulonglong),
                            ("tv", ctypes.c_ulonglong), ("av", ctypes.c_ulonglong), ("ae", ctypes.c_ulonglong)]
            m = MS()
            m.l = ctypes.sizeof(MS)
            ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(m))
            return m.total / 2**30
        with open("/proc/meminfo") as f:
            for line in f:
                if line.startswith("MemTotal:"):
                    return int(line.split()[1]) / 2**20
        return os.sysconf("SC_PAGE_SIZE") * os.sysconf("SC_PHYS_PAGES") / 2**30
    except Exception:
        return 0.0


def parse_nvidia_smi(text):
    gpus = []
    for i, line in enumerate(l for l in text.splitlines() if l.strip()):
        p = [x.strip() for x in line.split(",")]
        if len(p) < 5:
            continue
        try:
            gpus.append({"index": i, "vendor": "nvidia", "model": p[0], "vram_gb": float(p[1]) / 1024,
                         "vram_free_gb": float(p[2]) / 1024, "util_pct": float(p[3]), "temp_c": float(p[4]),
                         "backend": "cuda"})
        except ValueError:
            continue
    return gpus


def vendor_from_text(s):
    """Vendor-neutral classification (NODE-SPEC section 8): nvidia|amd|intel|apple|other."""
    t = (s or "").lower()
    if "nvidia" in t:
        return "nvidia"
    if any(k in t for k in ("amd", "advanced micro", "radeon", "ati ")):
        return "amd"
    if "intel" in t:
        return "intel"
    if "apple" in t:
        return "apple"
    return "other"


def default_backend(vendor):
    """Compute runtime implied by a vendor when the operator did not name one."""
    return {"nvidia": "cuda", "amd": "rocm", "apple": "metal"}.get(vendor, "vulkan")


def parse_rocm_smi(text):
    """Parse `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` (header-driven)."""
    lines = [l for l in text.splitlines() if l.strip()]
    if len(lines) < 2:
        return []
    head = [h.strip().lower() for h in lines[0].split(",")]

    def col(sub):
        return next((i for i, h in enumerate(head) if sub in h), -1)
    c_name, c_tot, c_used = col("card series"), col("vram total memory"), col("vram total used")
    c_use, c_temp = col("gpu use"), col("temperature")
    if c_tot < 0:
        return []
    gpus = []
    for line in lines[1:]:
        p = [x.strip() for x in line.split(",")]
        try:
            total = float(p[c_tot]) / 2**30
            used = float(p[c_used]) / 2**30 if c_used >= 0 else 0.0
            gpus.append({"index": len(gpus), "vendor": "amd", "model": p[c_name] if c_name >= 0 else "AMD GPU",
                         "vram_gb": total, "vram_free_gb": max(0.0, total - used),
                         "util_pct": float(p[c_use]) if c_use >= 0 else 0.0,
                         "temp_c": float(p[c_temp]) if c_temp >= 0 else 0.0, "backend": "rocm"})
        except (ValueError, IndexError):
            continue
    return gpus


WMI_CMD = ["powershell", "-NoProfile", "-NonInteractive", "-Command",
           "Get-CimInstance Win32_VideoController | ForEach-Object { '{0}|{1}|{2}|{3}' -f "
           "$_.Name,$_.AdapterRAM,$_.AdapterCompatibility,$_.DriverVersion }"]


def parse_wmi(text):
    """Parse 'name|adapter_ram_bytes|vendor|driver' rows. NOTE: WMI AdapterRAM is a 32-bit field (<= 4 GiB);
    it under-reports big cards, so tiers are conservative; use the config `hardware` override for exact VRAM."""
    gpus = []
    for line in text.splitlines():
        p = [x.strip() for x in line.split("|")]
        if len(p) < 4 or not p[0] or any(k in p[0].lower() for k in ("basic display", "remote display", "virtual")):
            continue
        try:
            ram = float(p[1]) if p[1] else 0.0
        except ValueError:
            ram = 0.0
        v = vendor_from_text(p[2] + " " + p[0])
        gpus.append({"index": len(gpus), "vendor": v, "model": p[0], "vram_gb": ram / 2**30,
                     "vram_free_gb": ram / 2**30, "util_pct": 0.0, "temp_c": 0.0, "backend": "directml",
                     "driver": p[3]})
    return gpus


def _run(argv):
    # SECURITY: fixed argv, no shell, 5 s timeout (CWE-78 / CWE-400).
    try:
        out = subprocess.run(argv, capture_output=True, text=True, timeout=5)
        return out.stdout if out.returncode == 0 else ""
    except (OSError, subprocess.SubprocessError):
        return ""


def query_gpus():
    """Live NVIDIA + AMD probe (also used by the heartbeat for utilisation/temperature/free VRAM)."""
    gpus = parse_nvidia_smi(_run(["nvidia-smi", "--query-gpu=name,memory.total,memory.free,utilization.gpu,"
                                  "temperature.gpu", "--format=csv,noheader,nounits"]))
    gpus += parse_rocm_smi(_run(["rocm-smi", "--showproductname", "--showmeminfo", "vram", "--showuse",
                                 "--showtemp", "--csv"]))
    for i, g in enumerate(gpus):
        g["index"] = i
    return gpus


def apple_gpu(system=None, machine=None, ram_gb=0.0):
    """Apple Silicon: unified memory; ~75% of RAM is GPU-addressable (estimate)."""
    import platform
    if (system or platform.system()) != "Darwin" or (machine or platform.machine()) != "arm64":
        return []
    return [{"index": 0, "vendor": "apple", "model": "Apple Silicon GPU", "vram_gb": round(ram_gb * 0.75, 2),
             "vram_free_gb": round(ram_gb * 0.75, 2), "util_pct": 0.0, "temp_c": 0.0, "backend": "metal"}]


def detect_gpus(ram_gb=0.0):
    gpus = query_gpus()
    if not gpus and os.name == "nt":
        gpus = parse_wmi(_run(WMI_CMD))
    return gpus or apple_gpu(ram_gb=ram_gb)


def detect(override=None):
    o = override or {}
    gpus = [dict(g, backend=g.get("backend") or default_backend(g.get("vendor", "")), index=i)
            for i, g in enumerate(o.get("gpus") or [])]
    ram = o.get("ram_gb") or round(_ram_gb(), 2)
    gpus = gpus if "gpus" in o else ([] if os.environ.get("P2P_NODE_GPU_PROBE") == "0" else detect_gpus(ram))  # explicit [] = no GPU
    return {"cpu_cores": o.get("cpu_cores") or os.cpu_count() or 1,
            "ram_gb": o.get("ram_gb") or round(_ram_gb(), 2), "gpus": gpus}


def cpu_util_pct():
    try:
        return min(100.0, os.getloadavg()[0] / (os.cpu_count() or 1) * 100)
    except (AttributeError, OSError):
        return 0.0
