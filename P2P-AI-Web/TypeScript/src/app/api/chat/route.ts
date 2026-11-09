// Ollama-compatible POST /api/chat (NDJSON streaming by default, like Ollama; tools are client-executed).
// Optional project (R-030): X-P2P-Project header or `p2p_project` body field (src/lib/projects.ts).
import { z } from "zod";
import { authed, readBody } from "@/lib/http";
import { startRun } from "@/lib/completion";
import { messageSchema, toChatMessages, toolDefSchema } from "@/lib/compat";
import { ollamaResponse } from "@/lib/ollama-compat";
import { applyProject, projectBodyField, resolveProject } from "@/lib/projects";

const schema = z.object({
  model: z.string().min(1).max(120),
  messages: z.array(messageSchema).min(1).max(200),
  stream: z.boolean().default(true),
  tools: z.array(toolDefSchema).max(64).optional(),
  options: z.object({ temperature: z.number().min(0).max(2).optional(), num_predict: z.number().int().min(1).max(8192).optional() }).passthrough().optional(),
  p2p_project: projectBodyField,
}).passthrough();

export const POST = authed(async (req, ctx) => {
  const b = await readBody(req, schema);
  // SECURITY: owner-scoped project lookup; another user's project id answers 404 (BOLA, CWE-639).
  const project = resolveProject(req, ctx.id, b.p2p_project);
  const events = startRun(ctx, applyProject(project, { model: b.model, messages: toChatMessages(b.messages), tools: b.tools, temperature: b.options?.temperature, maxTokens: b.options?.num_predict, signal: req.signal }), { source: "ollama", projectId: project?.id ?? null });
  return ollamaResponse(events, b.model, "chat", b.stream);
});
