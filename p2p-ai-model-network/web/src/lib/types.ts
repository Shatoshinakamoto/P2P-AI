// Shared, client-safe types and constants. No server imports allowed here.

export type PeerKind = "gpu" | "cpu" | "hybrid";
export type PeerAdminStatus = "active" | "maintenance" | "disabled";
export type PeerStatus = "online" | "degraded" | "offline" | "maintenance" | "disabled";
export type Tier = "light" | "standard" | "large" | "frontier";
export type Role = "admin" | "user";
export type UserRole = "user" | "admin";
export type ProjectRole = "owner" | "admin" | "member" | "viewer";
export type StageId = "validate" | "route" | "shard" | "dispatch" | "aggregate" | "compose";

/** A peer may hold at most this many models loaded at once. Enforced by the gateway. */
export const MAX_MODELS_PER_PEER = 2;

export const STAGES: { id: StageId; label: string; hint: string }[] = [
  { id: "validate", label: "Validate", hint: "Checking model & peers" },
  { id: "route", label: "Route", hint: "Picking clusters" },
  { id: "shard", label: "Shard", hint: "Splitting context" },
  { id: "dispatch", label: "Dispatch", hint: "Running on peers" },
  { id: "aggregate", label: "Aggregate", hint: "Compressing results" },
  { id: "compose", label: "Compose", hint: "Writing answer" },
];

export type Attachment = { name: string; type: string; size: number; content: string };

export type MessageStats = {
  jobId?: string;
  model: string;
  mode: "ollama" | "simulated";
  durationMs: number;
  tokens: number;
  tokensPerSec: number;
  shards: number;
  clusters: string[];
  peers: number;
  rawKb: number;
  compressedKb: number;
  stageLatencies?: StageLatencies;
  totalStageLatency?: number;
  bandwidthSavingsPct?: number;
};

export type StageLatencies = Record<StageId, { start: number; end: number; duration: number }>;

export type PeerModelRef = {
  modelId: string;
  tag: string;
  name: string;
  status: "loading" | "ready";
  tps: number;
};

export type PeerRow = {
  id: string;
  name: string;
  region: string;
  kind: PeerKind;
  gpuName: string;
  vramGb: number;
  cpuName: string;
  cpuCores: number;
  ramGb: number;
  os: string;
  bandwidthMbps: number;
  adminStatus: PeerAdminStatus;
  status: PeerStatus;
  clusterId: string | null;
  clusterName: string | null;
  load: number;
  temperatureC: number;
  activeJobs: number;
  lastHeartbeatAt: string | null;
  isSimulated: boolean;
  models: PeerModelRef[];
  createdAt: string;
};

export type ClusterMember = { id: string; name: string; vramGb: number; ramGb: number; kind: PeerKind; status: PeerStatus };

export type ClusterRow = {
  id: string;
  name: string;
  description: string;
  kind: PeerKind;
  minVramGb: number;
  minRamGb: number;
  maxPeers: number;
  color: string;
  memberCount: number;
  onlineCount: number;
  totalVramGb: number;
  totalRamGb: number;
  throughputTps: number;
  members: ClusterMember[];
  createdAt: string;
};

export type ModelRow = {
  id: string;
  tag: string;
  name: string;
  family: string;
  paramsB: number;
  quantization: string;
  vramGb: number;
  ramGb: number;
  contextK: number;
  description: string;
  tier: Tier;
  availablePeers: number;
  clusterNames: string[];
  createdAt: string;
};

export type ConversationSummary = {
  id: string;
  title: string;
  model: string | null;
  projectId: string | null;
  projectName: string | null;
  userId: string;
  updatedAt: string;
  messageCount: number;
};

export type MessageRow = {
  id: string;
  conversationId: string;
  role: "user" | "assistant" | "system";
  content: string;
  attachments: Attachment[];
  stats: MessageStats | null;
  createdAt: string;
};

export type ApiKeyRow = { id: string; name: string; prefix: string; createdAt: string; lastUsedAt: string | null };

export type SettingsRow = {
  maxClustersPerRequest: number;
  heavyClusterMinVramGb: number;
  heartbeatTimeoutSec: number;
  defaultMaxTokensPerMonth: number | null;
  defaultMaxRequestsPerMonth: number | null;
  defaultMaxConcurrentRequests: number;
  rateLimitWindowSeconds: number;
  rateLimitMaxRequests: number;
  rateLimitMaxTokens: number | null;
};

export type JobRow = {
  id: string;
  model: string;
  status: "queued" | "running" | "completed" | "failed";
  stage: string;
  progress: number;
  shardCount: number;
  clustersUsed: number;
  peersUsed: number;
  tokensOut: number;
  durationMs: number;
  userName: string | null;
  createdAt: string;
};

export type SessionUserView = {
  id: string;
  email: string;
  name: string;
  role: UserRole;
};

export type StreamEvent =
  | { type: "conversation"; id: string; title: string }
  | { type: "job"; jobId: string }
  | { type: "status"; stage: StageId; message: string; progress: number; etaSeconds: number | null; log?: string[] }
  | { type: "token"; text: string }
  | { type: "done"; stats: MessageStats; stageLatencies?: StageLatencies; totalStageLatency?: number; bandwidthSavingsPct?: number }
  | { type: "error"; message: string };

// Project types
export type ProjectRow = {
  id: string;
  name: string;
  description: string | null;
  ownerId: string;
  ownerName: string | null;
  isPublic: boolean;
  maxTokensPerMonth: number | null;
  maxRequestsPerMonth: number | null;
  maxConcurrentRequests: number;
  allowedModels: string[] | null;
  createdAt: string;
  updatedAt: string;
  memberCount: number;
};

export type ProjectMemberRow = {
  id: string;
  projectId: string;
  userId: string;
  userName: string;
  userEmail: string;
  role: ProjectRole;
  joinedAt: string;
};

// Usage types
export type UsageStatsRow = {
  id: string;
  userId: string;
  projectId: string | null;
  date: string;
  tokensIn: number;
  tokensOut: number;
  requestsCount: number;
  durationMs: number;
};

export type UserUsageSummary = {
  userId: string;
  userName: string;
  totalTokensIn: number;
  totalTokensOut: number;
  totalRequests: number;
  totalDurationMs: number;
  tokensThisMonth: number;
  requestsThisMonth: number;
  maxTokensPerMonth: number | null;
  maxRequestsPerMonth: number | null;
  tokensRemaining: number | null;
  requestsRemaining: number | null;
  isRateLimited: boolean;
  rateLimitWindow: { start: string; end: string; requestsCount: number; tokensCount: number; maxRequests: number; maxTokens: number | null };
};

// Rate limit types
export type RateLimitInfo = {
  allowed: boolean;
  remaining: number;
  resetAt: string;
  limit: number;
  current: number;
};

// Admin types
export type AdminStats = {
  totalUsers: number;
  totalProjects: number;
  totalConversations: number;
  totalJobs: number;
  totalTokensOut: number;
  activePeers: number;
  clustersCount: number;
  modelsCount: number;
  usageByUser: Array<{ userId: string; userName: string; tokensOut: number; requestsCount: number }>;
  usageByProject: Array<{ projectId: string; projectName: string; tokensOut: number; requestsCount: number }>;
  recentJobs: JobRow[];
};

// Supply compute types (for regular users wanting to supply GPU/CPU)
export type SupplyInfo = {
  canSupply: boolean;
  currentPeers: number;
  maxPeers: number;
  suppliesCompute: boolean;
  hardwareTypes: string[];
  minVramGb: number;
  minRamGb: number;
};
