/**
 * types.ts -- request and response types of the gateway API used by the TypeScript client
 * (docs/api/gateway.md). They follow the OpenAI wire format plus the gateway's own records; fields the
 * client does not name are still present at run time (index signatures), so a newer gateway never
 * breaks an older client. No runtime code, so no security controls of its own.
 */

/** GET /health. */
export interface Health {
  status: string;
  nodes_online: number;
}

/** One entry of GET /v1/models. */
export interface Model {
  id: string;
  object?: string;
  created?: number;
  owned_by?: string;
  /** The gateway's own record (context length, embeddings, ...). */
  p2p?: Record<string, unknown>;
  [k: string]: unknown;
}

/** A function call the model asked for. */
export interface ToolCall {
  index?: number;
  id?: string;
  type?: string;
  function: { name?: string; arguments?: string };
}

/** One chat message; content is text or a list of parts. */
export interface Message {
  role: "system" | "user" | "assistant" | "tool" | string;
  content: string | Array<Record<string, unknown>> | null;
  name?: string;
  tool_calls?: ToolCall[];
  tool_call_id?: string;
}

/** POST /v1/chat/completions. `stream` is set by the method called. */
export interface ChatRequest {
  model: string;
  messages: Message[];
  temperature?: number;
  top_p?: number;
  max_tokens?: number;
  stop?: string[];
  seed?: number;
  tools?: unknown[];
  tool_choice?: unknown;
  /** Node capabilities the request needs (docs/features/peer-capabilities.md). */
  requirements?: Record<string, unknown>;
  /** Any other request field; it never overrides the fields above. */
  extra?: Record<string, unknown>;
}

/** Token counts of one answer. */
export interface Usage {
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
}

/** The answer of a chat completion. */
export interface ChatResponse {
  id: string;
  object: string;
  created: number;
  model: string;
  choices: Array<{ index: number; message: Message; finish_reason: string | null }>;
  usage?: Usage;
  [k: string]: unknown;
}

/** One event of a streamed chat completion. */
export interface ChatChunk {
  id?: string;
  object?: string;
  created?: number;
  model?: string;
  choices: Array<{
    index: number;
    delta: { role?: string; content?: string; tool_calls?: ToolCall[] };
    finish_reason?: string | null;
  }>;
  usage?: Usage;
  [k: string]: unknown;
}

/** POST /v1/embeddings. */
export interface EmbeddingsRequest {
  model: string;
  input: string | string[];
  dimensions?: number;
}

/** The answer of POST /v1/embeddings (float encoding). */
export interface EmbeddingsResponse {
  model: string;
  data: Array<{ index: number; embedding: number[] }>;
  usage?: Usage;
}

/** GET /v1/usage: the key's own usage this month. */
export interface KeyUsage {
  key_id: string;
  name?: string;
  role: string;
  period: string;
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
  requests: number;
  monthly_cap: number | null;
  remaining: number | null;
}

/** The gateway's file object. */
export interface FileRecord {
  id: string;
  object?: string;
  bytes: number;
  created_at?: number;
  filename: string;
  purpose?: string;
  mime_type?: string;
  sha256?: string;
  session_id?: string;
  workspace_id?: string;
  state?: string;
  scan_status?: string;
  source?: string;
  job_id?: string;
  expires_at?: number;
}

/** A project record; `members` is set for the owner only. */
export interface Project {
  id: string;
  object?: string;
  name: string;
  description?: string;
  role?: string;
  owner_key_id?: string;
  version?: number;
  file_count?: number;
  bytes?: number;
  snapshot_count?: number;
  session_count?: number;
  created_at?: number;
  updated_at?: number;
  members?: Record<string, string>;
}

/** POST /v1/runs (docs/features/sandbox-runner.md). */
export interface RunRequest {
  steps: Array<{ argv: string[]; cwd?: string; timeout_s?: number }>;
  files?: Record<string, string>;
  inputs?: Array<Record<string, unknown>>;
  collect?: string[];
  wall_s?: number;
  requirements?: Record<string, unknown>;
}
