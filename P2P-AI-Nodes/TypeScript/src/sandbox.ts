// sandbox.ts -- forwards gateway-signed run_job and cancel_run commands to a p2psandbox runner (NODE-SPEC section 3.2).
//
// Purpose: the TypeScript counterpart of the Go node's sandbox_client.go and the Python node's sandbox.py
// (docs/features/sandbox-runner.md). The node never runs job code itself. With `sandbox_socket` set it passes the
// gateway's signed envelope, unchanged, over a Unix socket to the runner container, which verifies the signature again
// and runs the steps; the node relays the evidence to the gateway as the command result. Without `sandbox_socket`
// every run_job is refused.
//
// Inputs/outputs and trust boundaries: the envelope (verified by EnvelopeVerifier before it gets here) goes out over a
// local Unix socket shared with a separate, locked-down container; the runner's JSON answer comes back and is treated
// as untrusted data: size-bounded here and re-validated by the gateway. No network connection is opened.
//
// Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin rule as for run_inference
// (NIST AC-3); one forwarded job at a time (CWE-770, enforced by the caller); bounded answers (CWE-770); fixed error
// codes and texts, never the runner's raw output, in failures (CWE-209).
//
// Inputs by reference (feature "inputs_v1", advertised in node_features): a job may list input files as
// {path, sha256, bytes, file_id} plus one input_grant. The node checks the list (count, sizes, hex formats) before any
// download, fetches each file from its own gateway with the session token and the grant (GET /v1/node/files/{id},
// header X-P2P-Grant), reads at most the signed size plus one byte, checks size and SHA-256, and passes the content as
// `input_data` (base64, in the signed order) next to the unchanged envelope. The runner checks every hash again
// against the signed envelope (CWE-345, NIST SI-7). Nothing is written to disk on the node. Workspace snapshots are
// not implemented here and not advertised, so a job that carries one is refused.
//
// Dependencies: Node.js standard library only (node:http with socketPath, node:crypto for SHA-256).
import http from "node:http";
import { createHash } from "node:crypto";
import type { Http } from "./http.js";

/** The runner's answer: evidence plus a base64 zip (default limits give about 20 MiB; room for raised limits). */
export let MAX_RUN_RESPONSE = 96 << 20;
/** GET /v1/sandbox/info and POST /v1/sandbox/cancel answers are small. */
export const MAX_SMALL_RESPONSE = 64 << 10;
export const CANCEL_TIMEOUT_MS = 10_000;
export const INFO_TIMEOUT_MS = 3_000;
/** Error codes the runner may report that pass on to the gateway; anything else becomes "internal". */
export const VALID_CODES = new Set(["invalid_argument", "permission_denied", "unauthenticated", "expired", "replay",
  "resource_exhausted", "internal", "unavailable"]);
/** Mode -> origins it serves, as for run_inference (Go node policy.go originAllowed). PUBLIC serves anyone. */
const ORIGIN_ALLOWED: Record<string, string[]> = { PRIVATE: ["owner"], TRUSTED: ["owner", "trusted"], ADMIN_ONLY: ["admin"] };

/** node_features entry for inputs by reference (same name as the runner's feature and the Go node's). */
export const RUN_INPUTS_FEATURE = "inputs_v1";
/** Limits the node applies before any download (as the Go and Python nodes): at most 256 files and 64 MiB in total. */
export const MAX_RUN_INPUTS = 256;
export const MAX_RUN_INPUT_BYTES = 64 << 20;
/** A download may take 60 s plus one second per 64 KiB; 429/503 is retried at most 5 times, waiting at most 30 s. */
export const MIN_FETCH_RATE = 64 << 10;
export const MAX_FETCH_ATTEMPTS = 5;
export let MAX_RETRY_WAIT_MS = 30_000;
const HEX64 = /^[0-9a-f]{64}$/;
const HEX32 = /^[0-9a-f]{32}$/;

/** One checked input: the signed digest, size and the gateway's file id (the path is the runner's business). */
export interface RunInput { sha256: string; bytes: number; file_id: string }

/** Test hook: lower the run answer bound. */
export function setMaxRunResponse(n: number): void { MAX_RUN_RESPONSE = n; }

/** A forwarded call failed; `code` is a NODE-SPEC error code and `message` a fixed text (CWE-209). */
export class SandboxError extends Error {
  constructor(public code: string, message: string) { super(message); }
}

/** Calls a p2psandbox runner on the Unix socket `path` (config `sandbox_socket`). */
export class SandboxClient {
  constructor(public path: string) {}

  /**
   * Sends one request and resolves with [status, decoded JSON object].
   * Security: reading stops after `limit` bytes (CWE-770); a larger, non-JSON or non-object answer is a SandboxError
   * with a fixed message; a socket error is "unavailable".
   */
  private call(method: string, route: string, body: unknown, timeoutMs: number, limit: number): Promise<[number, Record<string, any>]> {
    return new Promise((resolve, reject) => {
      const data = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
      const req = http.request({ socketPath: this.path, method, path: route, timeout: timeoutMs, agent: false,
        headers: data ? { "Content-Type": "application/json", "Content-Length": data.length } : {} }, (res) => {
        const chunks: Buffer[] = []; let size = 0; let tooBig = false;
        res.on("data", (c: Buffer) => {
          size += c.length;
          if (size > limit) { tooBig = true; res.destroy(); return; }
          chunks.push(c);
        });
        const finish = () => {
          if (tooBig) return reject(new SandboxError("internal", "sandbox answer too large"));
          let out: unknown;
          try { out = JSON.parse(Buffer.concat(chunks).toString("utf8")); } catch { return reject(new SandboxError("internal", "sandbox answer invalid")); }
          if (out === null || typeof out !== "object" || Array.isArray(out)) return reject(new SandboxError("internal", "sandbox answer invalid"));
          resolve([res.statusCode ?? 0, out as Record<string, any>]);
        };
        res.on("end", finish);
        res.on("close", () => { if (tooBig) finish(); });
        res.on("error", () => { if (!tooBig) reject(new SandboxError("unavailable", "sandbox unreachable")); });
      });
      req.on("timeout", () => req.destroy(new Error("timeout")));
      req.on("error", () => reject(new SandboxError("unavailable", "sandbox unreachable")));
      req.end(data);
    });
  }

  /** The runner's GET /v1/sandbox/info, or undefined when it does not answer (sent as `sandbox` in capabilities). */
  async info(): Promise<Record<string, any> | undefined> {
    try {
      const [status, out] = await this.call("GET", "/v1/sandbox/info", undefined, INFO_TIMEOUT_MS, MAX_SMALL_RESPONSE);
      return status === 200 ? out : undefined;
    } catch { return undefined; }
  }

  /**
   * Forwards a signed run_job envelope; resolves with {evidence, artifact_zip_b64} or rejects with SandboxError.
   * Security: the envelope is passed unchanged, so the runner verifies the gateway's signature itself (CWE-345). On a
   * refusal only a known code passes through, and the runner's message only when it is short (CWE-209).
   */
  async run(envelope: unknown, timeoutMs: number, inputData?: string[]): Promise<{ evidence: unknown; artifact_zip_b64: unknown }> {
    // input_data: the downloaded inputs in base64, in the signed order; only sent when the job has inputs.
    const req: Record<string, unknown> = { envelope };
    if (inputData && inputData.length) req.input_data = inputData;
    const [status, out] = await this.call("POST", "/v1/sandbox/run", req, timeoutMs, MAX_RUN_RESPONSE);
    if (out.ok !== true || status !== 200) {
      let code = "internal", msg = "sandbox refused the job";
      const em = out.error;
      if (em && typeof em === "object") {
        if (VALID_CODES.has(em.code)) code = em.code;
        if (typeof em.message === "string" && em.message.length <= 200) msg = em.message;
      }
      throw new SandboxError(code, msg);
    }
    return { evidence: out.evidence, artifact_zip_b64: out.artifact_zip_b64 };
  }

  /**
   * Forwards a signed cancel_run envelope; resolves true when the job was running and is being stopped.
   * Security: the runner decides which job stops from the signed envelope (CWE-345, CWE-284); a refusal carries a
   * fixed message (CWE-209).
   */
  async cancel(envelope: unknown): Promise<boolean> {
    const [status, out] = await this.call("POST", "/v1/sandbox/cancel", { envelope }, CANCEL_TIMEOUT_MS, MAX_SMALL_RESPONSE);
    if (out.ok !== true || status !== 200) {
      const code = out.error && typeof out.error === "object" && VALID_CODES.has(out.error.code) ? out.error.code : "internal";
      throw new SandboxError(code, "sandbox refused the cancel");
    }
    return out.cancelled === true;
  }
}

/**
 * The node's own checks of a run_job body before it is forwarded; returns undefined or [code, message].
 * Security: deny by default without a socket (NIST CM-7); DISABLED refuses; the mode's origin rule (NIST AC-3);
 * workspace snapshots are refused because this node does not implement them. Inputs are checked by parseRunInputs.
 */
export function runJobRefusal(cfg: { sandbox_socket?: string; mode: string }, body: Record<string, any>): [string, string] | undefined {
  if (!cfg.sandbox_socket) return ["permission_denied", "sandbox_disabled"];
  if (cfg.mode === "DISABLED") return ["permission_denied", "disabled"];
  const allowed = ORIGIN_ALLOWED[cfg.mode];
  if (allowed && !allowed.includes(typeof body.origin === "string" && body.origin ? body.origin : "public")) return ["permission_denied", "origin_denied"];
  if (body.workspace !== undefined && body.workspace !== null) return ["failed_precondition", "workspace sync is off on this node"];
  return undefined;
}

/**
 * Validates the optional `inputs` and `input_grant` of a run_job body.
 * @returns the inputs in the signed order (empty when the job has none) and the grant ("" then).
 * @throws SandboxError("invalid_argument", fixed text) for a list that is not a list of at most 256 objects, a grant
 *   that is not 64 lowercase hex characters, a digest that is not 64 hex, a file id that is not 32 hex, a size that is
 *   not a non-negative safe integer, or more than 64 MiB in total.
 * Security: everything is checked before any download (CWE-20, CWE-770). The paths are not used on the node: the
 * runner validates them against its own rules.
 */
export function parseRunInputs(body: Record<string, any>): [RunInput[], string] {
  const raw = body.inputs;
  if (raw === undefined || raw === null) return [[], ""];
  if (!Array.isArray(raw) || raw.length > MAX_RUN_INPUTS) throw new SandboxError("invalid_argument", "inputs must be a list of at most 256");
  if (!raw.length) return [[], ""];
  const grant = body.input_grant;
  if (typeof grant !== "string" || !HEX64.test(grant)) throw new SandboxError("invalid_argument", "input_grant is invalid");
  const out: RunInput[] = []; let total = 0;
  for (const item of raw) {
    if (item === null || typeof item !== "object" || Array.isArray(item)) throw new SandboxError("invalid_argument", "inputs[] must be objects");
    const size = item.bytes;
    // SECURITY: a whole, non-negative number within the safe-integer range (CWE-20, CWE-190).
    if (typeof size !== "number" || !Number.isSafeInteger(size) || size < 0) throw new SandboxError("invalid_argument", "inputs[].bytes is invalid");
    if (typeof item.sha256 !== "string" || !HEX64.test(item.sha256) || typeof item.file_id !== "string" || !HEX32.test(item.file_id)) {
      throw new SandboxError("invalid_argument", "inputs[] has an invalid sha256 or file_id");
    }
    total += size;
    if (total > MAX_RUN_INPUT_BYTES) throw new SandboxError("invalid_argument", "inputs are larger than this node accepts");
    out.push({ sha256: item.sha256, bytes: size, file_id: item.file_id });
  }
  return [out, grant];
}

/** Test hook: shorten the longest wait between retries. */
export function setMaxRetryWaitMs(n: number): void { MAX_RETRY_WAIT_MS = n; }

/** Milliseconds from a Retry-After header: whole seconds 1-30, else 1 s (an HTTP date is not followed); capped. */
export function retryAfterMs(value: string): number {
  const s = /^\s*\d{1,6}\s*$/.test(value) ? parseInt(value, 10) : 1;
  return Math.min(Math.min(Math.max(s, 1), 30) * 1000, MAX_RETRY_WAIT_MS);
}

/** Waits `ms`, in 100 ms steps so a shutdown ends the wait early; resolves true when `stopped()` became true. */
async function waitUnlessStopped(ms: number, stopped: () => boolean): Promise<boolean> {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (stopped()) return true;
    await new Promise((r) => setTimeout(r, Math.min(100, end - Date.now())));
  }
  return stopped();
}

/**
 * Downloads the inputs of one job from the gateway; resolves with their content in base64, in the signed order.
 * @param gw the gateway client (the node's own TLS settings and pin apply). @param authHeaders returns the session's
 *   Authorization header. @param stopped true once the node shuts down (ends a retry wait). @param onUnauthorized
 *   called on a 401 so the node registers again.
 * @throws SandboxError "aborted" when an input changed, went away or is no longer granted (403, 404, 409, a size or
 *   digest mismatch); "unavailable" for an unreachable gateway, an expired session, repeated 429/503, a shutdown or
 *   another status. Fixed texts only (CWE-209).
 * Security: the read stops at the signed size plus one byte (CWE-400) and the content must match the signed size and
 * SHA-256 (CWE-345); the grant goes only to the configured gateway, in a header (never in a URL or a log).
 */
export async function fetchRunInputs(gw: Http, authHeaders: () => Record<string, string>, inputs: RunInput[], grant: string,
  stopped: () => boolean, onUnauthorized: () => void): Promise<string[]> {
  const data: string[] = [];
  for (const f of inputs) {
    const timeoutMs = 60_000 + Math.ceil(f.bytes / MIN_FETCH_RATE) * 1000;
    for (let attempt = 1; ; attempt++) {
      if (stopped()) throw new SandboxError("unavailable", "shutting down");
      let r: { status: number; body: Buffer; retryAfter: string };
      try { r = await gw.download("/v1/node/files/" + f.file_id, { ...authHeaders(), "X-P2P-Grant": grant }, f.bytes, timeoutMs); }
      catch { throw new SandboxError("unavailable", "run inputs could not be downloaded"); }
      if (r.status === 200) {
        // SECURITY: exactly the signed size and digest, or the job stops before the runner sees anything (CWE-345).
        if (r.body.length !== f.bytes || createHash("sha256").update(r.body).digest("hex") !== f.sha256) {
          throw new SandboxError("aborted", "a run input changed or is no longer granted");
        }
        data.push(r.body.toString("base64"));
        break;
      }
      if ((r.status === 429 || r.status === 503) && attempt < MAX_FETCH_ATTEMPTS) {
        if (await waitUnlessStopped(retryAfterMs(r.retryAfter), stopped)) throw new SandboxError("unavailable", "shutting down");
        continue;
      }
      if (r.status === 401) { onUnauthorized(); throw new SandboxError("unavailable", "gateway session expired"); }
      if (r.status === 403 || r.status === 404 || r.status === 409) throw new SandboxError("aborted", "a run input changed or is no longer granted");
      throw new SandboxError("unavailable", "run inputs could not be downloaded");
    }
  }
  return data;
}

/** Milliseconds to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result. */
export function wallTimeoutMs(body: Record<string, any>): number {
  const w = body.wall_s;
  const s = typeof w === "number" && Number.isFinite(w) && w > 0 && w <= 3600 ? Math.trunc(w) : 3600;
  return (s + 30) * 1000;
}
