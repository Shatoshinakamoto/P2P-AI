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
// codes and texts, never the runner's raw output, in failures (CWE-209). Inputs by reference and workspace snapshots
// are not implemented here and not advertised in node_features, so a correct gateway never sends them; a job that
// carries them is refused.
//
// Dependencies: Node.js standard library only (node:http with socketPath).
import http from "node:http";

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
  async run(envelope: unknown, timeoutMs: number): Promise<{ evidence: unknown; artifact_zip_b64: unknown }> {
    const [status, out] = await this.call("POST", "/v1/sandbox/run", { envelope }, timeoutMs, MAX_RUN_RESPONSE);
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
 * inputs by reference and workspace snapshots are refused because this node does not implement them.
 */
export function runJobRefusal(cfg: { sandbox_socket?: string; mode: string }, body: Record<string, any>): [string, string] | undefined {
  if (!cfg.sandbox_socket) return ["permission_denied", "sandbox_disabled"];
  if (cfg.mode === "DISABLED") return ["permission_denied", "disabled"];
  const allowed = ORIGIN_ALLOWED[cfg.mode];
  if (allowed && !allowed.includes(typeof body.origin === "string" && body.origin ? body.origin : "public")) return ["permission_denied", "origin_denied"];
  if (Array.isArray(body.inputs) ? body.inputs.length > 0 : body.inputs) return ["failed_precondition", "inputs by reference are not supported on this node"];
  if (body.workspace !== undefined && body.workspace !== null) return ["failed_precondition", "workspace sync is off on this node"];
  return undefined;
}

/** Milliseconds to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result. */
export function wallTimeoutMs(body: Record<string, any>): number {
  const w = body.wall_s;
  const s = typeof w === "number" && Number.isFinite(w) && w > 0 && w <= 3600 ? Math.trunc(w) : 3600;
  return (s + 30) * 1000;
}
