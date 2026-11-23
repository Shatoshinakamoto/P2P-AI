// src/lib/tracecontext.ts -- W3C trace context for the web app's calls to the gateway (request tracing).
//
// Purpose: the web app's server sends a fresh `traceparent` header (W3C Trace Context level 1) with each chat
// completion it relays to the gateway, and shows the trace id in the job's log lines. A gateway that trusts the web
// app (GATEWAY_TRACING_TRUST_PARENT=true, for a gateway behind this front end) then records the request under that
// trace id, so an operator can go from a chat in the web app to its trace in the viewer (docs/features/request-tracing.md).
// A gateway that does not trust it ignores the header; nothing else changes.
//
// Inputs / outputs: WEB_TRACING_SAMPLE (operator configuration, 0..1, default 1); returns header values only.
// Trust boundary: none crossed inward; the header goes out to the operator-configured gateway only.
//
// Security:
//   - SECURITY: ids come from the CSPRNG (crypto.randomBytes), never Math.random (CWE-330, CWE-338).
//   - SECURITY: the header is built only from those ids and a fixed flag, so no user text can reach it
//     (CWE-113 header injection); no incoming traceparent from a browser is ever copied (a person cannot pick
//     trace ids or force sampling, CWE-345).
//   - SECURITY: a trace id is an opaque random number, not a secret and not personal data; the job log line that
//     shows it holds nothing else new (CWE-532).
//
// Dependencies: node:crypto only.
import { randomBytes } from "node:crypto";

/** One outgoing trace context: the header value and the trace id shown in the job's logs. */
export type TraceContext = { traceparent: string; traceId: string; sampled: boolean };

/**
 * Parses WEB_TRACING_SAMPLE.
 * @param v raw environment value; a number from 0 to 1 (the share of requests marked sampled)
 * @returns the ratio, or 1 when unset or not a number in range (the same default as the volunteer gateway)
 */
export function sampleRatio(v: string | undefined): number {
  if (v === undefined || v.trim() === "") return 1;
  const n = Number(v);
  return Number.isFinite(n) && n >= 0 && n <= 1 ? n : 1;
}

/**
 * Makes a new W3C traceparent for one gateway call.
 * @param ratio share of calls marked sampled (0..1); the gateway keeps this decision only when it trusts the web app
 * @param rand random source (randomBytes; a parameter for tests)
 * @returns the header value `00-<32 hex trace id>-<16 hex span id>-<01|00>` and its parts
 * Security: ids are re-drawn in the (2^-64) case of all zeros, which W3C forbids and the gateway refuses (CWE-20).
 */
export function newTraceContext(ratio: number, rand: (n: number) => Buffer = randomBytes): TraceContext {
  let trace = rand(16);
  while (trace.every((b) => b === 0)) trace = rand(16);
  let span = rand(8);
  while (span.every((b) => b === 0)) span = rand(8);
  // Sampling from the CSPRNG too: a 32-bit draw compared with the ratio (ratio 1 = always, 0 = never).
  const sampled = ratio >= 1 || (ratio > 0 && rand(4).readUInt32BE(0) / 0x1_0000_0000 < ratio);
  const traceId = trace.toString("hex");
  return { traceparent: `00-${traceId}-${span.toString("hex")}-${sampled ? "01" : "00"}`, traceId, sampled };
}
