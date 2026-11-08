// OpenAI-compatible /v1/chat/completions (stream + non-stream, tools, usage block).
// Optional project (R-030): X-P2P-Project header or `p2p_project` body field selects one of the caller's projects;
// its instructions, temperature and max tokens apply (src/lib/projects.ts, docs/features/project-instructions.md).
import { z } from "zod";
import { authed, json, readBody } from "@/lib/http";
import { startRun } from "@/lib/completion";
import { messageSchema, normToolChoice, toChatMessages, toolChoiceSchema, toolDefSchema } from "@/lib/compat";
import { ApiError } from "@/lib/errors";
import { getLimits } from "@/lib/usage";
import { applyProject, projectBodyField, resolveProject } from "@/lib/projects";
import type { ToolCall, Usage } from "@/lib/types";

const schema = z.object({
  model: z.string().min(1).max(120),
  messages: z.array(messageSchema).min(1).max(200),
  stream: z.boolean().default(false),
  temperature: z.number().min(0).max(2).optional(),
  max_tokens: z.number().int().min(1).max(8192).optional(),
  max_completion_tokens: z.number().int().min(1).max(8192).optional(),
  tools: z.array(toolDefSchema).max(64).optional(),
  tool_choice: toolChoiceSchema.optional(),
  stream_options: z.object({ include_usage: z.boolean().optional() }).optional(),
  p2p_project: projectBodyField,
}).passthrough();

const usageHeaders = (userId: string) => {
  const l = getLimits(userId);
  return l.monthlyTokenCap === null ? ({} as Record<string, string>) : { "X-Usage-Monthly-Remaining": String(Math.max(0, l.monthlyTokenCap - l.monthlyTokensUsed)) };
};

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  // SECURITY: owner-scoped project lookup; another user's project id answers 404 (BOLA, CWE-639).
  const project = resolveProject(req, ctx.id, b.p2p_project);
  const events = startRun(ctx, applyProject(project, {
    model: b.model, messages: toChatMessages(b.messages), tools: b.tools, toolChoice: normToolChoice(b.tool_choice),
    temperature: b.temperature, maxTokens: b.max_completion_tokens ?? b.max_tokens, signal: req.signal,
  }), { source: "openai", projectId: project?.id ?? null });
  const id = `chatcmpl-${crypto.randomUUID().slice(0, 12)}`;
  const created = Math.floor(Date.now() / 1000);
  const mk = (delta: object, finish: string | null, extra: object = {}) => ({ id, object: "chat.completion.chunk", created, model: b.model, choices: [{ index: 0, delta, finish_reason: finish }], ...extra });

  if (b.stream) {
    const enc = new TextEncoder();
    const body = new ReadableStream({
      async start(c) {
        const send = (o: unknown) => c.enqueue(enc.encode(`data: ${typeof o === "string" ? o : JSON.stringify(o)}\n\n`));
        let sawTools = false;
        try {
          send(mk({ role: "assistant", content: "" }, null));
          for await (const ev of events) {
            if (ev.type === "token") send(mk({ content: ev.text }, null));
            else if (ev.type === "tool_calls") { sawTools = true; send(mk({ tool_calls: ev.tool_calls.map((t, i) => ({ index: i, ...t })) }, null)); }
            else if (ev.type === "done") {
              send(mk({}, sawTools ? "tool_calls" : "stop"));
              if (b.stream_options?.include_usage) send({ id, object: "chat.completion.chunk", created, model: b.model, choices: [], usage: ev.stats.usage });
            }
          }
          send("[DONE]");
        } catch (e) {
          send({ error: { message: e instanceof ApiError ? e.message : "stream failed", code: "stream_error" } });
        } finally { try { c.close(); } catch { /* closed */ } }
      },
      cancel() { void events.return(undefined); },
    });
    return new Response(body, { headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-store", ...usageHeaders(ctx.id) } });
  }

  let content = "";
  let tool_calls: ToolCall[] = [];
  let usage: Usage = { prompt_tokens: 0, completion_tokens: 0, total_tokens: 0 };
  for await (const ev of events) {
    if (ev.type === "token") content += ev.text;
    if (ev.type === "tool_calls") tool_calls = tool_calls.concat(ev.tool_calls);
    if (ev.type === "done") usage = ev.stats.usage;
  }
  const message = tool_calls.length ? { role: "assistant", content: null, tool_calls } : { role: "assistant", content };
  return json({ id, object: "chat.completion", created, model: b.model, choices: [{ index: 0, message, finish_reason: tool_calls.length ? "tool_calls" : "stop" }], usage }, 200, usageHeaders(ctx.id));
});
