// Config (NODE-SPEC section 10): same keys/defaults/validation as every other implementation.
import { readFileSync } from "node:fs";
import path from "node:path";
import { checkUrl, PolicyError } from "./netpolicy.js";

export const VERSION = "0.1.0";
export const MODES = ["PUBLIC", "PRIVATE", "TRUSTED", "ADMIN_ONLY", "DISABLED"];
export const HARD_MAX_MODELS = 2;
/** Upper bound for `max_output_tokens` (NODE-SPEC section 7): far above any model's context, low enough to stop typos. */
export const MAX_OUTPUT_TOKENS_CAP = 1048576;

export interface Config {
  node_name: string; gateway_url: string; gateway_id: string; gateway_public_key_hex: string;
  identity_key_file: string; enroll_token_file: string; ollama_url: string; ollama_allow_remote: boolean; mode: string; max_loaded_models: number;
  allowed_models: string[]; allow_pull: boolean; auto_load: boolean; max_context_tokens: number; max_gpu_util_pct: number;
  max_cpu_util_pct: number; max_temp_c: number; max_ram_util_pct: number; heartbeat_interval_s: number; rate_limit_per_min: number;
  max_concurrent_jobs: number; compress_min_bytes: number; compress_results: boolean;
  max_decompressed_bytes: number; max_prompt_bytes: number; max_output_tokens: number;
  tls: { ca_file: string; client_cert_file: string; client_key_file: string; pin_sha256: string };
  status_listen: string;
  hardware: { cpu_cores: number; ram_gb: number; gpus: { vendor?: string; model?: string; vram_gb: number }[] };
}

export class ConfigError extends Error {}

export function defaults(): Config {
  return {
    node_name: "", gateway_url: "", gateway_id: "", gateway_public_key_hex: "", identity_key_file: "node.key", enroll_token_file: "",
    ollama_url: "http://127.0.0.1:11434", ollama_allow_remote: false, mode: "PUBLIC", max_loaded_models: 2, allowed_models: [], allow_pull: false, auto_load: false,
    max_context_tokens: 8192, max_gpu_util_pct: 95, max_cpu_util_pct: 95, max_temp_c: 85, max_ram_util_pct: 95, heartbeat_interval_s: 5,
    rate_limit_per_min: 60, max_concurrent_jobs: 2, compress_min_bytes: 1024, compress_results: true,
    max_decompressed_bytes: 16 * 1024 * 1024, max_prompt_bytes: 1024 * 1024, max_output_tokens: 4096,
    tls: { ca_file: "", client_cert_file: "", client_key_file: "", pin_sha256: "" },
    status_listen: "127.0.0.1:8081", hardware: { cpu_cores: 0, ram_gb: 0, gpus: [] },
  };
}

export function parse(text: string): Config {
  let raw: any;
  try { raw = JSON.parse(text); } catch (e) { throw new ConfigError("invalid json"); }
  if (raw === null || typeof raw !== "object" || Array.isArray(raw)) throw new ConfigError("config must be an object");
  const cfg: any = defaults();
  for (const [k, v] of Object.entries(raw)) {
    if (!(k in cfg)) continue;
    if ((k === "tls" || k === "hardware") && v && typeof v === "object") Object.assign(cfg[k], v);
    else cfg[k] = v;
  }
  cfg.gateway_public_key_hex = String(cfg.gateway_public_key_hex).toLowerCase();
  for (const k of ["node_name", "gateway_url", "gateway_id"])
    if (typeof cfg[k] !== "string" || !cfg[k]) throw new ConfigError(`${k} is required`);
  if (!/^https?:\/\//.test(cfg.gateway_url)) throw new ConfigError("gateway_url must be http(s)");
  if (typeof cfg.ollama_allow_remote !== "boolean") throw new ConfigError("ollama_allow_remote must be true or false");
  // SECURITY: NODE-SPEC 10.1 ollama_url policy; refuse metadata/remote endpoints at startup (CWE-918).
  try { checkUrl(cfg.ollama_url, cfg.ollama_allow_remote); } catch (e) { throw new ConfigError(e instanceof PolicyError ? e.message : "ollama_url invalid"); }
  if (!/^[0-9a-f]{64}$/.test(cfg.gateway_public_key_hex)) throw new ConfigError("gateway_public_key_hex must be 64 hex chars");
  if (!MODES.includes(cfg.mode)) throw new ConfigError("mode invalid");
  if (!(Number(cfg.max_loaded_models) >= 0)) throw new ConfigError("max_loaded_models must be >= 0");
  for (const k of ["max_context_tokens", "rate_limit_per_min", "max_concurrent_jobs", "compress_min_bytes", "max_decompressed_bytes", "max_prompt_bytes", "heartbeat_interval_s"])
    if (!(Number(cfg[k]) > 0)) throw new ConfigError(`${k} must be > 0`);
  // SECURITY: strict whole number so a typo ("4096", true, 0) cannot lift or disable the output cap (CWE-770).
  // SECURITY: a number from 1 to 100 only; a string, boolean or 0 would silently disable or break the RAM check that
  // refuses gateway overcommit (NODE-SPEC section 4; CWE-1287, CWE-770). 100 turns the check off on purpose.
  if (typeof cfg.max_ram_util_pct !== "number" || !Number.isFinite(cfg.max_ram_util_pct) || cfg.max_ram_util_pct < 1 || cfg.max_ram_util_pct > 100)
    throw new ConfigError("max_ram_util_pct must be a number from 1 to 100");
  if (!Number.isInteger(cfg.max_output_tokens) || cfg.max_output_tokens < 1 || cfg.max_output_tokens > MAX_OUTPUT_TOKENS_CAP)
    throw new ConfigError(`max_output_tokens must be a whole number from 1 to ${MAX_OUTPUT_TOKENS_CAP}`);
  if (!Array.isArray(cfg.allowed_models)) throw new ConfigError("allowed_models must be a list");
  // SECURITY: strict type check so a string such as "false" cannot turn the feature on (CWE-20).
  if (typeof cfg.auto_load !== "boolean") throw new ConfigError("auto_load must be true or false");
  if (typeof cfg.enroll_token_file !== "string") throw new ConfigError("enroll_token_file must be a string");
  return cfg as Config;
}

export function load(file: string | undefined): Config {
  const p = file || process.env.P2P_NODE_CONFIG;
  if (!p) throw new ConfigError("--config or P2P_NODE_CONFIG required");
  let text: string;
  try { text = readFileSync(p, "utf8"); } catch { throw new ConfigError("cannot read config"); }
  const cfg = parse(text);
  if (!path.isAbsolute(cfg.identity_key_file)) cfg.identity_key_file = path.join(path.dirname(path.resolve(p)), cfg.identity_key_file);
  if (cfg.enroll_token_file && !path.isAbsolute(cfg.enroll_token_file)) cfg.enroll_token_file = path.join(path.dirname(path.resolve(p)), cfg.enroll_token_file);
  return cfg;
}

/**
 * Reads the gateway enrollment token from `file` (config `enroll_token_file`); "" when empty.
 * Security: the token is a secret, so it lives in its own file (e.g. a Docker secret), never in
 * the JSON config (CWE-798). It must be 16-512 visible ASCII characters, which also keeps it out
 * of header injection (CWE-113). Fails closed.
 */
export function readEnrollToken(file: string): string {
  if (!file) return "";
  let tok: string;
  try { tok = readFileSync(file, "utf8").trim(); } catch { throw new ConfigError("cannot read enroll_token_file"); }
  if (!/^[\x21-\x7e]{16,512}$/.test(tok)) throw new ConfigError("enroll_token_file must contain a 16-512 character token");
  return tok;
}
