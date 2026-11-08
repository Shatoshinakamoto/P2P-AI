"""Start, stop and watch one node daemon process for the Node Manager.

Inputs: the node command line, fixed when the manager starts (from the CLI or the installer's shortcut), never from
the browser. Outputs: process state and the node's recent log lines for the dashboard's log viewer.
Trust boundary: the node's output is text from a local process and is treated as untrusted when shown.

Security controls:
- The command is an argv list run without a shell (``shell=False``), so no value can inject shell syntax
  (CWE-78, NIST SI-10). The browser can only press "start" and "stop"; it can never choose what runs (CWE-77,
  least functionality CM-7). A custom node executable must be an absolute path to an existing regular file.
- The child gets no stdin, inherits no extra file descriptors (``close_fds``), runs as the same user as the manager
  (never elevated), and on Windows never opens a visible console window.
- Log lines are capped in length and count (ring buffer) and stripped of control characters, so the node cannot
  exhaust the manager's memory or inject terminal/HTML control sequences into the viewer (CWE-400, CWE-117).
- Stop first asks the node to shut down gracefully (SIGTERM on POSIX, CTRL_BREAK_EVENT on Windows; NODE-SPEC 11:
  running jobs end with "unavailable" so the gateway fails over at once), waits, then kills, so a hung node cannot
  keep running after the user pressed "stop" (fail closed). If the polite request cannot be delivered, the node is
  stopped hard at once instead.

Dependencies: standard library only (``subprocess``, ``threading``, ``collections``; ``ctypes`` on Windows).
"""
import collections
import os
import signal
# subprocess is used with argv lists only, never a shell (bandit B404 reviewed; see module header).
import subprocess  # nosec B404
import sys
import threading
import time

MAX_LOG_LINES = 2000
MAX_LINE_CHARS = 2000
STOP_TIMEOUT_S = 10.0  # covers the nodes' 5 s shutdown grace (NODE-SPEC 11)
CTRL_BREAK = 1  # CTRL_BREAK_EVENT (wincon.h); signal.CTRL_BREAK_EVENT exists only on Windows
_WINDOWS = os.name == "nt"

# Attaching to another process's console changes process-wide state, so only one thread may do it at a time.
_CONSOLE_LOCK = threading.Lock()


def _has_console():
    """Windows only: True when this process is attached to a console (run from a terminal, not the windowed app)."""
    import ctypes
    return bool(ctypes.windll.kernel32.GetConsoleWindow())


def _windows_popen_kwargs(own_console):
    """Return the extra ``subprocess.Popen`` arguments for the node on Windows.

    Args:
        own_console (bool): True when the manager has no console (the installed, windowed app). The node then gets
            its own console, hidden, so the console tools it runs for hardware detection (nvidia-smi, PowerShell)
            share it instead of flashing a window each time. False when the manager runs in a terminal: the node
            shares that console (its output still goes to the pipe).
    Both use a new process group, so the node's group id is its pid and a CTRL_BREAK_EVENT can be aimed at the node
    alone; Ctrl+C typed in the manager's terminal is not delivered to that group (the manager stops the node itself).
    """
    flags = subprocess.CREATE_NEW_PROCESS_GROUP
    if not own_console:
        return {"creationflags": flags}
    si = subprocess.STARTUPINFO()
    si.dwFlags |= subprocess.STARTF_USESHOWWINDOW
    si.wShowWindow = 0  # SW_HIDE
    return {"startupinfo": si, "creationflags": flags | subprocess.CREATE_NEW_CONSOLE}


def _ctrl_break_in_console(pid):
    """Windows only: send CTRL_BREAK_EVENT to the process group ``pid`` that runs in its own (hidden) console.

    GenerateConsoleCtrlEvent reaches only processes on the caller's console, so the manager briefly attaches to the
    node's console, sends the event to the node's group (the manager is not in that group, so it is not signalled),
    and detaches again. The manager's standard handles are saved and restored around this, so its own log output is
    not redirected. Raises OSError if any step fails; the caller then stops the node hard.
    """
    import ctypes
    k32 = ctypes.WinDLL("kernel32", use_last_error=True)
    # Explicit types: handles are pointers and the STD_*_HANDLE ids are DWORDs (-10, -11, -12 as unsigned).
    k32.GetStdHandle.argtypes = [ctypes.c_uint32]
    k32.GetStdHandle.restype = ctypes.c_void_p
    k32.SetStdHandle.argtypes = [ctypes.c_uint32, ctypes.c_void_p]
    k32.AttachConsole.argtypes = [ctypes.c_uint32]
    k32.GenerateConsoleCtrlEvent.argtypes = [ctypes.c_uint32, ctypes.c_uint32]
    std_ids = (0xFFFFFFF6, 0xFFFFFFF5, 0xFFFFFFF4)  # STD_INPUT_HANDLE, STD_OUTPUT_HANDLE, STD_ERROR_HANDLE
    with _CONSOLE_LOCK:
        saved = [k32.GetStdHandle(i) for i in std_ids]
        if not k32.AttachConsole(pid):
            raise OSError(ctypes.get_last_error(), "AttachConsole failed")
        try:
            if not k32.GenerateConsoleCtrlEvent(CTRL_BREAK, pid):
                raise OSError(ctypes.get_last_error(), "GenerateConsoleCtrlEvent failed")
        finally:
            k32.FreeConsole()
            for i, h in zip(std_ids, saved):
                k32.SetStdHandle(i, h)


def default_node_argv(config_path):
    """Return the command that runs the bundled Python node for ``config_path``.

    In a frozen (installer) build the node is the console program ``p2pnode.exe`` (``p2pnode`` elsewhere) installed
    next to the manager; if it is missing, the manager executable runs the node itself through its ``run-node``
    subcommand. From source it runs ``python -m p2pnode``.
    Security: the path is derived from the manager's own location, never from PATH or the working directory
    (CWE-426, CWE-427).
    """
    cfg = os.path.abspath(config_path)
    if getattr(sys, "frozen", False):
        sibling = os.path.join(os.path.dirname(os.path.abspath(sys.executable)),
                               "p2pnode.exe" if os.name == "nt" else "p2pnode")
        if os.path.isfile(sibling):
            return [sibling, "--config", cfg]
        return [sys.executable, "run-node", "--config", cfg]
    return [sys.executable, "-m", "p2pnode", "--config", cfg]


def custom_node_argv(exe, config_path):
    """Return ``[exe, "--config", config_path]`` for a node binary of another language (Go, Rust, C++, ...).

    Raises:
        ValueError: ``exe`` is not an absolute path to an existing regular file.
    Security: requiring an absolute path stops a relative name from being resolved against the working directory
    or PATH, where a planted program could be picked up (CWE-426, CWE-427).
    """
    if not isinstance(exe, str) or not os.path.isabs(exe) or not os.path.isfile(exe):
        raise ValueError("--node-exe must be an absolute path to an existing file")
    return [exe, "--config", os.path.abspath(config_path)]


def _clean_line(raw):
    """Decode one output line, drop control characters, cap its length."""
    text = raw.decode("utf-8", errors="replace").rstrip("\r\n")
    # SECURITY: printable characters only (no ANSI escapes, no NUL), capped length (CWE-117, CWE-400).
    return "".join(c if c.isprintable() else " " for c in text)[:MAX_LINE_CHARS]


class NodeProcess:
    """One supervised node process.

    Args:
        argv (list[str]): command line (from default_node_argv or custom_node_argv).
        cwd (str): working directory (the config file's folder, so relative key paths resolve as the node expects).
        env_extra (dict|None): extra environment variables (used to put the bundled ``p2pnode`` on PYTHONPATH).
    """

    def __init__(self, argv, cwd, env_extra=None):
        if not isinstance(argv, list) or not argv or not all(isinstance(a, str) for a in argv):
            raise ValueError("argv must be a non-empty list of strings")
        self.argv = list(argv)
        self.cwd = cwd
        self.env_extra = dict(env_extra or {})
        # Re-entrant: start() logs a line while it holds the lock.
        self._lock = threading.RLock()
        self._proc = None
        self._own_console = False  # Windows: the running node has its own hidden console (see _windows_popen_kwargs)
        self._started_at = None
        self._exit_code = None
        self._lines = collections.deque(maxlen=MAX_LOG_LINES)
        self._seq = 0  # number of the next log line; the viewer asks for lines after a number it has seen

    # ---- control ----
    def start(self):
        """Start the node if it is not running. Returns ``(ok, message)``; never raises for OS errors."""
        with self._lock:
            if self._proc is not None and self._proc.poll() is None:
                return False, "node is already running"
            env = dict(os.environ)
            for k, v in self.env_extra.items():
                env[k] = v
            kwargs = {}
            if _WINDOWS:
                self._own_console = not _has_console()
                kwargs = _windows_popen_kwargs(self._own_console)
            try:
                # SECURITY: argv list, shell=False, no stdin, no inherited descriptors (CWE-78).
                self._proc = subprocess.Popen(self.argv, cwd=self.cwd, env=env, shell=False,  # nosec B603
                                              stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                              stderr=subprocess.STDOUT, close_fds=True, **kwargs)
            except OSError:
                self._proc = None
                self._append("[manager] could not start the node (check the node program path)")
                return False, "could not start the node"
            self._started_at = time.time()
            self._exit_code = None
            self._append(f"[manager] node started (pid {self._proc.pid})")
            threading.Thread(target=self._pump, args=(self._proc,), name="p2pmanager-node-log", daemon=True).start()
            return True, "started"

    def _request_stop(self, proc):
        """Ask ``proc`` to shut down gracefully; fall back to a hard stop if the request cannot be delivered.

        POSIX: SIGTERM. Windows: CTRL_BREAK_EVENT to the node's own process group (``terminate()`` there is
        TerminateProcess, which would leave the node's jobs to the gateway's heartbeat timeout).
        """
        if not _WINDOWS:
            proc.terminate()
            return
        try:
            if self._own_console:
                _ctrl_break_in_console(proc.pid)
            else:
                proc.send_signal(getattr(signal, "CTRL_BREAK_EVENT", CTRL_BREAK))
        except OSError:
            # SECURITY: fail closed, the node is stopped hard rather than left running.
            self._append("[manager] graceful stop not possible; stopping the node now")
            proc.terminate()

    def stop(self, timeout=STOP_TIMEOUT_S):
        """Stop the node if it runs: ask it to shut down, wait up to ``timeout`` s, then kill. Returns ``(ok, msg)``."""
        with self._lock:
            proc = self._proc
        if proc is None or proc.poll() is not None:
            return False, "node is not running"
        self._request_stop(proc)
        try:
            proc.wait(timeout)
        except subprocess.TimeoutExpired:
            # SECURITY: fail closed, a node that ignores the request is killed (it must not keep serving).
            proc.kill()
            proc.wait(5)
        self._append("[manager] node stopped")
        return True, "stopped"

    def state(self):
        """Return ``{"running", "pid", "exit_code", "started_at", "command"}`` for the dashboard.

        ``command`` shows only the program name, not the full path, to keep the view short.
        """
        with self._lock:
            proc = self._proc
            running = proc is not None and proc.poll() is None
            if proc is not None and not running and self._exit_code is None:
                self._exit_code = proc.returncode
            return {"running": running, "pid": proc.pid if running else None,
                    "exit_code": None if running else self._exit_code,
                    "started_at": self._started_at if running else None,
                    "command": os.path.basename(self.argv[0])}

    # ---- logs ----
    def _append(self, line):
        with self._lock:
            self._lines.append((self._seq, line))
            self._seq += 1

    def _pump(self, proc):
        """Copy the node's output into the ring buffer until it exits."""
        for raw in iter(proc.stdout.readline, b""):
            self._append(_clean_line(raw))
        proc.stdout.close()
        code = proc.wait()
        with self._lock:
            self._exit_code = code
        self._append(f"[manager] node exited with code {code}")

    def logs(self, after=-1, limit=500):
        """Return ``{"next": n, "lines": [...]}`` with up to ``limit`` lines numbered above ``after``."""
        with self._lock:
            lines = [text for seq, text in self._lines if seq > after][:limit]
            first_after = next((seq for seq, _ in self._lines if seq > after), self._seq)
            return {"next": first_after + len(lines) - 1, "lines": lines}
