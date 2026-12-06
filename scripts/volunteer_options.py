#!/usr/bin/env python3
"""Check and render deploy/volunteer/options.json, the one list of volunteer setup choices.

Purpose: the desktop app draws its checkboxes, pickers and hover hints from options.json, and setup.sh is the
fallback that runs the same choices (docs/restructure/README.md section 7). This tool keeps the two from drifting
and generates the one public reference page, docs/run-without-the-app.md, so nobody edits that page by hand.

Commands:
  check              validate options.json against its format and against setup.sh and the Compose files
  render [--check]   write docs/run-without-the-app.md from options.json; with --check, fail if it is stale

Inputs (trust boundary): options.json and setup.sh are repository files (trusted, reviewed). The checks still
treat options.json as data: fixed key sets, types, lengths, an allow-list of characters for hints (no markup, so
the app can show a hint as text without any escaping question; CWE-79), and every pattern must equal setup.sh's
own (CWE-20: the app validates with exactly the rules the script enforces).
Outputs: messages on stdout; the rendered Markdown page. Exit codes: 0 ok, 1 problems found, 2 usage error.
Security: read-only except the rendered page; no network; no shell; standard library only (NIST SA-11, SSDF PW.7).
Run: python3 -I scripts/volunteer_options.py check
"""
import argparse
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
VOL = ROOT / "deploy" / "volunteer"
OPTIONS = VOL / "options.json"
SETUP = VOL / "setup.sh"
PAGE = ROOT / "docs" / "run-without-the-app.md"

TOP_KEYS = {"schema", "about", "groups", "patterns", "options", "internal_flags", "hardware"}
OPTION_KEYS = {"id", "flag", "type", "group", "default", "label", "hint", "choices", "roles", "experimental",
               "opens", "profiles", "overlays", "needs", "requires", "pattern", "range", "alt_flags", "cost",
               "presets", "warns", "recommended", "hardware"}
REQUIRED = {"id", "flag", "type", "group", "default", "label", "hint", "roles", "experimental", "opens",
            "profiles", "needs"}
TYPES = {"bool", "choice", "text", "list", "number", "file", "secret"}
ROLES = {"both", "node", "gateway"}  # setup.sh --role
NEEDS = {"kvm", "linux-engine", "docker-26", "nvidia", "linux-host"}
# SECURITY: plain text only in labels and hints; no < > & ` so nothing can be read as markup (CWE-79).
TEXT_RE = re.compile(r"^[A-Za-z0-9 .,:;'()/+%=_\-?!\"é]+$")
ID_RE = re.compile(r"^[a-z][a-z0-9-]{0,39}$")
FLAG_RE = re.compile(r"^--[a-z][a-z0-9-]{0,39}$")


# Minimum hardware (2026-12-06, docs/features/hardware-gating.md): the desktop app greys out an option, or one value
# of a choice, on a computer that lacks this, and says why. Same rules as P2P-AI-Desktop/core/src/hardware.rs.
NEED_KEYS = {"why", "os", "cpus", "ram_gib", "ram_plus_option", "disk_gib", "disk_plus_option", "virtualization",
             "vram_gib", "gpus", "gpu_vendor", "rocm"}
OS_NAMES = {"windows", "linux", "macos"}
NEED_LIMITS = {"cpus": 256, "ram_gib": 1024, "disk_gib": 4096, "vram_gib": 1024, "gpus": 16}


def need_errors(need, numbers: set) -> list:
    """Problems of one `hardware` entry (empty list when it is fine).

    Args:
        need: the parsed `hardware` value (untrusted JSON).
        numbers: ids of number options, which `ram_plus_option` / `disk_plus_option` may name.
    Security: only known keys, bounded integers and plain text (CWE-20, CWE-79), so the app can render it as text.
    """
    if not isinstance(need, dict):
        return ["hardware must be an object"]
    errs = []
    if set(need) - NEED_KEYS:
        errs.append(f"hardware: unknown keys {sorted(set(need) - NEED_KEYS)}")
    why = need.get("why")
    if not isinstance(why, str) or not why or len(why) > 300 or not TEXT_RE.match(why):
        errs.append("hardware: why must be 1-300 characters of plain text")
    for key in ("os", "virtualization"):
        v = need.get(key, [])
        if not isinstance(v, list) or set(v) - OS_NAMES:
            errs.append(f"hardware: {key} must be a list of {sorted(OS_NAMES)}")
    for key, limit in NEED_LIMITS.items():
        v = need.get(key)
        if v is not None and not (isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= limit):
            errs.append(f"hardware: {key} must be 1-{limit}")
    for key in ("ram_plus_option", "disk_plus_option"):
        if key in need and need[key] not in numbers:
            errs.append(f"hardware: {key} must name a number option")
    if "gpu_vendor" in need and need["gpu_vendor"] not in {"nvidia", "amd", "apple"}:
        errs.append("hardware: gpu_vendor must be nvidia, amd or apple")
    if "rocm" in need and not isinstance(need["rocm"], bool):
        errs.append("hardware: rocm must be true or false")
    return errs


def load(path: Path) -> dict:
    """Load a JSON file; SECURITY: json.loads only, never eval or a YAML loader (CWE-502)."""
    with path.open(encoding="utf-8") as f:
        return json.load(f)


def setup_facts(src: str) -> dict:
    """Read from setup.sh: the flags its option loop accepts, its *_re patterns, the allowed values of each
    choice flag, and the numeric ranges. Returns a dict of those facts."""
    loop = src[src.index("while [ $# -gt 0 ]; do"):]
    loop = loop[:loop.index("\ndone\n")]
    flags = set()
    for m in re.finditer(r"^\s+((?:-{1,2}[a-z][a-z0-9-]*\|?)+)\)", loop, re.M):
        flags.update(f for f in m.group(1).split("|") if f)
    patterns = dict(re.findall(r"^readonly ([a-z0-9_]+)_re='([^']*)'", src, re.M))
    choices = {}
    for m in re.finditer(r'case "\$[a-z_]+" in ([a-z0-9|-]+)\) ;; \*\) die 2 "(--[a-z-]+):', src):
        choices[m.group(2)] = set(m.group(1).split("|"))
    ranges = {m.group(3): (int(m.group(1)), int(m.group(2)))
              for m in re.finditer(r'in_range "\$[a-z_]+" ([0-9]+) ([0-9]+) \|\| die 2 "(--[a-z-]+):', src)}
    return {"flags": flags, "patterns": patterns, "choices": choices, "ranges": ranges}


def compose_profiles() -> set:
    """Every profile named in deploy/volunteer/compose*.yml (a plain text scan; the files are ours)."""
    found = set()
    for f in VOL.glob("compose*.yml"):
        for m in re.finditer(r"^\s+profiles:\s*\[([^\]]*)\]", f.read_text(encoding="utf-8"), re.M):
            found.update(p.strip() for p in m.group(1).split(",") if p.strip())
    return found


def check(doc: dict, src: str) -> list:
    """Return a list of problems (empty when options.json is valid and matches setup.sh and Compose)."""
    errs = []
    facts = setup_facts(src)
    profiles = compose_profiles()
    if set(doc) - TOP_KEYS or not {"schema", "groups", "patterns", "options", "internal_flags"} <= set(doc):
        errs.append(f"top-level keys must be {sorted(TOP_KEYS)}")
    if doc.get("schema") != "p2p-volunteer-options/1":
        errs.append("schema must be p2p-volunteer-options/1")
    groups = {g.get("id") for g in doc.get("groups", [])}
    for name, pat in doc.get("patterns", {}).items():
        if facts["patterns"].get(name) != pat:
            errs.append(f"pattern {name} differs from setup.sh's {name}_re")
    ids, covered = set(), set()
    opts = doc.get("options", [])
    by_id = {o.get("id"): o for o in opts}
    if "hardware" in doc:
        errs.extend(f"top-level {e}" for e in need_errors(doc["hardware"], {x.get("id") for x in opts if x.get("type") == "number"}))
    for o in opts:
        oid = o.get("id", "?")
        where = f"option {oid}"
        if not isinstance(o.get("id"), str) or not ID_RE.match(o["id"]):
            errs.append(f"{where}: bad id"); continue
        if oid in ids:
            errs.append(f"{where}: duplicate id")
        ids.add(oid)
        if set(o) - OPTION_KEYS:
            errs.append(f"{where}: unknown keys {sorted(set(o) - OPTION_KEYS)}")
        if REQUIRED - set(o):
            errs.append(f"{where}: missing keys {sorted(REQUIRED - set(o))}"); continue
        flag = o["flag"]
        if not FLAG_RE.match(flag) or flag not in facts["flags"]:
            errs.append(f"{where}: flag {flag} is not an option of setup.sh")
        covered.add(flag)
        for alt in o.get("alt_flags", []):
            if alt not in facts["flags"]:
                errs.append(f"{where}: alt flag {alt} is not an option of setup.sh")
            covered.add(alt)
        t = o["type"]
        if t not in TYPES:
            errs.append(f"{where}: type must be one of {sorted(TYPES)}")
        if o["group"] not in groups:
            errs.append(f"{where}: unknown group")
        for key, limit in (("label", 60), ("hint", 300)):
            v = o[key]
            if not isinstance(v, str) or not v or len(v) > limit or not TEXT_RE.match(v):
                errs.append(f"{where}: {key} must be 1-{limit} characters of plain text")
        if o["opens"] is not None and (not isinstance(o["opens"], str) or len(o["opens"]) > 200
                                       or not TEXT_RE.match(o["opens"])):
            errs.append(f"{where}: opens must be null or up to 200 characters of plain text")
        if not isinstance(o["experimental"], bool):
            errs.append(f"{where}: experimental must be true or false")
        if not o["roles"] or set(o["roles"]) - ROLES:
            errs.append(f"{where}: roles must be a non-empty subset of {sorted(ROLES)}")
        if set(o["needs"]) - NEEDS:
            errs.append(f"{where}: needs must come from {sorted(NEEDS)}")
        for p in o["profiles"]:
            if p not in profiles:
                errs.append(f"{where}: profile {p} is not in the Compose files")
        for ov in o.get("overlays", []):
            if not (VOL / ov).is_file():
                errs.append(f"{where}: overlay {ov} does not exist")
        if "pattern" in o and o["pattern"] not in doc.get("patterns", {}):
            errs.append(f"{where}: pattern {o['pattern']} is not in patterns")
        # Type-specific rules: the default must be one the script itself would accept.
        if t == "bool" and not isinstance(o["default"], bool):
            errs.append(f"{where}: a bool needs a true or false default")
        if t == "choice":
            values = [c.get("value") for c in o.get("choices", [])]
            if o["default"] not in values:
                errs.append(f"{where}: default is not one of the choices")
            for c in o.get("choices", []):
                for key in ("label", "hint"):
                    if key in c and (len(c[key]) > (60 if key == "label" else 300) or not TEXT_RE.match(c[key])):
                        errs.append(f"{where}: choice {c.get('value')} {key} must be plain text")
            if set(values) != facts["choices"].get(flag, set()):
                errs.append(f"{where}: choices {sorted(values)} differ from setup.sh's "
                            f"{sorted(facts['choices'].get(flag, set()))}")
        if t == "number":
            r = o.get("range", {})
            if (r.get("min"), r.get("max")) != facts["ranges"].get(flag):
                errs.append(f"{where}: range differs from setup.sh's {facts['ranges'].get(flag)}")
            elif not (isinstance(o["default"], int) and r["min"] <= o["default"] <= r["max"]):
                errs.append(f"{where}: default outside the range")
        # The app's preselected value (2026-11-23, bundled setup): the all-in-one layout the desktop app starts from,
        # while setup.sh's own defaults stay minimal for scripts. SECURITY: it must be a value the option allows, and
        # never on a secret, file or text option (CWE-20, CWE-798); an option that opens something is still
        # confirmed twice in the app, because the preselected value differs from setup.sh's default.
        if "recommended" in o:
            rv = o["recommended"]
            ok = ((t == "bool" and isinstance(rv, bool))
                  or (t == "choice" and rv in [c.get("value") for c in o.get("choices", [])]))
            if not ok:
                errs.append(f"{where}: recommended must be a bool or one of the choices")
        numbers = {x.get("id") for x in opts if x.get("type") == "number"}
        if "hardware" in o:
            if t not in ("bool", "choice"):
                errs.append(f"{where}: hardware only on a bool or choice option")
            errs.extend(f"{where}: {e}" for e in need_errors(o["hardware"], numbers))
        for c in o.get("choices", []):
            if "hardware" in c:
                if c.get("value") == o["default"]:
                    errs.append(f"{where}: the default choice cannot need hardware")
                errs.extend(f"{where}: choice {c.get('value')} {e}" for e in need_errors(c["hardware"], numbers))
        if t == "secret" and o["default"] != "":
            errs.append(f"{where}: a secret never has a default")
        # Presets (ADR-032 phase 1): buttons that fill a text option with a fixed value, e.g. "Use TandemForge
        # template". SECURITY: each value must pass the option's own pattern, the same allow-list setup.sh enforces,
        # so a preset can never put a value into .env the script would refuse (CWE-20); labels are plain text (CWE-79).
        presets = o.get("presets", [])
        if presets and (t != "text" or "pattern" not in o or not isinstance(presets, list) or len(presets) > 4):
            errs.append(f"{where}: presets need a text option with a pattern, at most 4")
            presets = []
        # Warnings (ADR-032 phase 2): plain text the app shows while the option has the value `is`, e.g. what opting
        # out of the master gateway costs. SECURITY: plain text only (CWE-79); the value must be a real choice.
        for w in o.get("warns", []):
            if not isinstance(w, dict) or set(w) != {"is", "text"}:
                errs.append(f"{where}: a warning has exactly is and text"); continue
            if t == "choice" and w["is"] not in [c.get("value") for c in o.get("choices", [])]:
                errs.append(f"{where}: warning value {w['is']} is not a choice")
            if t == "bool" and not isinstance(w["is"], bool):
                errs.append(f"{where}: warning value must be true or false")
            if not isinstance(w["text"], str) or not w["text"] or len(w["text"]) > 300 or not TEXT_RE.match(w["text"]):
                errs.append(f"{where}: warning text must be 1-300 characters of plain text")
        pat = doc.get("patterns", {}).get(o.get("pattern", ""), "")
        for pr in presets:
            if not isinstance(pr, dict) or set(pr) - {"label", "value", "hint"} or not {"label", "value"} <= set(pr):
                errs.append(f"{where}: a preset has label, value and an optional hint"); continue
            for key, limit in (("label", 60), ("hint", 300)):
                v = pr.get(key, "x")
                if not isinstance(v, str) or not v or len(v) > limit or not TEXT_RE.match(v):
                    errs.append(f"{where}: preset {key} must be 1-{limit} characters of plain text")
            if not isinstance(pr["value"], str) or not pat or not re.fullmatch(pat, pr["value"]):
                errs.append(f"{where}: preset {pr.get('label')} value does not match pattern {o.get('pattern')}")
        for req in o.get("requires", []):
            if req.get("option") not in by_id or not ({"is", "not"} & set(req)):
                errs.append(f"{where}: requires must name another option with is or not")
    internal = {i.get("flag") for i in doc.get("internal_flags", [])}
    for i in doc.get("internal_flags", []):
        if not i.get("why"):
            errs.append(f"internal flag {i.get('flag')}: say why it is not offered")
    missing = facts["flags"] - covered - internal
    extra = (covered | internal) - facts["flags"]
    if missing:
        errs.append(f"setup.sh options not in options.json: {sorted(missing)}")
    if extra:
        errs.append(f"options.json names flags setup.sh does not have: {sorted(extra)}")
    return errs


def render(doc: dict) -> str:
    """Return the Markdown reference page for people who run setup.sh without the app."""
    groups = {g["id"]: g["label"] for g in doc["groups"]}
    out = [
        "# Run the volunteer setup without the app",
        "",
        "<!-- GENERATED by scripts/volunteer_options.py render from deploy/volunteer/options.json. Do not edit. -->",
        "",
        "The desktop app shows every choice below as a checkbox, picker or field with the same hint. Without the app,",
        "pass the same choices to `deploy/volunteer/setup.sh` (Linux, macOS, Git Bash on Windows). Every flag,",
        "with its exit codes and examples: [commands/volunteer-setup.md](commands/volunteer-setup.md). The list itself",
        "and how to add to it: [files/volunteer-options.md](files/volunteer-options.md).",
        "",
        "Options marked **experimental** are off by default. Options that **open** something say what, and the app asks",
        "for a second confirmation before turning them on.",
        "",
        "```bash",
        "cd deploy/volunteer",
        "./setup.sh --models llama3.2:1b                          # own gateway, this computer's Ollama when there is one",
        "./setup.sh --gateway-url https://gw.example.org:8090 --gateway-id GW --pubkey-file gw.pub --token-stdin < token",
        "```",
        "",
    ]
    for gid, glabel in groups.items():
        rows = [o for o in doc["options"] if o["group"] == gid]
        if not rows:
            continue
        out += [f"## {glabel}", "", "| Choice | Flag | Default | Values | What it does |", "|---|---|---|---|---|"]
        for o in rows:
            if o["type"] == "choice":
                values = ", ".join(f"`{c['value']}`" for c in o["choices"])
            elif o["type"] == "number":
                values = f"{o['range']['min']} to {o['range']['max']}"
            elif o["type"] == "bool":
                values = "on or off"
            elif o["type"] == "secret":
                values = "secret, on standard input"
            else:
                values = o["type"]
            flag = " or ".join(f"`{f}`" for f in [o["flag"], *o.get("alt_flags", [])])
            if o["type"] == "bool":
                default = "on" if o["default"] else "off"
            else:
                default = f"`{o['default']}`" if o["default"] not in ("", None) else "none"
            notes = [o["hint"]]
            if "recommended" in o:
                rv = o["recommended"]
                shown = ("on" if rv else "off") if isinstance(rv, bool) else f"`{rv}`"
                notes.append(f"**The app preselects:** {shown}.")
            if o["experimental"]:
                notes.insert(0, "**Experimental.**")
            if o["opens"]:
                notes.append(f"**Opens:** {o['opens']}")
            for w in o.get("warns", []):
                notes.append(f"**When `{w['is']}`:** {w['text']}")
            for pr in o.get("presets", []):
                notes.append(f"**{pr['label']}:** `{pr['value']}`.")
            if o.get("cost"):
                notes.append(f"**Cost:** {o['cost']}.")
            if o["needs"]:
                notes.append("**Needs:** " + ", ".join(o["needs"]) + ".")
            if set(o["roles"]) != ROLES:
                notes.append("Roles: " + ", ".join(o["roles"]) + ".")
            out.append(f"| {o['label']} | {flag} | {default} | {values} | {' '.join(notes)} |")
        out.append("")
    out += ["## Not offered in the app", "", "| Flag | Why |", "|---|---|"]
    out += [f"| `{i['flag']}` | {i['why']} |" for i in doc["internal_flags"]]
    out.append("")
    return "\n".join(out)


def main(argv: list) -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("check", help="validate options.json")
    r = sub.add_parser("render", help="write docs/run-without-the-app.md")
    r.add_argument("--check", action="store_true", help="fail when the page is not up to date")
    a = ap.parse_args(argv)
    doc = load(OPTIONS)
    if a.cmd == "check":
        errs = check(doc, SETUP.read_text(encoding="utf-8"))
        for e in errs:
            print(f"options.json: {e}")
        print(f"{len(doc.get('options', []))} options checked, {len(errs)} problem(s)")
        return 1 if errs else 0
    page = render(doc)
    if a.check:
        if not PAGE.is_file() or PAGE.read_text(encoding="utf-8") != page:
            print("docs/run-without-the-app.md is stale: run python3 -I scripts/volunteer_options.py render")
            return 1
        print("docs/run-without-the-app.md is up to date")
        return 0
    PAGE.write_text(page, encoding="utf-8")
    print(f"wrote {PAGE.name}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
