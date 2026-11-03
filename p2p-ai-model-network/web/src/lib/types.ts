// Shared domain types (server + client safe; no Node imports here).

export const MAX_MODELS_PER_PEER = 2;

export type Role = "user" | "admin";
export type PeerKind = "gpu" | "cpu";
export type Tier = "edge" | "standard" | "heavy" | "frontier";
export type ClusterTier = "cpu_edge" | "gpu_standard" | "apex" | "distributed";
export type PeerStatus = "online" | "degraded" | "offline" | "maintenance" | "disabled" | "pending";

export type ToolCall = { id: string; type: "function"; function: { name: string; arguments: string } };
export type ChatMessage = {
  role: "system" | "user" | "assistant" | "tool";
  content: string;
  tool_calls?: ToolCall[];
  tool_call_id?: string;
  name?: string;
};
export type ToolDef = { type: "function"; function: { name: string; description?: string; parameters?: Record<string, unknown> } };

export type Usage = { prompt_tokens: number; completion_tokens: number; total_tokens: number };

export type PipelineStage = "validate" | "compress" | "route" | "map" | "climb" | "distributed" | "compose";
export const STAGE_ORDER: PipelineStage[] = ["validate", "compress", "route", "map", "climb", "distributed", "compose"];

export type PipelineStats = {
  mode: "simulated" | "ollama" | "gateway";
  model: string;
  durationMs: number;
  usage: Usage;
  tokensPerSec: number;
  clusters: string[];
  peers: number;
  shards: number;
  rawBytes: number;
  compressedBytes: number;
  compressionFormat: string;
  savingsPct: number;
  stageMs: Partial<Record<PipelineStage, number>>;
};

export type StreamEvent =
  | { type: "job"; jobId: string; mode: "simulated" | "ollama" | "gateway" }
  | { type: "status"; stage: PipelineStage; progress: number; message: string; etaMs: number; logs: string[] }
  | { type: "token"; text: string }
  | { type: "tool_calls"; tool_calls: ToolCall[] }
  | { type: "done"; stats: PipelineStats; conversationId?: string; messageId?: string; limits?: LimitsView }
  | { type: "error"; message: string };

export type LimitsView = {
  unlimited: boolean;
  monthlyTokenCap: number | null;
  monthlyTokensUsed: number;
  dailyRequestCap: number | null;
  dailyRequestsUsed: number;
  maxConcurrent: number | null;
};

export type SessionUser = { id: string; email: string; name: string; role: Role; csrf: string };
