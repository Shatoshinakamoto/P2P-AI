// HTTP client with optional mTLS / SHA-256 certificate pin; size-capped responses (CWE-770); NDJSON streaming.
// Optional `lookup` (NODE-SPEC 10.1): a resolver filter that only returns policy-allowed addresses, used for the
// provider-Ollama client so it cannot be pointed at metadata or remote hosts (CWE-918).
import http from "node:http";
import https from "node:https";
import { readFileSync } from "node:fs";
import { parsePins, pinMatches } from "./pins.js";
import { BackendDown, type Breaker } from "./breaker.js";
import { PolicyError } from "./netpolicy.js";
import type { Config } from "./config.js";

const MAX_RESPONSE = 64 * 1024 * 1024;

export class HttpError extends Error { constructor(public status: number, public body = "") { super(`http ${status}`); } }

/** A request the node stopped itself (abortableLines): says nothing about the backend, so it never trips a breaker. */
class StoppedByNode extends Error { constructor() { super("aborted"); } }

/**
 * The backend accepted the connection but sent no answer within the client's time limit. Raised instead of the plain
 * "timeout" error only by a client made with `readTimeoutKeepsBreaker` (the bounded status reads of ollama.ts): a
 * connected backend that is busy is slow, not gone, so it does not trip the breaker (NODE-SPEC 2 "Heartbeats while busy").
 */
export class ReadTimeout extends Error { constructor() { super("timeout"); } }

export class Http {
  private u: URL;
  private agentOpts: https.RequestOptions = {};
  private pins: string[];
  /**
   * @param lookup optional `net` lookup function (see netpolicy.policyLookup); undefined = system resolver.
   * @param breaker optional backend circuit breaker (breaker.ts), set on the provider-Ollama clients only: while it
   *   is open every request fails at once with BackendDown.
   * @param readTimeoutKeepsBreaker when true, a time-out after the connection was made rejects with ReadTimeout and
   *   leaves the breaker closed; a lookup or connect that times out still trips it (fail fast for a dead backend).
   */
  constructor(base: string, tls?: Config["tls"], private timeoutMs = 30000, private lookup?: any, private breaker?: Breaker,
    private readTimeoutKeepsBreaker = false) {
    this.u = new URL(base);
    if (this.u.protocol !== "http:" && this.u.protocol !== "https:") throw new Error("invalid url");
    this.pins = parsePins(tls?.pin_sha256); // SECURITY: validated once, before any connection (CWE-295)
    if (this.u.protocol === "https:") {
      if (tls?.ca_file) this.agentOpts.ca = readFileSync(tls.ca_file);
      if (tls?.client_cert_file) { this.agentOpts.cert = readFileSync(tls.client_cert_file); this.agentOpts.key = readFileSync(tls.client_key_file || tls.client_cert_file); }
      this.agentOpts.minVersion = "TLSv1.2"; // SECURITY: TLS verification stays on (CWE-295)
    }
  }

  /**
   * Send one request and resolve with the response once its headers arrived.
   * @param onReq called with the request object before anything is sent, so a caller can destroy it later
   *   (`abortableLines`); omitted by every other caller.
   */
  private open(method: string, path: string, body: any, headers: Record<string, string>, onReq?: (req: http.ClientRequest) => void): Promise<http.IncomingMessage> {
    return new Promise((resolve, reject) => {
      const br = this.breaker;
      // SECURITY: while the backend is known to be unreachable, fail at once instead of waiting seconds for a name
      // lookup or a connect that cannot succeed (breaker.ts; NIST SC-5, CWE-400).
      if (br?.isOpen()) { reject(new BackendDown()); return; }
      let answered = false;
      let connected = false;
      const data = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
      const mod = this.u.protocol === "https:" ? https : http;
      const req = mod.request({
        hostname: this.u.hostname, port: this.u.port || undefined, method, path: this.u.pathname.replace(/\/$/, "") + path,
        headers: { "Content-Type": "application/json", Accept: "application/json", ...(data ? { "Content-Length": String(data.length) } : {}), ...headers },
        timeout: this.timeoutMs, ...this.agentOpts,
        // SECURITY: the socket connects only to addresses returned by the policy lookup (CWE-918, CWE-367).
        ...(this.lookup ? { lookup: this.lookup, agent: false } : {}),
      }, (res) => { answered = true; unwatch?.(); br?.ok(); resolve(res); }); // any status is an answer: the backend is up
      // SECURITY: while this request resolves the backend name or connects, a breaker opened by another request fails
      // it at once instead of leaving it queued behind seconds-long lookups of a dead name (breaker.ts watch; CWE-400).
      const unwatch = br?.watch((e) => req.destroy(e));
      req.on("socket", (s: any) => {
        // Connected: the request reached the backend, so the breaker no longer cuts it short.
        const onConnect = () => { connected = true; unwatch?.(); };
        if (s.connecting) s.once("connect", onConnect); else onConnect();
        // SECURITY: after Node verified chain and host name, the leaf must match one of the pins (current or backup),
        // on EVERY request (CWE-295). A keep-alive socket from the shared agent is already connected and never emits
        // secureConnect again, so its certificate is checked at once; a new socket is checked when its handshake ends.
        // (Before 2026-11-12 only secureConnect checked, so a reused socket opened by another client skipped the pin.)
        if (this.pins.length && this.u.protocol === "https:") {
          const check = () => {
            const raw = s.getPeerCertificate()?.raw as Buffer | undefined;
            if (!raw || !pinMatches(raw, this.pins)) req.destroy(new Error("certificate pin mismatch"));
          };
          if (s.getPeerCertificate?.()?.raw) check();
          else s.once("secureConnect", check);
        }
      });
      // SECURITY: every request is bounded (CWE-400). A status client's read time-out (connected, no answer yet) is a
      // busy backend, so it keeps the breaker closed and the caller may use its last good reading.
      req.on("timeout", () => req.destroy(this.readTimeoutKeepsBreaker && connected ? new ReadTimeout() : new Error("timeout")));
      req.on("error", (e) => {
        unwatch?.();
        // No answer at all (lookup, connect or header wait failed) opens the breaker. A request the node stopped
        // itself, an address the NODE-SPEC 10.1 policy refused (a configuration or rebinding problem, reported as
        // itself), a request the open breaker failed, and an error after the answer began say nothing new about
        // whether the backend is reachable.
        if (br && !answered && !(e instanceof StoppedByNode) && !(e instanceof PolicyError) && !(e instanceof BackendDown) &&
          !(e instanceof ReadTimeout)) br.trip();
        reject(e);
      });
      onReq?.(req);
      req.end(data);
    });
  }

  /**
   * Send a JSON request and decode the JSON answer. @param limit the largest answer read (default 64 MiB; CWE-400).
   * @param onReq called with the request before it is sent, so a caller can destroy it later (the held heartbeat of
   *   instant pickup, which shutdown cuts short); omitted by every other caller.
   */
  async json(method: string, path: string, body?: any, headers: Record<string, string> = {}, limit = MAX_RESPONSE,
    onReq?: (req: http.ClientRequest) => void): Promise<any> {
    const res = await this.open(method, path, body, headers, onReq);
    const chunks: Buffer[] = []; let n = 0;
    for await (const c of res) { n += c.length; if (n > limit) { res.destroy(); throw new HttpError(502, "response too large"); } chunks.push(c); }
    const text = Buffer.concat(chunks).toString("utf8");
    if ((res.statusCode ?? 0) >= 300) throw new HttpError(res.statusCode ?? 0, text.slice(0, 512));
    return text.trim() ? JSON.parse(text) : {};
  }

  /**
   * GET `path` as raw bytes (run inputs by reference, NODE-SPEC 3.2).
   * @param headers extra request headers (session token, grant). @param limit the most bytes the caller accepts; the
   *   read stops at limit + 1, so a caller that gets more than `limit` bytes knows the server sent too much.
   * @param timeoutMs the whole download must finish within this time (the client's idle timeout also applies).
   * @returns status, body (empty unless 200) and the Retry-After header ("" when absent).
   * Security: bounded read and a total deadline (CWE-400, CWE-770); the same TLS verification, pin and address policy
   * as every other request (CWE-295); redirects are never followed (node:http does not follow them). A socket error
   * rejects with the underlying error; the caller turns it into a fixed text (CWE-209).
   */
  download(path: string, headers: Record<string, string>, limit: number, timeoutMs: number): Promise<{ status: number; body: Buffer; retryAfter: string }> {
    return new Promise((resolve, reject) => {
      let req: http.ClientRequest | undefined; let done = false;
      // SECURITY: a total deadline, so a gateway that trickles bytes cannot hold the job forever (CWE-400).
      const timer = setTimeout(() => { req?.destroy(new Error("timeout")); }, timeoutMs);
      const finish = (f: () => void) => { if (!done) { done = true; clearTimeout(timer); f(); } };
      this.open("GET", path, undefined, { Accept: "application/octet-stream", ...headers }, (r) => { req = r; }).then((res) => {
        const status = res.statusCode ?? 0;
        // A refusal's body is not used: read at most 64 KiB of it, then drop the connection.
        const cap = status === 200 ? limit + 1 : 64 << 10;
        const chunks: Buffer[] = []; let n = 0;
        res.on("data", (c: Buffer) => {
          if (n >= cap) return;
          const take = c.subarray(0, cap - n); n += take.length; chunks.push(take);
          // SECURITY: stop reading once the caller's limit is passed (CWE-770).
          if (n >= cap) { res.destroy(); finish(() => resolve(this.dl(status, chunks, res))); }
        });
        res.on("end", () => finish(() => resolve(this.dl(status, chunks, res))));
        res.on("error", (e) => finish(() => reject(e)));
        res.on("close", () => finish(() => (res.complete ? resolve(this.dl(status, chunks, res)) : reject(new Error("connection closed")))));
      }, (e) => finish(() => reject(e)));
    });
  }

  private dl(status: number, chunks: Buffer[], res: http.IncomingMessage) {
    const ra = res.headers["retry-after"];
    return { status, body: status === 200 ? Buffer.concat(chunks) : Buffer.alloc(0), retryAfter: typeof ra === "string" ? ra : "" };
  }

  async *streamLines(method: string, path: string, body?: any): AsyncGenerator<any> {
    yield* this.readLines(await this.open(method, path, body, {}));
  }

  /** NDJSON lines of a response as parsed objects; a line that is not JSON throws. Always frees the socket. */
  private async *readLines(res: http.IncomingMessage): AsyncGenerator<any> {
    if ((res.statusCode ?? 0) >= 300) { res.destroy(); throw new HttpError(res.statusCode ?? 0); }
    let buf = "";
    try {
      for await (const c of res) {
        buf += c.toString("utf8");
        if (buf.length > MAX_RESPONSE) throw new HttpError(502, "line too large");
        let i: number;
        while ((i = buf.indexOf("\n")) >= 0) { const line = buf.slice(0, i).trim(); buf = buf.slice(i + 1); if (line) yield JSON.parse(line); }
      }
      if (buf.trim()) yield JSON.parse(buf);
    } finally {
      // Runs on normal end, on error and when the caller stops early (output-token cap, cancel): free the socket.
      res.destroy();
    }
  }

  /**
   * Like `streamLines`, but the request can be stopped from outside at any moment: while it connects, while the
   * backend is silent, and between lines. Used by the idle eval worker (selftrain_eval.ts), which must give way to
   * real work without waiting for the model's next token.
   *
   * `abort()` destroys the request and with it the socket; the reader then sees an error (or, when nothing was sent
   * yet, an empty stream). It is safe to call more than once and after the stream ended.
   * SECURITY: a stopped request frees the connection at once, so idle work cannot hold the backend (CWE-400).
   */
  abortableLines(method: string, path: string, body?: any): AbortableLines {
    let req: http.ClientRequest | undefined; let aborted = false;
    const open = () => this.open(method, path, body, {}, (r) => { req = r; });
    const read = (res: http.IncomingMessage) => this.readLines(res);
    async function* lines(): AsyncGenerator<any> {
      if (aborted) return; // stopped before it started: nothing is sent
      yield* read(await open());
    }
    return { lines: lines(), abort: () => { aborted = true; req?.destroy(new StoppedByNode()); } };
  }
}

/** A streamed request that can be stopped from outside (see `Http.abortableLines`). */
export interface AbortableLines { lines: AsyncGenerator<any>; abort(): void }
