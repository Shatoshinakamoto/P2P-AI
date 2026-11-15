// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).
import { Http, type AbortableLines } from "./http.js";
import { Breaker } from "./breaker.js";
import { checkUrl, policyLookup } from "./netpolicy.js";
import { capSize } from "./pull_quota.js";
import { EMBED_IDLE_MS, type EmbedRequest } from "./embed.js";
import { MODEL_INFO_IDLE_MS, MODEL_INFO_MAX_BYTES } from "./model_info.js";

export interface Tag { name: string; digest: string; size: number }
export interface Running { name: string; digest: string; vram_bytes: number; size: number }

export interface OllamaLike {
  tags(): Promise<Tag[]>; ps(): Promise<Running[]>; load(n: string): Promise<void>; unload(n: string): Promise<void>;
  pullStream(n: string): AsyncGenerator<any>; delete(n: string): Promise<void>;
  stream(name: string, body: any, numPredict: number): AsyncGenerator<any>; alive(): Promise<boolean>;
  /** One plain generation for an idle eval_job (selftrain_eval.ts); the caller may stop it at any moment. */
  generateStream(name: string, prompt: string, numPredict: number): AbortableLines;
  /** One /api/embed call for an `embed` command (embed.ts); the answer is untrusted and checked by packEmbed. */
  embed(name: string, req: EmbedRequest): Promise<any>;
  /** One /api/show call for a `model_info` command (model_info.ts); the answer is untrusted and reduced by the caller. */
  show(name: string): Promise<any>;
  /** True while the backend is known to be unreachable (breaker.ts); a test double without it is never down. */
  down?(): boolean;
}

/** NODE-SPEC 4.1: longest a pull may go without data (CWE-400). */
export const PULL_IDLE_MS = 1800000;

export class OllamaClient implements OllamaLike {
  private h: Http;
  private pc: Http; // pulls: longer socket idle limit, Ollama is silent while it checksums a large download
  private sc: Http; // model_info: a 10 s idle limit
  private ec: Http; // embed: a shorter idle limit, one embed request must not hold an executor slot for long (CWE-400)
  // One breaker for all four clients (breaker.ts): a backend that stops answering makes every call fail at once.
  private br: Breaker;
  /** @param allowRemote config `ollama_allow_remote`; the NODE-SPEC 10.1 policy is always on. */
  constructor(base: string, allowRemote = false) {
    // SECURITY: config-time URL check, then a connect-time check of every resolved address (CWE-918).
    const p = checkUrl(base, allowRemote);
    // The probe goes through its own client without the breaker, with the same address policy (CWE-918) and a
    // 10 s limit, so one probe of a silent backend cannot hang (CWE-400).
    const probe = new Http(base, undefined, 10000, policyLookup(p.scheme, allowRemote));
    this.br = new Breaker(() => probe.json("GET", "/api/version"));
    this.h = new Http(base, undefined, 600000, policyLookup(p.scheme, allowRemote), this.br);
    this.pc = new Http(base, undefined, PULL_IDLE_MS, policyLookup(p.scheme, allowRemote), this.br);
    this.ec = new Http(base, undefined, EMBED_IDLE_MS, policyLookup(p.scheme, allowRemote), this.br);
    // SECURITY: model_info asks get a 10 s idle limit, so a stalled backend frees the slot (CWE-400).
    this.sc = new Http(base, undefined, MODEL_INFO_IDLE_MS, policyLookup(p.scheme, allowRemote), this.br);
  }
  /** True while the breaker is open: the last backend request got no answer and no probe has reached it since. */
  down(): boolean { return this.br.isOpen(); }
  async tags(): Promise<Tag[]> {
    const r = await this.h.json("GET", "/api/tags");
    return (r.models ?? []).map((m: any) => ({ name: m.name ?? m.model, digest: String(m.digest ?? "").toLowerCase(),
      // SECURITY: 0..2^51, floored, so a hostile or broken size cannot distort the disk quota sum (CWE-190; NODE-SPEC 4.1).
      size: capSize(m.size) }));
  }
  async ps(): Promise<Running[]> {
    const r = await this.h.json("GET", "/api/ps");
    return (r.models ?? []).map((m: any) => ({ name: m.name ?? m.model, digest: String(m.digest ?? "").toLowerCase(), vram_bytes: m.size_vram ?? 0, size: m.size ?? 0 }));
  }
  async load(name: string) { await this.h.json("POST", "/api/generate", { model: name, prompt: "", keep_alive: -1, stream: false }); }
  async unload(name: string) { await this.h.json("POST", "/api/generate", { model: name, prompt: "", keep_alive: 0, stream: false }); }
  /**
   * Pull `name` with `stream: true`, yielding the /api/pull progress objects (NODE-SPEC section 4.1). Leaving the
   * loop early (break/return) closes the socket, which makes Ollama stop the download. The client's 10 minute timeout
   * is Node's socket idle timeout, so a long download that keeps reporting progress is not cut off, while a stalled
   * one fails instead of holding the node's model lock forever (CWE-400). A line that is not JSON throws.
   */
  pullStream(name: string): AsyncGenerator<any> { return this.pc.streamLines("POST", "/api/pull", { model: name, stream: true }); }
  /**
   * Embedding vectors for `req.input` from /api/embed (NODE-SPEC 3.2). The answer is read up to the client's 64 MiB
   * response bound and returned as is; the caller checks it (packEmbed, CWE-20).
   * SECURITY: only the checked fields of parseEmbed are sent, under Ollama's names, with the node's model name.
   */
  async embed(name: string, req: EmbedRequest): Promise<any> { return this.ec.json("POST", "/api/embed", { model: name, ...req }); }
  /**
   * Model metadata from /api/show (NODE-SPEC 3.2 "Model metadata"), read up to 4 MiB (CWE-400) and returned as is;
   * the caller reduces it to the allow-list (reduceModelInfo). SECURITY: only the node's own model name is sent.
   */
  async show(name: string): Promise<any> { return this.sc.json("POST", "/api/show", { model: name }, {}, MODEL_INFO_MAX_BYTES); }
  /** Remove an installed model (used when a finished pull leaves the installed models above the disk quota). */
  async delete(name: string) { await this.h.json("DELETE", "/api/delete", { model: name }); }
  /**
   * Stream Ollama chunks for a run_inference body (/api/chat when messages/tools are given).
   * @param numPredict the output-token cap from `outputTokenLimit` (an integer >= 1). Always sent, because Ollama's
   *   own default is to generate until the model stops (CWE-770).
   */
  stream(name: string, cmd: any, numPredict: number): AsyncGenerator<any> {
    const o = cmd.options ?? {};
    const options: any = { num_predict: numPredict };
    if (o.temperature !== undefined && o.temperature !== null) options.temperature = Number(o.temperature);
    if (o.context_tokens) options.num_ctx = Math.trunc(o.context_tokens);
    if (cmd.messages?.length || cmd.tools?.length) {
      const body: any = { model: name, messages: cmd.messages?.length ? cmd.messages : [{ role: "user", content: cmd.prompt }], stream: true, keep_alive: -1, options };
      if (cmd.tools?.length) body.tools = cmd.tools;
      return this.h.streamLines("POST", "/api/chat", body);
    }
    return this.h.streamLines("POST", "/api/generate", { model: name, prompt: cmd.prompt, stream: true, keep_alive: -1, options });
  }
  /**
   * Stream one `/api/generate` answer for an idle eval_job (NODE-SPEC section 3.2).
   * @param name the node's own tag name of a loaded model. @param numPredict the answer's token cap (1-256).
   * Fixed sampling (temperature 0, seed 42) so every node answers the same question the same way; `keep_alive: -1`
   * so the eval does not change how long the model stays loaded. No tools, files or format: a plain generation.
   * SECURITY: `num_predict` is always sent, so the backend never generates without a bound (CWE-770).
   */
  generateStream(name: string, prompt: string, numPredict: number): AbortableLines {
    return this.h.abortableLines("POST", "/api/generate", { model: name, prompt, stream: true, keep_alive: -1,
      options: { num_predict: numPredict, temperature: 0, seed: 42 } });
  }
  async alive() { try { await this.h.json("GET", "/api/version"); return true; } catch { return false; } }
}
