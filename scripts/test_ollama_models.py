"""Tests for scripts/ollama_models.py: selection per hardware tier, disk budget, cloud opt-in, tag allow-list."""
import json
import os
import subprocess
import sys
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import ollama_models as om  # noqa: E402

with open(om.CANDIDATES, encoding="utf-8") as f:
    CAND = json.load(f)


def pick(ram, vram, disk, cloud=False):
    gpus = [{"vendor": "override", "name": "x", "vram_gb": vram}] if vram else []
    chosen, _ = om.plan(CAND["local"], ram, gpus, disk, cloud, CAND["cloud"], 4)
    return [m["tag"] for m in chosen]


class PlanTests(unittest.TestCase):
    def test_tiers(self):
        self.assertIn("qwen2.5:14b", pick(96, 20, 1000))
        self.assertIn("llama3.3:70b", pick(256, 80, 2000))
        small = pick(8, 0, 30)
        self.assertIn("qwen2.5:3b", small)
        self.assertNotIn("qwen2.5:7b", small)  # 8 GB RAM * 0.6 = 4.8 GB fast memory: 7b needs 6.1

    def test_big_ram_cpu_is_capped(self):
        self.assertNotIn("llama3.3:70b", pick(96, 0, 1000))
        self.assertNotIn("qwen2.5-coder:32b", pick(96, 0, 1000))

    def test_unusable_gpu_is_noted(self):
        gpus = [{"vendor": "intel", "name": "iGPU", "vram_gb": 24.0}]
        chosen, notes = om.plan(CAND["local"], 16, gpus, 500, False, [], 4)
        self.assertTrue(any("cannot be passed into Docker" in n for n in notes))
        self.assertNotIn("qwen2.5:14b", [m["tag"] for m in chosen])

    def test_host_mode_uses_the_amd_gpu(self):
        gpus = [{"vendor": "amd", "name": "RX 7900 XT", "vram_gb": 20.0}]
        docker_plan, notes = om.plan(CAND["local"], 96, gpus, 1000, False, [], 4)
        host_plan, _ = om.plan(CAND["local"], 96, gpus, 1000, False, [], 4, True)
        self.assertTrue(any("--host-ollama" in n for n in notes) or sys.platform.startswith("linux"))
        self.assertIn("qwen2.5:14b", [m["tag"] for m in host_plan])

    def test_tiny_machine_still_gets_the_fast_model(self):
        self.assertEqual(pick(3, 0, 20)[:2], ["nomic-embed-text", "llama3.2:1b"])

    def test_disk_budget(self):
        tags = pick(96, 20, 6)  # budget 3 GB
        total = sum(m["size_gb"] for m in CAND["local"] if m["tag"] in tags)
        self.assertLessEqual(total, 3.0)

    def test_cloud_is_opt_in(self):
        self.assertFalse(any(t.endswith("-cloud") for t in pick(96, 20, 1000)))
        self.assertTrue(any(t.endswith("-cloud") for t in pick(96, 20, 1000, cloud=True)))

    def test_tags_are_safe(self):
        for m in CAND["local"] + CAND["cloud"]:
            self.assertRegex(m["tag"], om.TAG_RE)
        for bad in ("a;rm -rf /", "$(id)", "x y", "-v", "a" * 70):
            self.assertIsNone(om.TAG_RE.match(bad), bad)

    def test_windows_registry_detection(self):
        """A fake winreg: the class key holds an AMD card with only the 32-bit size, the video key holds its
        64-bit size, plus a second AMD card, a basic display adapter and an unreadable subkey."""

        class Key:
            def __init__(self, node):
                self.node = node

            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

        class FakeReg:
            HKEY_LOCAL_MACHINE = "HKLM"
            tree = {
                om.WIN_CLASS_KEY: {
                    "0000": {"DriverDesc": "AMD Radeon RX 7900 XT", "HardwareInformation.MemorySize": (0xFFF00000).to_bytes(4, "little")},
                    "0001": {"DriverDesc": "Microsoft Basic Display Adapter"},
                    "0002": PermissionError,
                    "Properties": {},
                },
                om.WIN_VIDEO_KEY: {
                    "{A}": {"0000": {"HardwareInformation.AdapterString": "AMD Radeon RX 7900 XT".encode("utf-16-le"),
                                     "HardwareInformation.qwMemorySize": 20 * 2**30},
                            "0001": {"DriverDesc": "AMD Radeon RX 7900 XT", "HardwareInformation.qwMemorySize": 20 * 2**30},
                            "Video": {}},
                    "{B}": {"0000": {"DriverDesc": "Radeon RX 580 Series", "HardwareInformation.qwMemorySize": (8 * 2**30).to_bytes(8, "little")}},
                },
            }

            def OpenKey(self, parent, name):
                node = self.tree[name] if parent == "HKLM" else parent.node[name]
                if node is PermissionError:
                    raise PermissionError("denied")
                return Key(node)

            def EnumKey(self, key, i):
                names = sorted(key.node)
                if i >= len(names):
                    raise OSError("no more")
                return names[i]

            def QueryValueEx(self, key, value):
                if value not in key.node or isinstance(key.node[value], dict):
                    raise FileNotFoundError(value)
                return key.node[value], 0

        del om.DETECT_LOG[:]
        gpus = om.windows_gpus(FakeReg())
        self.assertEqual([(g["vendor"], g["name"], round(g["vram_gb"])) for g in gpus],
                         [("amd", "AMD Radeon RX 7900 XT", 20), ("amd", "Radeon RX 580 Series", 8)])
        log = " | ".join(om.DETECT_LOG)
        self.assertIn("2 usable adapter(s)", log)
        self.assertIn("PermissionError", log)
        # No registry at all (odd Python build): an empty list and a reason, never an exception.

        class NoReg(FakeReg):
            tree = {}

            def OpenKey(self, parent, name):
                raise FileNotFoundError(name)

        self.assertEqual(om.windows_gpus(NoReg()), [])

    def test_cli_dry_run(self):
        out = subprocess.run([sys.executable, os.path.join(HERE, "ollama_models.py"), "--json", "--ram-gb", "32", "--vram-gb", "8", "--disk-gb", "200"],
                             capture_output=True, text=True, check=True).stdout
        self.assertIn("qwen2.5:7b", json.loads(out)["serve_model"])

    def test_commercial_only_skips_non_commercial(self):
        # ADR-056 L-F1: the Qwen Research 3B models are annotated and --commercial-only leaves them out.
        with open(os.path.join(os.path.dirname(HERE), "deploy", "ollama-models.json"), encoding="utf-8") as f:
            local = json.load(f)["local"]
        lic = {m["tag"]: m.get("licence") for m in local}
        self.assertEqual(lic["qwen2.5:3b"], "qwen-research")
        self.assertEqual(lic["qwen2.5-coder:3b"], "qwen-research")
        kept, notes = om.commercial_ok(local)
        tags = [m["tag"] for m in kept]
        self.assertNotIn("qwen2.5:3b", tags)
        self.assertIn("qwen2.5:7b", tags)
        self.assertEqual(len(notes), 2)
        out = subprocess.run([sys.executable, os.path.join(HERE, "ollama_models.py"), "--json", "--commercial-only",
                              "--ram-gb", "8", "--vram-gb", "3", "--disk-gb", "200"],
                             capture_output=True, text=True, check=True).stdout
        self.assertNotIn("qwen2.5:3b", [m["tag"] for m in json.loads(out)["models"]])


if __name__ == "__main__":
    unittest.main()
