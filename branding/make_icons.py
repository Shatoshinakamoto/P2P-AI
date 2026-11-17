#!/usr/bin/env python3
"""make_icons.py -- builds every P2P-AI app icon from the one official logo (branding/p2p-ai-logo.png).

Purpose
    Pheonix chose one logo for all P2P-AI apps (a blue-to-purple brain with network nodes, 2026-11-17) and asked that
    each app add "something to make it different". This script is the single source for every icon file so the icons
    can be rebuilt from source instead of being opaque hand-edited binaries (NIST SSDF PS.3 / PW.6, reproducible
    artifacts). It:
      1. cuts the brain out of its white background into a transparent master (alpha from "how much darker than the
         local background"; colours are un-blended so no white halo shows on dark taskbars),
      2. adds a coloured corner badge per app (desktop = monitor, IDE = </>, website/gateway = globe,
         node = server stack), and
      3. writes the PNG/ICO/ICNS sets each app's build expects.
    The node tray icon is not written here as one picture per state: p2pmanager/tray.py draws the status light at run
    time on top of static/logo-tray.png (brain + node badge in the upper-left corner), so the light can keep changing.

Inputs (trusted, from this repository only)
    branding/p2p-ai-logo.png (1024x1024 RGB, SHA-256 in docs/files/branding-assets.md).
Outputs (only inside the given repository roots; nothing is fetched or executed)
    branding/p2p-ai-logo-transparent.png, branding/variants/*.png
    P2P-AI-Desktop/app/src-tauri/icons/{icon.png,32x32.png,128x128.png,128x128@2x.png,icon.ico,icon.icns}
    P2P-AI-Web/TypeScript/src/app/{favicon.ico,icon.png,apple-icon.png}
    P2P-AI-Nodes/Python/p2pmanager/static/{logo-node.png,logo-tray.png}
    with --ide-root DIR: DIR/app/src-tauri/icons/{...same set as the desktop app...}
Security
    - Reads one known file and writes fixed relative paths under the roots given; no user-controlled path pieces are
      joined (CWE-22). Paths are resolved and checked to stay inside their root before writing.
    - Pillow parses only the repository's own PNG (no untrusted image parsing, CWE-20).
    - Run with ``python3 -I`` so nothing from the current directory is imported (CWE-427).
Dependencies
    Pillow (already pinned with hashes for the node tray: P2P-AI-Nodes/Python/requirements-gui.txt). Standard library
    otherwise. Pillow is used for drawing, resampling and ICO/ICNS encoding so no extra packages are needed.
Run
    python3 -I branding/make_icons.py [--ide-root ../P2P-AI-IDE] [--check]
    --check rebuilds in memory and exits 1 if any committed icon differs (for CI / review).
"""
import argparse
import io
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageMath

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "branding" / "p2p-ai-logo.png"
SS = 4  # supersampling factor: badges are drawn 4x larger then shrunk, which gives smooth edges without AA support

# Badge colours. Distinct hues so the apps stay tellable apart at 16 px, where the glyph itself is unreadable.
BADGE = {
    "desktop": (14, 165, 233),   # sky blue, monitor
    "ide": (124, 58, 237),       # purple, </>
    "web": (37, 99, 235),        # blue, globe
    "node": (192, 38, 211),      # magenta, server stack
}


def cut_out(path):
    """Return the logo as a 1024x1024 RGBA image with a transparent background, cropped to the artwork.

    Args:
        path (Path): the official RGB logo on a light, slightly vignetted background.
    Returns:
        PIL.Image.Image: RGBA, 1024x1024, the brain centred with a small margin.
    How: the background is estimated by shrinking the image and taking a max filter (the light background wins over
    the darker brain), then each pixel's alpha is how much darker it is than that background. Colour is un-blended
    from the background (c = (p - (1 - a) * bg) / a) so semi-transparent edges carry the brain's colour, not white.
    """
    im = Image.open(path).convert("RGB")
    if im.size != (1024, 1024):
        raise SystemExit(f"expected a 1024x1024 logo, got {im.size}")
    bg = im.resize((32, 32), Image.BILINEAR).filter(ImageFilter.MaxFilter(7)).resize(im.size, Image.BICUBIC)
    p = [b.convert("F") for b in im.split()]
    q = [b.convert("F") for b in bg.split()]
    d = ImageMath.lambda_eval(lambda e: e["max"](e["max"](e["q0"] - e["p0"], e["q1"] - e["p1"]), e["q2"] - e["p2"]),
                              p0=p[0], p1=p[1], p2=p[2], q0=q[0], q1=q[1], q2=q[2])
    # 6..40 levels darker than the background ramps from fully clear to fully opaque.
    a = ImageMath.lambda_eval(lambda e: e["min"](e["max"]((e["d"] - 6.0) / 34.0, 0.0), 1.0), d=d)
    chans = []
    for pc, qc in zip(p, q):
        c = ImageMath.lambda_eval(
            lambda e: e["min"](e["max"]((e["p"] - (1.0 - e["a"]) * e["q"]) / e["max"](e["a"], 0.001), 0.0), 255.0),
            p=pc, q=qc, a=a)
        chans.append(c.convert("L"))
    alpha = ImageMath.lambda_eval(lambda e: e["a"] * 255.0, a=a).convert("L")
    # Drop the vignette in the far corners and near-zero speckle outside the artwork box.
    box = Image.new("L", im.size, 0)
    ImageDraw.Draw(box).rectangle((150, 160, 880, 845), fill=255)
    alpha = Image.composite(alpha.point(lambda v: 0 if v < 12 else v), Image.new("L", im.size, 0), box)
    out = Image.merge("RGBA", chans + [alpha])
    cx, cy, half = 513, 500, 372  # centre and half-size of a square around the artwork (measured once)
    return out.crop((cx - half, cy - half, cx + half, cy + half)).resize((1024, 1024), Image.LANCZOS)


def _glyph(kind, d, box, w):
    """Draw the white symbol for ``kind`` inside ``box`` (x0, y0, x1, y1) with line width ``w``."""
    x0, y0, x1, y1 = box
    cx, cy, s = (x0 + x1) / 2, (y0 + y1) / 2, x1 - x0
    white = (255, 255, 255, 255)
    if kind == "desktop":  # monitor on a stand
        d.rounded_rectangle((x0 + .12 * s, y0 + .2 * s, x1 - .12 * s, y0 + .66 * s), radius=.05 * s, outline=white,
                            width=w)
        d.line((cx, y0 + .66 * s, cx, y0 + .78 * s), fill=white, width=w)
        d.line((cx - .2 * s, y0 + .8 * s, cx + .2 * s, y0 + .8 * s), fill=white, width=w)
    elif kind == "ide":  # </>
        d.line((x0 + .34 * s, y0 + .3 * s, x0 + .16 * s, cy, x0 + .34 * s, y0 + .7 * s), fill=white, width=w,
               joint="curve")
        d.line((x1 - .34 * s, y0 + .3 * s, x1 - .16 * s, cy, x1 - .34 * s, y0 + .7 * s), fill=white, width=w,
               joint="curve")
        d.line((cx + .07 * s, y0 + .24 * s, cx - .07 * s, y0 + .76 * s), fill=white, width=w)
    elif kind == "web":  # globe
        r = .33 * s
        d.ellipse((cx - r, cy - r, cx + r, cy + r), outline=white, width=w)
        d.ellipse((cx - .14 * s, cy - r, cx + .14 * s, cy + r), outline=white, width=w)
        d.line((cx - r, cy, cx + r, cy), fill=white, width=w)
        d.line((cx, cy - r, cx, cy + r), fill=white, width=w)
    elif kind == "node":  # server stack with status LEDs
        for i in range(3):
            t = y0 + (.2 + i * .21) * s
            d.rounded_rectangle((x0 + .18 * s, t, x1 - .18 * s, t + .16 * s), radius=.03 * s, outline=white, width=w)
            d.ellipse((x1 - .32 * s, t + .05 * s, x1 - .26 * s, t + .11 * s), fill=white)
    else:
        raise ValueError(kind)


def badge(base, kind, corner="br", frac=.44):
    """Return ``base`` with a white-ringed, coloured, round badge for ``kind`` in a corner.

    Args:
        base (Image): 1024x1024 RGBA master.
        kind (str): a BADGE key.
        corner (str): "br" bottom-right (app icons) or "tl" top-left (tray, whose bottom-right is the status light).
        frac (float): badge diameter as a fraction of the icon size.
    """
    size = base.size[0] * SS
    layer = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    r, pad, ring = frac * size / 2, .02 * size, .035 * size
    cx = cy = (size - r - pad) if corner == "br" else (r + pad)
    d.ellipse((cx - r, cy - r, cx + r, cy + r), fill=(255, 255, 255, 255))
    d.ellipse((cx - r + ring, cy - r + ring, cx + r - ring, cy + r - ring), fill=BADGE[kind] + (255,))
    g = r * 1.25
    _glyph(kind, d, (cx - g / 2, cy - g / 2, cx + g / 2, cy + g / 2), int(.028 * size * frac / .44))
    out = base.copy()
    out.alpha_composite(layer.resize(base.size, Image.LANCZOS))
    return out


def _png(img, size):
    buf = io.BytesIO()
    img.resize((size, size), Image.LANCZOS).save(buf, "PNG", optimize=True)
    return buf.getvalue()


def _ico(img):
    buf = io.BytesIO()
    img.save(buf, "ICO", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
    return buf.getvalue()


def _icns(img):
    buf = io.BytesIO()
    img.save(buf, "ICNS", sizes=[16, 32, 64, 128, 256, 512, 1024])
    return buf.getvalue()


def tauri_set(img):
    """The files Tauri's bundler looks for in src-tauri/icons (see tauri.conf.json bundle.icon)."""
    return {"icon.png": _png(img, 512), "32x32.png": _png(img, 32), "128x128.png": _png(img, 128),
            "128x128@2x.png": _png(img, 256), "icon.ico": _ico(img), "icon.icns": _icns(img)}


def plan(ide_root=None):
    """Return {absolute output path: bytes} for every icon file, without writing anything."""
    master = cut_out(SRC)
    v = {k: badge(master, k) for k in BADGE}
    tray = badge(master, "node", corner="tl", frac=.40)
    files = {ROOT / "branding" / "p2p-ai-logo-transparent.png": _png(master, 1024)}
    for k, img in v.items():
        files[ROOT / "branding" / "variants" / f"p2p-ai-{k}.png"] = _png(img, 512)
    files[ROOT / "branding" / "variants" / "p2p-ai-tray-base.png"] = _png(tray, 512)
    for name, blob in tauri_set(v["desktop"]).items():
        files[ROOT / "P2P-AI-Desktop/app/src-tauri/icons" / name] = blob
    web = ROOT / "P2P-AI-Web/TypeScript/src/app"
    # Next.js app-router file conventions: these become <link rel="icon"> / apple-touch-icon with no code changes.
    files[web / "favicon.ico"] = _ico(v["web"])
    files[web / "icon.png"] = _png(v["web"], 512)
    files[web / "apple-icon.png"] = _png(v["web"], 180)
    static = ROOT / "P2P-AI-Nodes/Python/p2pmanager/static"
    files[static / "logo-node.png"] = _png(v["node"], 256)   # app/installer icon and dashboard favicon
    files[static / "logo-tray.png"] = _png(tray, 256)        # tray base; tray.py adds the status light
    if ide_root:
        ide = Path(ide_root).resolve()
        for name, blob in tauri_set(v["ide"]).items():
            files[ide / "app/src-tauri/icons" / name] = blob
    return files


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--ide-root", help="P2P-AI-IDE checkout to also write its icons into")
    ap.add_argument("--check", action="store_true", help="exit 1 if any committed icon differs from a fresh build")
    args = ap.parse_args(argv)
    roots = [ROOT] + ([Path(args.ide_root).resolve()] if args.ide_root else [])
    stale = []
    for path, blob in plan(args.ide_root).items():
        # SECURITY: every output must stay inside one of the given repository roots (CWE-22).
        if not any(path.resolve().is_relative_to(r) for r in roots):
            raise SystemExit(f"refusing to write outside the repositories: {path}")
        if args.check:
            if not path.is_file() or path.read_bytes() != blob:
                stale.append(path)
            continue
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(blob)
        print("wrote", path.relative_to(next(r for r in roots if path.resolve().is_relative_to(r))))
    if stale:
        print("out of date (run python3 -I branding/make_icons.py):", *stale, sep="\n  ")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
