package model

import "github.com/mizuki1412/go-frame/pkg/class"

// 消息状态
const (
	MessageStatusInterrupted = 0 // 中断/失败（不参与历史与抽取）
	MessageStatusComplete    = 1 // 完整
)

// 消息来源
const (
	MessageSourceServer = 1 // 服务端产生
	MessageSourceClient = 2 // 客户端上传的历史导入（仅作上下文，不参与记忆抽取）
)

// ChatMessage 会话中的一条消息（一行一条，避免单 JSON 列的并发读改写）
type ChatMessage struct {
	Id               int64        `json:"id" db:"id" pk:"true" table:"ai_chat_message" auto:"true" comment:"消息 id"`
	SessionId        class.Int64  `json:"session_id" db:"session_id" comment:"会话 id"`
	Namespace        class.String `json:"namespace" db:"namespace" comment:"命名空间"`
	OwnerType        class.String `json:"owner_type" db:"owner_type" comment:"归属类型"`
	OwnerId          class.String `json:"owner_id" db:"owner_id" comment:"归属 id"`
	Scene            class.String `json:"scene" db:"scene" comment:"场景类型"`
	SceneId          class.String `json:"scene_id" db:"scene_id" comment:"场景对象 id"`
	Role             class.String `json:"role" db:"role" comment:"user / assistant"`
	Content          class.String `json:"content" db:"content" comment:"消息正文"`
	ContextJson      class.String `json:"context_json" db:"context_json" comment:"本轮场景上下文 JSON（quote/chapter 等）"`
	RefsJson         class.String `json:"refs_json" db:"refs_json" comment:"引用片段 JSON"`
	PromptTokens     class.Int32  `json:"prompt_tokens" db:"prompt_tokens" comment:"输入 token"`
	CompletionTokens class.Int32  `json:"completion_tokens" db:"completion_tokens" comment:"输出 token"`
	Model            class.String `json:"model" db:"model" comment:"模型名"`
	LatencyMs        class.Int32  `json:"latency_ms" db:"latency_ms" comment:"耗时（毫秒）"`
	Status           class.Int32  `json:"status" db:"status" comment:"1 完整 0 中断"`
	Source           class.Int32  `json:"source" db:"source" comment:"1 服务端 2 客户端历史导入"`
	CreatedAt        class.Int64  `json:"created_at" db:"created_at" comment:"创建时间（秒）"`
}
