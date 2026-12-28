package logkit

// AI 交互日志：记录用户输入、agent 发给 LLM 的完整请求与 LLM 回复，供异常分析、数据流分析使用。
//
// 存储走通用按日分类日志（见 daily.go）：<日志目录>/ai-chat/<YYYY-MM-DD>.log，JSON Lines，
// 每行一条事件（type=input 用户输入 / type=llm 一次模型调用）；字段可增可减、追加即写、
// 单行损坏不影响其他记录。单文件超 logger.max-size（MB）按 <日期>.1.log…… 顺延，
// 超 logger.max-remain 天（含当天）的日期文件自动清理。开关 logger.aiLog（默认 true），
// 未配置 logger.path（未开启文件日志）时不生效。agent/runtime 已在模型层自动埋点。

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/rs/xid"
)

// AI 交互日志事件类型（AIEvent.Type）
const (
	// AIEventInput 用户输入（一轮交互开始）
	AIEventInput = "input"
	// AIEventLLM 一次 LLM 调用（agent 发给 LLM 的请求 + LLM 回复）
	AIEventLLM = "llm"
)

// AIEvent AI 交互日志中的一条记录（JSONL 的一行）。
// input 与 llm 两类事件共用同一结构，按 Type 区分字段含义。
type AIEvent struct {
	Time      string         `json:"time"`                // 事件时间（RFC3339Nano，项目时区）
	Type      string         `json:"type"`                // input（用户输入）/ llm（模型调用）
	Scene     string         `json:"scene,omitempty"`     // 业务场景（如 bookai / book_reading_assistant / chat_completion）
	TurnID    string         `json:"turnId,omitempty"`    // 一次用户交互的关联 id：同轮所有 LLM 调用（含工具循环、摘要压缩）共用
	Seq       int            `json:"seq,omitempty"`       // type=llm：本轮内第几次 LLM 调用，从 1 递增
	UserID    string         `json:"userId,omitempty"`    // 用户标识（可选）
	SessionID string         `json:"sessionId,omitempty"` // 会话标识（可选）
	Input     string         `json:"input,omitempty"`     // type=input：用户原始输入
	Meta      map[string]any `json:"meta,omitempty"`      // 业务附加字段（如 bookId），原样透传

	// --- type=llm ---
	Model      string      `json:"model,omitempty"`      // 模型名
	Stream     bool        `json:"stream,omitempty"`     // 是否流式调用
	Tools      []AITool    `json:"tools,omitempty"`      // 本次调用提供给模型的工具定义
	Messages   []AIMessage `json:"messages,omitempty"`   // agent 发给 LLM 的完整消息（system/history/user/tool/assistant）
	Response   *AIMessage  `json:"response,omitempty"`   // LLM 回复（流式为拼接后的完整消息）
	Usage      *AIUsage    `json:"usage,omitempty"`      // token 用量
	DurationMs int64       `json:"durationMs,omitempty"` // 调用耗时（毫秒）
	Error      string      `json:"error,omitempty"`      // 调用失败时的错误信息
}

// AIMessage 日志中的一条对话消息（与具体模型协议无关的归一化结构）
type AIMessage struct {
	Role       string       `json:"role"`
	Content    string       `json:"content,omitempty"`
	Reasoning  string       `json:"reasoning,omitempty"`
	Name       string       `json:"name,omitempty"`
	ToolCallID string       `json:"toolCallId,omitempty"`
	ToolName   string       `json:"toolName,omitempty"`
	ToolCalls  []AIToolCall `json:"toolCalls,omitempty"`
}

// AIToolCall 模型发起的工具调用
type AIToolCall struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
}

// AITool 提供给模型的工具定义摘要
type AITool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// AIUsage token 用量
type AIUsage struct {
	PromptTokens     int `json:"promptTokens,omitempty"`
	CompletionTokens int `json:"completionTokens,omitempty"`
	TotalTokens      int `json:"totalTokens,omitempty"`
	ReasoningTokens  int `json:"reasoningTokens,omitempty"`
}

// AIMeta 业务附加到一轮 AI 交互日志的元信息（可选）
type AIMeta struct {
	Scene     string         // 业务场景
	UserID    string         // 用户标识
	SessionID string         // 会话标识
	Fields    map[string]any // 业务附加字段
}

// AITurnInfo 一轮 AI 交互的日志上下文（由 WithAITurn/EnsureAITurn 创建，随 context 传递）。
type AITurnInfo struct {
	TurnID    string
	Scene     string
	UserID    string
	SessionID string
	Fields    map[string]any
	seq       atomic.Int64
}

// NextSeq 分配本轮内下一个 LLM 调用序号（从 1 起），并发安全。
func (t *AITurnInfo) NextSeq() int {
	return int(t.seq.Add(1))
}

type aiTurnCtxKey struct{}

// AINewID 生成一个日志关联 id（turnId 等）
func AINewID() string {
	return xid.New().String()
}

// AINowString 当前时间字符串（RFC3339Nano，项目时区）
func AINowString() string {
	return time.Now().In(logLocation()).Format(time.RFC3339Nano)
}

// WithAITurn 开始一轮 AI 交互：分配 turnId、立即记录一条用户输入事件（type=input），
// 返回携带轮次信息的 ctx。同一轮内后续所有 LLM 调用（含 ReAct 工具循环、摘要压缩）
// 都会带上同一个 turnId 并按 Seq 递增。
func WithAITurn(ctx context.Context, input string, meta AIMeta) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	ti := &AITurnInfo{
		TurnID:    AINewID(),
		Scene:     meta.Scene,
		UserID:    meta.UserID,
		SessionID: meta.SessionID,
		Fields:    meta.Fields,
	}
	ctx = context.WithValue(ctx, aiTurnCtxKey{}, ti)
	AIWrite(AIEvent{
		Type:      AIEventInput,
		Scene:     ti.Scene,
		TurnID:    ti.TurnID,
		UserID:    ti.UserID,
		SessionID: ti.SessionID,
		Input:     input,
		Meta:      ti.Fields,
	})
	return ctx
}

// EnsureAITurn 若 ctx 尚未绑定轮次则按 meta 调 WithAITurn 创建；已绑定则原样返回。
// 供 agent/runtime 入口在业务未显式开启轮次时兜底。
func EnsureAITurn(ctx context.Context, input string, meta AIMeta) context.Context {
	if AITurnFrom(ctx) != nil {
		return ctx
	}
	return WithAITurn(ctx, input, meta)
}

// AITurnFrom 取出 ctx 中绑定的一轮 AI 交互信息；未绑定返回 nil。
func AITurnFrom(ctx context.Context) *AITurnInfo {
	if ctx == nil {
		return nil
	}
	ti, _ := ctx.Value(aiTurnCtxKey{}).(*AITurnInfo)
	return ti
}

// AIEnabled 是否开启 AI 交互日志（配置 logger.aiLog 且配置了 logger.path）。
// 供调用方在构造昂贵日志字段（消息转换等）之前短路。
func AIEnabled() bool {
	if !configkit.GetBool(LogAiLog, true) {
		return false
	}
	return Daily(CategoryAIChat).Enabled()
}

// AIWrite 提交一条 AI 交互日志（异步写盘，不阻塞调用方）。
// 未开启、序列化/写盘失败或队列已满时静默丢弃（队列满会经 logkit.Error 提示）。
func AIWrite(ev AIEvent) {
	if !configkit.GetBool(LogAiLog, true) {
		return
	}
	if ev.Time == "" {
		ev.Time = AINowString()
	}
	Daily(CategoryAIChat).Append(ev)
}

// AIFlush 等待当前队列中已提交的 AI 交互日志全部落盘（测试与进程优雅退出用）；最多等 5 秒。
func AIFlush() {
	Daily(CategoryAIChat).Flush()
}

// AIClose 把已入队的 AI 交互日志落盘并关闭文件（进程优雅退出/测试用）；Close 后再写为空操作。
func AIClose() {
	Daily(CategoryAIChat).Close()
}

// String 便于调试输出一条事件的摘要
func (e AIEvent) String() string {
	return fmt.Sprintf("aievent{type=%s scene=%s turn=%s seq=%d}", e.Type, e.Scene, e.TurnID, e.Seq)
}
