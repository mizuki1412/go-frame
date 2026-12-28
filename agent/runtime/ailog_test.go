package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

// TestToAILogMessage 消息归一化：多模态文本拼接、内联图片 data URL 只留占位、工具调用与用量字段保留
func TestToAILogMessage(t *testing.T) {
	msg := &schema.Message{
		Role:    schema.User,
		Content: "首段",
		MultiContent: []schema.ChatMessagePart{
			{Type: schema.ChatMessagePartTypeText, Text: "请看图"},
			{Type: schema.ChatMessagePartTypeImageURL, ImageURL: &schema.ChatMessageImageURL{
				URL: "data:image/png;base64," + strings.Repeat("A", 100),
			}},
		},
	}
	got := toAILogMessage(msg)
	if got.Role != "user" {
		t.Fatalf("role = %q", got.Role)
	}
	if !strings.Contains(got.Content, "首段") || !strings.Contains(got.Content, "请看图") {
		t.Fatalf("文本内容丢失: %q", got.Content)
	}
	if strings.Contains(got.Content, "base64") || !strings.Contains(got.Content, "图片已省略") {
		t.Fatalf("内联图片应替换为占位: %q", got.Content)
	}

	resp := &schema.Message{
		Role:             schema.Assistant,
		Content:          "答案",
		ReasoningContent: "思考过程",
		ToolCalls: []schema.ToolCall{
			{ID: "call-1", Type: "function", Function: schema.FunctionCall{Name: "book_search", Arguments: `{"query":"x"}`}},
		},
		ResponseMeta: &schema.ResponseMeta{Usage: &schema.TokenUsage{
			PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15,
			CompletionTokensDetails: schema.CompletionTokensDetails{ReasoningTokens: 3},
		}},
	}
	out := toAILogMessage(resp)
	if out.Content != "答案" || out.Reasoning != "思考过程" || len(out.ToolCalls) != 1 {
		t.Fatalf("回复转换异常: %+v", out)
	}
	if out.ToolCalls[0].Name != "book_search" || out.ToolCalls[0].Arguments != `{"query":"x"}` {
		t.Fatalf("工具调用转换异常: %+v", out.ToolCalls[0])
	}
	usage := toAILogUsage(resp)
	if usage == nil || usage.PromptTokens != 10 || usage.CompletionTokens != 5 || usage.TotalTokens != 15 || usage.ReasoningTokens != 3 {
		t.Fatalf("用量转换异常: %+v", usage)
	}
	if toAILogUsage(&schema.Message{}) != nil {
		t.Fatal("无 ResponseMeta 时应返回 nil")
	}
}

// fakeLogModel 测试用最小模型：Generate 返回固定消息，Stream 返回固定分片序列
type fakeLogModel struct {
	genResp *schema.Message
	genErr  error
	frames  []*schema.Message
}

func (f *fakeLogModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return f.genResp, f.genErr
}

func (f *fakeLogModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return schema.StreamReaderFromArray(f.frames), nil
}

func (f *fakeLogModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return f, nil
}

// TestLoggingChatModelRecordsEvents 模型包装器：Generate 与 Stream（分片拼接）均落一条 llm 事件，
// 带同一 turnId 与递增 Seq、业务元信息、工具定义和完整回复
func TestLoggingChatModelRecordsEvents(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(logkit.AIClose) // 先关闭日志文件句柄，Windows 下否则无法删除临时目录
	configkit.Set(logkit.LogPath, dir)
	configkit.Set(logkit.LogAiLog, true)
	configkit.Set(logkit.LogMaxSize, 20)
	configkit.Set(logkit.LogMaxRemain, 0)

	fm := &fakeLogModel{
		genResp: &schema.Message{Role: schema.Assistant, Content: "非流式回答"},
		frames: []*schema.Message{
			{Role: schema.Assistant, Content: "流式"},
			{Role: schema.Assistant, Content: "回答"},
		},
	}
	cm := wrapChatModel(fm)
	if _, ok := cm.(*loggingChatModel); !ok {
		t.Fatal("wrapChatModel 应返回 *loggingChatModel")
	}
	if wrapChatModel(cm) != cm {
		t.Fatal("已包装的模型不应重复包装")
	}

	ctx := logkit.WithAITurn(context.Background(), "用户问题", logkit.AIMeta{
		Scene: "bookai", UserID: "42", SessionID: "7", Fields: map[string]any{"bookId": 9},
	})
	tools := []*schema.ToolInfo{{Name: "book_search", Desc: "检索书中内容"}}
	if _, err := cm.Generate(ctx,
		[]*schema.Message{{Role: schema.System, Content: "系统指令"}, {Role: schema.User, Content: "用户问题"}},
		model.WithTools(tools)); err != nil {
		t.Fatal(err)
	}

	sr, err := cm.Stream(ctx, []*schema.Message{{Role: schema.User, Content: "用户问题"}})
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, rerr := sr.Recv(); rerr != nil {
			if rerr != io.EOF {
				t.Fatalf("recv: %v", rerr)
			}
			break
		}
	}
	sr.Close()

	// 流式日志由独立 goroutine 汇总后提交，轮询等待 3 条记录落盘
	var files []string
	var events []logkit.AIEvent
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		files, _ = filepath.Glob(filepath.Join(dir, "ai-chat", "*.log"))
		if len(files) == 1 {
			events = readAILogFile(t, files[0])
			if len(events) >= 3 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	logkit.AIFlush()
	if len(files) != 1 {
		t.Fatalf("期望 1 个 ai-chat 日志文件，实际 %v", files)
	}
	if len(events) != 3 {
		t.Fatalf("期望 3 条事件（input + generate + stream），实际 %d", len(events))
	}
	in, gen, stream := events[0], events[1], events[2]
	if in.Type != logkit.AIEventInput || in.Input != "用户问题" || in.Scene != "bookai" {
		t.Fatalf("input 事件异常: %+v", in)
	}
	if gen.Type != logkit.AIEventLLM || gen.TurnID != in.TurnID || gen.Seq != 1 || gen.Stream {
		t.Fatalf("generate 事件异常: %+v", gen)
	}
	if gen.Scene != "bookai" || gen.UserID != "42" || gen.SessionID != "7" {
		t.Fatalf("generate 事件业务字段异常: %+v", gen)
	}
	if gen.Meta["bookId"] != float64(9) {
		t.Fatalf("generate 事件 meta 异常: %+v", gen.Meta)
	}
	if len(gen.Messages) != 2 || gen.Messages[0].Role != "system" || gen.Messages[1].Content != "用户问题" {
		t.Fatalf("generate 请求消息异常: %+v", gen.Messages)
	}
	if len(gen.Tools) != 1 || gen.Tools[0].Name != "book_search" || gen.Tools[0].Description != "检索书中内容" {
		t.Fatalf("generate 工具定义异常: %+v", gen.Tools)
	}
	if gen.Response == nil || gen.Response.Content != "非流式回答" {
		t.Fatalf("generate 回复异常: %+v", gen.Response)
	}
	if stream.Type != logkit.AIEventLLM || stream.TurnID != in.TurnID || stream.Seq != 2 || !stream.Stream {
		t.Fatalf("stream 事件异常: %+v", stream)
	}
	if stream.Response == nil || stream.Response.Content != "流式回答" {
		t.Fatalf("stream 拼接回复异常: %+v", stream.Response)
	}
}

func readAILogFile(t *testing.T, path string) []logkit.AIEvent {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []logkit.AIEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var ev logkit.AIEvent
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			t.Fatalf("解析日志行失败: %v, line=%s", err, sc.Text())
		}
		out = append(out, ev)
	}
	return out
}

// TestToAILogToolsParameters 工具参数 schema 必须转成真实 JSON Schema（不能是空对象）
func TestToAILogToolsParameters(t *testing.T) {
	infos := []*schema.ToolInfo{{
		Name: "book_search",
		Desc: "在书中检索",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {Type: schema.String, Desc: "检索关键词", Required: true},
		}),
	}}
	tools := toAILogTools(infos)
	if len(tools) != 1 || tools[0].Name != "book_search" {
		t.Fatalf("工具转换异常: %+v", tools)
	}
	if len(tools[0].Parameters) == 0 || !strings.Contains(string(tools[0].Parameters), `"query"`) {
		t.Fatalf("工具参数 schema 丢失: %s", string(tools[0].Parameters))
	}
}

// TestLastToolAgentUserInput 取最后一条用户消息作为本轮用户输入
func TestLastToolAgentUserInput(t *testing.T) {
	msgs := []ToolAgentMessage{
		{Role: "user", Content: "q1"},
		{Role: "assistant", Content: "a1"},
		{Role: "user", Content: "q2"},
	}
	if got := lastToolAgentUserInput(msgs); got != "q2" {
		t.Fatalf("got %q", got)
	}
	if got := lastToolAgentUserInput([]ToolAgentMessage{{Role: "system", Content: "s"}}); got != "" {
		t.Fatalf("got %q", got)
	}
}
