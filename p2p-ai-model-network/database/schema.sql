-- P2P Network GPU Database Schema
-- Run this against your PostgreSQL database to create all required tables

-- Enable UUID extension
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Users table
CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    role VARCHAR(32) NOT NULL DEFAULT 'user',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- API Keys table
CREATE TABLE IF NOT EXISTS api_keys (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    prefix VARCHAR(16) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMP
);

-- Peers table (GPU/CPU workers)
CREATE TABLE IF NOT EXISTS peers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    region VARCHAR(64) NOT NULL DEFAULT 'us-east',
    kind VARCHAR(16) NOT NULL, -- gpu, cpu, hybrid
    gpu_name VARCHAR(255),
    vram_gb INTEGER NOT NULL DEFAULT 0,
    cpu_name VARCHAR(255) NOT NULL DEFAULT '',
    cpu_cores INTEGER NOT NULL DEFAULT 0,
    ram_gb INTEGER NOT NULL DEFAULT 0,
    os VARCHAR(64) NOT NULL DEFAULT 'ubuntu-24.04',
    bandwidth_mbps INTEGER NOT NULL DEFAULT 1000,
    admin_status VARCHAR(32) NOT NULL DEFAULT 'active',
    status VARCHAR(32) NOT NULL DEFAULT 'online',
    cluster_id INTEGER,
    load_pct INTEGER NOT NULL DEFAULT 0,
    temperature_c INTEGER NOT NULL DEFAULT 35,
    active_jobs INTEGER NOT NULL DEFAULT 0,
    last_heartbeat_at TIMESTAMP,
    is_simulated BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Clusters table
CREATE TABLE IF NOT EXISTS clusters (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    kind VARCHAR(16) NOT NULL, -- gpu, cpu
    min_vram_gb INTEGER NOT NULL DEFAULT 0,
    min_ram_gb INTEGER NOT NULL DEFAULT 0,
    max_peers INTEGER NOT NULL DEFAULT 0,
    color VARCHAR(32) NOT NULL DEFAULT 'indigo',
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Models table
CREATE TABLE IF NOT EXISTS models (
    id SERIAL PRIMARY KEY,
    tag VARCHAR(255) NOT NULL UNIQUE,
    name VARCHAR(255) NOT NULL,
    family VARCHAR(64) NOT NULL DEFAULT 'llama',
    params_b REAL NOT NULL,
    quantization VARCHAR(32) NOT NULL,
    vram_gb REAL NOT NULL,
    ram_gb REAL NOT NULL,
    context_k INTEGER NOT NULL,
    description TEXT,
    tier VARCHAR(32) NOT NULL DEFAULT 'standard',
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Peer-Model association (models loaded on peers)
CREATE TABLE IF NOT EXISTS peer_models (
    id SERIAL PRIMARY KEY,
    peer_id INTEGER NOT NULL REFERENCES peers(id) ON DELETE CASCADE,
    model_id INTEGER NOT NULL REFERENCES models(id) ON DELETE CASCADE,
    status VARCHAR(32) NOT NULL DEFAULT 'loading', -- loading, ready
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE(peer_id, model_id)
);

-- Conversations table
CREATE TABLE IF NOT EXISTS conversations (
    id SERIAL PRIMARY KEY,
    project_id INTEGER REFERENCES projects(id),
    user_id INTEGER NOT NULL REFERENCES users(id),
    title VARCHAR(255) NOT NULL DEFAULT 'New chat',
    model VARCHAR(255),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Messages table
CREATE TABLE IF NOT EXISTS messages (
    id SERIAL PRIMARY KEY,
    conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role VARCHAR(32) NOT NULL, -- user, assistant, system
    content TEXT NOT NULL,
    attachments JSONB DEFAULT '[]',
    stats JSONB,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- Jobs table (inference jobs)
CREATE TABLE IF NOT EXISTS jobs (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id),
    project_id INTEGER REFERENCES projects(id),
    model VARCHAR(255) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'queued', -- queued, running, completed, failed
    stage VARCHAR(32) NOT NULL DEFAULT 'validate',
    progress INTEGER NOT NULL DEFAULT 0,
    shard_count INTEGER NOT NULL DEFAULT 0,
    clusters_used INTEGER NOT NULL DEFAULT 0,
    peers_used INTEGER NOT NULL DEFAULT 0,
    tokens_out INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMP
);

-- Usage stats table (for billing and monitoring)
CREATE TABLE IF NOT EXISTS usage_stats (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
    date TIMESTAMP NOT NULL DEFAULT NOW(),
    tokens_in INTEGER NOT NULL DEFAULT 0,
    tokens_out INTEGER NOT NULL DEFAULT 0,
    requests_count INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0
);

-- Rate limits table (for rate limiting per user)
CREATE TABLE IF NOT EXISTS rate_limits (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    window_start TIMESTAMP NOT NULL,
    window_end TIMESTAMP NOT NULL,
    requests_count INTEGER NOT NULL DEFAULT 0,
    tokens_count INTEGER NOT NULL DEFAULT 0,
    blocked_count INTEGER NOT NULL DEFAULT 0
);

-- Settings table
CREATE TABLE IF NOT EXISTS settings (
    id SERIAL PRIMARY KEY,
    max_clusters_per_request INTEGER NOT NULL DEFAULT 3,
    heavy_cluster_min_vram_gb INTEGER NOT NULL DEFAULT 64,
    heartbeat_timeout_sec INTEGER NOT NULL DEFAULT 90,
    default_max_tokens_per_month INTEGER,
    default_max_requests_per_month INTEGER,
    default_max_concurrent_requests INTEGER NOT NULL DEFAULT 5,
    rate_limit_window_seconds INTEGER NOT NULL DEFAULT 60,
    rate_limit_max_requests INTEGER NOT NULL DEFAULT 60,
    rate_limit_max_tokens INTEGER
);

-- Insert default settings
INSERT INTO settings (id, max_clusters_per_request, heavy_cluster_min_vram_gb, heartbeat_timeout_sec, default_max_concurrent_requests, rate_limit_window_seconds, rate_limit_max_requests)
VALUES (1, 3, 64, 90, 5, 60, 60)
ON CONFLICT (id) DO NOTHING;

-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_peers_status ON peers(status);
CREATE INDEX IF NOT EXISTS idx_peers_cluster_id ON peers(cluster_id);
CREATE INDEX IF NOT EXISTS idx_peers_kind ON peers(kind);
CREATE INDEX IF NOT EXISTS idx_models_tag ON models(tag);
CREATE INDEX IF NOT EXISTS idx_models_tier ON models(tier);
CREATE INDEX IF NOT EXISTS idx_conversations_user_id ON conversations(user_id);
CREATE INDEX IF NOT EXISTS idx_conversations_project_id ON conversations(project_id);
CREATE INDEX IF NOT EXISTS idx_messages_conversation_id ON messages(conversation_id);
CREATE INDEX IF NOT EXISTS idx_jobs_user_id ON jobs(user_id);
CREATE INDEX IF NOT EXISTS idx_jobs_project_id ON jobs(project_id);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON jobs(status);
CREATE INDEX IF NOT EXISTS idx_usage_stats_user_id ON usage_stats(user_id);
CREATE INDEX IF NOT EXISTS idx_usage_stats_project_id ON usage_stats(project_id);
CREATE INDEX IF NOT EXISTS idx_usage_stats_date ON usage_stats(date);
CREATE INDEX IF NOT EXISTS idx_rate_limits_user_id ON rate_limits(user_id);
CREATE INDEX IF NOT EXISTS idx_rate_limits_window_start ON rate_limits(window_start);
CREATE INDEX IF NOT EXISTS idx_api_keys_user_id ON api_keys(user_id);
CREATE INDEX IF NOT EXISTS idx_project_members_project_id ON project_members(project_id);
CREATE INDEX IF NOT EXISTS idx_project_members_user_id ON project_members(user_id);

-- Comments for documentation
COMMENT ON TABLE peers IS 'GPU/CPU worker peers in the network';
COMMENT ON TABLE clusters IS 'Groups of peers for workload distribution';
COMMENT ON TABLE models := 'AI models available in the network';
COMMENT ON TABLE peer_models IS 'Models loaded on each peer';
COMMENT ON TABLE conversations IS 'User conversations';
COMMENT ON TABLE messages IS 'Messages in conversations';
COMMENT ON TABLE jobs IS 'Inference jobs';
COMMENT ON TABLE usage_stats IS 'Usage statistics for billing';
COMMENT ON TABLE rate_limits IS 'Rate limiting state';
COMMENT ON TABLE settings IS 'System configuration';
