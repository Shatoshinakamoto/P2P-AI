// Database connection and schema
import { drizzle } from "drizzle-orm/node-postgres";
import { Pool } from "pg";
import { eq } from "drizzle-orm";

const pool = new Pool({ connectionString: process.env.DATABASE_URL || "postgresql://postgres:postgres@localhost:5432/p2p_network_gpu" });
export const db = drizzle(pool);
export { eq };

export * from "./schema";
