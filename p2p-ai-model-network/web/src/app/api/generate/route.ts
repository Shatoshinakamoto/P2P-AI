// Ollama-compatible POST /api/generate.
// Optional project (R-030): X-P2P-Project header or `p2p_project` body field; the project's instructions come
// before the request's own `system` text (src/lib/projects.ts).
import { z } from "zod";
import { authed, readBody } from "@/lib/http";
import { startRun } from "@/lib/completion";
import { ollamaResponse } from "@/lib/ollama-compat";
import type { ChatMessage } from "@/lib/types";
import { applyProject, projectBodyField, resolveProject } from "@/lib/projects";

const schema = z.object({
  model: z.string().min(1).max(120),
  prompt: z.string().min(1).max(32_000),
  system: z.string().max(8000).optional(),
  stream: z.boolean().default(true),
  options: z.object({ temperature: z.number().min(0).max(2).optional(), num_predict: z.number().int().min(1).max(8192).optional() }).passthrough().optional(),
  p2p_project: projectBodyField,
}).passthrough();

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  const messages: ChatMessage[] = [...(b.system ? [{ role: "system" as const, content: b.system }] : []), { role: "user", content: b.prompt }];
  // SECURITY: owner-scoped project lookup; another user's project id answers 404 (BOLA, CWE-639).
  const project = resolveProject(req, ctx.id, b.p2p_project);
  const events = startRun(ctx, applyProject(project, { model: b.model, messages, temperature: b.options?.temperature, maxTokens: b.options?.num_predict, signal: req.signal }), { source: "ollama", projectId: project?.id ?? null });
  return ollamaResponse(events, b.model, "generate", b.stream);
});
