/**
 * client.ts -- the TypeScript client of a P2P AI gateway (docs/features/client-sdk-typescript.md).
 *
 * Purpose: the same client as the Go library (P2P-AI-Clients/Go/p2pai) for Node.js programs: models,
 * chat (whole, or streamed as an async iterator), embeddings, usage, job progress, files, projects
 * and sandbox runs, plus `raw` for other `/v1` routes.
 *
 * Inputs / trust boundaries: the gateway URL, API key and request values come from the calling
 * program; every response is untrusted network data. The client checks what it sends and bounds
 * what it reads.
 *
 * Security controls:
 *   - CWE-319, NIST SC-8: https is required, except for a loopback gateway; plain http elsewhere
 *     needs `allowInsecureHttp` (INSECURE — DEV ONLY).
 *   - CWE-295, NIST SP 800-52r2: certificates are always verified (`rejectUnauthorized` is fixed to
 *     true), TLS 1.2 minimum; an optional CA file replaces the default roots.
 *   - CWE-601: node:https never follows redirects; a 3xx is an APIError, so the key never reaches
 *     another URL.
 *   - CWE-113: the key and user agent are checked for control characters before use.
 *   - CWE-22, CWE-74: ids are allow-listed before they go into a path; `raw` takes clean /v1 paths.
 *   - CWE-400: JSON answers, error bodies, SSE lines and downloads are capped; a larger answer is
 *     an error, not a silent cut.
 *   - CWE-345: a download is checked against the gateway's SHA-256 ETag.
 *   - CWE-532, CWE-209: no error and no `toString`/`inspect` output holds the key; the key is in a
 *     private class field.
 *   - CWE-117, CWE-150: control characters are removed from the gateway's error texts.
 *
 * Dependencies: Node.js 20+ built-ins only (node:http, node:https, node:crypto, node:fs, node:path).
 */

import { createHash, randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import * as http from "node:http";
import * as https from "node:https";
import { isIP } from "node:net";
import { posix as pathPosix } from "node:path";
import type { Readable, Writable } from "node:stream";
import { inspect } from "node:util";

import type {
  ChatChunk, ChatRequest, ChatResponse, EmbeddingsRequest, EmbeddingsResponse, FileRecord, Health,
  KeyUsage, Model, Project, RunRequest,
} from "./types.js";

/** The client's version, sent in the User-Agent header. */
export const VERSION = "0.1.0";

const DEFAULT_MAX_RESPONSE = 16 << 20; // the gateway's own request cap
const DEFAULT_MAX_DOWNLOAD = 1 << 30;
const DEFAULT_TIMEOUT_MS = 5 * 60 * 1000;
const MAX_ERROR_BODY = 64 << 10;
export const MAX_SSE_LINE = 1 << 20;

/** Options of a Client. Every field is optional; the defaults are the safe choice. */
export interface ClientOptions {
  /** PEM file of the CA certificates that sign the gateway's certificate; replaces the default roots. */
  caFile?: string;
  /** Timeout of every call that is not a stream, in milliseconds (default 5 minutes). */
  timeoutMs?: number;
  /** Cap of every JSON answer in bytes (default 16 MiB). */
  maxResponseBytes?: number;
  /** Cap of a download in bytes (default 1 GiB). */
  maxDownloadBytes?: number;
  /** Raise every request's trust level (header X-P2P-Trust); it can only raise the key's own level. */
  trust?: "public" | "trusted" | "private";
  /** SECURITY-WARNING: INSECURE — DEV ONLY. Allows plain http to a gateway that is not on loopback. */
  allowInsecureHttp?: boolean;
  /** Put before the client's own User-Agent, for example "myapp/1.2". */
  userAgent?: string;
}

/** Per-call options. */
export interface CallOptions {
  /** Abort the call (and a stream) with this signal. */
  signal?: AbortSignal;
  /** Overrides ClientOptions.timeoutMs for this call (ignored by streams unless set). */
  timeoutMs?: number;
}

/** A non-2xx answer from the gateway, in its error format {"error":{"message","type","code"}}. */
export class APIError extends Error {
  readonly status: number;
  /** The gateway's own message (control characters removed). */
  readonly detail: string;
  readonly code: string;
  readonly type: string;
  readonly requestId: string;
  /** Retry-After in seconds, 0 when absent. */
  readonly retryAfter: number;

  constructor(status: number, message: string, code = "", type = "", requestId = "", retryAfter = 0) {
    let text = `gateway answered ${status}`;
    if (code) text += ` (${code})`;
    if (message) text += `: ${message}`;
    if (requestId) text += ` [request ${requestId}]`;
    super(text);
    this.name = "APIError";
    this.status = status;
    this.detail = message;
    this.code = code;
    this.type = type;
    this.requestId = requestId;
    this.retryAfter = retryAfter;
  }

}

/** Thrown before any request when an id has characters an id never has. */
export class InvalidIdError extends Error {
  constructor() {
    super("p2pai: invalid id");
    this.name = "InvalidIdError";
  }
}

const ID_RE = /^[A-Za-z0-9_-]{1,128}$/;
const MODEL_RE = /^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$/;
// eslint-disable-next-line no-control-regex
const CTL_RE = /[\u0000-\u001f\u007f-\u009f]/g;

/** Removes control characters and cuts to n characters (CWE-117, CWE-150). */
export function clean(s: string, n: number): string {
  return s.replace(CTL_RE, "").slice(0, n);
}

function checkId(id: string): string {
  if (typeof id !== "string" || !ID_RE.test(id)) throw new InvalidIdError();
  return id;
}

function isLoopback(host: string): boolean {
  const h = host.replace(/^\[|\]$/g, "").toLowerCase();
  if (h === "localhost") return true;
  if (isIP(h) === 4) return h.startsWith("127.");
  if (isIP(h) === 6) return h === "::1" || h === "0:0:0:0:0:0:0:1";
  return false;
}

interface RawResponse {
  status: number;
  headers: http.IncomingHttpHeaders;
  body: http.IncomingMessage;
}

/** The client of one gateway with one API key. Safe to share between concurrent calls. */
export class Client {
  readonly #key: string; // SECURITY: private field, never printed (CWE-532)
  readonly #base: URL;
  readonly #basePath: string; // "" or "/prefix", never a trailing "/"
  readonly #agent: http.Agent | https.Agent;
  readonly #timeout: number;
  readonly #maxResp: number;
  readonly #maxDownload: number;
  readonly #trust: string;
  readonly #ua: string;

  /**
   * @param baseUrl the gateway, for example "https://gw.example:8080" (a path prefix is kept).
   * @param key the API key.
   * @throws Error when the URL is not absolute http(s), has user info, a query or a fragment, is
   *   plain http to a host that is not loopback without allowInsecureHttp; when the key is empty,
   *   longer than 512 bytes or holds control characters or spaces; when the CA file cannot be read
   *   or holds no certificate; when trust is not an allowed level.
   * SECURITY: every check runs before any connection, so a bad setting never sends the key.
   */
  constructor(baseUrl: string, key: string, options: ClientOptions = {}) {
    let u: URL;
    try {
      u = new URL(String(baseUrl).trim());
    } catch {
      throw new Error("p2pai: the gateway URL must be an absolute http(s) URL");
    }
    if ((u.protocol !== "https:" && u.protocol !== "http:") || !u.hostname) {
      throw new Error("p2pai: the gateway URL must be an absolute http(s) URL");
    }
    // SECURITY: no credentials in the URL (CWE-598), no query or fragment glued onto every path.
    if (u.username || u.password || u.search || u.hash) {
      throw new Error("p2pai: the gateway URL must not hold user info, a query or a fragment");
    }
    // SECURITY: plain http only to loopback unless the caller opts in (CWE-319).
    if (u.protocol === "http:" && !isLoopback(u.hostname) && !options.allowInsecureHttp) {
      throw new Error("p2pai: plain http is allowed only to a loopback gateway; use https");
    }
    const basePath = u.pathname.replace(/\/+$/, "");
    // SECURITY: the key goes into a header; refuse what could split it (CWE-113). The message never echoes it.
    if (typeof key !== "string" || key === "") throw new Error("p2pai: an API key is required");
    if (key.length > 512 || !/^[\x21-\x7e]+$/.test(key)) throw new Error("p2pai: the API key has an invalid format");
    const trust = options.trust ?? "";
    if (!["", "public", "trusted", "private"].includes(trust)) {
      throw new Error('p2pai: trust must be "public", "trusted" or "private"');
    }
    let ua = `p2pai-ts/${VERSION}`;
    const extra = (options.userAgent ?? "").trim();
    if (extra) {
      if (extra.length > 200 || /[\u0000-\u001f\u007f]/.test(extra)) throw new Error("p2pai: invalid userAgent");
      ua = `${extra} ${ua}`;
    }
    let ca: Buffer | undefined;
    if (options.caFile) {
      try {
        ca = readFileSync(options.caFile);
      } catch {
        throw new Error("p2pai: the CA file cannot be read");
      }
      if (!ca.toString("latin1").includes("-----BEGIN CERTIFICATE-----")) {
        throw new Error("p2pai: the CA file holds no PEM certificate");
      }
    }
    this.#key = key;
    this.#base = u;
    this.#basePath = basePath;
    this.#timeout = options.timeoutMs && options.timeoutMs > 0 ? options.timeoutMs : DEFAULT_TIMEOUT_MS;
    this.#maxResp = options.maxResponseBytes && options.maxResponseBytes > 0 ? options.maxResponseBytes : DEFAULT_MAX_RESPONSE;
    this.#maxDownload = options.maxDownloadBytes && options.maxDownloadBytes > 0 ? options.maxDownloadBytes : DEFAULT_MAX_DOWNLOAD;
    this.#trust = trust;
    this.#ua = ua;
    // SECURITY: TLS 1.2 minimum, verification always on; there is no option to turn it off (CWE-295).
    this.#agent = u.protocol === "https:"
      ? new https.Agent({ keepAlive: true, maxSockets: 16, minVersion: "TLSv1.2", rejectUnauthorized: true, ca })
      : new http.Agent({ keepAlive: true, maxSockets: 16 });
  }

  /** The gateway URL (never the key). */
  get baseUrl(): string {
    return this.#base.origin + this.#basePath;
  }

  /** Describes the client without the key (CWE-532). */
  toString(): string {
    return `p2pai.Client{${this.baseUrl}}`;
  }

  [inspect.custom](): string {
    return this.toString();
  }

  /** Closes idle keep-alive connections, so a short script can exit at once. */
  close(): void {
    this.#agent.destroy();
  }

  // ------------------------------------------------------------------ transport

  #url(path: string, query?: Record<string, string>): URL {
    const u = new URL(this.#base.toString());
    u.pathname = this.#basePath + path;
    if (query) for (const [k, v] of Object.entries(query)) u.searchParams.set(k, v);
    return u;
  }

  /** Sends one request; resolves with the response when its status is 2xx, else rejects with an APIError. */
  #send(method: string, path: string, opts: {
    query?: Record<string, string>; body?: Buffer | Readable; contentType?: string; accept?: string;
    signal?: AbortSignal;
  }): Promise<RawResponse> {
    const u = this.#url(path, opts.query);
    const headers: Record<string, string> = {
      // SECURITY: the key goes only into this header, to the URL fixed in the constructor (CWE-522).
      Authorization: `Bearer ${this.#key}`,
      "User-Agent": this.#ua,
      Accept: opts.accept ?? "application/json",
    };
    if (opts.contentType) headers["Content-Type"] = opts.contentType;
    if (this.#trust) headers["X-P2P-Trust"] = this.#trust;
    if (Buffer.isBuffer(opts.body)) headers["Content-Length"] = String(opts.body.length);
    const mod = u.protocol === "https:" ? https : http;
    return new Promise((resolve, reject) => {
      const req = mod.request(u, { method, headers, agent: this.#agent, signal: opts.signal }, (res) => {
        const status = res.statusCode ?? 0;
        if (status >= 200 && status < 300) {
          resolve({ status, headers: res.headers, body: res });
          return;
        }
        readCapped(res, MAX_ERROR_BODY, false).then(
          (raw) => reject(parseAPIError(status, res.headers, raw)),
          () => reject(parseAPIError(status, res.headers, Buffer.alloc(0))),
        );
      });
      req.on("error", (e: Error) => reject(new Error(`p2pai: ${method} ${u.pathname}: ${clean(e.message, 300)}`, { cause: e })));
      const b = opts.body;
      if (b === undefined) req.end();
      else if (Buffer.isBuffer(b)) req.end(b);
      else {
        b.on("error", (e) => req.destroy(e));
        b.pipe(req);
      }
    });
  }

  /** A signal that ends after timeoutMs, combined with the caller's. */
  #signal(o?: CallOptions, stream = false): { signal?: AbortSignal; done: () => void } {
    const ms = o?.timeoutMs ?? (stream ? 0 : this.#timeout);
    if (!ms) return { signal: o?.signal, done: () => {} };
    const ac = new AbortController();
    const t = setTimeout(() => ac.abort(new Error("p2pai: the call timed out")), ms);
    const onAbort = () => ac.abort(o?.signal?.reason);
    o?.signal?.addEventListener("abort", onAbort, { once: true });
    if (o?.signal?.aborted) ac.abort(o.signal.reason);
    return {
      signal: ac.signal,
      done: () => {
        clearTimeout(t);
        o?.signal?.removeEventListener("abort", onAbort);
      },
    };
  }

  async #json<T>(method: string, path: string, body?: unknown, o?: CallOptions, query?: Record<string, string>): Promise<T> {
    const s = this.#signal(o);
    try {
      const res = await this.#send(method, path, {
        query, signal: s.signal,
        body: body === undefined ? undefined : Buffer.from(JSON.stringify(body)),
        contentType: body === undefined ? undefined : "application/json",
      });
      return await this.#decode<T>(res);
    } finally {
      s.done();
    }
  }

  async #decode<T>(res: RawResponse): Promise<T> {
    // SECURITY: read at most maxResp bytes; a larger answer is refused, not cut (CWE-400).
    const raw = await readCapped(res.body, this.#maxResp, true);
    if (res.status === 204 || raw.length === 0 || raw.toString("utf8").trim() === "") return undefined as T;
    try {
      return JSON.parse(raw.toString("utf8")) as T;
    } catch {
      throw new Error("p2pai: the gateway's answer is not valid JSON");
    }
  }

  // ------------------------------------------------------------------ inference

  /** GET /health. */
  health(o?: CallOptions): Promise<Health> {
    return this.#json("GET", "/health", undefined, o);
  }

  /** The models some node can serve now, filtered by the key's allow-list. */
  async models(o?: CallOptions): Promise<Model[]> {
    const r = await this.#json<{ data?: Model[] }>("GET", "/v1/models", undefined, o);
    return r?.data ?? [];
  }

  /** One catalog entry (an APIError with status 404 when nobody serves it). */
  model(id: string, o?: CallOptions): Promise<Model> {
    // SECURITY: allow-list before the name goes into the path (CWE-22).
    if (typeof id !== "string" || !MODEL_RE.test(id) || id.includes("..")) throw new InvalidIdError();
    return this.#json("GET", "/v1/models/" + id.split("/").map(encodeURIComponent).join("/"), undefined, o);
  }

  /** A chat completion, waiting for the whole answer. `extra` fields never override typed ones. */
  chat(req: ChatRequest, o?: CallOptions): Promise<ChatResponse> {
    return this.#json("POST", "/v1/chat/completions", chatBody(req, false), o);
  }

  /**
   * A streamed chat completion: `for await (const chunk of client.chatStream(req)) ...`.
   * The iterator ends at [DONE]; it throws an APIError on an error event and an Error when the
   * connection ends without [DONE]. Breaking out of the loop closes the connection.
   * SECURITY: ":" comment lines and other SSE fields are skipped; each line is at most 1 MiB (CWE-400).
   */
  async *chatStream(req: ChatRequest, o?: CallOptions): AsyncGenerator<ChatChunk, void, undefined> {
    const s = this.#signal(o, true);
    let res: RawResponse | undefined;
    try {
      res = await this.#send("POST", "/v1/chat/completions", {
        body: Buffer.from(JSON.stringify(chatBody(req, true))), contentType: "application/json",
        accept: "text/event-stream", signal: s.signal,
      });
      const ct = String(res.headers["content-type"] ?? "");
      if (!ct.startsWith("text/event-stream")) throw new Error("p2pai: the gateway did not answer with an event stream");
      const reqId = clean(String(res.headers["x-request-id"] ?? ""), 64);
      for await (const line of sseLines(res.body)) {
        if (!line.startsWith("data:")) continue; // blank separators, ": p2p" comments, event:/id: fields
        const data = line.slice(5).trim();
        if (data === "[DONE]") return;
        let obj: unknown;
        try {
          obj = JSON.parse(data);
        } catch {
          throw new Error("p2pai: the stream holds an event that is not valid JSON");
        }
        const err = (obj as { error?: unknown } | null)?.error;
        if (err !== undefined && err !== null) {
          const e = typeof err === "object" ? err as Record<string, unknown> : { message: String(err) };
          throw new APIError(res.status, clean(String(e.message ?? ""), 500), typeof e.code === "string" ? clean(e.code, 64) : "",
            typeof e.type === "string" ? clean(e.type, 64) : "", reqId);
        }
        yield obj as ChatChunk;
      }
      throw new Error("p2pai: the stream ended before [DONE]; the answer may be cut");
    } finally {
      s.done();
      res?.body.destroy();
    }
  }

  /** One vector per input. */
  embeddings(req: EmbeddingsRequest, o?: CallOptions): Promise<EmbeddingsResponse> {
    return this.#json("POST", "/v1/embeddings", req, o);
  }

  /** The key's own usage, cap and what is left this month. */
  usage(o?: CallOptions): Promise<KeyUsage> {
    return this.#json("GET", "/v1/usage", undefined, o);
  }

  /** A job's progress (state, stage, progress, ETA). */
  job(id: string, o?: CallOptions): Promise<Record<string, unknown>> {
    return this.#json("GET", "/v1/jobs/" + checkId(id), undefined, o);
  }

  // ------------------------------------------------------------------ files

  /**
   * Uploads one small file (POST /v1/files, multipart). `content` is a Buffer or a Readable (streamed).
   * SECURITY: the base name only is sent, quoted; control characters are refused (CWE-73, CWE-93).
   */
  async uploadFile(filename: string, content: Buffer | Readable, purpose = "", o?: CallOptions): Promise<FileRecord> {
    const name = pathPosix.basename(String(filename).replace(/\\/g, "/"));
    if (!name || name === "." || name === ".." || name.length > 255 || /[\u0000-\u001f\u007f"]/.test(name)) {
      throw new Error("p2pai: invalid file name");
    }
    if (purpose.length > 64 || /[\u0000-\u001f\u007f"]/.test(purpose)) throw new Error("p2pai: invalid purpose");
    const boundary = "p2pai-" + randomBytes(16).toString("hex"); // CSPRNG: a file cannot guess and forge it
    const head = (purpose ? `--${boundary}\r\nContent-Disposition: form-data; name="purpose"\r\n\r\n${purpose}\r\n` : "") +
      `--${boundary}\r\nContent-Disposition: form-data; name="file"; filename="${name}"\r\n` +
      "Content-Type: application/octet-stream\r\n\r\n";
    const tail = `\r\n--${boundary}--\r\n`;
    let body: Buffer | Readable;
    if (Buffer.isBuffer(content)) body = Buffer.concat([Buffer.from(head), content, Buffer.from(tail)]);
    else {
      const { PassThrough } = await import("node:stream");
      const pt = new PassThrough();
      pt.write(head);
      content.on("error", (e) => pt.destroy(e));
      content.on("end", () => pt.end(tail));
      content.pipe(pt, { end: false });
      body = pt;
    }
    const s = this.#signal(o);
    try {
      const res = await this.#send("POST", "/v1/files", { body, contentType: `multipart/form-data; boundary=${boundary}`, signal: s.signal });
      return await this.#decode<FileRecord>(res);
    } finally {
      s.done();
    }
  }

  /** The key's own files. */
  async files(o?: CallOptions): Promise<FileRecord[]> {
    const r = await this.#json<{ data?: FileRecord[] }>("GET", "/v1/files", undefined, o);
    return r?.data ?? [];
  }

  /** One file's record. */
  file(id: string, o?: CallOptions): Promise<FileRecord> {
    return this.#json("GET", "/v1/files/" + checkId(id), undefined, o);
  }

  /** Deletes one of the key's files. */
  async deleteFile(id: string, o?: CallOptions): Promise<void> {
    await this.#json("DELETE", "/v1/files/" + checkId(id), undefined, o);
  }

  /**
   * Writes a file's content to `dest` and resolves with the number of bytes.
   * SECURITY: capped at maxDownloadBytes (CWE-400); length and SHA-256 ETag checked (CWE-345). On a
   * mismatch the bytes are already in `dest`: the caller must discard them.
   */
  async downloadFile(id: string, dest: Writable, o?: CallOptions): Promise<number> {
    checkId(id);
    const s = this.#signal(o);
    try {
      const res = await this.#send("GET", `/v1/files/${id}/content`, { accept: "*/*", signal: s.signal });
      const declared = Number(res.headers["content-length"] ?? -1);
      if (declared > this.#maxDownload) {
        res.body.destroy();
        throw new Error("p2pai: the download is larger than maxDownloadBytes");
      }
      const h = createHash("sha256");
      let n = 0;
      for await (const chunk of res.body as AsyncIterable<Buffer>) {
        n += chunk.length;
        if (n > this.#maxDownload) {
          res.body.destroy();
          throw new Error("p2pai: the download is larger than maxDownloadBytes");
        }
        h.update(chunk);
        if (!dest.write(chunk)) await new Promise((r) => dest.once("drain", r));
      }
      if (declared >= 0 && n !== declared) throw new Error("p2pai: the download was cut");
      const etag = String(res.headers.etag ?? "").replace(/^W\//, "").replace(/"/g, "");
      if (/^[0-9a-fA-F]{64}$/.test(etag) && etag.toLowerCase() !== h.digest("hex")) {
        throw new Error("p2pai: the downloaded content does not match its SHA-256");
      }
      return n;
    } finally {
      s.done();
    }
  }

  // ------------------------------------------------------------------ projects and runs

  /** Creates a project; the key becomes its owner. */
  createProject(name: string, description = "", o?: CallOptions): Promise<Project> {
    if (typeof name !== "string" || !name.trim()) throw new Error("p2pai: a project name is required");
    return this.#json("POST", "/v1/projects", description ? { name, description } : { name }, o);
  }

  /** The projects the key can access. */
  async projects(o?: CallOptions): Promise<Project[]> {
    const r = await this.#json<{ data?: Project[] }>("GET", "/v1/projects", undefined, o);
    return r?.data ?? [];
  }

  /** One project (the key must be a viewer). */
  project(id: string, o?: CallOptions): Promise<Project> {
    return this.#json("GET", "/v1/projects/" + checkId(id), undefined, o);
  }

  /** Deletes a project (the key must be the owner). */
  async deleteProject(id: string, o?: CallOptions): Promise<void> {
    await this.#json("DELETE", "/v1/projects/" + checkId(id), undefined, o);
  }

  /**
   * Runs steps in one peer's sandbox and waits for the evidence (POST /v1/runs; the gateway needs
   * EXEC for the key). Without timeoutMs the wait is the client timeout plus wall_s.
   */
  run(req: RunRequest, o?: CallOptions): Promise<Record<string, unknown>> {
    if (!req || !Array.isArray(req.steps) || req.steps.length === 0) throw new Error("p2pai: a run needs at least one step");
    const timeoutMs = o?.timeoutMs ?? this.#timeout + (req.wall_s ?? 0) * 1000;
    return this.#json("POST", "/v1/runs", req, { ...o, timeoutMs });
  }

  /**
   * Any JSON call to a "/v1/..." path the client does not wrap yet.
   * SECURITY: only a clean /v1 path (no "..", query, fragment, percent or backslash) (CWE-22).
   */
  raw(method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE", path: string, body?: unknown,
    query?: Record<string, string>, o?: CallOptions): Promise<Record<string, unknown>> {
    if (!["GET", "POST", "PUT", "PATCH", "DELETE"].includes(method)) throw new Error("p2pai: unsupported method");
    if (typeof path !== "string" || !path.startsWith("/v1/") || pathPosix.normalize(path) !== path || path.endsWith("/") ||
      /[?#%\\\u0000-\u001f\u007f]/.test(path)) {
      throw new Error('p2pai: the path must be a clean "/v1/..." path');
    }
    return this.#json(method, path, body, o, query);
  }
}

/** The JSON body of a chat request: extra first, then the typed fields win (CWE-915). */
function chatBody(req: ChatRequest, stream: boolean): Record<string, unknown> {
  const { extra, ...typed } = req;
  const body: Record<string, unknown> = { ...(extra ?? {}) };
  for (const [k, v] of Object.entries(typed)) if (v !== undefined) body[k] = v;
  body.stream = stream;
  return body;
}

/** Reads a stream into a Buffer of at most max bytes; over that it rejects (refuse) or stops (truncate). */
function readCapped(s: Readable, max: number, refuse: boolean): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    const parts: Buffer[] = [];
    let n = 0;
    s.on("data", (c: Buffer) => {
      n += c.length;
      if (n > max) {
        s.destroy();
        if (refuse) reject(new Error("p2pai: the response is larger than maxResponseBytes"));
        else resolve(Buffer.concat(parts));
        return;
      }
      parts.push(c);
    });
    s.on("end", () => resolve(Buffer.concat(parts)));
    s.on("error", reject);
    s.on("close", () => resolve(Buffer.concat(parts)));
  });
}

/** Splits an SSE body into lines; a line longer than MAX_SSE_LINE throws (CWE-400). */
async function* sseLines(body: AsyncIterable<Buffer>): AsyncGenerator<string> {
  let buf = "";
  for await (const chunk of body) {
    buf += chunk.toString("utf8");
    let i: number;
    while ((i = buf.indexOf("\n")) >= 0) {
      if (i > MAX_SSE_LINE) throw new Error("p2pai: a stream line is longer than 1 MiB");
      const line = buf.slice(0, i).replace(/\r$/, "");
      buf = buf.slice(i + 1);
      yield line;
    }
    if (buf.length > MAX_SSE_LINE) throw new Error("p2pai: a stream line is longer than 1 MiB");
  }
  if (buf) yield buf.replace(/\r$/, "");
}

function parseAPIError(status: number, headers: http.IncomingHttpHeaders, raw: Buffer): APIError {
  let message = "";
  let code = "";
  let type = "";
  try {
    const env = JSON.parse(raw.toString("utf8")) as { error?: unknown };
    if (typeof env?.error === "string") message = env.error; // the older {"error": "text"} form
    else if (env?.error && typeof env.error === "object") {
      const e = env.error as Record<string, unknown>;
      message = typeof e.message === "string" ? e.message : "";
      code = typeof e.code === "string" ? e.code : "";
      type = typeof e.type === "string" ? e.type : "";
    }
  } catch {
    // not JSON (a proxy's HTML page): status only
  }
  if (status >= 300 && status < 400 && !message) message = "redirect refused";
  const ra = Number.parseInt(String(headers["retry-after"] ?? ""), 10);
  return new APIError(status, clean(message, 500), clean(code, 64), clean(type, 64),
    clean(String(headers["x-request-id"] ?? ""), 64), ra > 0 && ra < 86400 ? ra : 0);
}
