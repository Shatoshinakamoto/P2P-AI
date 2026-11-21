"""Tests for scripts/third_party_notices.py's npm lockfile reader (npm_packages).

Purpose: the notices file must list every third-party npm package that ships, and must treat the app's own `file:`
folders (stand-in packages such as the IDE's `app/stubs/jschardet`) as project code, without letting a lockfile path
point outside the app folder (CWE-22).
Run: python3 -m pytest -q scripts/test_third_party_notices.py
"""
import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import third_party_notices as tpn


def _app(tmp_path: Path, packages: dict) -> Path:
    """Writes a minimal app folder with this package-lock.json and an empty node_modules."""
    app = tmp_path / "app"
    (app / "node_modules").mkdir(parents=True)
    (app / "package-lock.json").write_text(json.dumps({"lockfileVersion": 3, "packages": packages}), encoding="utf-8")
    return app


def test_local_stub_folder_is_project_code(tmp_path):
    app = _app(tmp_path, {
        "": {"name": "app"},
        "node_modules/left-pad": {"version": "1.3.0", "license": "MIT"},
        "node_modules/jschardet": {"resolved": "stubs/jschardet", "link": True},
        "stubs/jschardet": {"version": "0.0.0-stub", "license": "Apache-2.0"},
    })
    (app / "stubs" / "jschardet").mkdir(parents=True)
    names = [p["name"] for p in tpn.npm_packages(app)]
    assert names == ["left-pad"]


@pytest.mark.parametrize("key", ["../outside", "stubs/../../outside", "/abs/path"])
def test_paths_outside_the_app_still_fail(tmp_path, key):
    app = _app(tmp_path, {"": {}, key: {"version": "1.0.0", "license": "MIT"}})
    with pytest.raises(tpn.NoticeError):
        tpn.npm_packages(app)


def test_dev_only_packages_are_left_out(tmp_path):
    app = _app(tmp_path, {"": {}, "node_modules/vite": {"version": "8.0.0", "license": "MIT", "dev": True}})
    assert tpn.npm_packages(app) == []
