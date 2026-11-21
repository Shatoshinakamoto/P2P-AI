#!/usr/bin/env python3
"""Unit tests for scripts/release.py (no Docker, git tag or key needed).

Covers the input checks that guard the release (version, image prefix and SHA256SUMS names,
including path-traversal attempts, CWE-22/CWE-88), the refusal to keep a signing key inside the
repository (CWE-540), and the hardening of the tool containers: no network unless asked, all
capabilities dropped, secrets passed by name only so their values never reach a command line
(CWE-214). The product archives (`products`) are checked for their allow-lists (published.txt
lines, member names, secret-looking files, links; CWE-20, CWE-22, CWE-59, CWE-540) and for
reproducible bytes; those tests read the repository's own HEAD commit with git.
Run: python3 -I scripts/test_release.py
"""
from __future__ import annotations

import importlib.util
import io
import json
import os
import tarfile
import tempfile
import unittest
from pathlib import Path
from unittest import mock

SCRIPT = Path(__file__).with_name("release.py")
SPEC = importlib.util.spec_from_file_location("release", SCRIPT)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load release.py")
R = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(R)


class Validation(unittest.TestCase):
    def test_versions(self):
        for good in ("v1.0.0", "v0.1.0", "v12.3.45", "v1.0.0-rc.1"):
            self.assertEqual(R.check_version(good), good)
        for bad in ("1.0.0", "v1.0", "v01.0.0", "v1.0.0-beta", "v1.0.0;rm", "--help", "v1.0.0\n"):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.check_version(bad)

    def test_prefixes(self):
        for good in ("p2p-ai", "ghcr.io/shatoshinakamoto/p2p-ai", "localhost:5000/p2p-ai"):
            self.assertEqual(R.check_prefix(good), good)
        for bad in ("P2P", "-x", "a//b", "a/../b", "a b", "ghcr.io/x/", ""):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.check_prefix(bad)

    def test_select_images(self):
        self.assertEqual(R.select_images(None), list(R.IMAGES))
        self.assertEqual(R.select_images("gateway, web"), ["gateway", "web"])
        with self.assertRaises(R.ReleaseError):
            R.select_images("gateway,evil")

    def test_sums_parsing_and_traversal(self):
        h = "a" * 64
        self.assertEqual(R.parse_sums(f"{h}  images/gateway.tar\n{h}  images.txt\n"),
                         [(h, "images/gateway.tar"), (h, "images.txt")])
        for bad in (f"{h}  ../etc/passwd", f"{h}  /abs/path", f"{h}  a/../../b", f"{h}  C:\\x",
                    f"{'z' * 64}  ok.txt", f"{h} one-space.txt", ""):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.parse_sums(bad)

    def test_key_dir_inside_repo_refused(self):
        with self.assertRaises(R.ReleaseError):
            R.key_dir(str(R.ROOT / "keys"))
        with tempfile.TemporaryDirectory() as d:
            self.assertEqual(R.key_dir(d), Path(d).resolve())

    def test_weak_password_refused(self):
        with mock.patch.dict(os.environ, {"COSIGN_PASSWORD": "short"}):
            with self.assertRaises(R.ReleaseError):
                R.require_password()


class ToolContainer(unittest.TestCase):
    def capture(self, **kw):
        with mock.patch.object(R, "run", return_value="") as run:
            R.tool_run("cosign", ["version"], [(Path("/tmp/k"), "/keys", True)], **kw)
        return run.call_args[0][0]

    def test_offline_and_hardened_by_default(self):
        cmd = self.capture()
        self.assertIn("--network", cmd)
        self.assertEqual(cmd[cmd.index("--network") + 1], "none")
        for flag in ("--cap-drop", "--read-only", "--security-opt"):
            self.assertIn(flag, cmd)
        self.assertIn(f"type=bind,source={Path('/tmp/k')},target=/keys,readonly", cmd)
        self.assertIn(R.TOOL_IMAGES["cosign"], cmd)
        self.assertIn("@sha256:", R.TOOL_IMAGES["cosign"])

    def test_network_only_when_asked(self):
        self.assertNotIn("none", self.capture(network=True))

    def test_secret_passed_by_name_only(self):
        secret = "do-not-leak-this-passphrase"
        with mock.patch.dict(os.environ, {"COSIGN_PASSWORD": secret}):
            cmd = self.capture(env_names=("COSIGN_PASSWORD",), child_env=dict(os.environ))
        self.assertIn("COSIGN_PASSWORD", cmd)
        self.assertFalse(any(secret in part for part in cmd))


DIGEST = "sha256:" + "ab" * 32


def published(lines: list[str]) -> Path:
    """A temporary dist/<version>/ holding a published.txt with these lines."""
    d = Path(tempfile.mkdtemp(prefix="p2p-test-dist-"))
    (d / "published.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    return d


class Products(unittest.TestCase):
    """`release.py products`: what goes into a product archive, and that it reproduces."""

    def test_member_names(self):
        for good in ("LICENSE", "deploy/peer-node/compose.yml", "deploy/peer-node/.env.example",
                     "deploy/peer-node/setup.ps1", "deploy/generate_env.py"):
            self.assertTrue(R.product_member_ok(good), good)
        for bad in ("deploy/peer-node/.env", "deploy/peer-node/.env.local", "deploy/peer-node/secrets/enroll_token",
                    "deploy/gateway/tls/gateway.crt", "deploy/gateway/gateway.KEY", "deploy/x/node.pem",
                    "../etc/passwd", "/etc/passwd", "deploy/./x", "deploy/../x", "deploy//x", "a\\b", "",
                    "deploy/x y.yml", "deploy/x.token"):
            self.assertFalse(R.product_member_ok(bad), bad)

    def test_published_listing(self):
        d = published([f"node-go ghcr.io/o/p2p-ai-node-go@{DIGEST}", f"gateway ghcr.io/o/p2p-ai-gateway@{DIGEST}"])
        self.assertEqual(R.read_published(d), {"node-go": f"ghcr.io/o/p2p-ai-node-go@{DIGEST}",
                                               "gateway": f"ghcr.io/o/p2p-ai-gateway@{DIGEST}"})
        for bad in (["node-go ghcr.io/o/p2p-ai-node-go:v1.0.0"],            # a tag, no digest
                    [f"evil ghcr.io/o/x@{DIGEST}"],                        # not a release image
                    [f"node-go ghcr.io/o/a@{DIGEST}", f"node-go ghcr.io/o/b@{DIGEST}"],   # twice
                    [f"node-go ghcr.io/o/a@{DIGEST} extra"],
                    [f"node-go ghcr.io/o/a@{DIGEST};rm -rf /"],
                    [f"node-go GHCR.io/o/a@{DIGEST}"]):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.read_published(published(bad))
        with self.assertRaises(R.ReleaseError):
            R.read_published(Path(tempfile.mkdtemp()))   # publish never ran

    def build(self, product: str, images: dict[str, str]) -> bytes:
        commit = R.run(["git", "rev-parse", "HEAD"]).strip()
        with tempfile.TemporaryDirectory() as d:
            path = R.build_product(product, "v1.2.3", commit, 1_700_000_000, images, Path(d))
            self.assertEqual(path.name, f"p2p-ai-{product}-v1.2.3.tar.gz")
            return path.read_bytes()

    def test_peer_node_archive(self):
        ref = f"ghcr.io/o/p2p-ai-node-go@{DIGEST}"
        sbx = f"ghcr.io/o/p2p-ai-sandbox-dev-core-ubi9@{DIGEST}"
        data = self.build("peer-node", {"node-go": ref, "sandbox-dev-core-ubi9": sbx})
        self.assertEqual(data, self.build("peer-node", {"node-go": ref, "sandbox-dev-core-ubi9": sbx}),
                         "same commit, different bytes")
        self.assertEqual(int.from_bytes(data[4:8], "little"), 1_700_000_000)   # gzip header time
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as tar:
            members = tar.getmembers()
            names = [m.name for m in members]
            self.assertEqual(names, sorted(names))
            root = "p2p-ai-peer-node-v1.2.3/"
            for m in members:
                self.assertTrue(m.name.startswith(root) and m.isreg(), m.name)
                self.assertEqual((m.uid, m.gid, m.uname, m.gname, m.mtime), (0, 0, "", "", 1_700_000_000))
                self.assertIn(m.mode, (0o644, 0o755))
            for want in ("LICENSE", "NOTICE", "deploy/peer-node/compose.yml", "deploy/peer-node/setup.sh",
                         "deploy/peer-node/.env.example", "RELEASE-IMAGES.env", "README-RELEASE.txt"):
                self.assertIn(root + want, names)
            self.assertFalse(any("/secrets/" in n or n.endswith("/.env") for n in names))
            self.assertEqual(tar.getmember(root + "deploy/peer-node/setup.sh").mode, 0o755)
            env = tar.extractfile(root + "RELEASE-IMAGES.env").read().decode()
            self.assertIn(f"P2P_NODE_IMAGE_GO={ref}\n", env)
            # The variable deploy/peer-node/setup.sh reads for --sandbox dev-core-ubi9.
            self.assertIn(f"P2P_SANDBOX_IMAGE_DEV_CORE_UBI9={sbx}\n", env)
            readme = tar.extractfile(root + "README-RELEASE.txt").read().decode()
            self.assertIn("./setup.sh --lang <go>", readme)
            self.assertIn("--sandbox <runner>", readme)
            self.assertIn("dev-core-ubi9", readme)
            self.assertIn(f"node-go: {ref}", readme)
            self.assertNotIn("python", env.lower())   # only the published images are listed

    def test_peer_node_lists_every_sandbox_image_with_the_setup_script_names(self):
        names = R.PRODUCTS["peer-node"]["images"]
        for image in R.MANIFEST_IMAGES:
            self.assertIn(image, names)
        self.assertEqual(names["sandbox"], "P2P_SANDBOX_IMAGE_BASE")
        self.assertEqual(names["sandbox-dev-systems-ubuntu2604"], "P2P_SANDBOX_IMAGE_DEV_SYSTEMS_UBUNTU2604")
        # Every --sandbox choice of setup.sh has its variable, so a release can serve all of them.
        setup = (Path(R.__file__).resolve().parent.parent / "deploy/peer-node/setup.sh").read_text()
        choices = setup.split('case "$o" in base | ', 1)[1].split(")", 1)[0].split(" | ")
        for c in ["base", *choices]:
            var = "P2P_SANDBOX_IMAGE_" + c.upper().replace("-", "_")
            if c in R.SETUP_ONLY_SANDBOXES:
                # Built locally by setup.sh, deliberately not published: must not appear in a release.
                self.assertNotIn(var, names.values(), c)
                continue
            self.assertIn(var, names.values(), c)
        self.assertTrue(set(R.SETUP_ONLY_SANDBOXES) <= set(choices), "SETUP_ONLY_SANDBOXES names a setup.sh choice")

    def test_peer_gateway_archive(self):
        ref = f"ghcr.io/o/p2p-ai-gateway@{DIGEST}"
        with tarfile.open(fileobj=io.BytesIO(self.build("peer-gateway", {"gateway": ref})), mode="r:gz") as tar:
            names = tar.getnames()
            root = "p2p-ai-peer-gateway-v1.2.3/"
            for want in ("deploy/gateway/compose.yml", "deploy/gateway/.env.example", "deploy/generate_env.py"):
                self.assertIn(root + want, names)
            self.assertFalse(any("peer-node" in n for n in names))
            readme = tar.extractfile(root + "README-RELEASE.txt").read().decode()
            self.assertIn(f"P2P_GATEWAY_IMAGE={ref}", readme)
            # Without signed web images the README must not offer the web profile.
            self.assertNotIn("--profile web", readme)

    def test_peer_gateway_archive_with_web_app(self):
        refs = {n: f"ghcr.io/o/p2p-ai-{n}@{DIGEST}" for n in ("gateway", "web", "ingress")}
        with tarfile.open(fileobj=io.BytesIO(self.build("peer-gateway", refs)), mode="r:gz") as tar:
            root = "p2p-ai-peer-gateway-v1.2.3/"
            env = tar.extractfile(root + "RELEASE-IMAGES.env").read().decode()
            readme = tar.extractfile(root + "README-RELEASE.txt").read().decode()
        for var, n in (("P2P_GATEWAY_IMAGE", "gateway"), ("P2P_WEB_IMAGE", "web"), ("P2P_INGRESS_IMAGE", "ingress")):
            self.assertIn(f"{var}={refs[n]}", env)
            self.assertIn(f"{var}={refs[n]}", readme)
        self.assertIn("docker compose --profile web up -d --no-build", readme)
        # The variables are the ones deploy/gateway/compose.yml reads.
        compose = (Path(R.__file__).resolve().parent.parent / "deploy/gateway/compose.yml").read_text()
        for var in ("P2P_GATEWAY_IMAGE", "P2P_WEB_IMAGE", "P2P_INGRESS_IMAGE"):
            self.assertIn("${" + var + ":-", compose)

    def crafted(self, add):
        """Run build_product on a crafted `git archive` output (add(tar) writes its members)."""
        def fake_run(args, **kw):
            with tarfile.open(args[args.index("-o") + 1], "w") as tar:
                add(tar)
            return ""
        with mock.patch.object(R, "run", side_effect=fake_run), tempfile.TemporaryDirectory() as d:
            return R.build_product("peer-node", "v1.2.3", "a" * 40, 1, {"node-go": f"x/y@{DIGEST}"}, Path(d))

    def test_links_and_secrets_refused(self):
        def link(tar):
            info = tarfile.TarInfo("deploy/peer-node/compose.yml")
            info.type, info.linkname = tarfile.SYMTYPE, "/etc/shadow"
            tar.addfile(info)

        def secret(tar):
            info = tarfile.TarInfo("deploy/peer-node/secrets/enroll_token")
            info.size = 3
            tar.addfile(info, io.BytesIO(b"tok"))

        def device(tar):
            info = tarfile.TarInfo("deploy/peer-node/null")
            info.type = tarfile.CHRTYPE
            tar.addfile(info)
        for add in (link, secret, device):
            with self.assertRaises(R.ReleaseError, msg=add.__name__):
                self.crafted(add)

    def test_cmd_products_needs_published_images(self):
        d = Path(tempfile.mkdtemp(prefix="p2p-test-dist-"))
        args = mock.Mock(version="v1.2.3", products=None, allow_dirty=True)
        with mock.patch.object(R, "git_state", return_value=("a" * 40, 1)), \
                mock.patch.object(R, "dist_dir", return_value=d):
            with self.assertRaises(R.ReleaseError):      # no published.txt
                R.cmd_products(args)
            (d / "published.txt").write_text(f"web ghcr.io/o/p2p-ai-web@{DIGEST}\n", encoding="utf-8")
            with self.assertRaises(R.ReleaseError):      # neither product has an image
                R.cmd_products(args)
            (d / "published.txt").write_text(f"node-go ghcr.io/o/p2p-ai-node-go@{DIGEST}\n", encoding="utf-8")
            for bad in ("evil", "peer-node,evil", ","):     # unknown names fail before anything is written
                args.products = bad
                with self.assertRaises(R.ReleaseError, msg=bad):
                    R.cmd_products(args)
            self.assertFalse((d / "products").exists())

    def test_cmd_products_splits_the_images(self):
        d = Path(tempfile.mkdtemp(prefix="p2p-test-dist-"))
        commit = R.run(["git", "rev-parse", "HEAD"]).strip()
        (d / "published.txt").write_text(f"node-go ghcr.io/o/p2p-ai-node-go@{DIGEST}\n"
                                         f"gateway ghcr.io/o/p2p-ai-gateway@{DIGEST}\n"
                                         f"web ghcr.io/o/p2p-ai-web@{DIGEST}\n", encoding="utf-8")
        args = mock.Mock(version="v1.2.3", products=None, allow_dirty=True)
        with mock.patch.object(R, "git_state", return_value=(commit, 1)), mock.patch.object(R, "dist_dir", return_value=d):
            R.cmd_products(args)
        envs = {}
        for product in R.PRODUCTS:
            with tarfile.open(d / "products" / f"p2p-ai-{product}-v1.2.3.tar.gz", "r:gz") as tar:
                text = tar.extractfile(f"p2p-ai-{product}-v1.2.3/RELEASE-IMAGES.env").read().decode()
            envs[product] = [line.split("=")[0] for line in text.splitlines() if not line.startswith("#")]
        self.assertEqual(envs, {"peer-node": ["P2P_NODE_IMAGE_GO"], "peer-gateway": ["P2P_GATEWAY_IMAGE", "P2P_WEB_IMAGE"],
                                "everything": ["P2P_GATEWAY_IMAGE", "P2P_NODE_IMAGE", "P2P_WEB_IMAGE"]})
        with tarfile.open(d / "products" / "p2p-ai-everything-v1.2.3.tar.gz", "r:gz") as tar:
            names = tar.getnames()
        for need in ("docker-compose.yml", "deploy/everything/setup.sh", "deploy/everything/setup.ps1",
                     "deploy/everything/compose.tls.yml", "deploy/generate_env.py"):
            self.assertIn(f"p2p-ai-everything-v1.2.3/{need}", names)
        self.assertFalse([n for n in names if ".local-tls" in n or n.endswith((".key", ".pem"))])


# What deploy/probe-platform.sh prints inside a dev-core image (shape of docs/commands/probe-platform.md),
# with the architecture the manifest leaves out.
PROBE_DEV_CORE = {
    "capabilities_version": 1,
    "os": {"family": "linux", "arch": "amd64", "distro": "debian", "version": "12"},
    "image": {"name": "p2p-sandbox", "tag": "dev-core-debian12"},
    "toolchains": [
        {"language": "javascript", "runtime": "node", "version": "22.11.0", "tools": ["npm"]},
        {"language": "python", "version": "3.13.1", "tools": ["pytest", "pip", "pip"]},
        {"language": "c", "runtime": "gcc", "version": "12.2.0", "tools": ["make"]},
    ],
}
PROBE_BASE = {"capabilities_version": 1, "os": {"family": "linux", "arch": "amd64"},
              "toolchains": [{"language": "python", "version": "3.12.7"}]}
DIGEST_A, DIGEST_B = "sha256:" + "11" * 32, "sha256:" + "22" * 32
# The same bytes are read by the Go gateway's tests (toolchain_manifest_test.go), so the writer and
# the reader of the manifest cannot drift apart.
MANIFEST_FIXTURE = (R.ROOT / "P2P-AI-Gateways" / "Go" / "internal" / "gateway" / "testdata" / "toolchain-manifest.release.json")


def sample_entries() -> list[dict]:
    return [R.manifest_entry("sandbox-dev-core-debian12", f"ghcr.io/o/p2p-ai-sandbox-dev-core-debian12@{DIGEST_A}", PROBE_DEV_CORE),
            R.manifest_entry("sandbox", f"ghcr.io/o/p2p-ai-sandbox@{DIGEST_B}", PROBE_BASE)]


class ToolchainManifest(unittest.TestCase):
    """`release.py manifest`: what is written into the signed manifest, and how it is signed."""

    def test_entry_is_distilled_and_sorted(self):
        e = R.manifest_entry("sandbox-dev-core-debian12", f"ghcr.io/o/x@{DIGEST_A}", PROBE_DEV_CORE)
        self.assertEqual(e["digest"], DIGEST_A)
        self.assertEqual(e["os"], {"family": "linux", "distro": "debian", "version": "12"})   # no arch
        self.assertEqual([(c["language"], c.get("runtime")) for c in e["toolchains"]],
                         [("c", "gcc"), ("javascript", "node"), ("python", None)])
        self.assertEqual(e["toolchains"][2]["tools"], ["pip", "pytest"])                      # sorted, no repeats

    def test_strange_probe_output_stops_the_release(self):
        ref = f"ghcr.io/o/x@{DIGEST_A}"

        def with_(mod):
            rec = json.loads(json.dumps(PROBE_DEV_CORE))
            mod(rec)
            return rec
        bad = {
            "not a dict": ["x"],
            "version 2": with_(lambda r: r.update(capabilities_version=2)),
            "no os": with_(lambda r: r.pop("os")),
            "os family": with_(lambda r: r["os"].update(family="plan9")),
            "distro injection": with_(lambda r: r["os"].update(distro="debian\n")),
            "os version": with_(lambda r: r["os"].update(version="12; rm")),
            "language": with_(lambda r: r["toolchains"][0].update(language="Node!")),
            "toolchain version": with_(lambda r: r["toolchains"][0].update(version="latest")),
            "runtime": with_(lambda r: r["toolchains"][0].update(runtime=5)),
            "tool": with_(lambda r: r["toolchains"][0].update(tools=["a b"])),
            "tools shape": with_(lambda r: r["toolchains"][0].update(tools="npm")),
            "twice": with_(lambda r: r["toolchains"].append(dict(r["toolchains"][0]))),
            "too many": with_(lambda r: r.update(toolchains=[{"language": "a", "version": str(i)} for i in range(33)])),
            "chain not object": with_(lambda r: r["toolchains"].append("python")),
        }
        for name, rec in bad.items():
            with self.assertRaises(R.ReleaseError, msg=name):
                R.manifest_entry("sandbox", ref, rec)
        for pinned in ("ghcr.io/o/x:v1", "ghcr.io/o/x@sha256:abc", "x@sha256:" + "A" * 64, ""):
            with self.assertRaises(R.ReleaseError, msg=pinned):
                R.manifest_entry("sandbox", pinned, PROBE_BASE)

    def test_bytes_are_deterministic_and_refuse_a_repeated_digest(self):
        a, b = sample_entries(), list(reversed(sample_entries()))
        self.assertEqual(R.manifest_bytes("v1.2.3", a), R.manifest_bytes("v1.2.3", b))
        doc = json.loads(R.manifest_bytes("v1.2.3", a))
        self.assertEqual([e["name"] for e in doc["images"]], ["sandbox", "sandbox-dev-core-debian12"])
        self.assertEqual((doc["manifest_version"], doc["release"]), (1, "v1.2.3"))
        twin = [dict(a[0]), dict(a[1], digest=a[0]["digest"])]
        for bad in (twin, []):
            with self.assertRaises(R.ReleaseError):
                R.manifest_bytes("v1.2.3", bad)

    def test_fixture_matches_what_the_gateway_tests_read(self):
        self.assertEqual(MANIFEST_FIXTURE.read_bytes(), R.manifest_bytes("v1.2.3", sample_entries()),
                         "regenerate P2P-AI-Gateways/Go/internal/gateway/testdata/toolchain-manifest.release.json "
                         "with manifest_bytes('v1.2.3', sample_entries()) and run the Go tests")

    def run_cmd(self, published_lines, with_key=True):
        """cmd_manifest with docker and cosign replaced; returns (dist dir, key dir, tool_run calls)."""
        d = published(published_lines)
        kd = Path(tempfile.mkdtemp(prefix="p2p-test-keys-"))
        if with_key:
            (kd / "cosign.key").write_text("encrypted", encoding="utf-8")
            (kd / "cosign.pub").write_text("public", encoding="utf-8")
        calls, seen_dirs = [], []
        records = {"p2p-ai-sandbox:v1.2.3": PROBE_BASE, "p2p-ai-sandbox-dev-core-debian12:v1.2.3": PROBE_DEV_CORE}

        def fake_tool(tool, args, mounts, **kw):
            calls.append((tool, args, mounts, kw))
            seen_dirs.append({m[1]: sorted(p.name for p in m[0].iterdir()) for m in mounts})
            return ""
        args = mock.Mock(version="v1.2.3", prefix="p2p-ai", key_dir=str(kd), tlog=False, allow_dirty=True)
        with mock.patch.object(R, "git_state", return_value=("a" * 40, 1)), mock.patch.object(R, "dist_dir", return_value=d), \
                mock.patch.object(R, "probe_image", side_effect=lambda ref: records[ref]) as probe, \
                mock.patch.object(R, "tool_run", side_effect=fake_tool), \
                mock.patch.object(R, "require_password", return_value={"COSIGN_PASSWORD": "x" * 20}):
            R.cmd_manifest(args)
        self.probed = [c.args[0] for c in probe.call_args_list]
        return d, kd, calls, seen_dirs

    def test_cmd_manifest_writes_and_signs(self):
        d, kd, calls, seen = self.run_cmd([f"gateway ghcr.io/o/p2p-ai-gateway@{DIGEST}",
                                           f"sandbox ghcr.io/o/p2p-ai-sandbox@{DIGEST_B}",
                                           f"sandbox-dev-core-debian12 ghcr.io/o/p2p-ai-sandbox-dev-core-debian12@{DIGEST_A}"])
        self.assertEqual(sorted(self.probed), ["p2p-ai-sandbox-dev-core-debian12:v1.2.3", "p2p-ai-sandbox:v1.2.3"])
        self.assertEqual((d / R.MANIFEST_NAME).read_bytes(), R.manifest_bytes("v1.2.3", sample_entries()))
        sign, verify = calls
        self.assertEqual(sign[1][0], "sign-blob")
        self.assertIn(f"/out/{R.MANIFEST_BUNDLE}", sign[1])
        self.assertEqual(sign[1][-1], f"/out/{R.MANIFEST_NAME}")
        self.assertEqual(sign[3]["env_names"], ("COSIGN_PASSWORD",))        # the passphrase by name only
        self.assertNotIn("x" * 20, " ".join(sign[1]))
        self.assertFalse(sign[3]["network"])                                 # offline unless --tlog
        # SECURITY: the check of the result mounts a folder with the public key only.
        self.assertEqual(verify[1][0], "verify-blob")
        self.assertEqual(seen[1]["/key"], ["cosign.pub"])
        self.assertEqual(seen[0]["/keys"], ["cosign.key", "cosign.pub"])

    def test_cmd_manifest_refusals(self):
        with self.assertRaises(R.ReleaseError):      # no sandbox image was published
            self.run_cmd([f"gateway ghcr.io/o/p2p-ai-gateway@{DIGEST}"])
        with self.assertRaises(R.ReleaseError):      # no signing key
            self.run_cmd([f"sandbox ghcr.io/o/p2p-ai-sandbox@{DIGEST_B}"], with_key=False)


class GatewayPresets(unittest.TestCase):
    """Gateway preset files: only settings the Compose file reads, never a secret (CWE-540, CWE-20)."""

    def test_presets_use_known_settings_and_hold_no_secrets(self):
        root = Path(__file__).resolve().parents[1]
        compose = (root / "deploy" / "gateway" / "compose.yml").read_text(encoding="utf-8")
        presets = sorted((root / "deploy" / "gateway" / "presets").glob("*.env"))
        self.assertTrue(presets)
        for p in presets:
            for n, line in enumerate(p.read_text(encoding="utf-8").splitlines(), 1):
                if not line.strip() or line.startswith("#"):
                    continue
                self.assertRegex(line, r"^GATEWAY_[A-Z_]+=[a-z0-9_-]{1,32}$", f"{p.name}:{n}")
                key = line.split("=")[0]
                self.assertIn("${" + key, compose, f"{p.name}: {key} is not read by compose.yml")
                self.assertNotRegex(key, r"KEY|TOKEN|SECRET|PASSWORD")
        self.assertEqual({"GATEWAY_EXEC": "admin"}, {k: v for k, v in (
            l.split("=") for l in (root / "deploy/gateway/presets/exec.env").read_text().splitlines()
            if l and not l.startswith("#"))}, "the exec preset must default to admin-only")

    def test_go_gateway_is_the_only_gateway_image(self):
        # ADR-031: the Python, Rust and TypeScript gateway images were removed with their source.
        self.assertIn("gateway", R.IMAGES)
        self.assertTrue((Path(__file__).resolve().parents[1] / R.IMAGES["gateway"][1]).is_file())
        self.assertEqual([], [n for n in R.IMAGES if n.startswith("gateway-")])


class Binaries(unittest.TestCase):
    """`binaries`: fixed target lists, reproducible archives, no unknown targets (CWE-88, CWE-22)."""

    def _fake_out(self, root: Path, names):
        root.mkdir(parents=True)
        for n in names:
            (root / n).write_bytes(b"bin-" + n.encode())
        return root

    def test_lists_are_fixed_and_safe(self):
        for t in R.BINARY_TARGETS:
            self.assertRegex(t, r"^(linux|windows|darwin)/(amd64|arm64)$")
        self.assertTrue(R.LINUX_ONLY_COMMANDS <= set(R.BINARY_COMMANDS))
        self.assertIn("golang", R.TOOL_IMAGES)
        self.assertRegex(R.TOOL_IMAGES["golang"], r"@sha256:[0-9a-f]{64}$")

    def test_go_cache_is_a_volume_on_windows_by_default(self):
        """Windows: no Windows-drive bind for the Go cache (slow across Docker Desktop's WSL 2 boundary)."""
        mounts, volumes = R.go_cache_mounts(None, windows=True)
        self.assertEqual(mounts, [])
        self.assertEqual(volumes, [(R.GO_CACHE_VOLUME, "/cache")])
        d = tempfile.mkdtemp(prefix="p2p-test-cache-")
        mounts, volumes = R.go_cache_mounts(d, windows=True)  # an explicit folder is still honoured
        self.assertEqual((mounts, volumes), ([(Path(d).resolve(), "/cache", False)], []))
        with mock.patch.object(R, "DEFAULT_GO_CACHE_DIR", d):
            mounts, volumes = R.go_cache_mounts(None, windows=False)  # POSIX default stays a host folder
        self.assertEqual((mounts, volumes), ([(Path(d).resolve(), "/cache", False)], []))

    def test_tool_run_mounts_volumes(self):
        with mock.patch.object(R, "run", return_value="") as run:
            R.tool_run("golang", ["true"], [], volumes=[(R.GO_CACHE_VOLUME, "/cache")])
        cmd = run.call_args[0][0]
        self.assertIn(f"type=volume,source={R.GO_CACHE_VOLUME},target=/cache", cmd)

    def test_unknown_target_is_refused_before_any_build(self):
        args = mock.Mock(version="v1.2.3", allow_dirty=True, targets="linux/amd64,plan9/386",
                         cache_dir=tempfile.mkdtemp(prefix="p2p-test-cache-"))
        with mock.patch.object(R, "git_state", return_value=("0" * 40, 1)), mock.patch.object(R, "tool_run") as tr:
            with self.assertRaises(R.ReleaseError):
                R.cmd_binaries(args)
            tr.assert_not_called()

    def test_archives_are_reproducible_and_plain(self):
        tmp = Path(tempfile.mkdtemp(prefix="p2p-test-bin-"))
        notices = {"LICENSE": b"lic", "NOTICE": b"note"}
        lin = self._fake_out(tmp / "o" / "linux-amd64", ["gateway", "p2pnode", "p2psandbox"])
        win = self._fake_out(tmp / "o" / "windows-amd64", ["gateway.exe", "p2pnode.exe"])
        a = R.build_binary_archive("v1.2.3", "c" * 40, 1700000000, "linux-amd64", lin, tmp / "d1", notices)
        b = R.build_binary_archive("v1.2.3", "c" * 40, 1700000000, "linux-amd64", lin, tmp / "d2", notices)
        self.assertEqual(R.sha256_file(a), R.sha256_file(b))
        with tarfile.open(a, "r:gz") as tar:
            infos = tar.getmembers()
            self.assertTrue(all(i.isreg() and i.uid == 0 and i.gid == 0 and i.uname == "" for i in infos))
            names = [i.name for i in infos]
            self.assertIn("p2p-ai-v1.2.3-linux-amd64/bin/p2psandbox", names)
            self.assertTrue(all(".." not in n and not n.startswith("/") for n in names))
        w = R.build_binary_archive("v1.2.3", "c" * 40, 1700000000, "windows-amd64", win, tmp / "d1", notices)
        self.assertTrue(w.name.endswith(".zip"))
        import zipfile
        with zipfile.ZipFile(w) as z:
            self.assertIn("p2p-ai-v1.2.3-windows-amd64/bin/gateway.exe", z.namelist())
            self.assertNotIn("p2psandbox", " ".join(z.namelist()))

    def test_empty_target_is_an_error(self):
        tmp = Path(tempfile.mkdtemp(prefix="p2p-test-bin-"))
        (tmp / "e").mkdir()
        with self.assertRaises(R.ReleaseError):
            R.build_binary_archive("v1.2.3", "c" * 40, 1, "linux-arm64", tmp / "e", tmp / "d", {})


class MultiArch(unittest.TestCase):
    """publish --platforms: input checks and parsing of buildx output (fail closed, CWE-20)."""

    def test_platforms(self):
        self.assertEqual(R.select_platforms(None), [])
        self.assertEqual(R.select_platforms("linux/arm64, linux/amd64"), ["linux/amd64", "linux/arm64"])
        for bad in ("linux/386", "windows/amd64", "linux/amd64;rm -rf /", ",", "linux/arm64/v8"):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.select_platforms(bad)

    def test_by_platform(self):
        multi = {"linux/amd64": {"SLSA": {"buildDefinition": {}}}, "linux/arm64": {"SLSA": {"builder": {}}}}
        got = R.by_platform(multi, "SLSA", ["linux/amd64", "linux/arm64"])
        self.assertIn("buildDefinition", got["linux/amd64"])
        single = {"SLSA": {"buildDefinition": {}}}
        self.assertEqual(list(R.by_platform(single, "SLSA", ["linux/amd64"])), ["linux/amd64"])
        for bad in (None, [], {"linux/amd64": {"SLSA": {}}}, {"linux/amd64": {"SPDX": {}}}):
            with self.assertRaises(R.ReleaseError, msg=repr(bad)):
                R.by_platform(bad if bad != {"linux/amd64": {"SLSA": {}}} else {"linux/amd64": {"x": 1}},
                              "SLSA", ["linux/amd64", "linux/arm64"])

    def test_platform_digests(self):
        d1, d2, d3 = "sha256:" + "a" * 64, "sha256:" + "b" * 64, "sha256:" + "c" * 64
        index = {"manifests": [
            {"digest": d1, "platform": {"os": "linux", "architecture": "amd64"}},
            {"digest": d2, "platform": {"os": "linux", "architecture": "arm64"}},
            {"digest": d3, "platform": {"os": "unknown", "architecture": "unknown"}},  # attestation manifest
        ]}
        pinned = "ghcr.io/o/p2p-ai-gateway@sha256:" + "f" * 64
        with mock.patch.object(R, "run", return_value=json.dumps(index)):
            got = R.platform_digests(pinned, ["linux/amd64", "linux/arm64"])
        self.assertEqual(got["linux/amd64"], "ghcr.io/o/p2p-ai-gateway@" + d1)
        self.assertEqual(got["linux/arm64"], "ghcr.io/o/p2p-ai-gateway@" + d2)
        bad = {"manifests": [{"digest": "sha256:zz", "platform": {"os": "linux", "architecture": "amd64"}}]}
        with mock.patch.object(R, "run", return_value=json.dumps(bad)):
            with self.assertRaises(R.ReleaseError):
                R.platform_digests(pinned, ["linux/amd64"])

    def test_platform_line(self):
        ok = "gateway linux/arm64 ghcr.io/o/p2p-ai-gateway@sha256:" + "a" * 64 + " slsaprovenance1"
        self.assertTrue(R.PLATFORM_LINE_RE.fullmatch(ok))
        for bad in (ok.replace("slsaprovenance1", "custom"), ok.replace("linux/arm64", "linux/s390x"),
                    ok.replace("@sha256:", ":latest@x"), ok + " extra"):
            self.assertIsNone(R.PLATFORM_LINE_RE.fullmatch(bad), bad)


class SignDir(unittest.TestCase):
    """sign --dir (used by release_app.py) must stay inside dist/ (CWE-22)."""

    def test_inside_dist(self):
        a = mock.Mock(dir=str(R.ROOT / "dist" / "apps" / "desktop" / "v0.1.0"))
        self.assertEqual(R.release_dir(a, "v0.1.0"), (R.ROOT / "dist" / "apps" / "desktop" / "v0.1.0").resolve())
        self.assertEqual(R.release_dir(mock.Mock(dir=None), "v0.1.0"), R.dist_dir("v0.1.0"))

    def test_outside_refused(self):
        for bad in (str(R.ROOT), str(R.ROOT / "dist" / ".." / "docs"), tempfile.gettempdir(), "/"):
            with self.assertRaises(R.ReleaseError, msg=bad):
                R.release_dir(mock.Mock(dir=bad), "v0.1.0")


class KeyPreflight(unittest.TestCase):
    """publish checks the passphrase before pushing anything (unsigned image left behind on 2026-11-17)."""

    PUB = "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n"

    def _kd(self, d):
        kd = Path(d)
        (kd / "cosign.key").write_text("encrypted")
        (kd / "cosign.pub").write_text(self.PUB)
        return kd

    def test_match_passes(self):
        with tempfile.TemporaryDirectory() as d:
            with mock.patch.object(R, "tool_run", return_value=self.PUB.replace("\n", "\r\n")):
                R.check_key(self._kd(d), {})

    def test_wrong_passphrase_or_other_key_fails(self):
        with tempfile.TemporaryDirectory() as d:
            kd = self._kd(d)
            with mock.patch.object(R, "tool_run", side_effect=R.ReleaseError("decryption failed")):
                with self.assertRaisesRegex(R.ReleaseError, "nothing was pushed"):
                    R.check_key(kd, {})
            with mock.patch.object(R, "tool_run", return_value=self.PUB.replace("AAAA", "BBBB")):
                with self.assertRaisesRegex(R.ReleaseError, "does not match"):
                    R.check_key(kd, {})

    def test_missing_key_fails(self):
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(R.ReleaseError):
                R.check_key(Path(d), {})


class VerifyImagesAuth(unittest.TestCase):
    """verify --images pulls private GHCR packages with the registry credentials (PC run 2, 2026-11-17)."""

    REF = "ghcr.io/o/p2p-ai-test-gateway@sha256:" + "a" * 64

    def _run(self, env):
        calls = []
        with tempfile.TemporaryDirectory() as d:
            out, pub = Path(d) / "out", Path(d) / "cosign.pub"
            out.mkdir()
            pub.write_text("pub")
            (out / "published.txt").write_text(f"gateway {self.REF}\n")
            a = mock.Mock(tlog=False)
            with mock.patch.dict(os.environ, env, clear=False), \
                    mock.patch.object(R, "tool_run", side_effect=lambda *x, **k: calls.append((x, k)) or ""):
                R.verify_images(a, out, pub)
        return calls

    def test_credentials_mounted_and_removed(self):
        calls = self._run({"REGISTRY_USERNAME": "u", "REGISTRY_PASSWORD": "tok-SECRET-123"})
        self.assertEqual(len(calls), 2)
        for args, kw in calls:
            self.assertEqual(kw["env_values"], {"DOCKER_CONFIG": "/auth"})
            auth = next(m for m in args[2] if m[1] == "/auth")
            self.assertTrue(auth[2])  # read-only
            self.assertFalse(auth[0].exists())  # deleted after verify
            self.assertNotIn("tok-SECRET-123", " ".join(args[1]))  # token never in argv

    def _run_multi(self, plat_lines):
        calls = []
        with tempfile.TemporaryDirectory() as d:
            out, pub = Path(d) / "out", Path(d) / "cosign.pub"
            out.mkdir()
            pub.write_text("pub")
            (out / "published.txt").write_text(f"gateway {self.REF}\n")
            (out / "published-platforms.txt").write_text("".join(x + "\n" for x in plat_lines))
            with mock.patch.object(R, "tool_run", side_effect=lambda *x, **k: calls.append(x[1]) or ""):
                R.verify_images(mock.Mock(tlog=False), out, pub)
        return calls

    def test_multiarch_index_signature_then_per_platform(self):
        p = "ghcr.io/o/p2p-ai-test-gateway@sha256:" + "b" * 64
        calls = self._run_multi([f"gateway linux/amd64 {p} slsaprovenance1"])
        self.assertEqual(calls[0][0], "verify")  # index: signature only (PC run 3, 2026-11-17)
        types = [c[c.index("--type") + 1] for c in calls[1:]]
        self.assertEqual(types, ["slsaprovenance1", "spdxjson"])
        self.assertTrue(all(c[-1] == p for c in calls[1:]))

    def test_multiarch_image_without_platform_fails(self):
        p = "ghcr.io/o/p2p-ai-test-node-go@sha256:" + "b" * 64
        with self.assertRaisesRegex(R.ReleaseError, "no platform for gateway"):
            self._run_multi([f"node-go linux/amd64 {p} slsaprovenance1"])

    def test_public_images_without_credentials(self):
        with mock.patch.dict(os.environ, {}, clear=False):
            os.environ.pop("REGISTRY_USERNAME", None)
            os.environ.pop("REGISTRY_PASSWORD", None)
            calls = self._run({})
        for args, kw in calls:
            self.assertIsNone(kw["env_values"])
            self.assertEqual([m[1] for m in args[2]], ["/key"])


if __name__ == "__main__":
    unittest.main()
