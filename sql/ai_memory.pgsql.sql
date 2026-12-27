-- AI 记忆通用内核（agent/memory）PostgreSQL 建表脚本

CREATE TABLE IF NOT EXISTS ai_chat_session (
  id BIGSERIAL PRIMARY KEY,
  namespace VARCHAR(32) NOT NULL DEFAULT '',
  owner_type VARCHAR(16) NOT NULL DEFAULT 'user',
  owner_id VARCHAR(64) NOT NULL DEFAULT '',
  scene VARCHAR(32) NOT NULL DEFAULT '',
  scene_id VARCHAR(64) NOT NULL DEFAULT '',
  title VARCHAR(120) NOT NULL DEFAULT '',
  summary TEXT,
  summary_msg_id BIGINT NOT NULL DEFAULT 0,
  msg_count INT NOT NULL DEFAULT 0,
  status SMALLINT NOT NULL DEFAULT 0,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ai_chat_session_owner_scene ON ai_chat_session (namespace, owner_type, owner_id, scene, scene_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_ai_chat_session_status_updated ON ai_chat_session (status, updated_at);

CREATE TABLE IF NOT EXISTS ai_chat_message (
  id BIGSERIAL PRIMARY KEY,
  session_id BIGINT NOT NULL DEFAULT 0,
  namespace VARCHAR(32) NOT NULL DEFAULT '',
  owner_type VARCHAR(16) NOT NULL DEFAULT 'user',
  owner_id VARCHAR(64) NOT NULL DEFAULT '',
  scene VARCHAR(32) NOT NULL DEFAULT '',
  scene_id VARCHAR(64) NOT NULL DEFAULT '',
  role VARCHAR(16) NOT NULL DEFAULT '',
  content TEXT,
  context_json TEXT,
  refs_json TEXT,
  prompt_tokens INT NOT NULL DEFAULT 0,
  completion_tokens INT NOT NULL DEFAULT 0,
  model VARCHAR(64) NOT NULL DEFAULT '',
  latency_ms INT NOT NULL DEFAULT 0,
  status SMALLINT NOT NULL DEFAULT 1,
  source SMALLINT NOT NULL DEFAULT 1,
  created_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ai_chat_message_session_id ON ai_chat_message (session_id, id);
CREATE INDEX IF NOT EXISTS idx_ai_chat_message_owner_created ON ai_chat_message (namespace, owner_type, owner_id, created_at);

CREATE TABLE IF NOT EXISTS ai_memory (
  id BIGSERIAL PRIMARY KEY,
  namespace VARCHAR(32) NOT NULL DEFAULT '',
  owner_type VARCHAR(16) NOT NULL DEFAULT 'user',
  owner_id VARCHAR(64) NOT NULL DEFAULT '',
  scope VARCHAR(16) NOT NULL DEFAULT 'scene',
  scene VARCHAR(32) NOT NULL DEFAULT '',
  scene_id VARCHAR(64) NOT NULL DEFAULT '',
  kind VARCHAR(32) NOT NULL DEFAULT 'qa',
  content TEXT,
  keywords_json TEXT,
  meta_json TEXT,
  importance SMALLINT NOT NULL DEFAULT 3,
  confidence SMALLINT NOT NULL DEFAULT 80,
  access_count INT NOT NULL DEFAULT 0,
  last_access_at BIGINT NOT NULL DEFAULT 0,
  valid_from BIGINT NOT NULL DEFAULT 0,
  valid_to BIGINT NOT NULL DEFAULT 0,
  superseded_by BIGINT NOT NULL DEFAULT 0,
  version INT NOT NULL DEFAULT 1,
  source_session_id BIGINT NOT NULL DEFAULT 0,
  source_message_id BIGINT NOT NULL DEFAULT 0,
  source VARCHAR(16) NOT NULL DEFAULT 'extract',
  content_hash CHAR(64) NOT NULL DEFAULT '',
  embed_model VARCHAR(128) NOT NULL DEFAULT '',
  embed_status SMALLINT NOT NULL DEFAULT 0,
  status SMALLINT NOT NULL DEFAULT 1,
  created_at BIGINT NOT NULL DEFAULT 0,
  updated_at BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_ai_memory_owner_scope ON ai_memory (namespace, owner_type, owner_id, status, valid_to, scope, scene, scene_id);
CREATE INDEX IF NOT EXISTS idx_ai_memory_owner_updated ON ai_memory (namespace, owner_type, owner_id, status, updated_at);
CREATE INDEX IF NOT EXISTS idx_ai_memory_owner_hash ON ai_memory (namespace, owner_type, owner_id, content_hash);
CREATE INDEX IF NOT EXISTS idx_ai_memory_source_session ON ai_memory (source_session_id);
CREATE INDEX IF NOT EXISTS idx_ai_memory_embed ON ai_memory (embed_status);

CREATE TABLE IF NOT EXISTS ai_memory_job (
  id BIGSERIAL PRIMARY KEY,
  type VARCHAR(16) NOT NULL DEFAULT 'extract',
  namespace VARCHAR(32) NOT NULL DEFAULT '',
  owner_type VARCHAR(16) NOT NULL DEFAULT 'user',
  owner_id VARCHAR(64) NOT NULL DEFAULT '',
  session_id BIGINT NOT NULL DEFAULT 0,
  from_message_id BIGINT NOT NULL DEFAULT 0,
  to_message_id BIGINT NOT NULL DEFAULT 0,
  status SMALLINT NOT NULL DEFAULT 0,
  retry_count INT NOT NULL DEFAULT 0,
  error VARCHAR(500) NOT NULL DEFAULT '',
  created_at BIGINT NOT NULL DEFAULT 0,
  started_at BIGINT NOT NULL DEFAULT 0,
  finished_at BIGINT NOT NULL DEFAULT 0,
  CONSTRAINT uk_ai_memory_job_type_session_to UNIQUE (type, session_id, to_message_id)
);
CREATE INDEX IF NOT EXISTS idx_ai_memory_job_status_id ON ai_memory_job (status, id);

CREATE TABLE IF NOT EXISTS ai_user_interest (
  id BIGSERIAL PRIMARY KEY,
  namespace VARCHAR(32) NOT NULL DEFAULT '',
  owner_type VARCHAR(16) NOT NULL DEFAULT 'user',
  owner_id VARCHAR(64) NOT NULL DEFAULT '',
  tag_type VARCHAR(16) NOT NULL DEFAULT 'topic',
  tag_value VARCHAR(64) NOT NULL DEFAULT '',
  score DOUBLE PRECISION NOT NULL DEFAULT 0,
  source VARCHAR(16) NOT NULL DEFAULT 'memory',
  updated_at BIGINT NOT NULL DEFAULT 0,
  CONSTRAINT uk_ai_user_interest_owner_tag UNIQUE (namespace, owner_type, owner_id, tag_type, tag_value)
);
CREATE INDEX IF NOT EXISTS idx_ai_user_interest_owner_score ON ai_user_interest (namespace, owner_type, owner_id, score);