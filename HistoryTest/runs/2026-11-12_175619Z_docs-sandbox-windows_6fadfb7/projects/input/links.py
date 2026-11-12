"""links.py -- check that every relative link and #anchor in the given Markdown files resolves (scratch harness).

Usage: python3 -I links.py REPO_ROOT FILE... ; exit 1 when a link is broken. Anchors use GitHub's heading slugs.
"""
import os
import re
import sys

LINK = re.compile(r"\]\(([^)\s]+)\)")


def slugs(path):
    out = set()
    with open(path, encoding="utf-8") as f:
        in_code = False
        for line in f:
            if line.startswith("```"):
                in_code = not in_code
            if in_code or not line.startswith("#"):
                continue
            h = line.lstrip("#").strip().lower()
            h = re.sub(r"[^\w\- ]", "", h).replace(" ", "-")
            out.add(h)
    return out


def main():
    root, files = sys.argv[1], sys.argv[2:]
    bad = 0
    n = 0
    for rel in files:
        path = os.path.join(root, rel)
        text = open(path, encoding="utf-8").read()
        for target in LINK.findall(text):
            if re.match(r"^[a-z]+:", target):
                continue
            n += 1
            file_part, _, anchor = target.partition("#")
            dest = path if not file_part else os.path.normpath(os.path.join(os.path.dirname(path), file_part))
            if not os.path.exists(dest):
                print(f"BROKEN {rel}: {target}")
                bad += 1
                continue
            if anchor and dest.endswith(".md") and anchor not in slugs(dest):
                print(f"BROKEN ANCHOR {rel}: {target}")
                bad += 1
    print(f"links: {n} checked, {bad} broken")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
