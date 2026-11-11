/**
 * The `eval_job` worker of idle-time self-training (ADR-023 slice S2b, NODE-SPEC section 3.2).
 *
 * Purpose: while the node is idle, run a few short fixed prompts the gateway sends against one model the node holds,
 * at temperature 0, and return the answers. The gateway scores them; the node never judges itself. This is the
 * TypeScript port of the Go node's `selftrain_eval.go` and the Python node's `selftrain_eval.py`; all three run the
 * shared cases in `spec/vectors.json` (`self_training`).
 *
 * Inputs: a signed `eval_job{job_id, model_digest, tasks[{id, prompt}], max_tokens}` (gateway-signed, still validated
 * here). Outputs: `command_result{ok: true, eval: {model_digest, outputs[{id, text}], duration_ms}}` or an error.
 * Trust boundaries: the prompts are gateway data; the answers are model output (untrusted text: capped, returned as
 * data, never executed or logged).
 *
 * Security controls:
 * - refused before any handler unless the operator enabled `self_training` with kind `eval` (the gate in
 *   `Node.handleEnvelope`);
 * - the node must itself be `idle_ready` when the job arrives: every idle condition of `selftrain.ts` has held for
 *   `idle_after_s` and the daily minute budget is not spent. The gateway's belief is never enough (NIST AC-3);
 * - one eval at a time; it honours `allowed_models` and `mode: DISABLED` and evaluates only a model that is already
 *   loaded: an eval never loads or unloads anything, and stops if the model is unloaded meanwhile (NIST AC-6, CM-7;
 *   CWE-636);
 * - bounded work: at most 16 tasks, 1000-byte prompts, 256 tokens per answer, 400 bytes of each answer returned, and
 *   the daily minute budget is charged whatever the outcome (CWE-400, CWE-770);
 * - preempted at once by real work: an inference job, a sandbox job, a background model load or shutdown destroys
 *   the running request within about 100 ms (`aborted` / `preempted` or `shutdown`), well inside `preempt_s`;
 * - stopped when the machine stops being idle: a fresh probe at most every 2 s ends the job with `aborted` /
 *   `idle_lost` when the laptop is unplugged, the time window closes, the temperature cap or the daily budget is
 *   reached. CPU and GPU utilisation are not judged while the job runs, because the job is that load;
 * - each prompt has a 120 s deadline, so a stalled backend cannot hold the worker (NODE-SPEC 11);
 * - no files, no tools, no network, no sandbox: a plain Ollama generation (ADR-004).
 *
 * Dependencies: Node.js standard library only.
 */
import type { Config } from "./config.js";
import type { AbortableLines } from "./http.js";
import type { OllamaLike, Running } from "./ollama.js";
import { idleBlockers, localDay, monoSeconds, type IdleProbe, type IdleTracker } from "./selftrain.js";

export const EVAL_MAX_TASKS = 16;
export const EVAL_MAX_PROMPT_BYTES = 1000;
export const EVAL_MAX_TOKENS = 256;
export const EVAL_MAX_ANSWER_BYTES = 400;
/** Longest one generation may take before the eval ends as `unavailable`, in seconds. */
export const EVAL_TASK_TIMEOUT_S = 120;
/** How often a running eval looks for real work or shutdown; far inside `preempt_s` (minimum 1 s). */
export const EVAL_PREEMPT_POLL_MS = 100;
/** The two timings as the worker uses them; tests shorten `taskTimeoutS`. */
export const evalTiming = { taskTimeoutS: EVAL_TASK_TIMEOUT_S, preemptPollMs: EVAL_PREEMPT_POLL_MS };

const ID_RE = /^[a-z0-9_]{1,32}$/;
const HEX64_RE = /^[0-9a-f]{64}$/;
/** Idle blockers a running eval causes itself; they do not end it. */
export const EVAL_OWN_LOAD = new Set(["idle_work", "cpu_util", "gpu_util", "gpu_unknown_model_loaded"]);
/** Idle blockers that mean real work arrived. */
const REAL_WORK = new Set(["active_jobs", "sandbox_busy", "auto_load"]);

/** A validated `eval_job`. */
export interface EvalJob { digest: string; tasks: [id: string, prompt: string][]; maxTokens: number }

const isObject = (v: unknown): v is Record<string, unknown> => v !== null && typeof v === "object" && !Array.isArray(v);

/**
 * Validate the `eval_job` object of a command.
 * @param body the decoded object (anything else is refused).
 * @returns the job, or undefined when the body is invalid (the caller answers `invalid_argument`).
 * SECURITY: allow-list validation of every field at the trust boundary (CWE-20). Own properties only. Sizes are
 * counted in UTF-8 bytes, like every other node. `Number.isInteger` refuses strings, booleans and fractions
 * (CWE-1287). A prompt with an unpaired surrogate is refused: it is not text a backend can be given.
 */
export function parseEvalJob(body: unknown): EvalJob | undefined {
  if (!isObject(body)) return undefined;
  const own = (o: Record<string, unknown>, k: string) => (Object.prototype.hasOwnProperty.call(o, k) ? o[k] : undefined);
  const digest = own(body, "model_digest"), tasks = own(body, "tasks"), maxTok = own(body, "max_tokens");
  if (typeof digest !== "string" || !HEX64_RE.test(digest)) return undefined;
  if (!Array.isArray(tasks) || tasks.length < 1 || tasks.length > EVAL_MAX_TASKS) return undefined;
  if (!Number.isInteger(maxTok) || (maxTok as number) < 1 || (maxTok as number) > EVAL_MAX_TOKENS) return undefined;
  const work: [string, string][] = []; const seen = new Set<string>();
  for (const t of tasks) {
    if (!isObject(t)) return undefined;
    const id = own(t, "id"), prompt = own(t, "prompt");
    if (typeof id !== "string" || !ID_RE.test(id) || seen.has(id)) return undefined;
    if (typeof prompt !== "string" || !prompt) return undefined;
    const bytes = Buffer.from(prompt, "utf8");
    // Encoding turns an unpaired surrogate into U+FFFD, so the round trip differs exactly when the text is not well formed.
    if (bytes.length > EVAL_MAX_PROMPT_BYTES || bytes.toString("utf8") !== prompt) return undefined;
    seen.add(id);
    work.push([id, prompt]);
  }
  return { digest, tasks: work, maxTokens: maxTok as number };
}

/**
 * Turn what the backend generated into the `text` the node returns: trimmed, valid UTF-8, at most 400 bytes; a
 * character the cut would split is dropped whole, and the result is not trimmed again.
 * SECURITY: the answer is model output, so it is bounded before it leaves the node (CWE-770).
 */
export function capAnswer(text: string): string {
  // Encoding turns an unpaired surrogate into U+FFFD, as the Go node's JSON decoder does.
  const data = Buffer.from(text.trim(), "utf8");
  if (data.length <= EVAL_MAX_ANSWER_BYTES) return data.toString("utf8");
  let cut = EVAL_MAX_ANSWER_BYTES;
  // The first byte left out is a continuation byte: the cut is inside a character, so step back to its first byte.
  while (cut > 0 && (data[cut]! & 0xc0) === 0x80) cut--;
  return data.subarray(0, cut).toString("utf8");
}

/**
 * Why a running eval must stop, given the tokens of a fresh idle probe; "" means keep going. Its own load (its slot,
 * CPU, GPU, its loaded model on a host without a GPU figure) never stops it. Real work gives `preempted`; any other
 * condition that turned false gives `idle_lost`.
 */
export function stopReason(blockers: string[]): string {
  for (const b of blockers) {
    if (EVAL_OWN_LOAD.has(b)) continue;
    return REAL_WORK.has(b) ? "preempted" : "idle_lost";
  }
  return "";
}

/**
 * How often a running eval takes a full idle probe, in seconds: half of `preempt_s`, between 0.5 s and 2 s (the
 * probe may start a GPU vendor tool, so it is not taken on every 100 ms poll).
 */
export function probeEveryS(preemptS: number): number { return Math.max(0.5, Math.min(2, preemptS / 2)); }

/** What the worker needs from the node (`Node` implements it; tests may pass a stub). */
export interface EvalHost {
  cfg: Config; ollama: OllamaLike; idle: IdleTracker;
  /** True once shutdown began. */
  stopped: boolean;
  /** True while an inference job, a sandbox job or a background model load is in flight. */
  realWorkBusy(): boolean;
  /** A fresh set of the node's own readings. */
  idleProbe(): Promise<IdleProbe>;
  /** The models loaded right now (the node's own /api/ps reading; empty when it cannot be read). */
  loadedModels(): Promise<Running[]>;
  result(commandId: string, ok: boolean, code?: string, msg?: string, extra?: Record<string, unknown>): Promise<void>;
}

/** Runs at most one `eval_job` at a time for a node. */
export class EvalWorker {
  // SECURITY: one idle job at a time (CWE-770). The node runs on one event loop: the flag is read and set with no
  // await in between, so two jobs can never both take the slot.
  private running = false;
  /** The running eval, if any. Shutdown waits for it for a bounded time; tests await it. */
  work?: Promise<void>;
  constructor(private node: EvalHost) {}

  /** True while an eval runs. */
  busy(): boolean { return this.running; }

  private async loaded(digest: string): Promise<boolean> { return (await this.node.loadedModels()).some((m) => m.digest === digest); }

  /**
   * Why running idle work must stop now ("" = keep going). The cheap part runs on every poll: shutdown, or real work
   * (an inference job, a sandbox job, a background model load). With `full` it also takes a fresh idle probe.
   * @param started monotonic seconds when the job began, so the minutes it has used so far count against the daily
   *   budget before they are booked.
   */
  async stopNow(full: boolean, started: number): Promise<string> {
    const n = this.node;
    if (n.stopped) return "shutdown";
    if (n.realWorkBusy()) return "preempted";
    if (!full) return "";
    const p = await n.idleProbe();
    // The awaited probe gave other work a chance to start or the node to stop: look again before judging.
    if (n.stopped) return "shutdown";
    if (n.realWorkBusy()) return "preempted";
    p.minutes_used = n.idle.snapshot().minutes + (monoSeconds() - started) / 60;
    return stopReason(idleBlockers(n.cfg, p));
  }

  /**
   * Validate an `eval_job`, start the worker in the background and answer when it ends. The checks run in the order
   * NODE-SPEC section 3.2 fixes; every refusal is a fixed code and message.
   * @param cid the command id. @param body the `eval_job` value of the verified command, as decoded.
   */
  async handle(cid: string, body: unknown): Promise<void> {
    const n = this.node;
    const job = parseEvalJob(body);
    if (!job) return n.result(cid, false, "invalid_argument", "invalid eval_job");
    if (n.cfg.mode === "DISABLED") return n.result(cid, false, "permission_denied", "disabled");
    // The model is resolved from the node's own tag list by digest; the gateway's name is never trusted.
    let name: string | undefined;
    try { name = (await n.ollama.tags()).find((t) => t.digest === job.digest && typeof t.name === "string" && t.name)?.name; }
    catch { return n.result(cid, false, "unavailable", "backend unavailable"); }
    if (!name) return n.result(cid, false, "not_found", "model not found");
    if (n.cfg.allowed_models.length && !n.cfg.allowed_models.includes(name)) return n.result(cid, false, "permission_denied", "model_not_allowed");
    // SECURITY: only a model that is loaded right now is evaluated. An eval never loads a model: loading goes through
    // load_model and its resource admission (NODE-SPEC section 4), and idle work must not change what the node serves.
    if (!(await this.loaded(job.digest))) return n.result(cid, false, "failed_precondition", "model_not_loaded");
    if (this.running) return n.result(cid, false, "resource_exhausted", "busy");
    // SECURITY: the node must itself be idle_ready right now: its own readings, held for idle_after_s, with the daily
    // minute budget not spent. A gateway that sends early, or too often, is refused here (NIST AC-3, CWE-400).
    const [ready] = n.idle.observe(n.cfg, await n.idleProbe());
    if (!ready) return n.result(cid, false, "resource_exhausted", "not_idle");
    if (this.running) return n.result(cid, false, "resource_exhausted", "busy"); // taken while the probe was awaited
    this.running = true;
    this.work = this.run(cid, job, name);
  }

  private async run(cid: string, job: EvalJob, name: string): Promise<void> {
    const n = this.node;
    const start = monoSeconds();
    // The operator can see in the node's log when idle work ran and how it ended (NIST AU-2, AU-3). The model name is
    // the node's own tag, written as a JSON string so control characters cannot forge a log line (CWE-117); outcomes
    // are fixed tokens; no prompt or answer text is logged (CWE-532).
    const tag = JSON.stringify(name);
    const end = async (ok: boolean, code?: string, msg = "", extra: Record<string, unknown> = {}) => {
      console.error(`self-training: eval of ${tag} ended after ${(monoSeconds() - start).toFixed(3)} s: ${ok ? "completed" : `${code} / ${msg}`}`);
      await n.result(cid, ok, code, msg, extra);
    };
    try {
      console.error(`self-training: eval of ${tag} started (${job.tasks.length} tasks)`);
      const outs: { id: string; text: string }[] = [];
      for (const [id, prompt] of job.tasks) {
        const why = await this.stopNow(true, start);
        if (why) return await end(false, "aborted", why);
        // SECURITY: a generate call on an unloaded model would make Ollama load it. If the model was unloaded since
        // the job started (unload_model, an operator, memory pressure) the eval stops instead. The check and the call
        // are not atomic; the window is one request, and the load would still be of an allowed model.
        if (!(await this.loaded(job.digest))) return await end(false, "aborted", "model_unloaded");
        const r = await this.one(name, prompt, job.maxTokens, start);
        if (r.why) return await end(false, "aborted", r.why);
        if (r.failed) return await end(false, "unavailable", "backend unavailable");
        outs.push({ id, text: r.text });
      }
      await end(true, undefined, "", { eval: { model_digest: job.digest, outputs: outs, duration_ms: Math.trunc((monoSeconds() - start) * 1000) } });
    } catch {
      console.error("eval_job failed");
      await n.result(cid, false, "internal", "command failed");
    } finally {
      // Whatever the outcome, the time spent counts against the operator's daily budget.
      n.idle.spend(localDay(), (monoSeconds() - start) / 60);
      this.running = false;
    }
  }

  /**
   * Run one prompt. Returns the capped answer, or `why` it was stopped (`stopNow`), or `failed` for a backend error
   * or the per-task deadline. A timer destroys the request itself, so stopping does not wait for the model's next
   * token.
   */
  private async one(model: string, prompt: string, maxTok: number, started: number): Promise<{ text: string; why: string; failed: boolean }> {
    const n = this.node;
    let stream: AbortableLines;
    try { stream = n.ollama.generateStream(model, prompt, maxTok); } catch { return { text: "", why: "", failed: true }; }
    let why = "", timedOut = false, over = false, probing = false;
    const deadline = monoSeconds() + evalTiming.taskTimeoutS;
    const every = probeEveryS(n.cfg.self_training.preempt_s); let lastFull = monoSeconds();
    const tick = async () => {
      if (over) return;
      const now = monoSeconds();
      if (now >= deadline) { timedOut = true; over = true; stream.abort(); return; }
      if (probing) return; // a full probe is still being taken; the deadline above is checked regardless
      const full = now - lastFull >= every;
      if (full) lastFull = now;
      probing = true;
      let w: string;
      // SECURITY: a probe that cannot be taken ends idle work (fail closed, CWE-636).
      try { w = await this.stopNow(full, started); } catch { w = "idle_lost"; } finally { probing = false; }
      if (w && !over) { why = w; over = true; stream.abort(); }
    };
    const timer = setInterval(() => void tick(), evalTiming.preemptPollMs);
    const parts: string[] = []; let size = 0, failed = false;
    try {
      // Leaving the loop early calls the generator's return(), which destroys the HTTP response.
      for await (const ch of stream.lines) {
        if (!isObject(ch)) throw new Error("backend line is not an object");
        if (typeof ch.response === "string") { parts.push(ch.response); size += Buffer.byteLength(ch.response, "utf8"); }
        // SECURITY: stop reading once far more than the returned 400 bytes arrived (a backend ignoring num_predict).
        if (ch.done === true || size >= 8 * EVAL_MAX_ANSWER_BYTES) break;
      }
    } catch { failed = true; } // which error is not interesting to the gateway; `why` holds the cause when we made it
    finally { over = true; clearInterval(timer); }
    if (why) return { text: "", why, failed: false };
    if (failed || timedOut) return { text: "", why: "", failed: true };
    return { text: capAnswer(parts.join("")), why: "", failed: false };
  }
}
