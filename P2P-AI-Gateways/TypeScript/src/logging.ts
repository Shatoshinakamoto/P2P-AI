/**
 * logging.ts: log format and the per-request access log line of the TypeScript gateway
 * (docs/features/gateway-structured-logs.md). Same field names as the Go and Python gateways.
 *
 * Inputs: GATEWAY_LOG_FORMAT (text|json) and GATEWAY_ACCESS_LOG from Config. Output: lines on stdout/stderr.
 * Trust boundary: log fields come from the gateway itself and from request metadata (method, path without the
 * query string, the TCP peer, a validated client id). Bodies, credentials, query strings and tokens never reach
 * this file.
 * Security: CWE-117 log injection (JSON.stringify escapes control characters; a client id must match ID_RE;
 * text values are quoted when they hold anything but safe characters), CWE-532 secrets in logs (the key id, never
 * the key), CWE-779 probe flooding (successful /health and /metrics are not logged), NIST AU-2, AU-3, AU-12.
 * Dependencies: Node standard library only (node:crypto for the CSPRNG).
 */
import { randomBytes } from "node:crypto";

/** A client's X-Request-Id is kept only when it is short and made of safe characters (CWE-117). */
export const ID_RE = /^[A-Za-z0-9._:-]{1,64}$/;

/** Longest path, in bytes, written to the access log (CWE-400). */
export const MAX_LOG_PATH_BYTES = 128;

export type LogFormat = "text" | "json";

/** Gateway-generated request id: `req-` plus 16 hex characters from a CSPRNG, never taken from the client. */
export function newRequestId(): string {
  return "req-" + randomBytes(8).toString("hex");
}

/**
 * Return the client's own request id when it is safe to log, otherwise "".
 * @param v the raw header value (untrusted; may be undefined or repeated)
 * SECURITY: anything outside ID_RE is dropped, so a client cannot inject line breaks or fake fields (CWE-117).
 */
export function clientRequestId(v: string | string[] | undefined): string {
  return typeof v === "string" && ID_RE.test(v) ? v : "";
}

/** Cut a request path to MAX_LOG_PATH_BYTES bytes without splitting a UTF-8 sequence. The path has no query string. */
export function logPath(p: string): string {
  const b = Buffer.from(p, "utf8");
  if (b.length <= MAX_LOG_PATH_BYTES) return p;
  // SECURITY: a cut inside a multi-byte sequence would leave U+FFFD; those are removed (CWE-117, CWE-400).
  return b.subarray(0, MAX_LOG_PATH_BYTES).toString("utf8").replace(/�+$/, "");
}

/** One access log record. Optional fields are left out of the line when unset. */
export interface AccessFields {
  request_id: string; method: string; route: string; path: string; status: number; duration_ms: number; client_ip: string;
  client_request_id?: string; key_id?: string; error_code?: string; job_id?: string; model?: string; node?: string;
  tier?: string; node_attempts?: number;
}

/** INFO below 400, WARN for 4xx (access denials are audit events, NIST AU-2), ERROR for 5xx. */
export function levelFor(status: number): "INFO" | "WARN" | "ERROR" {
  return status >= 500 ? "ERROR" : status >= 400 ? "WARN" : "INFO";
}

const stamp = (): string => new Date().toISOString().replace(/\.\d{3}Z$/, "Z");

/** Quote a text-format value unless it is made of safe characters only (CWE-117: no raw spaces, quotes or control characters). */
function textValue(v: string | number): string {
  const s = String(v);
  return /^[A-Za-z0-9._:\/@+-]+$/.test(s) ? s : JSON.stringify(s);
}

/**
 * Format one access line.
 * @param fmt "json" for one JSON object, "text" for `time LEVEL request k=v ...`
 * @param f the record; undefined and empty optional fields are skipped
 * @returns the line without a trailing newline
 */
export function formatAccess(fmt: LogFormat, f: AccessFields): string {
  const level = levelFor(f.status);
  const kept = Object.entries(f).filter(([, v]) => v !== undefined && v !== "");
  if (fmt === "json") {
    // SECURITY: JSON.stringify escapes quotes, backslashes and control characters, so no value can break the line (CWE-117).
    return JSON.stringify({ time: stamp(), level, msg: "request", ...Object.fromEntries(kept) });
  }
  return `${stamp()} ${level} request ` + kept.map(([k, v]) => `${k}=${textValue(v as string | number)}`).join(" ");
}

/** Write one access line. Skips successful probes of /health and /metrics (CWE-779). Returns true when a line was written. */
export function writeAccess(fmt: LogFormat, f: AccessFields, out: (line: string) => void = (l) => process.stdout.write(l + "\n")): boolean {
  if (f.status < 400 && (f.route === "health" || f.route === "metrics")) return false;
  out(formatAccess(fmt, f));
  return true;
}

let installed = false;

/**
 * Configure process-wide logging. With "json" the gateway's free-text console.log/warn/error messages become
 * `{"time","level","msg"}` objects, one per line; "text" leaves the console untouched.
 * @param fmt validated by validateConfig (text or json)
 * SECURITY: an Error argument is reduced to its name and message; no stack trace is written in JSON lines (CWE-209).
 */
export function setupLogging(fmt: LogFormat): void {
  if (fmt !== "json" || installed) return;
  installed = true;
  const render = (a: unknown): string => a instanceof Error ? `${a.name}: ${a.message}` : typeof a === "string" ? a : JSON.stringify(a) ?? String(a);
  const line = (level: string, args: unknown[]): string => JSON.stringify({ time: stamp(), level, msg: args.map(render).join(" ") }) + "\n";
  console.log = (...a: unknown[]) => { process.stdout.write(line("INFO", a)); };
  console.info = console.log;
  console.warn = (...a: unknown[]) => { process.stderr.write(line("WARN", a)); };
  console.error = (...a: unknown[]) => { process.stderr.write(line("ERROR", a)); };
}
