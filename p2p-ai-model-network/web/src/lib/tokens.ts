// Token accounting using the same metrics LLM providers bill on (prompt/completion/total tokens).
// Providers (Ollama prompt_eval_count/eval_count, OpenAI usage) report exact counts; when a backend does
// not, we estimate with the common ~4 chars/token heuristic (OpenAI guidance) plus per-message overhead.
import type { ChatMessage, Usage } from "./types";

export const estimateTokens = (text: string) => (text ? Math.ceil(text.length / 4) : 0);

export function estimatePromptTokens(messages: ChatMessage[]): number {
  // +4 tokens per message for role/format framing, +3 priming (OpenAI cookbook convention).
  return messages.reduce((n, m) => n + 4 + estimateTokens(m.content) + (m.tool_calls ? estimateTokens(JSON.stringify(m.tool_calls)) : 0), 3);
}

export const makeUsage = (prompt: number, completion: number): Usage => ({
  prompt_tokens: prompt,
  completion_tokens: completion,
  total_tokens: prompt + completion,
});

/** Weighted tokens used for caps: output tokens cost more compute, so the weight is admin-configurable. */
export const weightedTokens = (u: Usage, completionWeight: number) =>
  Math.ceil(u.prompt_tokens + u.completion_tokens * completionWeight);
