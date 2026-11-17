# -*- mode: python -*-
# PyInstaller build recipe for the P2P-AI Node on Windows, Linux (packaging/linux/build.sh) and macOS
# (packaging/macos/build.sh, which also gets the P2P-AI-Node.app bundle below).
#
# Purpose: freeze two programs into ONE folder that the installer copies to the user's computer:
#   p2p-node-manager.exe  windowed (no console): dashboard server, tray icon, starts/stops the node
#   p2pnode.exe           console program: the Python node daemon (NODE-SPEC), started hidden by the manager
# Inputs: the source tree (P2P-AI-Nodes/Python), the build venv from requirements-build.txt, and these environment
# variables set by the build scripts: P2P_BUILD_VERSION (x.y.z), P2P_BUILD_ICON (optional .ico, or .png on macOS).
# Outputs: <distpath>/P2P-AI-Node/ (one-folder build); on macOS also <distpath>/P2P-AI-Node.app.
#
# Security choices (each also noted inline):
# - One-folder, not one-file: a one-file exe unpacks itself to %TEMP% at every start, where another process could
#   swap files between unpack and load (CWE-377/CWE-379). One-folder runs from the install folder, which the user
#   owns, and starts faster.
# - No UPX compression: it hides nothing worth hiding and makes antivirus false positives likely.
# - pystray and python-xlib (LGPL) are collected as plain .py files so a user can replace them, as the LGPL asks;
#   see docs/files/requirements-gui.md.
# - Only the static files the server serves are bundled (allow-list in p2pmanager/server.py).
# - Unused GUI toolkits and test modules are excluded to keep the attack surface and size down.
# - uac_admin is never set: both programs run as the signed-in user, never elevated (least privilege, AC-6).
import os
import sys

HERE = os.path.dirname(os.path.abspath(SPEC))  # noqa: F821 - SPEC is defined by PyInstaller
SRC = os.path.abspath(os.path.join(HERE, "..", ".."))  # P2P-AI-Nodes/Python
VERSION = os.environ.get("P2P_BUILD_VERSION", "0.0.0")
ICON = os.environ.get("P2P_BUILD_ICON") or None
WINDOWS = sys.platform == "win32"
MACOS = sys.platform == "darwin"

# Modules nobody here uses; keeping them out shrinks the bundle and what an attacker could reach.
EXCLUDES = ["tkinter", "_tkinter", "unittest", "pydoc", "pytest", "_pytest", "pip", "setuptools",
            "distutils", "lib2to3", "test", "xmlrpc"]

version_info = None
if WINDOWS:
    # Windows "Details" tab: lets users and support check exactly which build is installed.
    from PyInstaller.utils.win32.versioninfo import (FixedFileInfo, StringFileInfo, StringStruct, StringTable,
                                                     VarFileInfo, VarStruct, VSVersionInfo)
    nums = tuple(int(x) for x in (VERSION.split(".") + ["0", "0", "0"])[:3]) + (0,)

    def _version(description, internal):
        return VSVersionInfo(
            ffi=FixedFileInfo(filevers=nums, prodvers=nums),
            kids=[StringFileInfo([StringTable("040904B0", [
                StringStruct("CompanyName", "P2P-AI"),
                StringStruct("FileDescription", description),
                StringStruct("FileVersion", VERSION),
                StringStruct("InternalName", internal),
                StringStruct("LegalCopyright", "Copyright 2026 Johnathan Edward Brown. Apache-2.0."),
                StringStruct("OriginalFilename", internal + ".exe"),
                StringStruct("ProductName", "P2P-AI Node"),
                StringStruct("ProductVersion", VERSION)])]),
                VarFileInfo([VarStruct("Translation", [0x0409, 1200])])])

# ---- the manager (windowed) ----
manager = Analysis(  # noqa: F821
    [os.path.join(HERE, "entry_manager.py")],
    pathex=[SRC],
    # SECURITY: bundle exactly the served static files, nothing else from the source tree.
    datas=[(os.path.join(SRC, "p2pmanager", "static", n), os.path.join("p2pmanager", "static"))
           for n in ("index.html", "app.js", "app.css", "logo-node.png", "logo-tray.png")],
    hiddenimports=(["pystray._win32"] if WINDOWS else ["pystray._darwin"] if MACOS
                   else ["pystray._xorg", "pystray._appindicator"]),
    # SECURITY: drop Pillow parts the tray never uses (image codecs with their own native libraries, Qt/Tk,
    # screen grab). The tray only draws shapes and pystray saves them as ICO/PNG, which stay included.
    excludes=EXCLUDES + ["PIL._avif", "PIL._webp", "PIL._imagingcms", "PIL._imagingft", "PIL._imagingmath",
                         "PIL._imagingmorph", "PIL.ImageQt", "PIL.ImageTk", "PIL.ImageShow", "PIL.ImageGrab",
                         "PIL.AvifImagePlugin", "PIL.WebPImagePlugin", "PIL.ImageCms"],
    # LGPL libraries as replaceable source files (see header).
    module_collection_mode={"pystray": "py", "Xlib": "py"},
    noarchive=False,
)
manager_pyz = PYZ(manager.pure)  # noqa: F821
manager_exe = EXE(  # noqa: F821
    manager_pyz, manager.scripts, [],
    exclude_binaries=True,
    name="p2p-node-manager",
    console=False,          # tray app: no console window
    upx=False,              # SECURITY: no packer (see header)
    strip=False,
    icon=ICON,
    version=_version("P2P-AI Node Manager", "p2p-node-manager") if WINDOWS else None,
    uac_admin=False,        # SECURITY: never request elevation (AC-6)
)

# ---- the node (console) ----
node = Analysis(  # noqa: F821
    [os.path.join(HERE, "entry_node.py")],
    pathex=[SRC],
    # The fs-workspace toolkit files (tools_v1): data for Node.js, checked against their pins in toolkit.py at start.
    datas=[(os.path.join(SRC, "p2pnode", "toolkits", "fs_workspace", n),
            os.path.join("p2pnode", "toolkits", "fs_workspace"))
           for n in ("server.mjs", "tools.mjs", "paths.mjs", "extract.mjs", "zip.mjs", "glob.mjs", "pdf.mjs",
                     "snapshots.mjs", "diff.mjs")],
    excludes=EXCLUDES + ["pystray", "PIL", "Xlib", "p2pmanager"],
    noarchive=False,
)
node_pyz = PYZ(node.pure)  # noqa: F821
node_exe = EXE(  # noqa: F821
    node_pyz, node.scripts, [],
    exclude_binaries=True,
    name="p2pnode",
    console=True,           # started with a hidden console by the manager; usable from a terminal too
    upx=False,
    strip=False,
    icon=ICON,
    version=_version("P2P-AI Node (Python)", "p2pnode") if WINDOWS else None,
    uac_admin=False,
)

# One folder holding both programs; shared libraries are stored once.
coll = COLLECT(  # noqa: F821
    manager_exe, manager.binaries, manager.datas,
    node_exe, node.binaries, node.datas,
    upx=False,
    name="P2P-AI-Node",
)

if MACOS:
    # macOS app bundle: both programs end up in Contents/MacOS (the manager finds p2pnode next to itself); the first
    # program, the manager, is the one Finder starts. PyInstaller signs it ad hoc (Apple Silicon refuses unsigned
    # code); packaging/macos/build.sh re-signs with a Developer ID when one is given.
    BUNDLE(  # noqa: F821
        coll,
        name="P2P-AI-Node.app",
        icon=ICON,
        bundle_identifier="org.p2p-ai.node",
        version=VERSION,
        info_plist={
            "CFBundleName": "P2P-AI Node",
            "CFBundleDisplayName": "P2P-AI Node",
            "CFBundleShortVersionString": VERSION,
            "LSUIElement": True,            # menu-bar (tray) app: no Dock icon
            "LSMinimumSystemVersion": "11.0",
            "NSHighResolutionCapable": True,
            "NSHumanReadableCopyright": "Copyright 2026 Johnathan Edward Brown. Apache-2.0.",
        },
    )
