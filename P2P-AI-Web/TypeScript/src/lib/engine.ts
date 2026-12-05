// Inference pipeline: the 4-cluster ladder with compression, stage progress and ETA.
//
//   validate -> compress -> route -> map (CPU edge + GPU shards, parallel)
//            -> climb (compressed digests ascend to the Apex cluster)
//            -> distributed (4th pooled cluster: frontier models / long context)
//            -> compose (final answer streams from the Apex/serving peer)
//
// Backends: "ollama" (real tokens from a local/gateway Ollama) or "simulated" (deterministic demo text).
// The ladder bookkeeping (placement, shard digests, real zstd/brotli compression bytes) is computed in both modes;
// in ollama mode the final compose step is executed by the configured Ollama server (see docs/ARCHITECTURE.md).
import { createHash, randomUUID } from "node:crypto";
import { config } from "./config";
import { all, getSettings, numSetting } from "./db";
import { ApiError } from "./errors";
import { COMPRESSION_FORMAT, compressPayload, savingsPct } from "./compression";
import { estimatePromptTokens, estimateTokens, makeUsage } from "./tokens";
import { listClusters, listPeers, listModels, type ModelRow } from "./network";
import { isServing } from "./scoring";
import { gatewayEnabled, gatewayRun } from "./gateway";
import type { ChatMessage, PipelineStage, PipelineStats, StreamEvent, ToolCall, ToolDef, Usage } from "./types";

export type RunInput = {
  model: string;
  messages: ChatMessage[];
  tools?: ToolDef[];
  toolChoice?: "auto" | "none" | "required" | { name: string };
  temperature?: number;
  maxTokens?: number;
  // The project's licence block (LIC-9). Sent to the gateway, which enforces it fail-closed; the built-in
  // engine has no licence data for its models and does not apply it (docs/features/licence-routing.md).
  licence?: import("./licence").LicenceBlock;
  signal?: AbortSignal;
  // Authenticated web user the run is for (completion.ts). Gateway mode uses it to pick the user's own
  // gateway key (gateway-credentials.ts). Never taken from request bodies.
  userId?: string;
};

type PeerView = ReturnType<typeof listPeers>[number];
export type Plan = {
  model: ModelRow;
  synthesizer: PeerView | null;
  edge: PeerView[];
  gpu: PeerView[];
  distributed: PeerView[];
  useDistributed: boolean;
  clusters: string[];
};

const sleep = (ms: number, signal?: AbortSignal) =>
  new Promise<void>((resolve) => {
    if (ms <= 0 || signal?.aborted) return resolve();
    const t = setTimeout(resolve, ms);
    signal?.addEventListener("abort", () => { clearTimeout(t); resolve(); }, { once: true });
  });

export function findModel(tag: string): ModelRow {
  const m = listModels().find((x) => x.tag === tag || x.tag === `${tag}:latest` || x.name === tag);
  if (!m) throw new ApiError(404, `Model '${tag}' not found`, "model_not_found");
  return m;
}

/** Builds the route plan; throws 503 if no serving capacity exists for the model. */
export function planRoute(modelTag: string, promptTokens: number): Plan {
  const model = findModel(modelTag);
  const clusters = listClusters();
  const idOf = (tier: string) => clusters.find((c) => c.tier === tier)?.id;
  const peers = listPeers().filter((p) => isServing(p.status));
  const byLoad = (a: PeerView, b: PeerView) => a.load_pct - b.load_pct;
  const inCluster = (tier: string) => peers.filter((p) => p.cluster_id === idOf(tier)).sort(byLoad);
  const serves = (p: PeerView) => p.models.some((m) => m.tag === model.tag);

  const hosts = peers.filter(serves).sort((a, b) => b.vram_gb - a.vram_gb || a.load_pct - b.load_pct);
  const dist = inCluster("distributed");
  const needsPool = model.tier === "frontier" || promptTokens > 6000;
  const canPool = dist.length >= 2;
  const synthesizer = hosts[0] ?? null;
  if (!synthesizer && !(canPool && model.tier === "frontier")) {
    throw new ApiError(503, `No online peer is currently serving ${model.tag}. An admin can assign it to a peer.`, "no_capacity", { "Retry-After": "10" });
  }
  const useDistributed = canPool && (needsPool || !synthesizer);
  const edge = inCluster("cpu_edge").slice(0, 2);
  const gpu = inCluster("gpu_standard").slice(0, 3);
  const used = new Set<string>();
  const add = (tier: string, list: PeerView[]) => list.length && used.add(clusters.find((c) => c.tier === tier)!.name);
  add("cpu_edge", edge);
  add("gpu_standard", gpu);
  if (synthesizer?.cluster_id) used.add(clusters.find((c) => c.id === synthesizer.cluster_id)?.name ?? "");
  if (useDistributed) add("distributed", dist.slice(0, 6));
  return { model, synthesizer, edge, gpu, distributed: dist.slice(0, 6), useDistributed, clusters: [...used].filter(Boolean) };
}

let ollamaProbe: { at: number; ok: boolean } | null = null;
async function ollamaUp(): Promise<boolean> {
  if (!config.ollamaUrl || config.engineMode === "simulated") return false;
  if (config.engineMode === "ollama") return true;
  if (ollamaProbe && Date.now() - ollamaProbe.at < 15_000) return ollamaProbe.ok;
  let ok = false;
  try {
    ok = (await fetch(`${config.ollamaUrl}/api/tags`, { signal: AbortSignal.timeout(1500) })).ok;
  } catch { /* unreachable */ }
  ollamaProbe = { at: Date.now(), ok };
  return ok;
}

function lastUserText(messages: ChatMessage[]) {
  for (let i = messages.length - 1; i >= 0; i--) if (messages[i].role === "user") return messages[i].content;
  return "";
}

function chunk(text: string, n: number): string[] {
  const size = Math.max(1, Math.ceil(text.length / n));
  const out: string[] = [];
  for (let i = 0; i < text.length; i += size) out.push(text.slice(i, i + size));
  return out.length ? out : [""];
}

function simulatedAnswer(input: RunInput, plan: Plan): string {
  const q = lastUserText(input.messages).replace(/\s+/g, " ").trim();
  const sys = input.messages.find((m) => m.role === "system");
  const ladder = plan.clusters.join(" -> ") || "local";
  const lines = [
    `**Simulation mode** - no real model ran. The ladder below is real routing and compression; connect an Ollama server (OLLAMA_URL) to get real tokens.`,
    "",
    `You asked: "${q.length > 160 ? q.slice(0, 157) + "..." : q}"`,
    sys ? `Project instructions in effect: "${sys.content.slice(0, 120)}${sys.content.length > 120 ? "..." : ""}"` : "",
    "",
    `Your request was sharded across ${plan.edge.length + plan.gpu.length} lower-cluster peers, compressed with ${COMPRESSION_FORMAT}, and climbed to ${plan.synthesizer?.name ?? "the distributed cluster"} running ${plan.model.tag}.`,
    `Path: ${ladder}.`,
  ];
  return lines.filter((l, i) => l || lines[i - 1]).join("\n");
}

function simulatedToolCall(input: RunInput): ToolCall | null {
  if (!input.tools?.length || input.messages[input.messages.length - 1]?.role === "tool") return null;
  const tc = input.toolChoice;
  if (!tc || tc === "auto" || tc === "none") return null;
  const def = typeof tc === "object" ? input.tools.find((t) => t.function.name === tc.name) : input.tools[0];
  if (!def) return null;
  const props = (def.function.parameters?.properties ?? {}) as Record<string, { type?: string }>;
  const args: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(props)) args[k] = v.type === "number" || v.type === "integer" ? 0 : v.type === "boolean" ? false : lastUserText(input.messages).slice(0, 80);
  return { id: `call_${randomUUID().slice(0, 8)}`, type: "function", function: { name: def.function.name, arguments: JSON.stringify(args) } };
}

export async function* runPipeline(input: RunInput): AsyncGenerator<StreamEvent> {
  if (gatewayEnabled()) { yield* gatewayRun(input); return; }
  const started = Date.now();
  const speed = config.simSpeed;
  const promptTokens = estimatePromptTokens(input.messages);
  const plan = planRoute(input.model, promptTokens);
  const useOllama = await ollamaUp();
  const mode = useOllama ? "ollama" : "simulated";
  const jobId = `job_${randomUUID().slice(0, 12)}`;
  const stageMs: Partial<Record<PipelineStage, number>> = {};
  yield { type: "job", jobId, mode };

  const tps = Math.max(5, plan.synthesizer ? Math.round(40 + 3000 / Math.max(plan.model.params_b, 1) / 2) : 6);
  const expectedOut = Math.min(input.maxTokens ?? 512, 220);
  const base: [PipelineStage, number, boolean][] = [
    ["validate", 80, true], ["compress", 110, true], ["route", 120, true], ["map", 380, plan.edge.length + plan.gpu.length > 0],
    ["climb", 260, plan.edge.length + plan.gpu.length > 0], ["distributed", 420, plan.useDistributed], ["compose", (expectedOut / tps) * 1000, true],
  ];
  const active = base.filter((b) => b[2]);
  const total = active.reduce((n, b) => n + b[1], 0);
  let doneMs = 0;
  const progressAt = (stage: PipelineStage) => {
    const before = active.slice(0, active.findIndex((b) => b[0] === stage)).reduce((n, b) => n + b[1], 0);
    return Math.min(99, Math.round((before / total) * 100));
  };
  const status = (stage: PipelineStage, message: string, logs: string[]): StreamEvent => ({
    type: "status", stage, progress: progressAt(stage), message, etaMs: Math.max(0, Math.round((total - doneMs) / speed)), logs,
  });
  const step = async (stage: PipelineStage, ms: number) => {
    const t0 = Date.now();
    if (!useOllama || stage !== "compose") await sleep(ms / speed, input.signal);
    doneMs += ms;
    stageMs[stage] = Date.now() - t0;
  };

  yield status("validate", "Validating request and checking quota", [`model ${plan.model.tag} (${plan.model.tier}), ~${promptTokens} prompt tokens`]);
  await step("validate", 80);

  const text = input.messages.map((m) => m.content).join("\n");
  const shardCount = Math.max(1, Math.min(plan.edge.length + plan.gpu.length, 5));
  const shardPeers = [...plan.edge, ...plan.gpu].slice(0, shardCount);
  const digests = chunk(text, shardCount).map((c, i) => ({
    shard: i, peer: shardPeers[i]?.name ?? "local", sha256: createHash("sha256").update(c).digest("hex"),
    tokens: estimateTokens(c), head: c.slice(0, 200), keywords: [...new Set(c.toLowerCase().match(/[a-z]{5,}/g) ?? [])].slice(0, 24),
  }));
  const reqPayload = compressPayload({ messages: input.messages, tools: input.tools ?? [] });
  const digestPayload = compressPayload(digests);
  const raw = reqPayload.rawBytes + digestPayload.rawBytes;
  const comp = reqPayload.compressedBytes + digestPayload.compressedBytes;
  yield status("compress", `Compressing payloads (${COMPRESSION_FORMAT})`, [`request ${reqPayload.rawBytes} B -> ${reqPayload.compressedBytes} B`, `digests ${digestPayload.rawBytes} B -> ${digestPayload.compressedBytes} B`]);
  await step("compress", 110);

  yield status("route", "Routing across clusters", [`ladder: ${plan.clusters.join(" -> ") || "n/a"}`, `synthesizer: ${plan.synthesizer?.name ?? "distributed pool"}`]);
  await step("route", 120);

  if (shardPeers.length) {
    yield status("map", `Mapping ${shardCount} shard(s) in parallel`, shardPeers.map((p, i) => `shard ${i + 1} -> ${p.name} [${p.models[0]?.tag ?? "cpu"}]`));
    await step("map", 380);
    yield status("climb", "Climbing digests to the Apex cluster", [`${digests.length} digest(s), ${digestPayload.compressedBytes} B on the wire`]);
    await step("climb", 260);
  }
  if (plan.useDistributed) {
    yield status("distributed", `Pipeline across ${plan.distributed.length} pooled peers`, plan.distributed.map((p, i) => `stage ${i + 1}/${plan.distributed.length} -> ${p.name}`));
    await step("distributed", 420);
  }
  yield status("compose", "Composing final answer", [`streaming from ${plan.synthesizer?.name ?? "distributed pool"} (${plan.model.tag})`]);

  let output = "";
  let usage: Usage | null = null;
  const t0 = Date.now();
  if (useOllama) {
    const res = await fetch(`${config.ollamaUrl}/api/chat`, {
      method: "POST",
      headers: { "content-type": "application/json" },
      signal: input.signal,
      body: JSON.stringify({
        model: plan.model.tag, stream: true,
        messages: input.messages.map((m) => ({ role: m.role, content: m.content, ...(m.tool_calls ? { tool_calls: m.tool_calls.map((t) => ({ function: { name: t.function.name, arguments: safeParse(t.function.arguments) } })) } : {}) })),
        ...(input.tools?.length && input.toolChoice !== "none" ? { tools: input.tools } : {}),
        options: { ...(input.temperature !== undefined ? { temperature: input.temperature } : {}), ...(input.maxTokens ? { num_predict: input.maxTokens } : {}) },
      }),
    });
    if (!res.ok || !res.body) throw new ApiError(502, `Ollama returned ${res.status}`, "backend_error");
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = "";
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let nl: number;
      while ((nl = buf.indexOf("\n")) >= 0) {
        const line = buf.slice(0, nl).trim();
        buf = buf.slice(nl + 1);
        if (!line) continue;
        const j = JSON.parse(line) as { message?: { content?: string; tool_calls?: { function: { name: string; arguments: unknown } }[] }; done?: boolean; prompt_eval_count?: number; eval_count?: number };
        if (j.message?.content) { output += j.message.content; yield { type: "token", text: j.message.content }; }
        if (j.message?.tool_calls?.length) {
          yield { type: "tool_calls", tool_calls: j.message.tool_calls.map((t) => ({ id: `call_${randomUUID().slice(0, 8)}`, type: "function" as const, function: { name: t.function.name, arguments: typeof t.function.arguments === "string" ? t.function.arguments : JSON.stringify(t.function.arguments) } })) };
        }
        if (j.done) usage = makeUsage(j.prompt_eval_count ?? promptTokens, j.eval_count ?? estimateTokens(output));
      }
    }
  } else {
    const call = simulatedToolCall(input);
    if (call) {
      yield { type: "tool_calls", tool_calls: [call] };
      usage = makeUsage(promptTokens, estimateTokens(call.function.arguments) + 8);
    } else {
      const words = simulatedAnswer(input, plan).split(/(\s+)/);
      const limit = input.maxTokens ?? 1024;
      let emitted = 0;
      for (const w of words) {
        if (input.signal?.aborted || emitted >= limit * 4) break;
        output += w;
        emitted += w.length;
        yield { type: "token", text: w };
        if (w.trim()) await sleep(Math.min(40, 1000 / tps) / speed, input.signal);
      }
      usage = makeUsage(promptTokens, estimateTokens(output));
    }
  }
  stageMs.compose = Date.now() - t0;
  const final = usage ?? makeUsage(promptTokens, estimateTokens(output));
  const durationMs = Date.now() - started;
  const stats: PipelineStats = {
    mode, model: plan.model.tag, durationMs, usage: final,
    tokensPerSec: Math.round((final.completion_tokens / Math.max(Date.now() - t0, 1)) * 1000),
    clusters: plan.clusters, peers: shardPeers.length + (plan.synthesizer ? 1 : 0) + (plan.useDistributed ? plan.distributed.length : 0),
    shards: shardCount, rawBytes: raw, compressedBytes: comp, compressionFormat: COMPRESSION_FORMAT, savingsPct: savingsPct(raw, comp), stageMs,
  };
  yield { type: "done", stats };
}

function safeParse(s: string): unknown {
  try { return JSON.parse(s); } catch { return {}; }
}

export function servingModelTags(): string[] {
  const rows = all<{ tag: string }>("SELECT DISTINCT m.tag FROM peer_models pm JOIN models m ON m.id=pm.model_id JOIN peers p ON p.id=pm.peer_id WHERE p.admin_status='active'");
  const tags = new Set(rows.map((r) => r.tag));
  // Frontier models are served by the pooled cluster even though no single peer hosts them.
  for (const m of listModels()) if (m.tier === "frontier" && numSetting(getSettings(), "max_clusters_per_request") >= 4) tags.add(m.tag);
  return [...tags];
}
