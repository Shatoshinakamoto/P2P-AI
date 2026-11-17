#!/usr/bin/env python3
"""verify_icons.py -- checks the icons built by make_icons.py (sizes, formats, transparency, badge colours).

Purpose: test evidence for the branding change; run after make_icons.py and before committing icons.
Inputs: the P2P-AI checkout (argument 1), optionally a P2P-AI-IDE checkout (argument 2, or - to skip) and a
TandemForge checkout (argument 3). Read only.
Output: one PASS/FAIL line per check and a summary; exit 1 on any failure.
Security: opens only icon files at fixed paths inside the given checkouts (no user-chosen file names, CWE-22);
Pillow is the only dependency (already pinned for the node tray).
Run: python3 -I branding/verify_icons.py . [../P2P-AI-IDE|-] [../TandemForge]
"""
import sys
from pathlib import Path
from PIL import Image
root = Path(sys.argv[1]); ide = Path(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] != "-" else None
tf = Path(sys.argv[3]) if len(sys.argv) > 3 else None
ok = fail = 0
def check(cond, msg):
    global ok, fail
    print(("PASS " if cond else "FAIL ") + msg); ok += cond; fail += (not cond)
BADGE = {"desktop": (14,165,233), "ide": (124,58,237), "web": (37,99,235), "node": (192,38,211), "tandemforge": (234,88,12)}
def badge_col(img):  # sample badge centre (bottom-right), away from the glyph's strokes
    im = img.convert("RGBA").resize((1024,1024)); c=int(1024-0.22*1024-0.02*1024); return im.getpixel((c+165, c))[:3]  # inside the ring, right of the glyph
def near(a,b,t=30): return all(abs(x-y)<=t for x,y in zip(a,b))
def tauri(d, kind):
    for n,s in [("32x32.png",32),("128x128.png",128),("128x128@2x.png",256),("icon.png",512)]:
        im = Image.open(d/n); check(im.size==(s,s) and im.mode=="RGBA", f"{d.name}/{n} {im.size} {im.mode}")
        check(im.getpixel((0,0))[3]==0, f"{n} transparent corner")
    ico = Image.open(d/"icon.ico"); sizes = sorted(ico.info.get("sizes", []))
    check({(16,16),(32,32),(48,48),(256,256)} <= set(sizes), f"icon.ico sizes {sizes}")
    icns = Image.open(d/"icon.icns"); check(icns.size[0] >= 512, f"icon.icns largest {icns.size}")
    check(near(badge_col(Image.open(d/"icon.png")), BADGE[kind]), f"{kind} badge colour {badge_col(Image.open(d/'icon.png'))}")
tauri(root/"P2P-AI-Desktop/app/src-tauri/icons", "desktop")
web = root/"P2P-AI-Web/TypeScript/src/app"
check(Image.open(web/"icon.png").size==(512,512), "web icon.png 512")
check(Image.open(web/"apple-icon.png").size==(180,180), "web apple-icon.png 180")
check((16,16) in Image.open(web/"favicon.ico").info.get("sizes", []), "web favicon.ico has 16x16")
check(near(badge_col(Image.open(web/"icon.png")), BADGE["web"]), "web badge colour")
st = root/"P2P-AI-Nodes/Python/p2pmanager/static"
check(near(badge_col(Image.open(st/"logo-node.png")), BADGE["node"]), "node badge colour")
t = Image.open(st/"logo-tray.png").convert("RGBA").resize((1024,1024))
check(near(t.getpixel((int(0.20*1024+0.02*1024)+150, int(0.20*1024+0.02*1024)))[:3], BADGE["node"]), "tray base: node badge upper-left")
check(t.getpixel((1000,1000))[3] == 0, "tray base: lower-right corner left clear for the status light")
if ide: tauri(ide/"app/src-tauri/icons", "ide")
if tf:
    d = tf/"apps/desktop/src-tauri/icons"; tauri(d, "tandemforge")
    for n in (30, 44, 71, 89, 107, 142, 150, 284, 310):
        check(Image.open(d/f"Square{n}x{n}Logo.png").size == (n, n), f"Square{n}x{n}Logo.png size")
    check(Image.open(d/"StoreLogo.png").size == (50, 50), "StoreLogo.png 50")
    check(Image.open(d/"64x64.png").size == (64, 64), "64x64.png")
    check(Image.open(tf/"apps/desktop/src/assets/logo.png").size == (128, 128), "tab icon logo.png 128")
print(f"passed {ok} failed {fail}"); sys.exit(1 if fail else 0)
