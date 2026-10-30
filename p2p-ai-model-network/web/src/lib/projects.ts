import { z } from "zod";

export type ProjectRow = {
  id: string; owner_id: string; name: string; description: string; instructions: string;
  default_model: string | null; temperature: number; max_output_tokens: number; created_at: number; updated_at: number;
};

export const projectSchema = z.object({
  name: z.string().trim().min(1).max(80),
  description: z.string().trim().max(500).default(""),
  instructions: z.string().max(8000).default(""),
  defaultModel: z.string().max(120).nullable().default(null),
  temperature: z.number().min(0).max(2).default(0.7),
  maxOutputTokens: z.number().int().min(16).max(8192).default(1024),
});
