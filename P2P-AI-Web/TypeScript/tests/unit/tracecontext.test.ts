// Tests for the web app's outgoing trace context (src/lib/tracecontext.ts): the header is a strict W3C traceparent
// (version 00, lower-case hex, non-zero ids) that the Go gateway's parser accepts, ids are fresh per call, the
// sampled flag follows WEB_TRACING_SAMPLE, and bad settings fall back to the default.
import { describe, expect, it } from "vitest";
import { newTraceContext, sampleRatio } from "@/lib/tracecontext";

// The same strict form the gateway checks (tracing.go parseTraceparent).
const W3C = /^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$/;

describe("newTraceContext", () => {
  it("builds a strict traceparent with fresh ids", () => {
    const a = newTraceContext(1);
    const b = newTraceContext(1);
    expect(a.traceparent).toMatch(W3C);
    expect(a.traceparent.split("-")[1]).toBe(a.traceId);
    expect(a.traceparent.endsWith("-01")).toBe(true);
    expect(a.sampled).toBe(true);
    expect(a.traceId).not.toBe(b.traceId);
  });

  it("marks nothing sampled at ratio 0 and follows the ratio in between", () => {
    expect(newTraceContext(0).traceparent.endsWith("-00")).toBe(true);
    // A fixed random source: draw 0x40000000 / 2^32 = 0.25.
    const fixed = (n: number) => (n === 4 ? Buffer.from([0x40, 0, 0, 0]) : Buffer.alloc(n, 7));
    expect(newTraceContext(0.5, fixed).sampled).toBe(true);
    expect(newTraceContext(0.2, fixed).sampled).toBe(false);
  });

  it("never sends all-zero ids (W3C forbids them; the gateway refuses them)", () => {
    let calls = 0;
    const zerosFirst = (n: number) => (calls++ < 2 ? Buffer.alloc(n, 0) : Buffer.alloc(n, 1));
    const c = newTraceContext(1, zerosFirst);
    expect(c.traceparent).toMatch(W3C);
    expect(c.traceId).not.toBe("0".repeat(32));
    expect(c.traceparent.split("-")[2]).not.toBe("0".repeat(16));
  });
});

describe("sampleRatio", () => {
  it("accepts 0..1 and defaults to 1 otherwise", () => {
    expect(sampleRatio(undefined)).toBe(1);
    expect(sampleRatio("")).toBe(1);
    expect(sampleRatio("0")).toBe(0);
    expect(sampleRatio("0.25")).toBe(0.25);
    expect(sampleRatio("1")).toBe(1);
    for (const bad of ["-0.1", "1.5", "abc", "NaN", "Infinity"]) expect(sampleRatio(bad)).toBe(1);
  });
});
