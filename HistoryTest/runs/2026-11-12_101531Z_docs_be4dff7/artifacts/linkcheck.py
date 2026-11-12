"""Check relative Markdown links (file and #anchor) in the given files. Scratch helper, not shipped."""
import re, sys
from pathlib import Path
LINK = re.compile(r"\[[^\]]*\]\(([^)\s]+)\)")
def anchors(p):
    out = set()
    for line in p.read_text(encoding="utf-8", errors="replace").splitlines():
        m = re.match(r"^#{1,6}\s+(.*)", line)
        if m:
            t = m.group(1).strip().lower()
            t = re.sub(r"[^\w\- ]", "", t).replace(" ", "-")
            out.add(t)
    return out
bad = 0
for f in sys.argv[1:]:
    fp = Path(f)
    text = fp.read_text(encoding="utf-8", errors="replace")
    text = re.sub(r"```.*?```", "", text, flags=re.S)
    for m in LINK.finditer(text):
        t = m.group(1)
        if re.match(r"^[a-z]+:", t) or t.startswith("mailto:"):
            continue
        path, _, frag = t.partition("#")
        target = (fp.parent / path).resolve() if path else fp.resolve()
        if not target.exists():
            print(f"{f}: missing {t}"); bad += 1; continue
        if frag and target.is_file() and target.suffix == ".md" and frag not in anchors(target):
            print(f"{f}: bad anchor {t}"); bad += 1
print("bad:", bad)
