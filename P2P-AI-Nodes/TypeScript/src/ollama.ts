// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).
import { Http } from "./http.js";
import { checkUrl, policyLookup } from "./netpolicy.js";

export interface Tag { name: string; digest: string; size: number }
export interface Running { name: string; digest: string; vram_bytes: number; size: number }

export interface OllamaLike {
  tags(): Promise<Tag[]>; ps(): Promise<Running[]>; load(n: string): Promise<void>; unload(n: string): Promise<void>;
  pull(n: string): Promise<void>; stream(name: string, body: any, numPredict: number): AsyncGenerator<any>; alive(): Promise<boolean>;
}

export class OllamaClient implements OllamaLike {
  private h: Http;
  /** @param allowRemote config `ollama_allow_remote`; the NODE-SPEC 10.1 policy is always on. */
  constructor(base: string, allowRemote = false) {
    // SECURITY: config-time URL check, then a connect-time check of every resolved address (CWE-918).
    const p = checkUrl(base, allowRemote);
    this.h = new Http(base, undefined, 600000, policyLookup(p.scheme, allowRemote));
  }
  async tags(): Promise<Tag[]> {
    const r = await this.h.json("GET", "/api/tags");
    return (r.models ?? []).map((m: any) => ({ name: m.name ?? m.model, digest: String(m.digest ?? "").toLowerCase(), size: m.size ?? 0 }));
  }
  async ps(): Promise<Running[]> {
    const r = await this.h.json("GET", "/api/ps");
    return (r.models ?? []).map((m: any) => ({ name: m.name ?? m.model, digest: String(m.digest ?? "").toLowerCase(), vram_bytes: m.size_vram ?? 0, size: m.size ?? 0 }));
  }
  async load(name: string) { await this.h.json("POST", "/api/generate", { model: name, prompt: "", keep_alive: -1, stream: false }); }
  async unload(name: string) { await this.h.json("POST", "/api/generate", { model: name, prompt: "", keep_alive: 0, stream: false }); }
  async pull(name: string) { await this.h.json("POST", "/api/pull", { model: name, stream: false }); }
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
  async alive() { try { await this.h.json("GET", "/api/version"); return true; } catch { return false; } }
}
