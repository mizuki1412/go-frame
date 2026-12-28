package logkit

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/viper"
)

// TestAIInteractionLogging AI 交互日志：轮次上下文（input 事件 + 同 turnId 递增 seq 的 llm 事件）、
// 异步落盘到 <日志目录>/ai-chat/<日期>.log、EnsureAITurn 兜底建轮、logger.aiLog 开关
func TestAIInteractionLogging(t *testing.T) {
	dir := t.TempDir()
	configkit.Set(LogPath, dir)
	configkit.Set(LogMaxSize, 20)
	configkit.Set(LogMaxRemain, 0)
	configkit.Set(LogAiLog, true)
	t.Cleanup(func() {
		AIClose() // 先关闭文件句柄，再清理临时目录与配置
		viper.Set(LogPath, nil)
		viper.Set(LogMaxSize, nil)
		viper.Set(LogMaxRemain, nil)
		viper.Set(LogAiLog, nil)
	})

	if !AIEnabled() {
		t.Fatal("配置 logger.path 且 logger.aiLog 默认 true 时应启用")
	}
	if AITurnFrom(context.Background()) != nil {
		t.Fatal("未绑定轮次的 ctx 不应有 AITurnInfo")
	}

	input := "第一行\n第二行 \"引号\""
	ctx := WithAITurn(context.Background(), input, AIMeta{
		Scene: "bookai", UserID: "42", SessionID: "7",
		Fields: map[string]any{"bookId": 9},
	})
	ti := AITurnFrom(ctx)
	if ti == nil || ti.TurnID == "" {
		t.Fatal("WithAITurn 后应可取到 TurnInfo 且 turnId 非空")
	}
	if same := EnsureAITurn(ctx, "其他", AIMeta{Scene: "other"}); same != ctx {
		t.Fatal("EnsureAITurn 对已绑定轮次的 ctx 应原样返回")
	}
	if got := ti.NextSeq(); got != 1 {
		t.Fatalf("NextSeq = %d，期望 1", got)
	}
	if got := ti.NextSeq(); got != 2 {
		t.Fatalf("NextSeq = %d，期望 2", got)
	}
	AIWrite(AIEvent{
		Type: AIEventLLM, Scene: ti.Scene, TurnID: ti.TurnID, Seq: 1,
		UserID: ti.UserID, SessionID: ti.SessionID, Meta: ti.Fields,
		Model:    "test-model",
		Messages: []AIMessage{{Role: "user", Content: input}},
		Response: &AIMessage{Role: "assistant", Content: "回答"},
	})
	AIFlush()

	files, err := filepath.Glob(filepath.Join(dir, CategoryAIChat, "*.log"))
	if err != nil || len(files) != 1 {
		t.Fatalf("期望 1 个 ai-chat 日志文件, files=%v err=%v", files, err)
	}
	lines := readFileLines(t, files[0])
	if len(lines) != 2 {
		t.Fatalf("期望 2 行（input + llm），实际 %d: %v", len(lines), lines)
	}
	var in, llm AIEvent
	if err := json.Unmarshal([]byte(lines[0]), &in); err != nil {
		t.Fatalf("解析 input 事件失败: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &llm); err != nil {
		t.Fatalf("解析 llm 事件失败: %v", err)
	}
	if in.Type != AIEventInput || in.Input != input || in.TurnID != ti.TurnID || in.Scene != "bookai" {
		t.Fatalf("input 事件异常: %+v", in)
	}
	if in.Meta["bookId"] != float64(9) {
		t.Fatalf("meta 透传异常: %+v", in.Meta)
	}
	if llm.Type != AIEventLLM || llm.TurnID != in.TurnID || llm.Seq != 1 || llm.Model != "test-model" {
		t.Fatalf("llm 事件异常: %+v", llm)
	}
	if llm.Response == nil || llm.Response.Content != "回答" {
		t.Fatalf("llm 回复异常: %+v", llm.Response)
	}
	if llm.UserID != "42" || llm.SessionID != "7" {
		t.Fatalf("llm 用户/会话字段异常: %+v", llm)
	}

	// EnsureAITurn 对未绑定轮次的 ctx 应新建一轮并记录 input
	fresh := EnsureAITurn(context.Background(), "全新输入", AIMeta{Scene: "chat_completion"})
	ti2 := AITurnFrom(fresh)
	if ti2 == nil || ti2.TurnID == ti.TurnID || ti2.Scene != "chat_completion" {
		t.Fatalf("EnsureAITurn 未新建轮次: %+v", ti2)
	}
	AIFlush()
	lines = readFileLines(t, files[0])
	if len(lines) != 3 {
		t.Fatalf("期望 3 行（新增一轮 input），实际 %d", len(lines))
	}
	if !strings.Contains(lines[2], "全新输入") {
		t.Fatalf("新轮次 input 事件内容异常: %s", lines[2])
	}

	// logger.aiLog=false 时关闭 AI 交互日志（不再追加）
	configkit.Set(LogAiLog, false)
	if AIEnabled() {
		t.Fatal("logger.aiLog=false 时 AIEnabled 应为 false")
	}
	AIWrite(AIEvent{Type: AIEventLLM, TurnID: ti.TurnID, Seq: 2})
	AIFlush()
	if got := len(readFileLines(t, files[0])); got != 3 {
		t.Fatalf("关闭后不应再写入，行数 = %d", got)
	}
}
