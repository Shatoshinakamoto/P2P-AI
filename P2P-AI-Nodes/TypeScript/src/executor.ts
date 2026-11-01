// Job executor: validation, decompression, rate limiting, streaming from Ollama (NODE-SPEC 3.2, 3.3, 6, 7).
import type { Config } from "./config.js";
import { CompressionError, compressB64, decompressB64, sha256Hex } from "./compression.js";
import type { OllamaLike } from "./ollama.js";

export class RateLimiter {
  private tokens: number; private last: number;
  constructor(private perMin: number, private clock: () => number = () => performance.now() / 1000) { this.tokens = perMin; this.last = clock(); }
  allow(): boolean {
    const now = this.clock();
    this.tokens = Math.min(this.perMin, this.tokens + (now - this.last) * (this.perMin / 60));
    this.last = now;
    if (this.tokens >= 1) { this.tokens -= 1; return true; }
    return false;
  }
}

export function preparePrompt(body: any, cfg: Pick<Config, "max_decompressed_bytes" | "max_prompt_bytes">): string {
  let prompt: string = body.prompt ?? "";
  const dec = new TextDecoder("utf-8", { fatal: true });
  const lossy = new TextDecoder("utf-8");
  try {
    if (body.prompt_gzip_b64) prompt = dec.decode(decompressB64(body.prompt_gzip_b64, cfg.max_decompressed_bytes));
  } catch (e) { if (e instanceof CompressionError) throw e; throw new CompressionError("bad utf-8"); }
  let out = prompt;
  for (const f of body.files ?? []) {
    const data = decompressB64(f.gzip_b64 ?? "", cfg.max_decompressed_bytes);
    if (f.sha256 && sha256Hex(data) !== f.sha256) throw new CompressionError("file hash mismatch");
    out += `\n\n[file: ${String(f.name ?? "").slice(0, 128)}]\n${lossy.decode(data)}`;
  }
  if (Buffer.byteLength(out) > cfg.max_prompt_bytes) throw new CompressionError("prompt too large");
  if (!body.messages?.length && !out.trim()) throw new CompressionError("empty prompt");
  return out;
}

export type Emit = (jobId: string, ev: any) => void | Promise<void>;

export class Executor {
  limiter: RateLimiter;
  active = new Map<string, { cancelled: boolean }>();
  counters = { jobs_ok: 0, jobs_failed: 0, jobs_rejected: 0 };
  constructor(private cfg: Config, private ollama: OllamaLike, private emit: Emit) { this.limiter = new RateLimiter(cfg.rate_limit_per_min); }

  admit(jobId: string): string | null {
    if (this.active.size >= this.cfg.max_concurrent_jobs || this.active.has(jobId) || !this.limiter.allow()) { this.counters.jobs_rejected++; return "resource_exhausted"; }
    this.active.set(jobId, { cancelled: false });
    return null;
  }
  cancel(jobId: string) { const j = this.active.get(jobId); if (j) j.cancelled = true; }
  activeJobs() { return this.active.size; }

  private async fail(jobId: string, code: string, message: string) {
    this.counters.jobs_failed++;
    await this.emit(jobId, { type: "error", error: { code, message } });
  }

  async run(jobId: string, modelName: string, body: any): Promise<void> {
    const job = this.active.get(jobId) ?? { cancelled: false };
    try {
      await this.emit(jobId, { type: "scheduled" });
      try { body = { ...body, prompt: preparePrompt(body, this.cfg) }; }
      catch (e: any) { return await this.fail(jobId, "invalid_argument", e instanceof CompressionError ? e.message : "bad prompt"); }
      const text: string[] = []; let pending: string[] = []; let tokens = 0; let last = Date.now();
      try {
        for await (const chunk of this.ollama.stream(modelName, body)) {
          if (job.cancelled) return await this.fail(jobId, "cancelled", "job cancelled");
          const msg = chunk.message ?? {};
          const tok: string = chunk.response || msg.content || "";
          if (msg.tool_calls?.length) await this.emit(jobId, { type: "token", token: "", tool_calls: msg.tool_calls });
          if (tok) { text.push(tok); pending.push(tok); tokens++; }
          if (pending.length && (pending.length >= 8 || Date.now() - last > 200 || chunk.done)) { await this.emit(jobId, { type: "token", token: pending.join("") }); pending = []; last = Date.now(); }
          if (chunk.done) { tokens = chunk.eval_count ?? tokens; break; }
        }
      } catch { return await this.fail(jobId, "internal", "inference backend error"); } // SECURITY: no internals leaked
      const raw = Buffer.from(text.join(""));
      const ev: any = { type: "completed", tokens, result_sha256: sha256Hex(raw) };
      if (this.cfg.compress_results && raw.length >= this.cfg.compress_min_bytes) ev.result_gzip_b64 = compressB64(raw);
      await this.emit(jobId, ev);
      this.counters.jobs_ok++;
    } finally { this.active.delete(jobId); }
  }
}
