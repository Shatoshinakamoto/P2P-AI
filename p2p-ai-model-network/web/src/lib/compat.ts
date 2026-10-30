// Shared request schemas/adapters for the OpenAI- and Ollama-compatible API surfaces.
// Tool calls are CLIENT-EXECUTED: the gateway only forwards tool definitions and returns tool_calls;
// contributor peers and the gateway never execute tools (see docs/AGENTS.md).
import { z } from "zod";
import type { ChatMessage, ToolDef } from "./types";

const textContent = z.union([
  z.string(),
  z.array(z.object({ type: z.string(), text: z.string().optional() }).passthrough()),
  z.null(),
]);

const flatten = (c: z.infer<typeof textContent>) =>
  typeof c === "string" ? c : Array.isArray(c) ? c.map((p) => p.text ?? "").join("") : "";

export const toolDefSchema = z.object({
  type: z.literal("function"),
  function: z.object({ name: z.string().min(1).max(64), description: z.string().max(2000).optional(), parameters: z.record(z.string(), z.unknown()).optional() }),
});

const toolCallSchema = z.object({
  id: z.string().max(64).default(() => `call_${Math.random().toString(36).slice(2, 10)}`),
  type: z.literal("function").default("function"),
  function: z.object({ name: z.string(), arguments: z.union([z.string(), z.record(z.string(), z.unknown())]) }),
});

export const messageSchema = z.object({
  role: z.enum(["system", "user", "assistant", "tool", "developer"]),
  content: textContent.optional(),
  tool_calls: z.array(toolCallSchema).max(32).optional(),
  tool_call_id: z.string().max(64).optional(),
  name: z.string().max(64).optional(),
});

export function toChatMessages(list: z.infer<typeof messageSchema>[]): ChatMessage[] {
  return list.map((m) => ({
    role: m.role === "developer" ? "system" : m.role,
    content: flatten(m.content ?? null),
    ...(m.tool_calls ? { tool_calls: m.tool_calls.map((t) => ({ id: t.id, type: "function" as const, function: { name: t.function.name, arguments: typeof t.function.arguments === "string" ? t.function.arguments : JSON.stringify(t.function.arguments) } })) } : {}),
    ...(m.tool_call_id ? { tool_call_id: m.tool_call_id } : {}),
    ...(m.name ? { name: m.name } : {}),
  }));
}

export const toolChoiceSchema = z.union([
  z.enum(["auto", "none", "required"]),
  z.object({ type: z.literal("function"), function: z.object({ name: z.string() }) }),
]);

export function normToolChoice(tc: z.infer<typeof toolChoiceSchema> | undefined) {
  if (!tc) return undefined;
  return typeof tc === "string" ? tc : { name: tc.function.name };
}

export type { ToolDef };
