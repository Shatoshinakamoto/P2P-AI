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


def cpu_util_from_times(prev, cur):
    """Busy percent between two ``(idle, kernel, user)`` samples in 100 ns ticks (kernel includes idle).

    NODE-SPEC 8.1, vectors ``cpu_util_windows``. Returns -1 when the pair gives no valid reading (no time passed,
    a counter went backwards, idle > total). SECURITY: invalid samples never produce a reading, so a counter
    reset cannot report a fake 0 % to the overload policy (CWE-20).
    """
    if cur[0] < prev[0] or cur[1] < prev[1] or cur[2] < prev[2]:
        return -1
    idle = cur[0] - prev[0]
    total = (cur[1] - prev[1]) + (cur[2] - prev[2])
    if total == 0 or idle > total:
        return -1
    return 100.0 * (1.0 - idle / total)


class CpuSampler:
    """Keeps the previous sample and the last good reading; samples at most once per second (thread-safe)."""

    def __init__(self, read):
        import threading
        self._read, self._lock = read, threading.Lock()  # SECURITY: shared by heartbeat and job threads (CWE-362)
        self._prev, self._at, self._last = None, 0.0, 0.0

    def pct(self, now):
        with self._lock:
            if self._prev is not None and now - self._at < 1.0:
                return self._last
            t = self._read()
            if t is None:
                return self._last
            if self._prev is not None:
                v = cpu_util_from_times(self._prev, t)
                if v >= 0:
                    self._last = v
            self._prev, self._at = t, now
            return self._last


def _windows_system_times():
    """kernel32 GetSystemTimes as ``(idle, kernel, user)`` 100 ns ticks, or None on failure."""
    try:
        class FT(ctypes.Structure):
            _fields_ = [("lo", ctypes.c_uint32), ("hi", ctypes.c_uint32)]
        i, k, u = FT(), FT(), FT()
        if not ctypes.windll.kernel32.GetSystemTimes(ctypes.byref(i), ctypes.byref(k), ctypes.byref(u)):
            return None
        return tuple((f.hi << 32) | f.lo for f in (i, k, u))
    except (AttributeError, OSError):
        return None


_WIN_CPU = CpuSampler(_windows_system_times) if os.name == "nt" else None


def cpu_util_pct():
    """CPU utilisation (NODE-SPEC 8.1): Windows GetSystemTimes deltas, else load average / cores; 0 = unknown."""
    if _WIN_CPU is not None:
        import time
        return _WIN_CPU.pct(time.monotonic())
    try:
        return min(100.0, os.getloadavg()[0] / (os.cpu_count() or 1) * 100)
    except (AttributeError, OSError):
        return 0.0


cpu_util_pct()  # first sample at import, so the first heartbeat already has a Windows reading


# ---- RAM use for resource admission (NODE-SPEC 8.2, vectors ``meminfo``) ----
_LIMIT = 1 << 53  # values at or above 2^53 are refused, so every language gets the same exact integers


def _digits(s, max_len=15):
    """Non-negative decimal integer of 1..max_len ASCII digits, else None (no sign, spaces or exponent)."""
    if not (1 <= len(s) <= max_len) or not all("0" <= c <= "9" for c in s):
        return None
    return int(s)


def parse_meminfo(text):
    """``/proc/meminfo`` text -> ``(total_bytes, available_bytes)``; -1 for a missing or malformed value.

    SECURITY: strict ``<Name>: <digits> kB`` lines and a 2^53 bound, so odd input can't produce a huge or negative
    reading that would switch the memory check off or on by mistake (CWE-20, CWE-190).
    """
    found = {}
    for line in text.split("\n"):
        f = line.split()
        if not f or f[0] not in ("MemTotal:", "MemAvailable:") or f[0] in found:
            continue
        n = _digits(f[1]) if len(f) == 3 and f[2] == "kB" else None
        found[f[0]] = n * 1024 if n is not None and n * 1024 < _LIMIT else -1
    return found.get("MemTotal:", -1), found.get("MemAvailable:", -1)


def parse_vm_stat(text):
    """macOS ``vm_stat`` text -> available bytes ((free + inactive + speculative) x page size), or -1."""
    lines = text.split("\n")
    head = lines[0]
    i = head.find("(page size of ")
    if i < 0:
        return -1
    rest = head[i + len("(page size of "):]
    j = rest.find(" bytes)")
    page = _digits(rest[:j], 7) if j > 0 else None
    if page is None or not 1 <= page <= 1048576:
        return -1
    want = {"Pages free": None, "Pages inactive": None, "Pages speculative": None}
    for line in lines[1:]:
        name, sep, val = line.partition(":")
        name, val = name.strip(), val.strip()
        if sep and name in want and want[name] is None:
            want[name] = _digits(val[:-1] if val.endswith(".") else val)
            if want[name] is None:
                return -1
    if any(v is None for v in want.values()):
        return -1
    avail = sum(want.values()) * page
    return avail if avail < _LIMIT else -1


def ram_reading(total, available):
    """``(ram_util_pct, available_bytes)``; ``(0.0, -1)`` when unknown. Available is clamped to total."""
    if total <= 0 or available < 0:
        return 0.0, -1
    a = min(available, total)
    return 100.0 * (total - a) / total, a


def _windows_memory():
    try:
        class MS(ctypes.Structure):
            _fields_ = [("l", ctypes.c_ulong), ("load", ctypes.c_ulong), ("total", ctypes.c_ulonglong),
                        ("avail", ctypes.c_ulonglong), ("tp", ctypes.c_ulonglong), ("ap", ctypes.c_ulonglong),
                        ("tv", ctypes.c_ulonglong), ("av", ctypes.c_ulonglong), ("ae", ctypes.c_ulonglong)]
        m = MS()
        m.l = ctypes.sizeof(MS)
        if not ctypes.windll.kernel32.GlobalMemoryStatusEx(ctypes.byref(m)):
            return -1, -1
        return int(m.total), int(m.avail)
    except (AttributeError, OSError):
        return -1, -1


def ram_status(total_hint_bytes=0):
    """Live ``(ram_util_pct, available_bytes)`` for this host (NODE-SPEC 8.2); ``(0.0, -1)`` when unknown.

    ``total_hint_bytes`` is the detected RAM, used as the total on macOS. SECURITY: ``vm_stat`` runs with a fixed
    argv and no shell (CWE-78); any failure means "unknown", which never blocks work by itself.
    """
    import sys
    try:
        if os.name == "nt":
            return ram_reading(*_windows_memory())
        if sys.platform == "darwin":
            return ram_reading(int(total_hint_bytes), parse_vm_stat(_run(["vm_stat"])))
        with open("/proc/meminfo", encoding="ascii", errors="replace") as f:
            return ram_reading(*parse_meminfo(f.read(1 << 16)))
    except (OSError, ValueError):
        return 0.0, -1


def mem_free_bytes(available, ram_cap_bytes, live_gpus):
    """Available RAM (capped at the reported RAM when > 0) plus live free VRAM of cuda/rocm GPUs (NODE-SPEC section 4);
    -1 when RAM is unknown."""
    if available < 0:
        return -1
    if ram_cap_bytes > 0:
        available = min(available, int(ram_cap_bytes))
    vram = sum(int(g.get("vram_free_gb", 0) * 2**30) for g in live_gpus if g.get("backend") in ("cuda", "rocm"))
    return available + max(0, vram)
