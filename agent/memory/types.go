package memory

import (
	"strconv"
	"strings"
)

// Scope 记忆归属：命名空间 + 归属类型 + 归属 id（默认 namespace=default、owner_type=user）
type Scope struct {
	Namespace string
	OwnerType string
	OwnerID   string
}

// Normalize 补齐默认值并去空白
func (s Scope) Normalize() Scope {
	s.Namespace = strings.TrimSpace(s.Namespace)
	if s.Namespace == "" {
		s.Namespace = "default"
	}
	s.OwnerType = strings.TrimSpace(s.OwnerType)
	if s.OwnerType == "" {
		s.OwnerType = "user"
	}
	s.OwnerID = strings.TrimSpace(s.OwnerID)
	return s
}

// UserScope 用户归属的快捷构造（owner_type=user，owner_id 为 uid 十进制）
func UserScope(namespace string, userID int64) Scope {
	s := Scope{Namespace: namespace, OwnerType: "user", OwnerID: strconv.FormatInt(userID, 10)}
	return s.Normalize()
}

// SessionKey 会话归属 + 场景对象
type SessionKey struct {
	Scope
	Scene   string
	SceneID string
}

func (k SessionKey) normalize() SessionKey {
	k.Scope = k.Scope.Normalize()
	k.Scene = strings.TrimSpace(k.Scene)
	k.SceneID = strings.TrimSpace(k.SceneID)
	return k
}

// HistoryMessage 客户端历史消息（旧客户端兼容导入用）
type HistoryMessage struct {
	Role    string
	Content string
}

// MessageInput 追加一条消息的入参
type MessageInput struct {
	Role             string
	Content          string
	Context          map[string]any // 场景上下文（quote/chapter 等），序列化进 context_json
	Refs             any            // 引用片段，序列化进 refs_json
	PromptTokens     int
	CompletionTokens int
	Model            string
	LatencyMs        int
	Interrupted      bool // true 表示回答中断/失败（不参与历史与抽取），默认完整
	Source           int  // 0 表示按默认服务端来源
}

// RecalledItem 一条被召回的的记忆
type RecalledItem struct {
	Memory   *ModelMemoryBrief `json:"memory,omitempty"`
	Relation string            `json:"relation"` // scene / preference / global / other / cross
	Sim      float64           `json:"sim"`
	Score    float64           `json:"score"`
	Content  string            `json:"content"` // 注入用正文（可能被预算截断）
}

// ModelMemoryBrief 召回结果里的记忆摘要（避免把整行内部字段都暴露给调用方）
type ModelMemoryBrief struct {
	Id          int64  `json:"id"`
	Scope       string `json:"scope"`
	Scene       string `json:"scene"`
	SceneId     string `json:"scene_id"`
	Kind        string `json:"kind"`
	Importance  int    `json:"importance"`
	ValidFrom   int64  `json:"valid_from"`
	AccessCount int    `json:"access_count"`
}

// RecallResult 召回结果：条目 + 渲染好的记忆块（无记忆时 block 为空）
type RecallResult struct {
	Items []RecalledItem `json:"items"`
	Block string         `json:"block"`
}
