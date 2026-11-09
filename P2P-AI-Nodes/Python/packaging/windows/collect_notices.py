"""Write the third-party licence notices and a CycloneDX SBOM for the packaged P2P-AI Node.

Run by build.ps1 with the build virtual environment's Python, in isolated mode:
    python -I collect_notices.py --version 0.1.0 --notices OUT.txt --sbom OUT.cdx.json --file EXE [--file EXE ...]

Inputs: the installed package metadata of the build environment (trusted: installed from requirements-build.txt
with hash checking) and the built executables (hashed). Outputs: a plain-text notices file shipped with the
installer, and a CycloneDX 1.6 JSON SBOM published next to it.

Security / compliance purpose:
- SBOM for supply-chain transparency (NIST SSDF PS.3.2, PW.4; NIST SP 800-161; CISA SBOM minimum elements:
  supplier, name, version, unique id (purl), dependency relationship, author, timestamp).
- Licence texts and source locations for every bundled library, including the LGPL ones (pystray,
  python-xlib), as their licences require when they are redistributed.
- SHA-256 of each built executable is recorded so the SBOM is tied to exactly these binaries.
Dependencies: standard library only.
"""
import argparse
import datetime
import hashlib
import importlib.metadata as md
import json
import os
import platform
import sys
import uuid

# Python distributions that end up inside the frozen folder (runtime only; build and test tools are not shipped).
BUNDLED = ["cryptography", "cffi", "pycparser", "pystray", "pillow", "six", "python-xlib"]
MAX_LICENCE_BYTES = 256 * 1024


def _licence(dist):
    """Return a CycloneDX licence entry for ``dist`` from its metadata (expression, name, or classifier)."""
    meta = dist.metadata
    expr = meta.get("License-Expression")
    if expr:
        return [{"expression": expr.strip()}]
    name = (meta.get("License") or "").strip()
    if name and len(name) <= 80 and "\n" not in name:
        return [{"license": {"name": name}}]
    for c in meta.get_all("Classifier") or []:
        if c.startswith("License :: ") and c.count("::") >= 2:
            return [{"license": {"name": c.split("::")[-1].strip()}}]
    return [{"license": {"name": "see notices file"}}]


def _licence_texts(dist):
    """Yield (relative path, text) for the licence files a distribution installed."""
    for f in dist.files or []:
        base = os.path.basename(str(f)).upper()
        if base.startswith(("LICENSE", "LICENCE", "COPYING", "NOTICE", "AUTHORS")):
            path = dist.locate_file(f)
            try:
                if os.path.getsize(path) > MAX_LICENCE_BYTES:
                    continue
                with open(path, "r", encoding="utf-8", errors="replace") as fh:
                    yield str(f), fh.read()
            except OSError:
                continue


def _sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--version", required=True)
    ap.add_argument("--notices", required=True)
    ap.add_argument("--sbom", required=True)
    ap.add_argument("--file", action="append", default=[], help="built executable to hash into the SBOM")
    a = ap.parse_args(argv)

    dists = []
    for name in BUNDLED:
        try:
            dists.append(md.distribution(name))
        except md.PackageNotFoundError:
            continue  # e.g. python-xlib on Windows

    # ---- notices ----
    lines = ["P2P-AI Node - third-party software notices", "=" * 44, "",
             "P2P-AI Node is licensed under the Apache License 2.0 (see LICENSE).",
             "It bundles the following software, each under its own licence. Source code for every Python package",
             "is available from PyPI at the address given. pystray and python-xlib (LGPL) are installed as plain",
             "Python source files in the _internal folder, so you can replace them with your own builds.", ""]
    py = platform.python_version()
    lines += [f"Python {py} - Python Software Foundation License - https://www.python.org/downloads/",
              "PyInstaller bootloader - GPL-2.0-or-later with the PyInstaller bootloader exception, which allows",
              "distributing the frozen program under its own licence - https://pyinstaller.org", ""]
    for d in dists:
        name, ver = d.metadata["Name"], d.version
        lic = _licence(d)[0]
        lic_text = lic.get("expression") or lic["license"]["name"]
        lines += ["-" * 78, f"{name} {ver} - {lic_text} - https://pypi.org/project/{name}/{ver}/", ""]
        for rel, text in _licence_texts(d):
            lines += [f"[{rel}]", text.rstrip(), ""]
    base_licence = os.path.join(sys.base_prefix, "LICENSE.txt")
    if os.path.isfile(base_licence):
        with open(base_licence, "r", encoding="utf-8", errors="replace") as fh:
            lines += ["-" * 78, "[Python LICENSE.txt]", fh.read().rstrip(), ""]
    with open(a.notices, "w", encoding="utf-8", newline="\r\n") as f:
        f.write("\n".join(lines) + "\n")

    # ---- SBOM (CycloneDX 1.6) ----
    app_ref = f"pkg:generic/p2p-ai-node@{a.version}"
    components = [{
        "type": "framework", "bom-ref": f"pkg:generic/python@{py}", "name": "python", "version": py,
        "licenses": [{"license": {"id": "PSF-2.0"}}],
    }]
    for d in dists:
        name, ver = d.metadata["Name"].lower(), d.version
        components.append({
            "type": "library", "bom-ref": f"pkg:pypi/{name}@{ver}", "name": name, "version": ver,
            "purl": f"pkg:pypi/{name}@{ver}", "licenses": _licence(d),
            "externalReferences": [{"type": "distribution", "url": f"https://pypi.org/project/{name}/{ver}/"}],
        })
    for path in a.file:
        components.append({
            "type": "application", "bom-ref": "file:" + os.path.basename(path), "name": os.path.basename(path),
            "version": a.version, "hashes": [{"alg": "SHA-256", "content": _sha256(path)}],
        })
    bom = {
        "bomFormat": "CycloneDX", "specVersion": "1.6", "serialNumber": "urn:uuid:" + str(uuid.uuid4()),
        "version": 1,
        "metadata": {
            "timestamp": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "tools": {"components": [{"type": "application", "name": "collect_notices.py"}]},
            "authors": [{"name": "P2P-AI project"}],
            "component": {"type": "application", "bom-ref": app_ref, "name": "p2p-ai-node", "version": a.version,
                          "licenses": [{"license": {"id": "Apache-2.0"}}]},
        },
        "components": components,
        "dependencies": [{"ref": app_ref, "dependsOn": [c["bom-ref"] for c in components]}],
    }
    with open(a.sbom, "w", encoding="utf-8") as f:
        json.dump(bom, f, indent=2)
        f.write("\n")
    print(f"notices: {len(dists)} packages; sbom: {len(components)} components")
    return 0


if __name__ == "__main__":
    sys.exit(main())
