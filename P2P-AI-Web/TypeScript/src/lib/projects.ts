// Projects: a named group of chats with shared instructions, default model, temperature and output length
// (like ChatGPT/Claude Projects). Server-only (imports the database).
//
// Inputs: project bodies from the owner (projectSchema); on the OpenAI- and Ollama-compatible APIs, a project id
// from the X-P2P-Project header or the `p2p_project` body field (R-030, docs/features/project-instructions.md).
// Trust boundary: the project id comes from the caller, so every lookup is scoped by owner_id.
// Security controls:
//   - Owner-scoped queries; another user's project id answers exactly like an unknown id (404), so ids cannot be
//     probed (OWASP API1:2023 BOLA, CWE-639, CWE-204).
//   - Allow-listed id format (UUID) before any query (CWE-20, ASVS V5.1.3).
//   - Instructions are length-limited (8000) and go to the model as a system message only; they are never
//     interpreted by the server (no templating, CWE-1336).
//   - Licence block (LIC-9, ADR-046/047): strict schema (fixed keys, registry ids/flags/uses only, bounded lists,
//     CWE-20/CWE-770); stored as JSON and sent to the gateway with every run of the project, where the gateway
//     enforces it fail-closed (CWE-863, NIST AC-3). Only the project owner can set it (owner-scoped routes).
import { z } from "zod";
import { get } from "@/lib/db";
import { ApiError } from "@/lib/errors";
import type { ChatMessage } from "@/lib/types";
import { LICENCE_FLAGS, LICENCE_USES, LICENCES, type LicenceBlock } from "@/lib/licence";

export type ProjectRow = {
  id: string; owner_id: string; name: string; description: string; instructions: string;
  default_model: string | null; temperature: number; max_output_tokens: number; created_at: number; updated_at: number;
  /** JSON text of the project's licence block, or null (LIC-9). Parse with parseStoredLicence(). */
  licence?: string | null;
};

const LICENCE_IDS = LICENCES.filter((l) => !("sentinel" in l && l.sentinel)).map((l) => l.id) as [string, ...string[]];
const UNKNOWN_POLICIES = ["ask", "stop", "allow-this-request"] as const;

/**
 * The flow-file / routing_profile `licence` block the gateway accepts (licence_request.go), restricted to what the
 * licence panel produces: registry ids, registry flags and the three uses. Unknown keys are refused (CWE-20).
 */
export const licenceBlockSchema = z
  .object({
    required: z.array(z.enum(LICENCE_FLAGS.filter((f) => f !== "unknown") as [string, ...string[]])).max(16).optional(),
    accepted: z.array(z.enum(LICENCE_IDS)).max(32).optional(),
    unknown: z.enum(UNKNOWN_POLICIES),
    deny_use: z.array(z.enum(LICENCE_USES)).max(3).optional(),
    on_unresolved: z.enum(UNKNOWN_POLICIES),
  })
  .strict();

/** Parse a stored licence column; corrupt data is treated as "no block" and never widens anything. */
export function parseStoredLicence(text: string | null | undefined): LicenceBlock | undefined {
  if (!text) return undefined;
  try {
    const r = licenceBlockSchema.safeParse(JSON.parse(text));
    return r.success ? (r.data as LicenceBlock) : undefined;
  } catch {
    return undefined;
  }
}

export const projectSchema = z.object({
  name: z.string().trim().min(1).max(80),
  description: z.string().trim().max(500).default(""),
  instructions: z.string().max(8000).default(""),
  defaultModel: z.string().max(120).nullable().default(null),
  temperature: z.number().min(0).max(2).default(0.7),
  maxOutputTokens: z.number().int().min(16).max(8192).default(1024),
  licence: licenceBlockSchema.nullable().default(null),
});

/**
 * PATCH body: every field optional and WITHOUT defaults. (zod 4's `.partial()` still fills `.default()` values, so
 * `projectSchema.partial()` turned `PATCH {name}` into a reset of description, instructions, temperature, output
 * length and the licence block. Fixed 2026-12-05 with LIC-9.) `licence: null` clears the block; absent keeps it.
 */
export const projectPatchSchema = z.object({
  name: z.string().trim().min(1).max(80).optional(),
  description: z.string().trim().max(500).optional(),
  instructions: z.string().max(8000).optional(),
  defaultModel: z.string().max(120).nullable().optional(),
  temperature: z.number().min(0).max(2).optional(),
  maxOutputTokens: z.number().int().min(16).max(8192).optional(),
  licence: licenceBlockSchema.nullable().optional(),
});

/** Request header that selects one of the caller's projects on the compatible APIs (lower case, as Headers returns it). */
export const PROJECT_HEADER = "x-p2p-project";

/** Body field with the same meaning, for clients that cannot add headers (several Ollama clients). Max 64 chars. */
export const projectBodyField = z.string().max(64).optional();

// SECURITY: project ids are server-made randomUUID() values; anything else is rejected before a query (CWE-20).
const projectId = z.string().uuid();

/**
 * Find the project a compatible-API request asks for.
 *
 * @param req       the incoming request; its `X-P2P-Project` header is read.
 * @param userId    the authenticated caller (precondition: authed() has run).
 * @param bodyValue the optional `p2p_project` body field, already length-checked by the route schema.
 * @returns the caller's own project, or `undefined` when the request names none.
 * @throws ApiError 400 `invalid_project` when the id is not a UUID or the header and body name different projects;
 *         404 `not_found` when the project does not exist or belongs to another user.
 *
 * Security: the lookup is scoped by owner_id, and the 404 is the same for "missing" and "someone else's", so a
 * caller learns nothing about other users' projects (BOLA, CWE-639, CWE-204).
 */
export function resolveProject(req: Request, userId: string, bodyValue?: string): ProjectRow | undefined {
  const header = req.headers.get(PROJECT_HEADER)?.trim() || undefined;
  const body = bodyValue?.trim() || undefined;
  if (header && body && header !== body) {
    throw new ApiError(400, "X-P2P-Project and p2p_project name different projects", "invalid_project");
  }
  const id = header ?? body;
  if (!id) return undefined;
  if (!projectId.safeParse(id).success) throw new ApiError(400, "Invalid project id", "invalid_project");
  // SECURITY: owner-scoped, parameterized query (CWE-639, CWE-89).
  const project = get<ProjectRow>("SELECT * FROM projects WHERE id=? AND owner_id=?", id, userId);
  if (!project) throw new ApiError(404, "Project not found", "not_found");
  return project;
}

/** The parts of a run that a project can fill in. */
type ProjectInput = { messages: ChatMessage[]; temperature?: number; maxTokens?: number; licence?: LicenceBlock };

/**
 * Apply a project's settings to one run.
 *
 * - The project's instructions (when not empty) become the first message, as a system message, ahead of any system
 *   message the client sent. The client can add to them but cannot remove them from the request.
 * - Temperature and max output tokens are defaults: a value in the request wins.
 * - The model is not changed; the compatible APIs require the client to name one.
 * - The project's licence block (LIC-9) is attached to the run; the gateway enforces it. Nothing in a request can
 *   remove or widen it (callers of the compatible APIs cannot set `licence` themselves).
 *
 * @param project the caller's project from resolveProject(), or undefined (then `input` is returned unchanged).
 * @param input   the run input built from the request.
 * @returns a new input object; `input` is not mutated.
 *
 * Security: instructions are plain text sent to the model, never evaluated by the server. They are not a security
 * boundary: a model can be talked out of following them (prompt injection, OWASP LLM01), so they must not be used
 * to hide secrets or enforce access rules.
 */
export function applyProject<T extends ProjectInput>(project: ProjectRow | undefined, input: T): T {
  if (!project) return input;
  const messages: ChatMessage[] = project.instructions
    ? [{ role: "system", content: project.instructions }, ...input.messages]
    : input.messages;
  return {
    ...input,
    messages,
    temperature: input.temperature ?? project.temperature,
    maxTokens: input.maxTokens ?? project.max_output_tokens,
    licence: parseStoredLicence(project.licence) ?? input.licence,
  };
}
