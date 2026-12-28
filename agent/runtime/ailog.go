package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

// loggingChatModel 包装 model.ToolCallingChatModel，把每次 LLM 调用的
// 「agent 发给 LLM 的完整消息 + 工具定义 + LLM 回复 + 用量/耗时/错误」记录到
// logkit 的 AI 交互日志（按日文件 <logkit 日志目录>/ai-chat/<日期>.log，JSON Lines）。
//
// 放在模型层而不是业务调用点：NewRunner / StreamToolAgent / ChatCompletion /
// ChatCompletionVision 以及 summarization 中间件等所有经 NewChatModel 的调用
// 都会自动覆盖，且记录的是模型实际收到的输入（含 system 指令、历史、工具结果）。
type loggingChatModel struct {
	base  model.ToolCallingChatModel
	tools []*schema.ToolInfo // 经 WithTools 绑定的工具（调用点也可经 model.WithTools 选项传入）
}

var _ model.ToolCallingChatModel = (*loggingChatModel)(nil)

// wrapChatModel 给 ChatModel 套上日志包装；已包装过的直接返回，避免重复记录
func wrapChatModel(cm model.ToolCallingChatModel) model.ToolCallingChatModel {
	if cm == nil {
		return nil
	}
	if _, ok := cm.(*loggingChatModel); ok {
		return cm
	}
	return &loggingChatModel{base: cm}
}

func (m *loggingChatModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	nm, err := m.base.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &loggingChatModel{base: nm, tools: tools}, nil
}

func (m *loggingChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if !logkit.AIEnabled() {
		return m.base.Generate(ctx, input, opts...)
	}
	start := time.Now()
	resp, err := m.base.Generate(ctx, input, opts...)
	recordLLMCall(ctx, m.toolInfos(opts), input, resp, err, false, start)
	return resp, err
}

func (m *loggingChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if !logkit.AIEnabled() {
		return m.base.Stream(ctx, input, opts...)
	}
	start := time.Now()
	sr, err := m.base.Stream(ctx, input, opts...)
	if err != nil {
		recordLLMCall(ctx, m.toolInfos(opts), input, nil, err, true, start)
		return nil, err
	}
	// 复制流：调用方消费 copies[0]，日志 goroutine 消费 copies[1] 收集完整回复后落一条记录
	copies := sr.Copy(2)
	tools := m.toolInfos(opts)
	go func() {
		defer copies[1].Close()
		var frames []*schema.Message
		var streamErr error
		for {
			frame, rerr := copies[1].Recv()
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				streamErr = rerr
				break
			}
			if frame != nil {
				frames = append(frames, frame)
			}
		}
		var resp *schema.Message
		if len(frames) > 0 {
			if merged, cerr := schema.ConcatMessages(frames); cerr == nil {
				resp = merged
			} else {
				resp = frames[len(frames)-1]
				if streamErr == nil {
					streamErr = cerr
				}
			}
		}
		recordLLMCall(ctx, tools, input, resp, streamErr, true, start)
	}()
	return copies[0], nil
}

// toolInfos 本次调用实际提供给模型的工具：优先取 model.WithTools 选项，其次取 WithTools 绑定的
func (m *loggingChatModel) toolInfos(opts []model.Option) []*schema.ToolInfo {
	if common := model.GetCommonOptions(nil, opts...); len(common.Tools) > 0 {
		return common.Tools
	}
	return m.tools
}

// recordLLMCall 组装并提交一条 type=llm 的 AI 交互日志
func recordLLMCall(ctx context.Context, tools []*schema.ToolInfo, input []*schema.Message,
	resp *schema.Message, callErr error, stream bool, start time.Time) {
	ev := logkit.AIEvent{
		Time:       logkit.AINowString(),
		Type:       logkit.AIEventLLM,
		Scene:      "llm",
		Model:      configkit.GetString(configkit.LLMModel),
		Stream:     stream,
		Tools:      toAILogTools(tools),
		Messages:   toAILogMessages(input),
		DurationMs: time.Since(start).Milliseconds(),
	}
	if ti := logkit.AITurnFrom(ctx); ti != nil {
		ev.TurnID = ti.TurnID
		ev.Seq = ti.NextSeq()
		if ti.Scene != "" {
			ev.Scene = ti.Scene
		}
		ev.UserID = ti.UserID
		ev.SessionID = ti.SessionID
		ev.Meta = ti.Fields
	} else {
		// 未经 WithAITurn/EnsureAITurn 的直接模型调用：单次调用自成一组，仍可按时间顺序分析
		ev.TurnID = logkit.AINewID()
		ev.Seq = 1
	}
	if resp != nil {
		ev.Response = toAILogMessage(resp)
		ev.Usage = toAILogUsage(resp)
	}
	if callErr != nil {
		ev.Error = callErr.Error()
	}
	logkit.AIWrite(ev)
}

// toAILogMessages 转换消息列表（跳过 nil）
func toAILogMessages(msgs []*schema.Message) []logkit.AIMessage {
	out := make([]logkit.AIMessage, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		out = append(out, *toAILogMessage(m))
	}
	return out
}

// toAILogMessage 把 eino 消息归一化为日志消息：
// 多模态文本拼接进 Content，图片等二进制内容只保留占位（避免 data URL 把日志撑爆）。
func toAILogMessage(m *schema.Message) *logkit.AIMessage {
	if m == nil {
		return nil
	}
	out := &logkit.AIMessage{
		Role:       string(m.Role),
		Content:    m.Content,
		Reasoning:  m.ReasoningContent,
		Name:       m.Name,
		ToolCallID: m.ToolCallID,
		ToolName:   m.ToolName,
	}
	var parts []string
	if out.Content != "" {
		parts = append(parts, out.Content)
	}
	if len(m.MultiContent) > 0 {
		parts = append(parts, multiContentText(m.MultiContent))
	}
	if len(m.UserInputMultiContent) > 0 {
		parts = append(parts, inputMultiContentText(m.UserInputMultiContent))
	}
	if len(m.AssistantGenMultiContent) > 0 {
		parts = append(parts, outputMultiContentText(m.AssistantGenMultiContent))
	}
	out.Content = strings.Join(parts, "\n")
	for _, tc := range m.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, logkit.AIToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	return out
}

// multiContentText 旧版多模态内容转文本
func multiContentText(parts []schema.ChatMessagePart) string {
	var sb strings.Builder
	for _, p := range parts {
		switch p.Type {
		case schema.ChatMessagePartTypeText:
			sb.WriteString(p.Text)
		case schema.ChatMessagePartTypeImageURL:
			url := ""
			if p.ImageURL != nil {
				url = p.ImageURL.URL
				if url == "" {
					url = p.ImageURL.URI
				}
			}
			sb.WriteString(mediaPlaceholder("图片", url))
		default:
			sb.WriteString(fmt.Sprintf("[%s 已省略]", p.Type))
		}
	}
	return sb.String()
}

// inputMultiContentText 新版用户多模态输入转文本（非文本只留占位）
func inputMultiContentText(parts []schema.MessageInputPart) string {
	var sb strings.Builder
	for _, p := range parts {
		switch p.Type {
		case schema.ChatMessagePartTypeText:
			sb.WriteString(p.Text)
		case schema.ChatMessagePartTypeImageURL:
			sb.WriteString("[图片已省略]")
		default:
			sb.WriteString(fmt.Sprintf("[%s 已省略]", p.Type))
		}
	}
	return sb.String()
}

// outputMultiContentText 模型多模态输出转文本（仅保留文本内容）
func outputMultiContentText(parts []schema.MessageOutputPart) string {
	var sb strings.Builder
	for _, p := range parts {
		switch p.Type {
		case schema.ChatMessagePartTypeText:
			sb.WriteString(p.Text)
		default:
			sb.WriteString(fmt.Sprintf("[%s 已省略]", p.Type))
		}
	}
	return sb.String()
}

// mediaPlaceholder 媒体地址占位：内联 data URL（base64）不写入日志，只记长度
func mediaPlaceholder(kind, url string) string {
	if url == "" {
		return "[" + kind + "已省略]"
	}
	if strings.HasPrefix(url, "data:") {
		return fmt.Sprintf("[%s已省略：内联 data URL，%d 字符]", kind, len(url))
	}
	return "[" + kind + ": " + url + "]"
}

// toAILogUsage 提取响应 token 用量
func toAILogUsage(resp *schema.Message) *logkit.AIUsage {
	if resp == nil || resp.ResponseMeta == nil || resp.ResponseMeta.Usage == nil {
		return nil
	}
	u := resp.ResponseMeta.Usage
	return &logkit.AIUsage{
		PromptTokens:     u.PromptTokens,
		CompletionTokens: u.CompletionTokens,
		TotalTokens:      u.TotalTokens,
		ReasoningTokens:  u.CompletionTokensDetails.ReasoningTokens,
	}
}

// toAILogTools 转换工具定义列表（名称 + 说明 + 参数 JSON Schema）
func toAILogTools(infos []*schema.ToolInfo) []logkit.AITool {
	if len(infos) == 0 {
		return nil
	}
	out := make([]logkit.AITool, 0, len(infos))
	for _, ti := range infos {
		if ti == nil {
			continue
		}
		t := logkit.AITool{Name: ti.Name, Description: ti.Desc}
		// ParamsOneOf 的字段未导出，直接 json.Marshal 得到 {}；须经 ToJSONSchema 转成真实参数 schema
		if ti.ParamsOneOf != nil {
			if js, err := ti.ParamsOneOf.ToJSONSchema(); err == nil && js != nil {
				if b, err := json.Marshal(js); err == nil && string(b) != "null" {
					t.Parameters = b
				}
			}
		}
		out = append(out, t)
	}
	return out
}
