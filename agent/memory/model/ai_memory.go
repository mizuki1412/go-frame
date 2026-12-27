package model

import "github.com/mizuki1412/go-frame/pkg/class"

// 记忆作用域
const (
	ScopeScene  = "scene"  // 限定在某个场景对象内（如某一本书）
	ScopeGlobal = "global" // 用户全局（偏好、背景事实）
)

// 记忆类型（开放集合，框架只约定常用取值的语义）
const (
	KindQA         = "qa"         // 场景对象内问过的问答结论
	KindFact       = "fact"       // 用户自述的背景/事实
	KindPreference = "preference" // 回答方式/阅读偏好
	KindInterest   = "interest"   // 主题兴趣信号（画像用）
)

// 记忆状态
const (
	MemoryStatusInactive = 0 // 已失效/归档（被取代或被删除；行保留用于回溯）
	MemoryStatusActive   = 1 // 有效
)

// 向量同步状态
const (
	EmbedStatusPending = 0 // 待向量化
	EmbedStatusSynced  = 1 // 已同步到 Qdrant
	EmbedStatusFailed  = 2 // 同步失败，等待重试
)

// AiMemory 记忆条目（Qdrant 的源数据；时间有效性：被 UPDATE/DELETE 时不物理删除，
// 写入 valid_to + superseded_by，新版本作为新行插入）
type AiMemory struct {
	Id              int64        `json:"id" db:"id" pk:"true" table:"ai_memory" auto:"true" comment:"记忆 id（Qdrant point id）"`
	Namespace       class.String `json:"namespace" db:"namespace" comment:"命名空间"`
	OwnerType       class.String `json:"owner_type" db:"owner_type" comment:"归属类型"`
	OwnerId         class.String `json:"owner_id" db:"owner_id" comment:"归属 id"`
	Scope           class.String `json:"scope" db:"scope" comment:"scene 场景对象内 / global 用户全局"`
	Scene           class.String `json:"scene" db:"scene" comment:"场景类型"`
	SceneId         class.String `json:"scene_id" db:"scene_id" comment:"场景对象 id（global 时为空）"`
	Kind            class.String `json:"kind" db:"kind" comment:"qa/fact/preference/interest 等"`
	Content         class.String `json:"content" db:"content" comment:"记忆正文（自包含陈述句）"`
	KeywordsJson    class.String `json:"keywords_json" db:"keywords_json" comment:"关键词 JSON 数组"`
	MetaJson        class.String `json:"meta_json" db:"meta_json" comment:"场景扩展信息 JSON"`
	Importance      class.Int32  `json:"importance" db:"importance" comment:"重要度 1-5"`
	Confidence      class.Int32  `json:"confidence" db:"confidence" comment:"置信度 0-100"`
	AccessCount     class.Int32  `json:"access_count" db:"access_count" comment:"被召回次数"`
	LastAccessAt    class.Int64  `json:"last_access_at" db:"last_access_at" comment:"最近召回时间（秒）"`
	ValidFrom       class.Int64  `json:"valid_from" db:"valid_from" comment:"生效时间（秒）"`
	ValidTo         class.Int64  `json:"valid_to" db:"valid_to" comment:"失效时间（秒），0=仍有效"`
	SupersededBy    class.Int64  `json:"superseded_by" db:"superseded_by" comment:"取代它的新记忆 id（时间有效性）"`
	Version         class.Int32  `json:"version" db:"version" comment:"版本号（每次取代 +1）"`
	SourceSessionId class.Int64  `json:"source_session_id" db:"source_session_id" comment:"来源会话 id"`
	SourceMessageId class.Int64  `json:"source_message_id" db:"source_message_id" comment:"来源消息 id"`
	Source          class.String `json:"source" db:"source" comment:"extract/merge/manual"`
	ContentHash     class.String `json:"content_hash" db:"content_hash" comment:"正文 sha256"`
	EmbedModel      class.String `json:"embed_model" db:"embed_model" comment:"向量化所用模型"`
	EmbedStatus     class.Int32  `json:"embed_status" db:"embed_status" comment:"0 待向量化 1 已同步 2 失败"`
	Status          class.Int32  `json:"status" db:"status" comment:"1 有效 0 已失效/归档"`
	CreatedAt       class.Int64  `json:"created_at" db:"created_at" comment:"创建时间（秒）"`
	UpdatedAt       class.Int64  `json:"updated_at" db:"updated_at" comment:"更新时间（秒）"`
}

// IsActive 记忆是否有效（status=1 且未被时间失效）
func (m *AiMemory) IsActive() bool {
	return m != nil && m.Status.Int32 == MemoryStatusActive && m.ValidTo.Int64 == 0
}
