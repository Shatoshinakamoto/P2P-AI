"""Check that relative Markdown links (and #anchors within the same file) in the given files resolve."""
import re, sys, pathlib
def slug(h): return re.sub(r'[^a-z0-9 -]','',h.strip().lower()).replace(' ','-')
bad=0; n=0
for f in sys.argv[1:]:
    p=pathlib.Path(f); text=p.read_text()
    for m in re.finditer(r'\]\(([^)\s]+)\)', text):
        t=m.group(1)
        if t.startswith(('http','mailto:')): continue
        n+=1; path,_,anchor=t.partition('#')
        tgt=(p.parent/path) if path else p
        if not tgt.exists(): print('MISSING',f,t); bad+=1; continue
        if anchor and tgt.suffix=='.md':
            heads={slug(h) for h in re.findall(r'^#+ (.*)$', tgt.read_text(), re.M)}
            if anchor not in heads: print('ANCHOR',f,t); bad+=1
print(f'{n} links checked, {bad} broken'); sys.exit(1 if bad else 0)
