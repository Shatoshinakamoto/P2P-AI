// Database schema for P2P Network GPU
// Matches the SQL schema in p2p-ai-model-network/database/schema.sql

import { pgTable, serial, text, varchar, integer, boolean, timestamp, jsonb, real, pgEnum } from "drizzle-orm/pg-core";

export const userRole = pgEnum("user_role", ["user", "admin"]);

export const users = pgTable("users", {
	id: serial("id").primaryKey(),
	email: varchar("email", { length: 255 }).notNull().unique(),
	name: varchar("name", { length: 255 }).notNull(),
	role: userRole("role").notNull().default("user"),
	created_at: timestamp("created_at").notNull().defaultNow(),
	updated_at: timestamp("updated_at").notNull().defaultNow()
});

export const apiKeys = pgTable("api_keys", {
	id: serial("id").primaryKey(),
	user_id: integer("user_id").notNull().references(() => users.id),
	name: varchar("name", { length: 255 }).notNull(),
	prefix: varchar("prefix", { length: 16 }).notNull(),
	created_at: timestamp("created_at").notNull().defaultNow(),
	last_used_at: timestamp("last_used_at")
});

export const peers = pgTable("peers", {
	id: serial("id").primaryKey(),
	name: varchar("name", { length: 255 }).notNull(),
	region: varchar("region", { length: 64 }).notNull().default("us-east"),
	kind: varchar("kind", { length: 16 }).notNull(), // gpu | cpu | hybrid
	gpu_name: varchar("gpu_name", { length: 255 }),
	vram_gb: integer("vram_gb").notNull().default(0),
	cpu_name: varchar("cpu_name", { length: 255 }).notNull().default(""),
	cpu_cores: integer("cpu_cores").notNull().default(0),
	ram_gb: integer("ram_gb").notNull().default(0),
	os: varchar("os", { length: 64 }).notNull().default("ubuntu-24.04"),
	bandwidth_mbps: integer("bandwidth_mbps").notNull().default(1000),
	admin_status: varchar("admin_status", { length: 32 }).notNull().default("active"),
	status: varchar("status", { length: 32 }).notNull().default("online"),
	cluster_id: integer("cluster_id"),
	load_pct: integer("load_pct").notNull().default(0),
	temperature_c: integer("temperature_c").notNull().default(35),
	active_jobs: integer("active_jobs").notNull().default(0),
	last_heartbeat_at: timestamp("last_heartbeat_at"),
	is_simulated: boolean("is_simulated").notNull().default(true),
	created_at: timestamp("created_at").notNull().defaultNow()
});

export const clusters = pgTable("clusters", {
	id: serial("id").primaryKey(),
	name: varchar("name", { length: 255 }).notNull(),
	description: text("description"),
	kind: varchar("kind", { length: 16 }).notNull(), // gpu | cpu
	min_vram_gb: integer("min_vram_gb").notNull().default(0),
	min_ram_gb: integer("min_ram_gb").notNull().default(0),
	max_peers: integer("max_peers").notNull().default(0),
	color: varchar("color", { length: 32 }).notNull().default("indigo"),
	created_at: timestamp("created_at").notNull().defaultNow()
});

export const models = pgTable("models", {
	id: serial("id").primaryKey(),
	tag: varchar("tag", { length: 255 }).notNull().unique(),
	name: varchar("name", { length: 255 }).notNull(),
	family: varchar("family", { length: 64 }).notNull().default("llama"),
	params_b: real("params_b").notNull(),
	quantization: varchar("quantization", { length: 32 }).notNull(),
	vram_gb: real("vram_gb").notNull(),
	ram_gb: real("ram_gb").notNull(),
	context_k: integer("context_k").notNull(),
	description: text("description"),
	tier: varchar("tier", { length: 32 }).notNull().default("standard"),
	created_at: timestamp("created_at").notNull().defaultNow()
});

export const peer_models = pgTable("peer_models", {
	id: serial("id").primaryKey(),
	peer_id: integer("peer_id").notNull().references(() => peers.id),
	model_id: integer("model_id").notNull().references(() => models.id),
	status: varchar("status", { length: 32 }).notNull().default("loading"), // loading | ready
	created_at: timestamp("created_at").notNull().defaultNow()
});

export const projects = pgTable("projects", {
	id: serial("id").primaryKey(),
	name: varchar("name", { length: 255 }).notNull(),
	description: text("description"),
	owner_id: integer("owner_id").notNull().references(() => users.id),
	is_public: boolean("is_public").notNull().default(false),
	max_tokens_per_month: integer("max_tokens_per_month"),
	max_requests_per_month: integer("max_requests_per_month"),
	max_concurrent_requests: integer("max_concurrent_requests").notNull().default(5),
	allowed_models: text("allowed_models").array(), // array of model tags
	created_at: timestamp("created_at").notNull().defaultNow(),
	updated_at: timestamp("updated_at").notNull().defaultNow()
});

export const project_members = pgTable("project_members", {
	id: serial("id").primaryKey(),
	project_id: integer("project_id").notNull().references(() => projects.id),
	user_id: integer("user_id").notNull().references(() => users.id),
	role: varchar("role", { length: 32 }).notNull().default("member"), // owner | admin | member | viewer
	joined_at: timestamp("joined_at").notNull().defaultNow()
});

export const conversations = pgTable("conversations", {
	id: serial("id").primaryKey(),
	project_id: integer("project_id").references(() => projects.id),
	user_id: integer("user_id").notNull().references(() => users.id),
	title: varchar("title", { length: 255 }).notNull().default("New chat"),
	model: varchar("model", { length: 255 }),
	updated_at: timestamp("updated_at").notNull().defaultNow()
});

export const messages = pgTable("messages", {
	id: serial("id").primaryKey(),
	conversation_id: integer("conversation_id").notNull().references(() => conversations.id) .onDelete("cascade"),
	role: varchar("role", { length: 32 }).notNull(), // user | assistant | system
	content: text("content").notNull(),
	attachments: jsonb("attachments").$type<Array<{ name: string; type: string; size: number; content: string }>>().default([]),
	stats: jsonb("stats"),
	created_at: timestamp("created_at").notNull().defaultNow()
});

export const jobs = pgTable("jobs", {
	id: serial("id").primaryKey(),
	user_id: integer("user_id").notNull().references(() => users.id),
	project_id: integer("project_id").references(() => projects.id),
	model: varchar("model", { length: 255 }).notNull(),
	status: varchar("status", { length: 32 }).notNull().default("queued"), // queued | running | completed | failed
	stage: varchar("stage", { length: 32 }).notNull().default("validate"),
	progress: integer("progress").notNull().default(0),
	shard_count: integer("shard_count").notNull().default(0),
	clusters_used: integer("clusters_used").notNull().default(0),
	peers_used: integer("peers_used").notNull().default(0),
	tokens_out: integer("tokens_out").notNull().default(0),
	duration_ms: integer("duration_ms").notNull().default(0),
	created_at: timestamp("created_at").notNull().defaultNow(),
	completed_at: timestamp("completed_at")
});

export const usage_stats = pgTable("usage_stats", {
	id: serial("id").primaryKey(),
	user_id: integer("user_id").notNull().references(() => users.id) .onDelete("cascade"),
	project_id: integer("project_id").references(() => projects.id) .onDelete("cascade"),
	date: timestamp("date").notNull().defaultNow(),
	tokens_in: integer("tokens_in").notNull().default(0),
	tokens_out: integer("tokens_out").notNull().default(0),
	requests_count: integer("requests_count").notNull().default(0),
	duration_ms: integer("duration_ms").notNull().default(0)
});

export const rate_limits = pgTable("rate_limits", {
	id: serial("id").primaryKey(),
	user_id: integer("user_id").notNull().references(() => users.id) .onDelete("cascade"),
	window_start: timestamp("window_start").notNull(),
	window_end: timestamp("window_end").notNull(),
	requests_count: integer("requests_count").notNull().default(0),
	tokens_count: integer("tokens_count").notNull().default(0),
	blocked_count: integer("blocked_count").notNull().default(0)
});

export const settings = pgTable("settings", {
	id: serial("id").primaryKey(),
	max_clusters_per_request: integer("max_clusters_per_request").notNull().default(3),
	heavy_cluster_min_vram_gb: integer("heavy_cluster_min_vram_gb").notNull().default(64),
	heartbeat_timeout_sec: integer("heartbeat_timeout_sec").notNull().default(90),
	default_max_tokens_per_month: integer("default_max_tokens_per_month"),
	default_max_requests_per_month: integer("default_max_requests_per_month"),
	default_max_concurrent_requests: integer("default_max_concurrent_requests").notNull().default(5),
	rate_limit_window_seconds: integer("rate_limit_window_seconds").notNull().default(60),
	rate_limit_max_requests: integer("rate_limit_max_requests").notNull().default(60),
	rate_limit_max_tokens: integer("rate_limit_max_tokens")
});
