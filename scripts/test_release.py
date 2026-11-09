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
        data = self.build("peer-node", {"node-go": ref})
        self.assertEqual(data, self.build("peer-node", {"node-go": ref}), "same commit, different bytes")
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
            readme = tar.extractfile(root + "README-RELEASE.txt").read().decode()
            self.assertIn(f"--lang go --image {ref}", readme)
            self.assertNotIn("python", env.lower())   # only the published images are listed

    def test_peer_gateway_archive(self):
        ref = f"ghcr.io/o/p2p-ai-gateway@{DIGEST}"
        with tarfile.open(fileobj=io.BytesIO(self.build("peer-gateway", {"gateway": ref})), mode="r:gz") as tar:
            names = tar.getnames()
            root = "p2p-ai-peer-gateway-v1.2.3/"
            for want in ("deploy/gateway/compose.yml", "deploy/gateway/.env.example", "deploy/generate_env.py"):
                self.assertIn(root + want, names)
            self.assertFalse(any("peer-node" in n for n in names))
            self.assertIn(f"P2P_GATEWAY_IMAGE={ref}", tar.extractfile(root + "README-RELEASE.txt").read().decode())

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
        self.assertEqual(envs, {"peer-node": ["P2P_NODE_IMAGE_GO"], "peer-gateway": ["P2P_GATEWAY_IMAGE"],
                                "everything": ["P2P_GATEWAY_IMAGE", "P2P_NODE_IMAGE", "P2P_WEB_IMAGE"]})
        with tarfile.open(d / "products" / "p2p-ai-everything-v1.2.3.tar.gz", "r:gz") as tar:
            names = tar.getnames()
        for need in ("docker-compose.yml", "deploy/everything/setup.sh", "deploy/everything/setup.ps1",
                     "deploy/everything/compose.tls.yml", "deploy/generate_env.py"):
            self.assertIn(f"p2p-ai-everything-v1.2.3/{need}", names)
        self.assertFalse([n for n in names if ".local-tls" in n or n.endswith((".key", ".pem"))])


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

    def test_language_gateways_are_release_images(self):
        for n in ("gateway", "gateway-python", "gateway-rust", "gateway-typescript"):
            self.assertIn(n, R.IMAGES)
            self.assertTrue((Path(__file__).resolve().parents[1] / R.IMAGES[n][1]).is_file())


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


if __name__ == "__main__":
    unittest.main()
