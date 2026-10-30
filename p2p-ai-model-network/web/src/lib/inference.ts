// Adapter to a real Ollama server. Enabled when OLLAMA_URL is set.
export function ollamaBaseUrl(): string | null {
  const url = process.env.OLLAMA_URL?.trim();
  return url ? url.replace(/\/+$/, "") : null;
}

export async function ollamaGenerate(opts: { model: string; prompt: string; numPredict?: number; signal?: AbortSignal }): Promise<string> {
  const base = ollamaBaseUrl();
  if (!base) throw new Error("OLLAMA_URL is not configured");
  const res = await fetch(`${base}/api/generate`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ model: opts.model, prompt: opts.prompt, stream: false, options: { num_predict: opts.numPredict ?? 256, temperature: 0.2 } }), signal: opts.signal });
  if (!res.ok) throw new Error(`ollama generate failed (${res.status})`);
  const data = (await res.json()) as { response?: string };
  return data.response ?? "";
}

export async function* ollamaChatStream(opts: { model: string; messages: { role: "system" | "user" | "assistant"; content: string }[]; signal?: AbortSignal }): AsyncGenerator<string> {
  const base = ollamaBaseUrl();
  if (!base) throw new Error("OLLAMA_URL is not configured");
  const res = await fetch(`${base}/api/chat`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ model: opts.model, messages: opts.messages, stream: true }), signal: opts.signal });
  if (!res.ok || !res.body) throw new Error(`ollama chat failed (${res.status})`);
  const reader = res.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) { const { value, done } = await reader.read(); if (done) break; buffer += decoder.decode(value, { stream: true }); let newline = buffer.indexOf("\n"); while (newline !== -1) { const line = buffer.slice(0, newline).trim(); buffer = buffer.slice(newline + 1); if (line) { const obj = JSON.parse(line) as { message?: { content?: string }; error?: string }; if (obj.error) throw new Error(obj.error); if (obj.message?.content) yield obj.message.content; } newline = buffer.indexOf("\n"); } }
}
