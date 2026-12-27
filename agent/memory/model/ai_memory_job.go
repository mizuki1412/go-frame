package model

import "github.com/mizuki1412/go-frame/pkg/class"

// 任务类型
const (
	JobTypeExtract = "extract" // 会话摘要 + 记忆抽取
)

// 任务状态
const (
	JobStatusPending = 0 // 待处理
	JobStatusRunning = 1 // 处理中（已被抢占）
	JobStatusDone    = 2 // 成功
	JobStatusFailed  = 3 // 失败（超过重试次数）
)

// AiMemoryJob 异步任务（摘要/抽取），唯一键 (type, session_id, to_message_id) 保证幂等
type AiMemoryJob struct {
	Id            int64        `json:"id" db:"id" pk:"true" table:"ai_memory_job" auto:"true" comment:"任务 id"`
	Type          class.String `json:"type" db:"type" comment:"任务类型：extract"`
	Namespace     class.String `json:"namespace" db:"namespace" comment:"命名空间"`
	OwnerType     class.String `json:"owner_type" db:"owner_type" comment:"归属类型"`
	OwnerId       class.String `json:"owner_id" db:"owner_id" comment:"归属 id"`
	SessionId     class.Int64  `json:"session_id" db:"session_id" comment:"会话 id"`
	FromMessageId class.Int64  `json:"from_message_id" db:"from_message_id" comment:"覆盖消息起始 id（不含）"`
	ToMessageId   class.Int64  `json:"to_message_id" db:"to_message_id" comment:"覆盖消息结束 id（含）"`
	Status        class.Int32  `json:"status" db:"status" comment:"0 待处理 1 处理中 2 成功 3 失败"`
	RetryCount    class.Int32  `json:"retry_count" db:"retry_count" comment:"已尝试次数"`
	Error         class.String `json:"error" db:"error" comment:"最近一次失败原因"`
	CreatedAt     class.Int64  `json:"created_at" db:"created_at" comment:"创建时间（秒）"`
	StartedAt     class.Int64  `json:"started_at" db:"started_at" comment:"开始处理时间（秒）"`
	FinishedAt    class.Int64  `json:"finished_at" db:"finished_at" comment:"结束时间（秒）"`
}
