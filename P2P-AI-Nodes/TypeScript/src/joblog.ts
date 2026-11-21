// joblog.ts - job log lines (NODE-SPEC section 12, request attribution), the TypeScript counterpart of the Go node's
// joblog.go: one line when a run_inference job is accepted, with the job id and the gateway's request id
// (gateway_request_id, the X-Request-Id the client got back), and one line when any job's terminal event is posted,
// with the outcome. With them an operator can follow one request from the client through the gateway's access log to
// this node.
//
// Inputs / trust boundaries: values come from a verified (signed) gateway command but are treated as untrusted text.
//
// SECURITY controls:
//   - CWE-117 / CWE-113: the request id is kept only when it matches ^[A-Za-z0-9._:-]{1,64}$; the job id and error
//     code are cleaned of control and format characters and cut (activity.cleanText).
//   - CWE-532: only ids and outcome codes, never a prompt, answer, file, tool argument, key or token (NIST AU-3).
//   - Shared vectors spec/vectors.json "job_log" keep all five nodes on the same rule.
//
// Dependencies: none beyond this package.
import { cleanText } from "./activity.js";

const RID_RE = /^[A-Za-z0-9._:-]{1,64}$/;

/** Where the lines go: stderr, like the node's other log lines. Tests replace it with setJobLogSink. */
let sink: (line: string) => void = (line) => console.error(line);

/** Replaces the log sink (tests); returns the previous one. */
export function setJobLogSink(f: (line: string) => void): (line: string) => void {
  const old = sink;
  sink = f;
  return old;
}

/** The gateway_request_id when it is a string the allow-list accepts, else "" (left out). */
export function gatewayRequestId(v: unknown): string {
  return typeof v === "string" && RID_RE.test(v) ? v : "";
}

/** Writes the line for an accepted run_inference job. */
export function logJobAccepted(jobId: string, body: any): void {
  const rid = gatewayRequestId(body?.gateway_request_id) || "-";
  sink(`job ${cleanText(String(jobId), 64)} accepted (gateway request ${rid})`);
}

/** Writes the line for a job's terminal event: "completed" or the error code. */
export function logJobEnded(jobId: string, event: any): void {
  let outcome = "completed";
  if (event?.type === "error") {
    const code = typeof event?.error?.code === "string" ? cleanText(event.error.code, 40) : "";
    outcome = "error " + (code || "unknown");
  }
  sink(`job ${cleanText(String(jobId), 64)} ended: ${outcome}`);
}
