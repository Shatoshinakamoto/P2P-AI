// Ollama-compatible POST /api/chat (NDJSON streaming by default, like Ollama; tools are client-executed).
import { z } from "zod";
import { authed, readBody } from "@/lib/http";
import { startRun } from "@/lib/completion";
import { messageSchema, toChatMessages, toolDefSchema } from "@/lib/compat";
import { ollamaResponse } from "@/lib/ollama-compat";

const schema = z.object({
  model: z.string().min(1).max(120),
  messages: z.array(messageSchema).min(1).max(200),
  stream: z.boolean().default(true),
  tools: z.array(toolDefSchema).max(64).optional(),
  options: z.object({ temperature: z.number().min(0).max(2).optional(), num_predict: z.number().int().min(1).max(8192).optional() }).passthrough().optional(),
}).passthrough();

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  const events = startRun(ctx, { model: b.model, messages: toChatMessages(b.messages), tools: b.tools, temperature: b.options?.temperature, maxTokens: b.options?.num_predict, signal: req.signal }, { source: "ollama" });
  return ollamaResponse(events, b.model, "chat", b.stream);
});
