#!/usr/bin/env python3
"""Tests for scripts/nexus_profile_contract.py (ADR-054): the P2P-AI <-> NEXUS Engine profile contract checker.

They pin: the repository's own sources match the contract; a nexus-engine tree that matches passes and every kind of
drift (features, routes, limits, copies, headers, advert OS names) is reported; a missing constant fails closed; the
contract file is parsed strictly; Rust number expressions are parsed without eval; paths cannot leave their root.
Set NEXUS_SRC to a nexus-engine checkout to also compare against the real thing.

Run: python3 -I -m unittest discover -s scripts -p test_nexus_profile_contract.py
"""
from __future__ import annotations

import copy
import io
import json
import os
import shutil
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import nexus_profile_contract as npc  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
CONTRACT = REPO / "deploy/nexus/profile-contract.json"


def fake_nexus_tree(root: Path, c: dict) -> None:
    """Write the minimal nexus-engine sources the checker reads, built from contract c."""
    def arr(name: str, items: list[str], fixed: bool = False) -> str:
        body = ",\n".join(f'    "{x}"' for x in items)
        typ = f"[&str; {len(items)}]" if fixed else "&[&str]"
        amp = "" if fixed else "&"
        return f"pub const {name}: {typ} = {amp}[\n{body},\n];\n"

    files = {
        npc.NX_LIB: (f'pub const PROFILE_VERSION: u32 = {c["profile"]["version"]};\n'
                     f'pub const PROFILE_NAME: &str = "{c["profile"]["name"]}";\n'
                     f'pub const MIN_TOKEN_BYTES: usize = {c["profile"]["min_token_bytes"]};\n'
                     f'pub const MAX_TOKEN_FILE_BYTES: u64 = {c["profile"]["max_token_file_bytes"]};\n'),
        npc.NX_TOOLS: (arr("KNOWN_P2P_COPIES", c["tools"]["known_copies"])
                       + f'pub const MAX_REQUEST_TOOLS: usize = {c["tools"]["max_request_tools"]};\n'
                       + f'if id.is_empty() || id.len() > {c["tools"]["stage_id_max"]} {{}}\n'
                       + f'"field \'p2p.stage.id\' must be 1..={c["tools"]["stage_id_max"]} ASCII"\n'
                       + f'if copies_arr.is_empty() || copies_arr.len() > {c["tools"]["stage_copies_max"]} {{}}\n'
                       + f'"each entry in \'p2p.stage.copies\' must be 1..={c["tools"]["stage_copy_name_max"]} ASCII"\n'),
        npc.NX_NODE_CORE: "const " + arr("P2P_SANDBOX_OS", c["advert_sandbox_os"], fixed=True).removeprefix("pub const "),
        npc.NX_PROXY_PROFILE: (arr("PROXY_ROUTES", c["services"]["nexus-proxy"]["routes"])
                               + arr("PROXY_FEATURES", c["services"]["nexus-proxy"]["features"])),
        npc.NX_RUNTIME_SERVER: arr("P2P_FEATURES", c["services"]["nexus-runtime"]["features"]),
        npc.NX_PROXY_CHAT: "".join(f'    headers.insert("{h}", v);\n' for h in c["telemetry_headers"]),
        npc.NX_PROXY_MAIN: "".join(
            f'    #[arg(long, env = "{lim["env"]}", default_value_t = {lim["default"]},\n'
            f'          value_parser = clap::value_parser!(u64).range({lim["min"]}..={lim["max"]}))]\n'
            for lim in c["limits"].values()),
    }
    for rel, text in files.items():
        p = root / rel
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text, encoding="utf-8")


class ContractTests(unittest.TestCase):
    def setUp(self) -> None:
        self.c = json.loads(CONTRACT.read_text(encoding="utf-8"))
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)

    def write_contract(self, c: dict) -> Path:
        p = self.tmp / "contract.json"
        p.write_text(json.dumps(c), encoding="utf-8")
        return p

    def nexus(self, c: dict | None = None) -> Path:
        root = self.tmp / "nexus"
        shutil.rmtree(root, ignore_errors=True)
        fake_nexus_tree(root, c or self.c)
        return root

    def test_repository_matches_contract(self) -> None:
        self.assertEqual(npc.run_check(CONTRACT, REPO, None), [])

    def test_matching_nexus_tree_passes(self) -> None:
        self.assertEqual(npc.run_check(CONTRACT, REPO, self.nexus()), [])

    def test_nexus_drift_is_reported(self) -> None:
        cases = {
            "feature removed": lambda c: c["services"]["nexus-proxy"]["features"].remove("stage-toolcards"),
            "route added": lambda c: c["services"]["nexus-proxy"]["routes"].append("/nexus/tools/execute"),
            "limit default": lambda c: c["limits"]["max_tokens"].update(default=2048),
            "limit range": lambda c: c["limits"]["max_concurrent"].update(max=64),
            "copy renamed": lambda c: c["tools"].update(known_copies=["universal", "linux", "windows", "mac", "gateway"]),
            "header renamed": lambda c: c["telemetry_headers"].__setitem__(2, "x-nexus-packed"),
            "advert os": lambda c: c["advert_sandbox_os"].__setitem__(2, "macos"),
            "profile version": lambda c: c["profile"].update(version=2),
            "stage copies cap": lambda c: c["tools"].update(stage_copies_max=8),
        }
        for name, mutate in cases.items():
            with self.subTest(name):
                drifted = copy.deepcopy(self.c)
                mutate(drifted)
                problems = npc.run_check(CONTRACT, REPO, self.nexus(drifted))
                self.assertTrue(problems, name)
                self.assertTrue(all(p.startswith("nexus ") for p in problems), problems)

    def test_runtime_without_tool_calls_out_is_an_internal_problem(self) -> None:
        c = copy.deepcopy(self.c)
        c["services"]["nexus-runtime"]["features"].remove("tool-calls-out")
        problems = npc.run_check(self.write_contract(c), REPO, None)
        self.assertTrue(any("nexus-runtime: lacks tool-calls-out" in p for p in problems), problems)

    def test_p2p_prefix_must_be_a_nexus_copy(self) -> None:
        c = copy.deepcopy(self.c)
        c["p2p_ai"]["tool_prefixes"].append("mac")
        problems = npc.run_check(self.write_contract(c), REPO, None)
        self.assertTrue(any("are not NEXUS Engine copies" in p for p in problems), problems)

    def test_p2p_source_drift_is_reported(self) -> None:
        repo = self.tmp / "repo"
        for rel in (npc.P_NODE_BACKEND, npc.P_NODE_ADVERT, npc.P_GW_ENGINE, npc.P_GW_TOOLS, npc.P_GW_ADVERT,
                    npc.P_FLOW_SCHEMA):
            (repo / rel).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(REPO / rel, repo / rel)
        self.assertEqual(npc.run_check(CONTRACT, repo, None), [])
        node = repo / npc.P_NODE_BACKEND
        node.write_text(node.read_text().replace("NexusDefaultMaxTokens     = 4096", "NexusDefaultMaxTokens     = 8192"))
        problems = npc.run_check(CONTRACT, repo, None)
        self.assertEqual(len(problems), 1, problems)
        self.assertIn("P2P-AI limits.max_tokens", problems[0])

    def test_missing_sources_fail_closed(self) -> None:
        empty = self.tmp / "empty"
        empty.mkdir()
        problems = npc.run_check(CONTRACT, empty, empty)
        self.assertTrue(problems)
        self.assertTrue(any("not found in the sources" in p for p in problems))
        self.assertFalse(any(p.startswith("p2p_ai.") for p in problems))  # the contract itself is consistent

    def test_contract_is_parsed_strictly(self) -> None:
        bad = [
            lambda c: c.update(extra=1),
            lambda c: c.pop("limits"),
            lambda c: c.update(format=2),
            lambda c: c.update(nexus_ref="main"),
            lambda c: c["limits"]["max_tokens"].update(default=0),
            lambda c: c["limits"]["max_body_bytes"].update(min="1024"),
            lambda c: c.update(telemetry_headers="x-nexus-original-tokens"),
        ]
        for i, mutate in enumerate(bad):
            with self.subTest(i):
                c = copy.deepcopy(self.c)
                mutate(c)
                with self.assertRaises(npc.ContractError):
                    npc.load_contract(self.write_contract(c))
        (self.tmp / "junk.json").write_text("{not json")
        with self.assertRaises(npc.ContractError):
            npc.load_contract(self.tmp / "junk.json")

    def test_rust_int_never_evaluates_code(self) -> None:
        self.assertEqual(npc.rust_int("4 * 1024 * 1024"), 4194304)
        self.assertEqual(npc.rust_int("131_072"), 131072)
        self.assertEqual(npc.rust_int(" 8 "), 8)
        for expr in ("__import__('os')", "4 + 4", "1 << 20", "", "4 *", "0x10"):
            self.assertIsNone(npc.rust_int(expr), expr)

    @unittest.skipIf(os.name == "nt", "symlinks need privileges on Windows")
    def test_paths_cannot_leave_their_root(self) -> None:
        outside = self.tmp / "outside.rs"
        outside.write_text("pub const PROFILE_VERSION: u32 = 1;")
        root = self.tmp / "root"
        (root / "crates/nexus-p2p-profile/src").mkdir(parents=True)
        os.symlink(outside, root / npc.NX_LIB)
        with self.assertRaises(npc.ContractError):
            npc.nexus_facts(root)

    def test_cli_exit_codes(self) -> None:
        with redirect_stdout(io.StringIO()) as out:
            self.assertEqual(npc.main(["check", "--nexus-src", str(self.nexus())]), 0)
        self.assertIn("contract matches P2P-AI and nexus-engine", out.getvalue())
        drifted = copy.deepcopy(self.c)
        drifted["limits"]["max_tokens"]["default"] = 1024
        with redirect_stdout(io.StringIO()) as out:
            self.assertEqual(npc.main(["check", "--nexus-src", str(self.nexus(drifted))]), 1)
        self.assertIn("DRIFT nexus limits.max_tokens", out.getvalue())
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()) as err:
            self.assertEqual(npc.main(["check", "--contract", str(self.tmp / "none.json")]), 2)
        self.assertIn("cannot read the contract", err.getvalue())
        with redirect_stdout(io.StringIO()):
            self.assertEqual(npc.main(["show"]), 0)

    @unittest.skipUnless(os.environ.get("NEXUS_SRC"), "set NEXUS_SRC to a nexus-engine checkout")
    def test_real_nexus_engine_checkout(self) -> None:
        self.assertEqual(npc.run_check(CONTRACT, REPO, Path(os.environ["NEXUS_SRC"])), [])


if __name__ == "__main__":
    unittest.main()
