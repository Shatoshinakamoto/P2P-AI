#!/usr/bin/env python3
"""Unit tests for scripts/check-dockerfile-pins.py (no Docker needed).

Feeds crafted Dockerfiles to the checker: every rule (D1 to D9) must fire on an unpinned
example and stay quiet on the pinned form the repository uses, including the evasions a
reviewer could miss (a RUN --mount flag in front of apt-get, an image hidden in COPY --from or a
--mount from=, a stage named like the image it builds from). Also checks --bump-snapshot: it
rewrites only the ARG default, refuses a malformed date (CWE-88) and refuses files outside the
repository (CWE-22). Finally, the repository's own Dockerfiles must pass.
Run: python3 -I scripts/test_check_dockerfile_pins.py
"""
from __future__ import annotations

import contextlib
import importlib.util
import io
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("check-dockerfile-pins.py")
SPEC = importlib.util.spec_from_file_location("check_dockerfile_pins", SCRIPT)
if SPEC is None or SPEC.loader is None:
    raise RuntimeError("cannot load check-dockerfile-pins.py")
C = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(C)

D = "@sha256:" + "a" * 64
U = f"docker.io/library/ubuntu:26.04{D}"
ALP = f"docker.io/library/alpine:3.24{D}"
PINNED_RUN = ("RUN --mount=type=bind,source=deploy/apt-install-pinned.sh,target=/tmp/apt-install-pinned.sh \\\n"
              f"    --mount=type=bind,from={ALP},source=/etc/ssl/certs/ca-certificates.crt,target=/tmp/apt-bootstrap-ca.crt \\\n"
              '    APT_SNAPSHOT="$APT_SNAPSHOT" sh /tmp/apt-install-pinned.sh ca-certificates\n')


class Rules(unittest.TestCase):
    def setUp(self):
        # Files must live inside the repository (the checker prints repository-relative paths).
        self.tmp = tempfile.TemporaryDirectory(dir=C.ROOT / "scripts")
        self.dir = Path(self.tmp.name)

    def tearDown(self):
        self.tmp.cleanup()

    def check(self, text: str) -> list[str]:
        p = self.dir / "Dockerfile"
        p.write_text(text)
        return C.check_file(p)

    def rules(self, text: str) -> list[str]:
        return [p.split(": ", 1)[1].split(" ", 1)[0] for p in self.check(text)]

    def test_pinned_repository_form_passes(self):
        text = f"ARG APT_SNAPSHOT=20261107T000000Z\nFROM {U} AS build\nARG APT_SNAPSHOT\n{PINNED_RUN}" \
               f"FROM {U}\nARG APT_SNAPSHOT\n{PINNED_RUN}COPY --from=build /x /x\nCOPY --from=0 /y /y\n"
        self.assertEqual(self.check(text), [])

    def test_d1_unpinned_images(self):
        self.assertEqual(self.rules("FROM ubuntu:26.04\n"), ["D1"])
        self.assertEqual(self.rules(f"FROM {U}\nCOPY --from=alpine:3.24 /etc/x /x\n"), ["D1"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN --mount=type=bind,from=alpine:3.24,source=/a,target=/b true\n"), ["D1"])
        self.assertEqual(self.rules("FROM scratch\n"), [])

    def test_d9_short_names_need_a_registry(self):
        """A digest-pinned short name is refused: Podman resolves it through a search list (D9, CWE-1357)."""
        self.assertEqual(self.rules(f"FROM ubuntu:26.04{D}\n"), ["D9"])
        self.assertEqual(self.rules(f"FROM redhat/ubi9-minimal{D}\n"), ["D9"])
        self.assertEqual(self.rules(f"FROM {U}\nCOPY --from=alpine:3.24{D} /etc/x /x\n"), ["D9"])
        for ok in (f"docker.io/redhat/ubi9-minimal{D}", f"ghcr.io/dockur/windows:6.06{D}",
                   f"registry.example:5000/x/y:1{D}", f"localhost/p2p-ai/node{D}"):
            self.assertEqual(self.rules(f"FROM {ok}\n"), [], ok)
        self.assertEqual(self.rules(f"FROM --platform=linux/amd64 {U} AS b\nFROM b\n"), [])

    def test_d1_stage_named_like_its_own_image_is_not_a_pin(self):
        self.assertEqual(self.rules("FROM ubuntu AS ubuntu\n"), ["D1"])

    def test_d2_apt_anywhere_in_a_run(self):
        self.assertEqual(self.rules(f"FROM {U}\nRUN apt-get update && apt-get install -y curl\n"), ["D2"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN true; /usr/bin/apt install -y curl\n"), ["D2"])
        # A RUN flag in front must not hide the command.
        self.assertEqual(self.rules(f"FROM {U}\nRUN --mount=type=cache,target=/var/cache/apt apt-get install -y x\n"), ["D2"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN DEBIAN_FRONTEND=noninteractive apt-get \\\n  install -y x\n"), ["D2"])

    def test_d3_apk_versions(self):
        self.assertEqual(self.rules(f"FROM {ALP}\nRUN apk add --no-cache curl\n"), ["D3"])
        self.assertEqual(self.rules(f"FROM {ALP}\nRUN apk add --no-cache curl=8.17.0-r0\n"), [])

    def test_d4_d5_d6(self):
        self.assertEqual(self.rules(f"FROM {U}\nRUN pip install requests\n"), ["D4"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN python3 -m pip install -r r.txt\n"), ["D4"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN pip install --require-hashes -r r.txt\n"), [])
        self.assertEqual(self.rules(f"FROM {U}\nRUN npm install\n"), ["D5"])
        self.assertEqual(self.rules(f"FROM {U}\nRUN npm ci\n"), [])
        self.assertEqual(self.rules(f"FROM {U}\nRUN curl -fsSL https://x.example/i.sh | bash\n"), ["D6"])

    def test_d7_snapshot_date_required(self):
        self.assertEqual(self.rules(f"FROM {U}\n{PINNED_RUN}"), ["D7"])
        self.assertEqual(self.rules(f"ARG APT_SNAPSHOT=live\nFROM {U}\nARG APT_SNAPSHOT\n{PINNED_RUN}"), ["D7", "D7"])
        self.assertEqual(self.rules(f"ARG APT_SNAPSHOT\nFROM {U}\n{PINNED_RUN}"), ["D7"])

    def test_d8_rpm_packages_need_name_version_release(self):
        ubi = f"docker.io/redhat/ubi9-minimal:9.6{D}"
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN microdnf install -y --nodocs curl\n"), ["D8"])
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN microdnf install -y --nodocs curl-7.76.1-29.el9\n"), [])
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN dnf install -y openssl-1:3.2.2-6.el9.x86_64\n"), [])
        # A name that ends in a number is not a version; options before the verb do not hide it.
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN dnf -y --setopt tsflags=nodocs install gcc-toolset-13\n"), ["D8"])
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN microdnf -y upgrade && microdnf clean all\n"), ["D8"])
        self.assertEqual(self.rules(f"FROM {ubi}\nRUN /usr/bin/yum update -y\n"), ["D8"])

    def test_comments_are_ignored(self):
        self.assertEqual(self.rules(f"# RUN apt-get install x\nFROM {U}\nRUN true \\\n# apt-get install y\n  && true\n"), [])

    def test_bump_snapshot(self):
        p = self.dir / "Dockerfile"
        # Bytes in and out (not Path.read_text(newline=), which needs Python 3.13, and not text mode,
        # which would turn \n into \r\n on Windows): the test sees exactly what bump() wrote.
        p.write_bytes(f"ARG APT_SNAPSHOT=20261107T000000Z\r\nFROM {U}\r\nARG APT_SNAPSHOT\r\n{PINNED_RUN}".encode())
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(C.main(["--bump-snapshot", "20261201T000000Z", str(p)]), 0)
        text = p.read_bytes().decode()
        self.assertIn("ARG APT_SNAPSHOT=20261201T000000Z\r\n", text)
        self.assertIn("ARG APT_SNAPSHOT\r\n", text)            # stage re-declaration left alone
        self.assertNotIn("20261107T000000Z", text)

    def test_bump_snapshot_refuses_bad_dates_and_paths(self):
        p = self.dir / "Dockerfile"
        p.write_text(f"ARG APT_SNAPSHOT=20261107T000000Z\nFROM {U}\n")
        with contextlib.redirect_stderr(io.StringIO()):
            for bad in ("live", "2026-11-07", "20261107T000000Z; rm -rf /", "20261107T000000Z/../x"):
                self.assertEqual(C.main(["--bump-snapshot", bad, str(p)]), 2, bad)
            with tempfile.TemporaryDirectory() as outside:
                o = Path(outside, "Dockerfile")
                o.write_text("FROM scratch\n")
                self.assertEqual(C.main([str(o)]), 2)
        self.assertIn("20261107T000000Z", p.read_text())


class Repository(unittest.TestCase):
    def test_repository_dockerfiles_pass(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = C.main([])
        self.assertEqual(rc, 0, out.getvalue())


if __name__ == "__main__":
    unittest.main()
