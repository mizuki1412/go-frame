// Package model AI 记忆内核（agent/memory）的持久化实体。
// 表名统一 ai_ 前缀：ai_chat_session / ai_chat_message / ai_memory / ai_memory_job / ai_user_interest。
// 通用字段约定：namespace 应用隔离；owner_type + owner_id 记忆归属（默认 user）；
// scene + scene_id 业务场景对象（如 book/22817）；scope = scene | global。
package model

import (
	"github.com/mizuki1412/go-frame/pkg/class"
)

// 会话状态
const (
	SessionStatusActive  = 0 // 进行中
	SessionStatusClosed  = 1 // 已关闭（空闲超时/显式结束）
	SessionStatusDeleted = 2 // 已删除
)

// ChatSession AI 会话（一次连续对话一行）
type ChatSession struct {
	Id           int64        `json:"id" db:"id" pk:"true" table:"ai_chat_session" auto:"true" comment:"会话 id"`
	Namespace    class.String `json:"namespace" db:"namespace" comment:"命名空间（应用标识）"`
	OwnerType    class.String `json:"owner_type" db:"owner_type" comment:"归属类型：user/team/org 等"`
	OwnerId      class.String `json:"owner_id" db:"owner_id" comment:"归属 id"`
	Scene        class.String `json:"scene" db:"scene" comment:"场景类型：book/article/course 等"`
	SceneId      class.String `json:"scene_id" db:"scene_id" comment:"场景对象 id"`
	Title        class.String `json:"title" db:"title" comment:"会话标题（取首个问题前若干字）"`
	Summary      class.String `json:"summary" db:"summary" comment:"滚动摘要（覆盖 summary_msg_id 及之前的消息）"`
	SummaryMsgId class.Int64  `json:"summary_msg_id" db:"summary_msg_id" comment:"摘要与记忆抽取已覆盖到的消息 id"`
	MsgCount     class.Int32  `json:"msg_count" db:"msg_count" comment:"完整消息数（status=1）"`
	Status       class.Int32  `json:"status" db:"status" comment:"0 进行中 1 已关闭 2 已删除"`
	CreatedAt    class.Int64  `json:"created_at" db:"created_at" comment:"创建时间（秒）"`
	UpdatedAt    class.Int64  `json:"updated_at" db:"updated_at" comment:"最近更新时间（秒）"`
}
