"""fw_extract.py -- copy checkFirewall (sys_windows.go) and its test (sys_windows_test.go) into a scratch module, so
the parser's test also runs on Linux in the cloud. Usage: python3 -I fw_extract.py SANDBOX_DIR OUT_DIR"""
import os
import sys

src_dir, out = sys.argv[1], sys.argv[2]
src = open(os.path.join(src_dir, "sys_windows.go"), encoding="utf-8").read()
t = open(os.path.join(src_dir, "sys_windows_test.go"), encoding="utf-8").read()
body = src[src.index("// firewallLineRe is a profile line"):src.index("// systemRootRe is the only form")] + \
    src[src.index("// maxFirewallOutput bounds"):src.index("// CheckNotElevated returns an error")]
test = t[t.index("func TestCheckFirewall(t *testing.T) {"):t.index("// TestKillAllReapsAndClearsLowStores")]
os.makedirs(out, exist_ok=True)
open(os.path.join(out, "go.mod"), "w").write("module fwparse\n\ngo 1.22\n")
open(os.path.join(out, "fw.go"), "w").write('package fwparse\n\nimport (\n\t"bufio"\n\t"bytes"\n\t"errors"\n\t"fmt"\n'
                                            '\t"regexp"\n\t"strings"\n)\n\n' + body)
open(os.path.join(out, "fw_test.go"), "w").write('package fwparse\n\nimport (\n\t"strings"\n\t"testing"\n)\n\n' + test)
