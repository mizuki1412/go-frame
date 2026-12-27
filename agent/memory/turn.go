package memory

import (
	"context"
	"strings"
	"time"

	"github.com/mizuki1412/go-frame/agent/memory/model"
	"github.com/mizuki1412/go-frame/pkg/library/stringkit"
)

// 一轮 AI 对话的会话生命周期门面：把「解析/续接会话 → 导入旧客户端历史 → 加载最近历史 →
// 落用户消息 → 生成成功后落助手消息并触发记忆抽取 / 失败标记中断」这套各业务重复的胶水
// 集中到内核；业务只关心鉴权、检索、Prompt 与工具。
const (
	defaultHistoryLimit   = 6
	defaultLegacyMaxMsgs  = 6
	defaultLegacyMaxRunes = 1200
	// turnCompleteTimeout 回答落库的最长写库时间（脱离请求取消，客户端收到 done 立即断开也不丢记录）
	turnCompleteTimeout = 10 * time.Second
	// turnAbortTimeout 标记中断消息的最长写库时间
	turnAbortTimeout = 5 * time.Second
)

// TurnOptions 一轮对话的会话准备参数
type TurnOptions struct {
	// Key 会话归属 + 场景（必填）
	Key SessionKey
	// SessionID 显式会话 id；<=0 时续接空闲窗口内同场景对象的最近会话或新建
	SessionID int64
	// HistoryLimit 加载最近多少条完整历史消息（<=0 用默认 6）
	HistoryLimit int
	// LegacyHistory 旧客户端上传的历史（仅会话尚无消息时导入，source=客户端，不参与记忆抽取）
	LegacyHistory []HistoryMessage
	// LegacyMaxMsgs / LegacyMaxRunes 旧历史清洗上限（<=0 用默认 6 条 / 1200 字）
	LegacyMaxMsgs  int
	LegacyMaxRunes int
}

// Turn 一轮对话的会话上下文
type Turn struct {
	Session     *model.ChatSession
	History     *History
	UserMessage *model.ChatMessage // AppendUser 后非空
}

// TurnMeta 助手回答落库时的附加信息
type TurnMeta struct {
	Refs             any // 引用片段（序列化进 refs_json）
	PromptTokens     int
	CompletionTokens int
	Model            string
	LatencyMs        int
}

// BeginTurn 解析/续接会话；会话尚无消息时导入并清洗旧客户端历史；加载最近历史供业务组装模型输入。
// 会话不存在/不属于当前归属时 panic（与 ResolveSession 一致）。
func BeginTurn(ctx context.Context, opts TurnOptions) *Turn {
	session := ResolveSession(ctx, opts.Key, opts.SessionID)
	if session.MsgCount.Int32 == 0 && len(opts.LegacyHistory) > 0 {
		maxMsgs := opts.LegacyMaxMsgs
		if maxMsgs <= 0 {
			maxMsgs = defaultLegacyMaxMsgs
		}
		maxRunes := opts.LegacyMaxRunes
		if maxRunes <= 0 {
			maxRunes = defaultLegacyMaxRunes
		}
		ImportHistory(ctx, session, SanitizeHistory(opts.LegacyHistory, maxMsgs, maxRunes))
	}
	limit := opts.HistoryLimit
	if limit <= 0 {
		limit = defaultHistoryLimit
	}
	return &Turn{Session: session, History: LoadHistory(ctx, session, limit)}
}

// SanitizeHistory 清洗旧客户端历史：角色归一（ai→assistant）、仅保留 user/assistant 非空文本、
// 单条按 maxRunes 截断、只保留最近 maxMsgs 条。
func SanitizeHistory(items []HistoryMessage, maxMsgs, maxRunes int) []HistoryMessage {
	out := make([]HistoryMessage, 0, len(items))
	for _, h := range items {
		role := strings.ToLower(strings.TrimSpace(h.Role))
		if role == "ai" {
			role = "assistant"
		}
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(h.Content)
		if content == "" {
			continue
		}
		if maxRunes > 0 {
			content = stringkit.TruncateRunes(content, maxRunes)
		}
		out = append(out, HistoryMessage{Role: role, Content: content})
	}
	if maxMsgs > 0 && len(out) > maxMsgs {
		out = out[len(out)-maxMsgs:]
	}
	return out
}

// AppendUser 落本轮用户消息（含可选场景上下文），供 SSE 首帧回传 message id。
func (t *Turn) AppendUser(ctx context.Context, content string, msgCtx map[string]any) *model.ChatMessage {
	if t == nil || t.Session == nil {
		panic("会话不存在")
	}
	msg := AppendMessage(ctx, t.Session, MessageInput{Role: "user", Content: content, Context: msgCtx})
	t.UserMessage = msg
	return msg
}

// Complete 在生成成功后落助手完整回答并触发记忆抽取（AfterTurn）。
// 使用脱离请求取消的 ctx 与独立超时：客户端收到 done 后立即断开也不会丢记录；
// 写库失败只记日志，不影响主回答链路。
func (t *Turn) Complete(ctx context.Context, answer string, meta TurnMeta) {
	if t == nil || t.Session == nil {
		return
	}
	safeRun("turn_complete", func() {
		if ctx == nil {
			ctx = context.Background()
		}
		pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnCompleteTimeout)
		defer cancel()
		AppendMessage(pctx, t.Session, MessageInput{
			Role:             "assistant",
			Content:          answer,
			Refs:             meta.Refs,
			PromptTokens:     meta.PromptTokens,
			CompletionTokens: meta.CompletionTokens,
			Model:            meta.Model,
			LatencyMs:        meta.LatencyMs,
		})
		AfterTurn(pctx, t.Session.Id)
	})
}

// Abort 生成失败或用户中途断开时，把本轮用户消息标记为中断并回退消息计数，
// 避免后续历史出现无回答的悬挂提问；失败只记日志。
func (t *Turn) Abort() {
	if t == nil || t.UserMessage == nil || t.UserMessage.Id <= 0 {
		return
	}
	msgID := t.UserMessage.Id
	safeRun("turn_abort", func() {
		pctx, cancel := context.WithTimeout(context.Background(), turnAbortTimeout)
		defer cancel()
		MarkInterrupted(pctx, msgID)
	})
}
