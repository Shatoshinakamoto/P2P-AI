"""Node side of idle-time self-training: the ``self_training`` config block, the idle detector and the refusal gate.

Purpose: lets an operator opt this node in to background work while it has nothing else to do (ADR-023 slices S2a and
S2b, docs/features/network-self-training.md). This module decides *when the node is idle*; the work itself is in
``selftrain_eval.py``. It is the Python port of the Go node's ``selftrain.go`` and behaves the same: both run the
shared cases in ``spec/vectors.json`` (``self_training``).

Inputs and trust boundaries:
- the operator's ``node.json`` block (trusted, but typos are refused at start-up);
- the node's own readings: jobs in flight, CPU, RAM, GPU, temperature, power source, user input age, the clock.
  Nothing here comes from the gateway (ADR-006, NODE-SPEC section 4).
Outputs: ``idle_ready`` and ``idle_blocked_by`` for the heartbeat and the loopback status page, the ``self_training``
summary of the capabilities message, and the yes/no of the refusal gate for ``eval_job`` and ``train_job``.

Security controls:
- opt-in, off by default, fails closed (NIST SP 800-53 AC-6, CM-7; CWE-636): a node that did not enable the block
  never reports idle and refuses every idle-work command before any handler;
- every range is checked at start-up whether or not the block is enabled, and a value outside it is a config error,
  never clamped, so a typo cannot lift a cap (CWE-1287, CWE-770). Types are strict: ``"false"`` is not ``false`` and
  ``true`` is not ``1`` (CWE-20);
- an unknown power source counts as on battery;
- the reasons a node is not idle are fixed tokens, never text from outside (CWE-117);
- host readings open fixed sysfs paths with a 64-byte cap or call fixed Windows APIs; no program is run (CWE-78,
  CWE-400).

Dependencies: standard library only (``ctypes`` for the two Windows calls, as ``hardware.py`` already uses).
"""
import dataclasses
import datetime
import os
import sys
import threading
import time

# Upper bound of max_disk_gb: the same cap as max_model_disk_gb (config.MAX_MODEL_DISK_GB). Kept here as a literal
# because config.py imports this module.
MAX_DISK_GB_CAP = 1048576

#: The ``self_training`` block with every default applied; ``enabled`` stays false (NODE-SPEC section 10).
DEFAULTS = {
    "enabled": False,  # the operator's opt-in
    "kinds": ["eval"],  # idle job kinds the node accepts: "eval" (scorecard) and "train" (adapters, not built)
    "idle_after_s": 600,  # how long every idle condition must hold before idle_ready turns true (60-86400)
    "windows": [],  # local-time ranges "HH:MM-HH:MM", at most 8, may wrap midnight; empty = always
    "max_minutes_per_day": 180,  # idle work per local day (1-1440)
    "max_disk_gb": 20,  # idle-work files on disk (0-1048576; 0 = none)
    "max_gpu_util_pct": 10,  # GPU utilisation above which the node is not idle (0-100)
    "allow_gpu_with_loaded_models": False,  # without a GPU figure, idle only while no model is loaded unless true
    "require_no_user_input": True,  # a person using the machine blocks idle work (hosts that report it: Windows)
    "never_on_battery": True,  # on battery, or power source unknown, is never idle
    "preempt_s": 10,  # how long an idle job may take to stop when real work arrives (1-120)
}

KINDS = ("eval", "train")
#: Idle-work command types and the kind the operator must have listed for each.
IDLE_WORK_KINDS = {"eval_job": "eval", "train_job": "train"}
MAX_WINDOWS = 8
_DIGITS = "0123456789"


def whole_number(v):
    """Return ``v`` as an int when it is a whole JSON number, else None.

    SECURITY: bool is a subclass of int in Python and is refused, so ``true`` cannot pass as 1; a fraction is refused,
    never rounded (CWE-1287). ``600.0`` is the same JSON number as ``600`` and is accepted, as for the node's other
    whole-number settings.
    """
    if isinstance(v, bool):
        return None
    if isinstance(v, int):
        return v
    if isinstance(v, float) and v.is_integer():
        return int(v)
    return None


def _number(v):
    """True when ``v`` is a JSON number (not a boolean, not NaN or infinity)."""
    return not isinstance(v, bool) and isinstance(v, (int, float)) and v == v and v not in (float("inf"), float("-inf"))


def parse_window(w):
    """Turn ``"HH:MM-HH:MM"`` into ``(start, end)`` minutes after local midnight.

    :param w: one entry of ``self_training.windows``.
    :raises ValueError: the text is not two ``HH:MM`` times (two ASCII digits each, 00-23 and 00-59) joined by one
        ``-``, or start equals end (an empty and a whole-day range would look the same; an empty list already means
        "always").

    SECURITY: only ASCII digits are accepted. ``int()`` alone would also take a sign, spaces, underscores and other
    scripts' digits, so ``"+1:00"`` would silently become 01:00 (CWE-20).
    """
    if not isinstance(w, str):
        raise ValueError("a window must be a string HH:MM-HH:MM")
    parts = w.split("-")
    if len(parts) != 2:
        raise ValueError("%r is not HH:MM-HH:MM" % w)

    def hm(s):
        f = s.split(":")
        if len(f) != 2 or any(len(x) != 2 or any(c not in _DIGITS for c in x) for x in f):
            raise ValueError("%r is not HH:MM" % s)
        h, m = int(f[0]), int(f[1])
        if h > 23 or m > 59:
            raise ValueError("%r is not HH:MM" % s)
        return h * 60 + m

    start, end = hm(parts[0]), hm(parts[1])
    if start == end:
        raise ValueError("%r has the same start and end" % w)
    return start, end


def in_windows(windows, minute):
    """Whether local minute-of-day ``minute`` (0-1439) falls inside any configured range.

    A range whose end is before its start wraps midnight (``22:00-07:00``). The start is inside, the end is not. An
    empty list means always.
    """
    if not windows:
        return True
    for w in windows:
        try:
            s, e = parse_window(w)
        except ValueError:
            continue  # validated at start-up; never reached
        if (s < e and s <= minute < e) or (s > e and (minute >= s or minute < e)):
            return True
    return False


def validate(block):
    """Check a ``self_training`` block and return it normalised (whole numbers as int).

    :param block: the block with every key present (``merge`` fills in the defaults).
    :raises ValueError: with a message that names the key; ``config.validate`` turns it into a ``ConfigError``.

    The block is checked whether or not it is enabled, so turning it on later never meets a surprise.
    SECURITY: every range is closed at both ends and a value outside it is refused, never clamped (CWE-1287, CWE-770).
    """
    s = dict(block)
    for k in ("enabled", "allow_gpu_with_loaded_models", "require_no_user_input", "never_on_battery"):
        # SECURITY: strict type, so the string "false" cannot switch a rule on or off (CWE-20).
        if not isinstance(s[k], bool):
            raise ValueError("self_training.%s must be true or false" % k)
    kinds = s["kinds"]
    if not isinstance(kinds, list):
        raise ValueError("self_training.kinds must be a list")
    seen = set()
    for k in kinds:
        if not isinstance(k, str) or k not in KINDS or k in seen:
            raise ValueError("self_training.kinds: unknown or repeated kind (eval, train)")
        seen.add(k)
    if s["enabled"] and not kinds:
        raise ValueError("self_training.kinds must list eval or train when enabled")
    for key, lo, hi in (("idle_after_s", 60, 86400), ("max_minutes_per_day", 1, 1440), ("preempt_s", 1, 120)):
        n = whole_number(s[key])
        if n is None or not lo <= n <= hi:
            raise ValueError("self_training.%s must be a whole number from %d to %d" % (key, lo, hi))
        s[key] = n
    windows = s["windows"]
    if not isinstance(windows, list):
        raise ValueError("self_training.windows must be a list")
    if len(windows) > MAX_WINDOWS:
        raise ValueError("self_training.windows: at most %d ranges" % MAX_WINDOWS)
    for w in windows:
        try:
            parse_window(w)
        except ValueError as e:
            raise ValueError("self_training.windows: %s" % e) from e
    for key, hi in (("max_disk_gb", MAX_DISK_GB_CAP), ("max_gpu_util_pct", 100)):
        if not _number(s[key]) or not 0 <= s[key] <= hi:
            raise ValueError("self_training.%s must be a number from 0 to %d" % (key, hi))
    return s


def merge(raw):
    """Lay the operator's block over the defaults.

    :param raw: the decoded ``self_training`` value of node.json, or None when the key is absent.
    :raises ValueError: ``raw`` is not a JSON object.

    Unknown keys are ignored (as everywhere in node.json). A key set to ``null`` keeps its default, except that a
    ``null`` list is an empty list; this matches what the Go node's decoder does with the same file.
    """
    out = {k: (list(v) if isinstance(v, list) else v) for k, v in DEFAULTS.items()}
    if raw is None:
        return out
    if not isinstance(raw, dict):
        raise ValueError("self_training must be an object")
    for k in DEFAULTS:
        if k not in raw:
            continue
        v = raw[k]
        if v is None:
            if isinstance(DEFAULTS[k], list):
                out[k] = []
            continue
        out[k] = v
    return out


@dataclasses.dataclass
class IdleProbe:
    """One set of readings the idle detector judges. Every value is the node's own measurement."""

    active_jobs: int = 0
    sandbox_busy: bool = False
    auto_load_busy: bool = False
    idle_work_busy: bool = False  # an idle job runs right now: its own load must not look like idleness
    cpu_util_pct: float = 0.0
    ram_util_pct: float = 0.0  # 0 when unknown
    gpu_util_pct: float = 0.0
    gpu_known: bool = False  # False when no GPU figure is available (CPU node, or the vendor tool is missing)
    loaded_models: int = 0
    temp_c: float = 0.0  # 0 when unknown
    on_battery: str = "unknown"  # "yes" | "no" | "unknown"
    user_input_age_s: float = 0.0  # seconds since the last keyboard or mouse input
    user_input_known: bool = False  # False when the host cannot report user input
    minutes_used: float = 0.0  # idle work already spent today
    disk_used_gb: float = 0.0  # idle-work files on disk
    minute: int = 0  # local minutes after midnight (time windows)
    day: str = ""  # local date YYYY-MM-DD (daily budget)
    mono: float = 0.0  # monotonic seconds (settling period; immune to clock changes and daylight saving)


def clock(now=None, mono=None):
    """Return the three clock fields of a probe as keyword arguments.

    :param now: a naive local ``datetime`` (default: now). :param mono: monotonic seconds (default: now).
    """
    now = now or datetime.datetime.now()
    return {"minute": now.hour * 60 + now.minute, "day": now.strftime("%Y-%m-%d"),
            "mono": time.monotonic() if mono is None else mono}


def idle_blockers(cfg, p):
    """Why the node is not idle under ``cfg`` given probe ``p``; an empty list means every idle condition holds now.

    :param cfg: the node config (uses ``self_training``, ``max_cpu_util_pct``, ``max_ram_util_pct``, ``max_temp_c``).
    :param p: an :class:`IdleProbe`.
    :returns: fixed tokens in a fixed order (shown to the operator and sent in the heartbeat).

    SECURITY: fails closed on unknown power state; the tokens are constants, never text from outside (CWE-117).
    """
    s = cfg["self_training"]
    out = []
    if not s["enabled"]:
        out.append("disabled")
    if p.active_jobs > 0:
        out.append("active_jobs")
    if p.sandbox_busy:
        out.append("sandbox_busy")
    if p.auto_load_busy:
        out.append("auto_load")
    if p.idle_work_busy:
        # One idle job at a time; it also restarts the settling period, which spaces idle jobs by idle_after_s.
        out.append("idle_work")
    if p.cpu_util_pct >= cfg["max_cpu_util_pct"]:
        out.append("cpu_util")
    # 100 turns the RAM check off, as for the admission policy (NODE-SPEC section 4).
    if cfg["max_ram_util_pct"] < 100 and p.ram_util_pct >= cfg["max_ram_util_pct"]:
        out.append("ram_util")
    if p.gpu_known:
        if p.gpu_util_pct > s["max_gpu_util_pct"]:
            out.append("gpu_util")
    elif p.loaded_models > 0 and not s["allow_gpu_with_loaded_models"]:
        out.append("gpu_unknown_model_loaded")
    if p.temp_c > 0 and cfg["max_temp_c"] > 0 and p.temp_c >= cfg["max_temp_c"]:
        out.append("temperature")
    if not in_windows(s["windows"], p.minute):
        out.append("outside_windows")
    if s["never_on_battery"]:
        if p.on_battery == "yes":
            out.append("on_battery")
        elif p.on_battery != "no":
            # SECURITY: fail closed; a laptop whose power source cannot be read is treated as unplugged.
            out.append("battery_unknown")
    if s["require_no_user_input"] and p.user_input_known and p.user_input_age_s < s["idle_after_s"]:
        out.append("user_input")
    if p.minutes_used >= s["max_minutes_per_day"]:
        out.append("minutes_budget")
    if (s["max_disk_gb"] > 0 and p.disk_used_gb >= s["max_disk_gb"]) or (s["max_disk_gb"] == 0 and p.disk_used_gb > 0):
        out.append("disk_budget")
    return out


class IdleTracker:
    """Remembers since when every condition has held, and the minutes of idle work spent today (thread-safe).

    SECURITY: shared by the heartbeat thread, the eval worker and its watcher; one lock guards every field (CWE-362).
    """

    def __init__(self):
        self._lock = threading.Lock()
        self._quiet_since = None  # monotonic seconds; None while some condition blocks
        self._day = ""  # local date of _minutes
        self._minutes = 0.0
        self._ready = False
        self._blockers = []

    def _roll_day(self, day):
        if day != self._day:
            self._day, self._minutes = day, 0.0

    def observe(self, cfg, p):
        """Judge one probe. Returns ``(ready, blockers)``; ready is true when no condition blocks and that has been
        so for ``idle_after_s``. While the conditions hold but not long enough, blockers is ``["settling"]``."""
        with self._lock:
            self._roll_day(p.day)
            p.minutes_used = self._minutes
            blockers = idle_blockers(cfg, p)
            if blockers:
                self._quiet_since = None
                ready = False
            else:
                if self._quiet_since is None:
                    self._quiet_since = p.mono
                ready = p.mono - self._quiet_since >= cfg["self_training"]["idle_after_s"]
                if not ready:
                    blockers = ["settling"]
            self._ready, self._blockers = ready, blockers
            return ready, list(blockers)

    def spend(self, day, minutes):
        """Book idle work done on local date ``day`` against the daily budget."""
        with self._lock:
            self._roll_day(day)
            self._minutes += minutes

    def snapshot(self):
        """The operator-facing state: ``(ready, blockers, minutes_used_today)`` of the last observation."""
        with self._lock:
            return self._ready, list(self._blockers), self._minutes


def caps(cfg):
    """The ``self_training`` summary of the capabilities message.

    The gateway sends idle work only to a node that reports ``enabled: true`` and lists the kind (the same shape of
    promise as ``serve_public_network``). A node that did not opt in reveals nothing but ``enabled: false``.
    """
    s = cfg["self_training"]
    if not s["enabled"]:
        return {"enabled": False}
    return {"enabled": True, "kinds": list(s["kinds"]), "windows": list(s["windows"]),
            "max_minutes_per_day": s["max_minutes_per_day"], "max_gpu_util_pct": s["max_gpu_util_pct"],
            "preempt_s": s["preempt_s"]}


def idle_work_allowed(cfg, ctype):
    """The refusal gate for idle-work commands. Returns ``(is_idle_work, allowed)``.

    SECURITY: ``allowed`` is false unless the operator enabled ``self_training`` and listed the command's kind. The
    node calls this before any handler, so the opt-in cannot be bypassed by a gateway that ignores the capabilities
    report (CWE-636, NIST AC-6).
    """
    kind = IDLE_WORK_KINDS.get(ctype) if isinstance(ctype, str) else None
    if kind is None:
        return False, True
    s = cfg["self_training"]
    return True, bool(s["enabled"]) and kind in s["kinds"]


# ---- host readings ----
#: The sysfs power directory; tests point ``linux_on_battery`` at a fixture instead.
POWER_SUPPLY_ROOT = "/sys/class/power_supply"
_SMALL = 64  # bytes read from one sysfs attribute


def _read_small(path):
    """The first 64 bytes of a small text file, stripped; "" when it cannot be read (CWE-400: bounded read)."""
    try:
        with open(path, "rb") as f:
            return f.read(_SMALL).decode("ascii", "replace").strip()
    except OSError:
        return ""


def linux_on_battery(root=POWER_SUPPLY_ROOT):
    """Whether a Linux machine runs on battery: ``"yes"``, ``"no"`` or ``"unknown"``.

    A supply of type ``Battery`` that is ``Discharging`` means on battery. A ``Mains`` or ``USB`` supply that is
    online, or no battery at all (desktop, server, container), means not on battery. A battery that powers a
    peripheral (``scope`` = ``Device``: a wireless mouse or keyboard) is not the machine's battery and is ignored.
    A directory that cannot be read is unknown, which the detector treats as on battery (fail closed, CWE-636).
    """
    try:
        names = os.listdir(root)
    except OSError:
        return "unknown"
    has_battery = discharging = mains_online = False
    for name in names:
        d = os.path.join(root, name)
        kind = _read_small(os.path.join(d, "type"))
        if kind == "Battery":
            if _read_small(os.path.join(d, "scope")) == "Device":
                continue
            has_battery = True
            if _read_small(os.path.join(d, "status")) == "Discharging":
                discharging = True
        elif kind in ("Mains", "USB"):
            if _read_small(os.path.join(d, "online")) == "1":
                mains_online = True
    if not has_battery or (mains_online and not discharging):
        return "no"
    if discharging:
        return "yes"
    # A battery that is Charging, Full or Not charging while no supply reports online: treat as plugged in.
    return "no"


def _windows_idle_readings():
    """Windows: GetSystemPowerStatus for the power source, GetLastInputInfo for the last keyboard or mouse input.

    SECURITY: fixed kernel32/user32 calls, no program is run (CWE-78); a failed call is reported as unknown.
    """
    import ctypes

    class PowerStatus(ctypes.Structure):
        _fields_ = [("ac", ctypes.c_ubyte), ("flag", ctypes.c_ubyte), ("pct", ctypes.c_ubyte), ("sys", ctypes.c_ubyte),
                    ("life", ctypes.c_uint32), ("full", ctypes.c_uint32)]

    class LastInput(ctypes.Structure):
        _fields_ = [("size", ctypes.c_uint32), ("time", ctypes.c_uint32)]

    on_battery, age, known = "unknown", 0.0, False
    try:
        k32, u32 = ctypes.windll.kernel32, ctypes.windll.user32
        ps = PowerStatus()
        if k32.GetSystemPowerStatus(ctypes.byref(ps)):
            on_battery = {0: "yes", 1: "no"}.get(ps.ac, "unknown")
        li = LastInput()
        li.size = ctypes.sizeof(LastInput)
        if u32.GetLastInputInfo(ctypes.byref(li)):
            k32.GetTickCount64.restype = ctypes.c_uint64
            # GetLastInputInfo is a 32-bit tick; compare with the low 32 bits of GetTickCount64 so the difference
            # survives the 49-day wrap (unsigned subtraction).
            age = ((k32.GetTickCount64() & 0xFFFFFFFF) - li.time) % (1 << 32) / 1000.0
            known = True
    except (AttributeError, OSError):
        pass
    return on_battery, age, known


def host_idle_readings():
    """Return ``(on_battery, user_input_age_s, user_input_known)`` for this host.

    Linux: the sysfs power supplies; user input age is not available, so the user-input rule does not apply there.
    Windows: both readings. Other systems (macOS): unknown, and no tool is run to find out.
    """
    if os.name == "nt":
        return _windows_idle_readings()
    if sys.platform.startswith("linux"):
        return linux_on_battery(), 0.0, False
    return "unknown", 0.0, False
