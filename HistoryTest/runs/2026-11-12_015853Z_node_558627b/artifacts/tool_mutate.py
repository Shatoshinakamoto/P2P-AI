#!/usr/bin/env python3
"""Fault injection for the bounded tool runner (Rust src/models.rs run_tool_within, C++ src/tool.cpp run_tool).

Each fault edits one line of the product code, rebuilds and runs only the tool tests; the fault counts as caught
when the tests fail or time out. The file is restored after every fault (also on error). Usage:
    python3 -I tool_mutate.py <repo root> <C++ build dir>
"""
import subprocess, sys
from pathlib import Path

root, cppb = Path(sys.argv[1]), sys.argv[2]
RS = root / "P2P-AI-Nodes/Rust/src/models.rs"
CP = root / "P2P-AI-Nodes/CPP/src/tool.cpp"
rust_test = (["cargo", "test", "--locked", "--quiet", "--test", "tools"], root / "P2P-AI-Nodes/Rust")
cpp_test = (["bash", "-c", f"cmake --build {cppb} --target p2pnode_tests >/dev/null 2>&1 || exit 99; "
             f"{cppb}/p2pnode_tests 2>&1 | grep -E 'FAIL|tests:'; {cppb}/p2pnode_tests >/dev/null 2>&1"], root)
FAULTS = [
    ("rust: no time limit", RS, "Ok(None) if Instant::now() < deadline =>", "Ok(None) if true =>", rust_test),
    ("rust: limit 10 s", RS, "Duration::from_secs(5);", "Duration::from_secs(10);", rust_test),
    ("rust: no output bound", RS, "(&mut stdout).take(TOOL_MAX_OUTPUT).read_to_end", "(&mut stdout).take(u64::MAX).read_to_end", rust_test),
    ("rust: no drain after the bound", RS, "let _ = std::io::copy(&mut stdout, &mut std::io::sink());", "", rust_test),
    ("rust: output of a failed run kept", RS, "Some(st) if st.success() =>", "Some(_) =>", rust_test),
    ("rust: waits forever for the pipe", RS, "rx.recv_timeout(Duration::from_secs(1)).unwrap_or_default()", "rx.recv().unwrap_or_default()", rust_test),
    ("cpp: no time limit", CP, "if (now >= deadline || (exited && now - exit_at >= kPipeGrace)) break;\n    if (eof)", "if (exited && now - exit_at >= kPipeGrace) break;\n    if (eof)", cpp_test),
    ("cpp: no grace for a held pipe", CP, "if (now >= deadline || (exited && now - exit_at >= kPipeGrace)) break;\n    if (eof)", "if (now >= deadline) break;\n    if (eof)", cpp_test),
    ("cpp: no output bound", CP, "if (out.size() < kToolMaxOutput) out.append(buf, std::min(n, kToolMaxOutput - out.size()));", "out.append(buf, n);", cpp_test),
    ("cpp: exit status ignored", CP, "return (eof && WIFEXITED(status) && WEXITSTATUS(status) == 0) ? out : std::string();", "return out;", cpp_test),
    ("cpp: slow output kept", CP, "    kill(pid, SIGKILL);\n    waitpid(pid, &status, 0);\n    return \"\";", "    kill(pid, SIGKILL);\n    waitpid(pid, &status, 0);\n    return out;", cpp_test),
    ("cpp: through a shell", CP, "int rc = posix_spawnp(&pid, argv[0].c_str(), &fa, nullptr, args.data(), environ);",
     "std::string joined; for (auto& a : argv) joined += a + \" \"; const char* sh[] = {\"sh\", \"-c\", joined.c_str(), nullptr};\n  int rc = posix_spawnp(&pid, \"sh\", &fa, nullptr, const_cast<char* const*>(sh), environ);", cpp_test),
]
caught = 0
for name, f, old, new, (cmd, cwd) in FAULTS:
    text = f.read_text()
    assert text.count(old) == 1, name
    try:
        f.write_text(text.replace(old, new))
        try:
            r = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True, timeout=240)
            ok = r.returncode != 0
            how = f"tests failed (rc={r.returncode})" if ok else "tests PASSED"
        except subprocess.TimeoutExpired:
            ok, how = True, "tests timed out (hang)"
    finally:
        f.write_text(text)
    caught += ok
    print(f"{'CAUGHT' if ok else 'MISSED'}: {name}: {how}", flush=True)
subprocess.run(cpp_test[0], cwd=cpp_test[1], capture_output=True)  # rebuild the unmodified code
print(f"tool faults: {caught} of {len(FAULTS)} caught")
sys.exit(0 if caught == len(FAULTS) else 1)
