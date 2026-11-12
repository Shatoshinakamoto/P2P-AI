"""Mutation check for the C++ node's self-training code: each planted fault must make the self-training tests fail.

Usage: python3 cpp_mutate.py <CPP dir> <build dir> [mutation name ...]
Each mutation edits one source file in place, rebuilds, runs `p2pnode_tests self_training` and restores the file.
"""
import subprocess, pathlib, sys, os
root = pathlib.Path(sys.argv[1]); build = pathlib.Path(sys.argv[2])
E = "src/selftrain_eval.cpp"; T = "src/selftrain.cpp"; N = "src/node.cpp"; H = "src/http.cpp"
M = [
 ("gate removed", N, [("if (!idle_work_allowed(cfg.self_training, typ)) return", "if (false && !idle_work_allowed(cfg.self_training, typ)) return")]),
 ("not_idle removed", E, [('if (!idle_.observe(cfg.self_training, IdleLimits::of(cfg), p).first) return result(cid, false, "resource_exhausted", "not_idle");', 'if (false) return result(cid, false, "resource_exhausted", "not_idle");')]),
 ("loaded check removed", E, [('if (!model_loaded(job.digest)) return result(cid, false, "failed_precondition", "model_not_loaded");', 'if (false) return result(cid, false, "failed_precondition", "model_not_loaded");')]),
 ("abort is a no-op", H, [("  aborted_ = true;\n  // httplib's", "  // httplib's"), ("  if (stop_) stop_();\n}", "}")]),
 ("full probe never taken", E, [("if (now - last_full >= every && !probing.exchange(true)) {", "if (false && now - last_full >= every && !probing.exchange(true)) {")]),
 ("own load ends the eval", E, [("if (in_list(OWN_LOAD, 4, b)) continue;", "if (false) continue;")]),
 ("budget not charged", E, [("idle_.spend(local_clock().second, took / 60.0);", "idle_.spend(local_clock().second, 0.0 * took);")]),
 ("unknown battery allowed", T, [('else if (p.on_battery != BATTERY_NO) out.push_back("battery_unknown");', 'else if (false) out.push_back("battery_unknown");')]),
 ("allowed_models ignored", E, [("if (!cfg.allowed_models.empty() && std::find(cfg.allowed_models.begin(), cfg.allowed_models.end(), name) == cfg.allowed_models.end())", "if (false)")]),
 ("heartbeat reports idle when disabled", N, [("if (cfg.self_training.enabled) {\n    // Idle-time self-training", "if (true) {\n    // Idle-time self-training")]),
 ("mid-run unload not checked", E, [('if (!model_loaded(job.digest)) {\n      code = "aborted";', 'if (false) {\n      code = "aborted";')]),
 ("deadline never fires", E, [("if (now >= deadline) {", "if (false) {")]),
 ("real work not seen on the poll", E, [('  if (real_work_busy()) return "preempted";\n  if (!full) return "";', '  if (!full) return "";')]),
 ("shutdown not seen on the poll", E, [('  if (stop_) return "shutdown";\n  if (real_work_busy()) return "preempted";\n  if (!full) return "";', '  if (real_work_busy()) return "preempted";\n  if (!full) return "";')]),
 ("answer not capped", E, [("if (t.size() <= EVAL_MAX_ANSWER_BYTES) return t;", "return t;")]),
 ("reads a backend forever", E, [("text.size() >= 8 * EVAL_MAX_ANSWER_BYTES", "text.size() >= 800000 * EVAL_MAX_ANSWER_BYTES")]),
 ("window sign accepted", T, [("if (w[i] < '0' || w[i] > '9') return fail", "if ((w[i] < '0' || w[i] > '9') && w[i] != '+') return fail")]),
 ("peripheral battery counted", T, [('if (read_small(d / "scope") == "Device") continue;', "if (false) continue;")]),
 ("DISABLED mode ignored", E, [('if (cfg.mode == "DISABLED") return result(cid, false, "permission_denied", "disabled");', 'if (false) return result(cid, false, "permission_denied", "disabled");')]),
 ("drain does not wait for the eval", N, [("return autoload_busy_.load() || eval_busy_.load(); };", "return autoload_busy_.load(); };")]),
 ("second eval admitted while busy", E, [('if (eval_busy_) return result(cid, false, "resource_exhausted", "busy");', 'if (false) return result(cid, false, "resource_exhausted", "busy");')]),
 ("lines delivered after abort", H, [("      if (ab && ab->aborted()) return false;\n      json j", "      json j")]),
 ("abort before send ignored", H, [('if (ab->aborted_) throw HttpErr(0, "aborted");\n    ab->stop_ = [cl]', 'ab->stop_ = [cl]')]),
 ("enabled with no kind accepted", T, [("if (s.enabled && s.kinds.empty()) throw", "if (false) throw")]),
 ("settling period skipped", T, [("ready = p.mono - quiet_since_ >= (double)s.idle_after_s;", "ready = true;")]),
 ("user input ignored", T, [('p.user_input_age_s < (double)s.idle_after_s) out.push_back("user_input");', 'p.user_input_age_s < 0) out.push_back("user_input");')]),
]
bad = 0
only = sys.argv[3:]
M = [m for m in M if not only or m[0] in only]
env = dict(os.environ, P2P_NODE_GPU_PROBE="0")
for name, f, edits in M:
    p = root / f; src = p.read_text(encoding="utf-8")
    counts = [src.count(o) for o, _ in edits]
    if counts != [1] * len(edits):
        print("SKIP (pattern counts %s): %s" % (counts, name), flush=True); bad += 1; continue
    mut = src
    for o, n in edits:
        mut = mut.replace(o, n, 1)
    p.write_text(mut, encoding="utf-8")
    try:
        b = subprocess.run(["cmake", "--build", str(build), "-j4"], capture_output=True, text=True)
        if b.returncode != 0:
            print("caught at compile: %s" % name, flush=True); continue
        r = subprocess.run([str(build / "p2pnode_tests"), "self_training"], capture_output=True, text=True, timeout=900, env=env)
        out = r.stdout + r.stderr
        fails = [l.split(":")[0].replace("[FAIL] ", "") for l in out.splitlines() if l.startswith("[FAIL]")]
        if r.returncode == 0:
            print("NOT CAUGHT: %s" % name, flush=True); bad += 1
        else:
            print("caught (%d failing: %s): %s" % (len(fails), ", ".join(fails[:3]), name), flush=True)
    except subprocess.TimeoutExpired:
        print("caught (suite timed out): %s" % name, flush=True)
    finally:
        p.write_text(src, encoding="utf-8")
subprocess.run(["cmake", "--build", str(build), "-j4"], capture_output=True, text=True)
print("mutations: %d, not caught or skipped: %d" % (len(M), bad))
sys.exit(1 if bad else 0)
