#!/usr/bin/env python3
"""Unit tests for scripts/compose-hardening-check.py (no Docker needed).

Each test feeds a hand-written service definition, shaped like `docker compose config --format
json` output, to check_service and asserts which checks fail. The malicious/misconfigured cases
cover the controls the script exists for: privileged mode, seccomp=unconfined, missing limits,
public ports and argument-injection attempts on the command line (CWE-88).
Run: python3 -I scripts/test_compose_hardening_check.py
"""
from __future__ import annotations

import contextlib
import importlib.util
import io
import unittest
from pathlib import Path

CHECKER = Path(__file__).with_name("compose-hardening-check.py")
SPEC = importlib.util.spec_from_file_location("compose_hardening_check", CHECKER)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load compose-hardening-check.py")
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)

GOOD = {
    "cap_drop": ["ALL"],
    "security_opt": ["no-new-privileges:true"],
    "read_only": True,
    "mem_limit": "536870912",
    "pids_limit": 256,
    "ports": [{"host_ip": "127.0.0.1", "target": 8080, "published": "8080"}],
}


def failures(svc: dict, name: str = "svc", allow_public: bool = False) -> list[str]:
    """Run check_service quietly and return the FAIL lines it printed."""
    report = MODULE.Report()
    out = io.StringIO()
    with contextlib.redirect_stdout(out):
        MODULE.check_service(name, svc, report, allow_public)
    return [line for line in out.getvalue().splitlines() if line.startswith("FAIL")]


class ServiceChecks(unittest.TestCase):
    def test_hardened_service_passes(self):
        self.assertEqual(failures(dict(GOOD)), [])

    def test_windows_vm_exceptions(self):
        """The Windows VM services may add SETUID/SETGID, keep a writable root and have /dev/kvm (2026-11-12)."""
        vm = {**GOOD, "read_only": False, "cap_add": ["SETUID", "SETGID"],
              "devices": [{"source": "/dev/kvm", "target": "/dev/kvm", "permissions": "rwm"}]}
        for name in ("windows", "windows-prepare"):
            self.assertEqual(failures(vm, name=name), [], name)
        # SECURITY: any other service with the same settings fails three checks (caps, devices, read_only).
        self.assertEqual(len(failures(vm, name="sandbox")), 3)
        # The VM services get nothing beyond the two capabilities.
        self.assertEqual(len(failures({**vm, "cap_add": ["SETUID", "SETGID", "NET_ADMIN"]}, name="windows")), 1)

    def test_devices_allow_list(self):
        gpu = {**GOOD, "devices": ["/dev/kfd:/dev/kfd", {"source": "/dev/dri/renderD128", "target": "/dev/dri/renderD128"}]}
        self.assertEqual(failures(gpu, name="ollama"), [])
        for bad in ("/dev/sda", "/dev/mem", "/dev/net/tun", "/dev/kvm", "/dev/bus/usb"):
            self.assertEqual(len(failures({**GOOD, "devices": [bad]}, name="ollama")), 1, bad)
        self.assertEqual(len(failures({**GOOD, "devices": ["/dev/net/tun"]}, name="windows")), 1)

    def test_privileged_fails(self):
        self.assertTrue(any("privileged" in f for f in failures({**GOOD, "privileged": True})))

    def test_seccomp_unconfined_fails(self):
        svc = {**GOOD, "security_opt": ["no-new-privileges:true", "seccomp=unconfined"]}
        self.assertTrue(any("seccomp" in f for f in failures(svc)))

    def test_apparmor_and_label_disable_fail(self):
        for opt in ("apparmor:unconfined", "label=disable", "systempaths=unconfined"):
            svc = {**GOOD, "security_opt": ["no-new-privileges:true", opt]}
            self.assertEqual(len(failures(svc)), 1, opt)

    def test_missing_limits_fail(self):
        svc = {k: v for k, v in GOOD.items() if k not in ("mem_limit", "pids_limit")}
        found = failures(svc)
        self.assertTrue(any("mem_limit" in f for f in found))
        self.assertTrue(any("pids_limit" in f for f in found))

    def test_zero_or_negative_limits_fail(self):
        self.assertEqual(len(failures({**GOOD, "mem_limit": "0", "pids_limit": -1})), 2)

    def test_cap_add_outside_allowlist_fails(self):
        self.assertTrue(any("cap_add" in f for f in failures({**GOOD, "cap_add": ["NET_ADMIN"]})))

    def test_cap_drop_missing_fails(self):
        self.assertTrue(any("cap_drop" in f for f in failures({**GOOD, "cap_drop": ["NET_RAW"]})))

    def test_host_namespaces_and_socket_fail(self):
        svc = {**GOOD, "network_mode": "host", "pid": "host",
               "volumes": [{"type": "bind", "source": "/var/run/docker.sock", "target": "/s"}]}
        self.assertEqual(len(failures(svc)), 3)

    def test_docker_socket_only_for_the_isolated_broker(self):
        # SECURITY: CIS Docker 5.31. Only the allow-listed compose broker may hold the engine socket, and only
        # with no network at all; any other service, or the broker with a network, fails.
        sock = [{"type": "bind", "source": "/var/run/docker.sock", "target": "/var/run/docker.sock"}]
        self.assertEqual(failures({**GOOD, "network_mode": "none", "volumes": sock}, name="compose-broker"), [])
        self.assertEqual(len(failures({**GOOD, "volumes": sock}, name="compose-broker")), 1)
        self.assertEqual(len(failures({**GOOD, "network_mode": "bridge", "volumes": sock}, name="compose-broker")), 1)
        self.assertEqual(len(failures({**GOOD, "network_mode": "none", "volumes": sock}, name="p2p-node")), 1)

    def test_public_port_fails_unless_allowed(self):
        svc = {**GOOD, "ports": [{"host_ip": "", "target": 8080, "published": "8080"}]}
        self.assertEqual(len(failures(svc)), 1)
        self.assertEqual(failures(svc, allow_public=True), [])

    def test_read_write_allowlist(self):
        svc = {**GOOD, "read_only": False}
        self.assertEqual(len(failures(svc, name="gateway")), 1)
        # The web app runs read-only now, so it is no longer allow-listed.
        self.assertEqual(len(failures(svc, name="web")), 1)
        self.assertEqual(failures(svc, name="p2p-runtime-tests"), [])


class Parsing(unittest.TestCase):
    def test_proc_status(self):
        st = MODULE.parse_proc_status("Name:\tx\nSeccomp:\t2\nNoNewPrivs:\t1\nbogus line\n")
        self.assertEqual(st["Seccomp"], "2")
        self.assertEqual(st["NoNewPrivs"], "1")

    def test_rejects_injected_arguments(self):
        err = io.StringIO()
        with contextlib.redirect_stderr(err), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(MODULE.main(["-f=--version"]), 2)
            self.assertEqual(MODULE.main(["--profile", "a;b"]), 2)
            self.assertEqual(MODULE.main(["--running", "Bad Name"]), 2)


if __name__ == "__main__":
    unittest.main()
