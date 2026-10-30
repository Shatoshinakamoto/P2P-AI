// Shared NDJSON streaming for Ollama-compatible /api/chat and /api/generate.
import { ApiError } from "./errors";
import type { StreamEvent } from "./types";

type Shape = "chat" | "generate";

export async function ollamaResponse(events: AsyncGenerator<StreamEvent>, model: string, shape: Shape, stream: boolean): Promise<Response> {
  const base = (done: boolean) => ({ model, created_at: new Date().toISOString(), done });
  const piece = (text: string, calls?: { function: { name: string; arguments: unknown } }[]) =>
    shape === "chat" ? { ...base(false), message: { role: "assistant", content: text, ...(calls ? { tool_calls: calls } : {}) } } : { ...base(false), response: text };
  const toOllamaCalls = (c: { function: { name: string; arguments: string } }[]) =>
    c.map((t) => ({ function: { name: t.function.name, arguments: (() => { try { return JSON.parse(t.function.arguments); } catch { return {}; } })() } }));
  const final = (ev: Extract<StreamEvent, { type: "done" }>) => ({
    ...base(true), ...(shape === "chat" ? { message: { role: "assistant", content: "" } } : { response: "" }), done_reason: "stop",
    total_duration: ev.stats.durationMs * 1e6, prompt_eval_count: ev.stats.usage.prompt_tokens, eval_count: ev.stats.usage.completion_tokens,
  });

  if (!stream) {
    let text = "";
    let calls: ReturnType<typeof toOllamaCalls> | undefined;
    let last: Extract<StreamEvent, { type: "done" }> | null = null;
    for await (const ev of events) {
      if (ev.type === "token") text += ev.text;
      if (ev.type === "tool_calls") calls = [...(calls ?? []), ...toOllamaCalls(ev.tool_calls)];
      if (ev.type === "done") last = ev;
    }
    const f = last ? final(last) : base(true);
    const out = shape === "chat" ? { ...f, message: { role: "assistant", content: text, ...(calls ? { tool_calls: calls } : {}) } } : { ...f, response: text };
    return new Response(JSON.stringify(out), { headers: { "Content-Type": "application/json", "Cache-Control": "no-store" } });
  }

  const enc = new TextEncoder();
  const body = new ReadableStream({
    async start(c) {
      const send = (o: unknown) => c.enqueue(enc.encode(JSON.stringify(o) + "\n"));
      try {
        for await (const ev of events) {
          if (ev.type === "token") send(piece(ev.text));
          else if (ev.type === "tool_calls") send(piece("", toOllamaCalls(ev.tool_calls)));
          else if (ev.type === "done") send(final(ev));
        }
      } catch (e) {
        send({ error: e instanceof ApiError ? e.message : "stream failed" });
      } finally { try { c.close(); } catch { /* closed */ } }
    },
    cancel() { void events.return(undefined); },
  });
  return new Response(body, { headers: { "Content-Type": "application/x-ndjson", "Cache-Control": "no-store" } });
}
