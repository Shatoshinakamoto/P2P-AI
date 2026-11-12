"""Mutation check for the Rust node's self-training code: each mutation must make `cargo test` fail."""
import subprocess, pathlib, sys
root = pathlib.Path(sys.argv[1])
M = [
 ("gate removed", "src/node.rs", "if idle_work && !allowed {", "if false && idle_work && !allowed {"),
 ("not_idle removed", "src/selftrain_eval.rs", 'if !ready {\n        return ctx.refuse(cid, "resource_exhausted", "not_idle");', 'if false {\n        return ctx.refuse(cid, "resource_exhausted", "not_idle");'),
 ("loaded check removed", "src/selftrain_eval.rs", 'if !ctx.src.loaded(&job.digest) {\n        return ctx.refuse', 'if false {\n        return ctx.refuse'),
 ("abort is a no-op", "src/abortable.rs", "        s.aborted = true;\n        if let Some(t) = s.sock.take() {\n            let _ = t.shutdown(Shutdown::Both);\n        }\n", "        let _ = &mut s;\n"),
 ("full probe never taken", "src/selftrain_eval.rs", "if now - last_full >= every && !w.probing", "if false && now - last_full >= every && !w.probing"),
 ("own load ends the eval", "src/selftrain_eval.rs", "if EVAL_OWN_LOAD.contains(b) {", "if false && EVAL_OWN_LOAD.contains(b) {"),
 ("budget not charged", "src/selftrain_eval.rs", ".spend(&local_day(), (mono_seconds() - self.start) / 60.0);", ".spend(&local_day(), 0.0 * (mono_seconds() - self.start));"),
 ("unknown battery allowed", "src/selftrain.rs", 'out.push("battery_unknown");', '{}'),
 ("allowed_models ignored", "src/selftrain_eval.rs", "if !ctx.cfg.allowed_models.is_empty() && !ctx.cfg.allowed_models.contains(&name) {", "if false {"),
 ("heartbeat reports idle when disabled", "src/node.rs", "if self.cfg.self_training.enabled {", "if true {"),
 ("mid-run unload not checked", "src/selftrain_eval.rs", 'if !ctx.src.loaded(&job.digest) {\n            return Err(("aborted", "model_unloaded"));', 'if false {\n            return Err(("aborted", "model_unloaded"));'),
 ("deadline never fires", "src/selftrain_eval.rs", "if now >= deadline {", "if false {"),
 ("real work not seen on the poll", "src/selftrain_eval.rs", '        if self.src.real_work_busy() {\n            return "preempted";\n        }\n        if !full {', '        if !full {'),
 ("shutdown not seen on the poll", "src/selftrain_eval.rs", '            return "shutdown";\n        }\n        if self.src.real_work_busy() {\n            return "preempted";\n        }\n        if !full {', '            return "";\n        }\n        if self.src.real_work_busy() {\n            return "preempted";\n        }\n        if !full {'),
 ("answer not capped", "src/selftrain_eval.rs", "if t.len() <= EVAL_MAX_ANSWER_BYTES {", "if true {"),
 ("reads a backend forever", "src/selftrain_eval.rs", "|| text.len() >= 8 * EVAL_MAX_ANSWER_BYTES", "|| text.len() >= 800000 * EVAL_MAX_ANSWER_BYTES"),
 ("window sign accepted", "src/selftrain.rs", ".all(|&i| b[i].is_ascii_digit());", ".all(|&i| b[i].is_ascii_digit() || b[i] == b'+');"),
 ("peripheral battery counted", "src/selftrain.rs", 'if read_small(&d.join("scope")) == "Device" {', 'if false {'),
 ("DISABLED mode ignored", "src/selftrain_eval.rs", 'if ctx.cfg.mode == "DISABLED" {', 'if false {'),
 ("drain does not wait for the eval", "src/node.rs", "|| self.autoload_busy.load(Ordering::SeqCst) || self.eval_busy.load(Ordering::SeqCst);", "|| self.autoload_busy.load(Ordering::SeqCst);"),
 ("second eval admitted while busy", "src/selftrain_eval.rs", 'if ctx.src.eval_busy.load(Ordering::SeqCst) {\n        return ctx.refuse(cid, "resource_exhausted", "busy");', 'if false {\n        return ctx.refuse(cid, "resource_exhausted", "busy");'),
 ("poll ignores abort", "src/abortable.rs", '            if self.abort.is_aborted() {\n                // Not ErrorKind::Interrupted', '            if false {\n                // Not ErrorKind::Interrupted'),
 ("enabled with no kind accepted", "src/selftrain.rs", "if s.enabled && s.kinds.is_empty() {", "if false {"),
 ("chunk terminator not checked", "src/abortable.rs", 'if &crlf != b"\\r\\n" {', 'if false {'),
]
bad = 0
only = sys.argv[2:]
M = [m for m in M if not only or m[0] in only]
for name, f, old, new in M:
    p = root / f; src = p.read_text(encoding="utf-8")
    if src.count(old) != 1:
        print("SKIP (pattern count %d): %s" % (src.count(old), name), flush=True); bad += 1; continue
    p.write_text(src.replace(old, new, 1), encoding="utf-8")
    try:
        r = subprocess.run(["cargo", "test", "--quiet", "--lib", "--test", "selftrain", "--test", "integration", "--test", "unit"],
                           cwd=root, capture_output=True, text=True, timeout=900)
        out = r.stdout + r.stderr
        if "error[" in out and "could not compile" in out:
            print("caught at compile: %s" % name, flush=True); continue
        fails = [l for l in out.splitlines() if l.startswith("---- ") and l.endswith(" stdout ----")]
        if r.returncode == 0:
            print("NOT CAUGHT: %s" % name, flush=True); bad += 1
        else:
            print("caught (%d failing: %s): %s" % (len(fails), ", ".join(l.split()[1] for l in fails[:3]), name), flush=True)
    finally:
        p.write_text(src, encoding="utf-8")
print("mutations: %d, not caught or skipped: %d" % (len(M), bad))
sys.exit(1 if bad else 0)
