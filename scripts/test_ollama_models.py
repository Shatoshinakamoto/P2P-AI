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

    def test_cli_dry_run(self):
        out = subprocess.run([sys.executable, os.path.join(HERE, "ollama_models.py"), "--json", "--ram-gb", "32", "--vram-gb", "8", "--disk-gb", "200"],
                             capture_output=True, text=True, check=True).stdout
        self.assertIn("qwen2.5:7b", json.loads(out)["serve_model"])


if __name__ == "__main__":
    unittest.main()
