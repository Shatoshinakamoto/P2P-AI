// Ollama-compatible POST /api/generate.
import { z } from "zod";
import { authed, readBody } from "@/lib/http";
import { startRun } from "@/lib/completion";
import { ollamaResponse } from "@/lib/ollama-compat";
import type { ChatMessage } from "@/lib/types";

const schema = z.object({
  model: z.string().min(1).max(120),
  prompt: z.string().min(1).max(32_000),
  system: z.string().max(8000).optional(),
  stream: z.boolean().default(true),
  options: z.object({ temperature: z.number().min(0).max(2).optional(), num_predict: z.number().int().min(1).max(8192).optional() }).passthrough().optional(),
}).passthrough();

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  const messages: ChatMessage[] = [...(b.system ? [{ role: "system" as const, content: b.system }] : []), { role: "user", content: b.prompt }];
  const events = startRun(ctx, { model: b.model, messages, temperature: b.options?.temperature, maxTokens: b.options?.num_predict, signal: req.signal }, { source: "ollama" });
  return ollamaResponse(events, b.model, "generate", b.stream);
});
