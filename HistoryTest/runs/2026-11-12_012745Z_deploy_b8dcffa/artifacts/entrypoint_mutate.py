"""Deliberate faults in deploy/node-native-entrypoint.sh's self-training section; each must fail scripts/test_node_entrypoint.py."""
import pathlib, subprocess, sys
p = pathlib.Path("deploy/node-native-entrypoint.sh")
M = [
 ("switch on by default", 'case "${P2P_NODE_SELF_TRAINING:-0}" in', 'case "${P2P_NODE_SELF_TRAINING:-1}" in'),
 ("same start and end accepted", '[ "${w%-*}" != "${w#*-}" ] || die', 'true || die'),
 ("idle upper bound dropped", '[ "$v" -le 86400 ]; }', 'true; }'),
 ("sub-settings without the switch", '0) [ -z "$st_sub" ] || die', '0) true || die'),
 ("train kind written", "st_json='\"enabled\": true, \"kinds\": [\"eval\"]'", "st_json='\"enabled\": true, \"kinds\": [\"eval\", \"train\"]'"),
 ("nine windows allowed", '"$hm-$hm(,$hm-$hm){0,7}"', '"$hm-$hm(,$hm-$hm){0,8}"'),
 ("any value is true", "        *) die \"$1 must be 0 or 1\" ;;\n    esac\n}", "        *) b=true ;;\n    esac\n}"),
 ("minutes upper bound dropped", '[ "$v" -le 1440 ] || die', 'true || die'),
 ("block not written", '    if [ -n "$st_line" ]; then printf', '    if false; then printf'),
]
src = p.read_text(); bad = 0
for name, old, new in M:
    if src.count(old) != 1:
        print("SKIP", src.count(old), name); bad += 1; continue
    p.write_text(src.replace(old, new, 1))
    try:
        r = subprocess.run([sys.executable, "-I", "scripts/test_node_entrypoint.py"], capture_output=True, text=True, timeout=300)
        print(("caught: " if r.returncode else "NOT CAUGHT: ") + name, flush=True)
        bad += r.returncode == 0
    finally:
        p.write_text(src)
print("faults: %d, not caught or skipped: %d" % (len(M), bad)); sys.exit(1 if bad else 0)
