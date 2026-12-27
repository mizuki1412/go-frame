-- AI 记忆通用内核（agent/memory）MySQL 8 建表脚本
-- 通用字段约定：namespace 应用隔离；owner_type + owner_id 归属（默认 user）；
-- scene + scene_id 业务场景对象；scope = scene | global；时间字段均为秒级时间戳。

CREATE TABLE IF NOT EXISTS `ai_chat_session` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '会话 id',
  `namespace` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '命名空间（应用标识）',
  `owner_type` VARCHAR(16) NOT NULL DEFAULT 'user' COMMENT '归属类型：user/team/org 等',
  `owner_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '归属 id',
  `scene` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '场景类型：book/article/course 等',
  `scene_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '场景对象 id',
  `title` VARCHAR(120) NOT NULL DEFAULT '' COMMENT '会话标题（取首个问题前若干字）',
  `summary` TEXT COMMENT '滚动摘要（覆盖 summary_msg_id 及之前的消息）',
  `summary_msg_id` BIGINT NOT NULL DEFAULT 0 COMMENT '摘要与记忆抽取已覆盖到的消息 id',
  `msg_count` INT NOT NULL DEFAULT 0 COMMENT '完整消息数（status=1）',
  `status` TINYINT NOT NULL DEFAULT 0 COMMENT '0 进行中 1 已关闭 2 已删除',
  `created_at` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间（秒）',
  `updated_at` BIGINT NOT NULL DEFAULT 0 COMMENT '最近更新时间（秒）',
  PRIMARY KEY (`id`),
  KEY `idx_owner_scene` (`namespace`, `owner_type`, `owner_id`, `scene`, `scene_id`, `updated_at`),
  KEY `idx_status_updated` (`status`, `updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 对话会话';

CREATE TABLE IF NOT EXISTS `ai_chat_message` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '消息 id',
  `session_id` BIGINT NOT NULL DEFAULT 0 COMMENT '会话 id',
  `namespace` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '命名空间',
  `owner_type` VARCHAR(16) NOT NULL DEFAULT 'user' COMMENT '归属类型',
  `owner_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '归属 id',
  `scene` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '场景类型',
  `scene_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '场景对象 id',
  `role` VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'user / assistant',
  `content` MEDIUMTEXT COMMENT '消息正文',
  `context_json` TEXT COMMENT '本轮场景上下文 JSON（quote/chapter 等）',
  `refs_json` TEXT COMMENT '引用片段 JSON',
  `prompt_tokens` INT NOT NULL DEFAULT 0 COMMENT '输入 token',
  `completion_tokens` INT NOT NULL DEFAULT 0 COMMENT '输出 token',
  `model` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '模型名',
  `latency_ms` INT NOT NULL DEFAULT 0 COMMENT '耗时（毫秒）',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1 完整 0 中断',
  `source` TINYINT NOT NULL DEFAULT 1 COMMENT '1 服务端 2 客户端历史导入',
  `created_at` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间（秒）',
  PRIMARY KEY (`id`),
  KEY `idx_session_id` (`session_id`, `id`),
  KEY `idx_owner_created` (`namespace`, `owner_type`, `owner_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 对话消息（一行一条）';

CREATE TABLE IF NOT EXISTS `ai_memory` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '记忆 id（Qdrant point id）',
  `namespace` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '命名空间',
  `owner_type` VARCHAR(16) NOT NULL DEFAULT 'user' COMMENT '归属类型',
  `owner_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '归属 id',
  `scope` VARCHAR(16) NOT NULL DEFAULT 'scene' COMMENT 'scene 场景对象内 / global 用户全局',
  `scene` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '场景类型（global 时为空）',
  `scene_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '场景对象 id（global 时为空）',
  `kind` VARCHAR(32) NOT NULL DEFAULT 'qa' COMMENT 'qa/fact/preference/interest 等',
  `content` TEXT COMMENT '记忆正文（自包含陈述句）',
  `keywords_json` TEXT COMMENT '关键词 JSON 数组',
  `meta_json` TEXT COMMENT '场景扩展信息 JSON',
  `importance` TINYINT NOT NULL DEFAULT 3 COMMENT '重要度 1-5',
  `confidence` TINYINT NOT NULL DEFAULT 80 COMMENT '置信度 0-100',
  `access_count` INT NOT NULL DEFAULT 0 COMMENT '被召回次数',
  `last_access_at` BIGINT NOT NULL DEFAULT 0 COMMENT '最近召回时间（秒）',
  `valid_from` BIGINT NOT NULL DEFAULT 0 COMMENT '生效时间（秒）',
  `valid_to` BIGINT NOT NULL DEFAULT 0 COMMENT '失效时间（秒），0=仍有效',
  `superseded_by` BIGINT NOT NULL DEFAULT 0 COMMENT '取代它的新记忆 id（时间有效性）',
  `version` INT NOT NULL DEFAULT 1 COMMENT '版本号（每次取代 +1）',
  `source_session_id` BIGINT NOT NULL DEFAULT 0 COMMENT '来源会话 id',
  `source_message_id` BIGINT NOT NULL DEFAULT 0 COMMENT '来源消息 id',
  `source` VARCHAR(16) NOT NULL DEFAULT 'extract' COMMENT 'extract/merge/manual',
  `content_hash` CHAR(64) NOT NULL DEFAULT '' COMMENT '正文 sha256',
  `embed_model` VARCHAR(128) NOT NULL DEFAULT '' COMMENT '向量化所用模型',
  `embed_status` TINYINT NOT NULL DEFAULT 0 COMMENT '0 待向量化 1 已同步 2 失败',
  `status` TINYINT NOT NULL DEFAULT 1 COMMENT '1 有效 0 已失效/归档',
  `created_at` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间（秒）',
  `updated_at` BIGINT NOT NULL DEFAULT 0 COMMENT '更新时间（秒）',
  PRIMARY KEY (`id`),
  KEY `idx_owner_scope` (`namespace`, `owner_type`, `owner_id`, `status`, `valid_to`, `scope`, `scene`, `scene_id`),
  KEY `idx_owner_updated` (`namespace`, `owner_type`, `owner_id`, `status`, `updated_at`),
  KEY `idx_owner_hash` (`namespace`, `owner_type`, `owner_id`, `content_hash`),
  KEY `idx_source_session` (`source_session_id`),
  KEY `idx_embed` (`embed_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 用户记忆条目（时间有效性：被取代不物理删除）';

CREATE TABLE IF NOT EXISTS `ai_memory_job` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '任务 id',
  `type` VARCHAR(16) NOT NULL DEFAULT 'extract' COMMENT '任务类型：extract',
  `namespace` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '命名空间',
  `owner_type` VARCHAR(16) NOT NULL DEFAULT 'user' COMMENT '归属类型',
  `owner_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '归属 id',
  `session_id` BIGINT NOT NULL DEFAULT 0 COMMENT '会话 id',
  `from_message_id` BIGINT NOT NULL DEFAULT 0 COMMENT '覆盖消息起始 id（不含）',
  `to_message_id` BIGINT NOT NULL DEFAULT 0 COMMENT '覆盖消息结束 id（含）',
  `status` TINYINT NOT NULL DEFAULT 0 COMMENT '0 待处理 1 处理中 2 成功 3 失败',
  `retry_count` INT NOT NULL DEFAULT 0 COMMENT '已尝试次数',
  `error` VARCHAR(500) NOT NULL DEFAULT '' COMMENT '最近一次失败原因',
  `created_at` BIGINT NOT NULL DEFAULT 0 COMMENT '创建时间（秒）',
  `started_at` BIGINT NOT NULL DEFAULT 0 COMMENT '开始处理时间（秒）',
  `finished_at` BIGINT NOT NULL DEFAULT 0 COMMENT '结束时间（秒）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_type_session_to` (`type`, `session_id`, `to_message_id`),
  KEY `idx_status_id` (`status`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 记忆异步任务（摘要/抽取）';

CREATE TABLE IF NOT EXISTS `ai_user_interest` (
  `id` BIGINT NOT NULL AUTO_INCREMENT COMMENT '主键',
  `namespace` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '命名空间',
  `owner_type` VARCHAR(16) NOT NULL DEFAULT 'user' COMMENT '归属类型',
  `owner_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '归属 id',
  `tag_type` VARCHAR(16) NOT NULL DEFAULT 'topic' COMMENT '标签类型：topic/category/author 等',
  `tag_value` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '标签值',
  `score` DOUBLE NOT NULL DEFAULT 0 COMMENT '综合得分（重要度×时间衰减累加）',
  `source` VARCHAR(16) NOT NULL DEFAULT 'memory' COMMENT '来源：memory/behavior',
  `updated_at` BIGINT NOT NULL DEFAULT 0 COMMENT '更新时间（秒）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_owner_tag` (`namespace`, `owner_type`, `owner_id`, `tag_type`, `tag_value`),
  KEY `idx_owner_score` (`namespace`, `owner_type`, `owner_id`, `score`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 用户兴趣画像（L3，与记忆分开）';