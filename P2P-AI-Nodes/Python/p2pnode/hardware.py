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


def query_gpus():
    try:
        out = subprocess.run(["nvidia-smi", "--query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu",
                              "--format=csv,noheader,nounits"], capture_output=True, text=True, timeout=5)
        return parse_nvidia_smi(out.stdout) if out.returncode == 0 else []
    except (OSError, subprocess.SubprocessError):
        return []


def detect(override=None):
    o = override or {}
    gpus = [dict(g, backend=g.get("backend", "cuda"), index=i) for i, g in enumerate(o.get("gpus") or [])] or query_gpus()
    return {"cpu_cores": o.get("cpu_cores") or os.cpu_count() or 1,
            "ram_gb": o.get("ram_gb") or round(_ram_gb(), 2), "gpus": gpus}


def cpu_util_pct():
    try:
        return min(100.0, os.getloadavg()[0] / (os.cpu_count() or 1) * 100)
    except (AttributeError, OSError):
        return 0.0
