package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mizuki1412/go-frame/agent/runtime"
	"github.com/mizuki1412/go-frame/agent/tools"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// bindCLI 复刻 cli 的真实调用链：RootCMD(root) 的 init 注册 -> AddChildCMD ->
// decoCmd 中「先 ParseFlags 再 bind(child) 再 loadConfig」的顺序。
// cfg 传 "" 表示不加载配置文件（纯 flag 启动）。
func bindCLI(t *testing.T, cfg string, args ...string) {
	t.Helper()
	viper.Reset()
	root := &cobra.Command{Use: "main"}
	RootCMD(root)
	child := &cobra.Command{Use: "agent", Run: func(c *cobra.Command, args []string) {}}
	root.AddCommand(child)
	if err := child.ParseFlags(args); err != nil {
		t.Fatal(err)
	}
	bind(child)
	if cfg != "" {
		viper.Set("config", cfg)
		loadConfig()
	}
}

// 无配置文件、无命令行传参时，agent/qdrant/embedding 各键取到的值必须与改动前一致：
//   - 带兜底参数的 configkit.Get*(key, def) 命中业务侧 def（viper.IsSet 对未改动的 flag 为 false）；
//   - 不带兜底参数的 configkit.GetString(key) 命中 viper 的 flag 默认值，
//     故 agent/runtime/flags.go 与 agent/tools/flags.go 里配置的默认值
//     必须与业务侧默认值逐项相等（本用例即校验该约束）。
func TestBindAgentQdrantFallsBackToCodeDefault(t *testing.T) {
	bindCLI(t, "")

	if got := configkit.GetInt(runtime.AgentMaxIterations, 20); got != 20 {
		t.Errorf("agent.maxIterations = %d, want 20", got)
	}
	if got := configkit.GetInt(tools.QdrantTopK, 5); got != 5 {
		t.Errorf("qdrant.topK = %d, want 5", got)
	}
	if got := configkit.GetInt(tools.QdrantCandidates, 20); got != 20 {
		t.Errorf("qdrant.candidates = %d, want 20", got)
	}
	if got := configkit.GetInt(tools.QdrantTimeoutSeconds, 30); got != 30 {
		t.Errorf("qdrant.timeoutSeconds = %d, want 30", got)
	}
	if got := configkit.GetInt(tools.EmbeddingTimeoutSeconds, 30); got != 30 {
		t.Errorf("embedding.timeoutSeconds = %d, want 30", got)
	}
	if got := configkit.GetInt(runtime.LLMMaxTokens); got != 0 {
		t.Errorf("llm.maxTokens = %d, want 0", got)
	}
	if got := configkit.GetBool(runtime.AgentStream, true); got != true {
		t.Errorf("agent.stream = %v, want true", got)
	}
	if got := configkit.GetBool(tools.QdrantHybrid, true); got != true {
		t.Errorf("qdrant.hybrid = %v, want true", got)
	}
	// GetString(key) 不带兜底参数时会命中 viper 的 flag 默认值，
	// 故此处断言的正是 agent/runtime/flags.go 与 agent/tools/flags.go 里配置的默认值必须与业务侧默认值一致
	if got := configkit.GetString(runtime.LLMApiType); got != "openai-chat-completions" {
		t.Errorf("llm.apiType = %q, want openai-chat-completions", got)
	}
	if got := configkit.GetString(tools.QdrantCollection); got != "kb" {
		t.Errorf("qdrant.collection = %q, want kb", got)
	}
	if got := configkit.GetString(tools.QdrantVectorName); got != "dense" {
		t.Errorf("qdrant.vectorName = %q, want dense", got)
	}
	if got := configkit.GetString(tools.QdrantTextField); got != "text" {
		t.Errorf("qdrant.textField = %q, want text", got)
	}
	if got := configkit.GetString(tools.QdrantScoreThreshold); got != "0" {
		t.Errorf("qdrant.scoreThreshold = %q, want 0", got)
	}
	for _, k := range []string{
		runtime.LLMBaseUrl, runtime.LLMApiKey, configkit.LLMModel,
		runtime.AgentSkillsDir, runtime.AgentCheckpointDir,
		runtime.AgentWorkspaceDir, runtime.AgentSessionDir,
		tools.QdrantBaseUrl, tools.QdrantApiKey,
		tools.EmbeddingBaseUrl, tools.EmbeddingApiKey, tools.EmbeddingModel,
	} {
		if got := configkit.GetString(k); got != "" {
			t.Errorf("%s = %q, want empty", k, got)
		}
	}
}

// config.yml 的值必须生效（新增 flag 绑定不得抢占配置文件）
func TestBindAgentQdrantConfigFileWins(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.yml")
	content := `
agent:
  stream: false
  maxIterations: 3
qdrant:
  baseUrl: "http://x:6333"
  collection: "kb1"
  topK: 9
  candidates: 7
  scoreThreshold: 0.9
  hybrid: false
  timeoutSeconds: 5
embedding:
  baseUrl: "http://e:11434/v1"
  apiKey: "ek"
  model: "bge-m3"
  timeoutSeconds: 12
`
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	bindCLI(t, cfg)

	if got := configkit.GetBool(runtime.AgentStream, true); got != false {
		t.Errorf("agent.stream = %v, want false", got)
	}
	if got := configkit.GetInt(runtime.AgentMaxIterations, 999); got != 3 {
		t.Errorf("agent.maxIterations = %d, want 3", got)
	}
	if got := configkit.GetInt(tools.QdrantTopK, 999); got != 9 {
		t.Errorf("qdrant.topK = %d, want 9", got)
	}
	if got := configkit.GetInt(tools.QdrantCandidates, 999); got != 7 {
		t.Errorf("qdrant.candidates = %d, want 7", got)
	}
	if got := configkit.GetBool(tools.QdrantHybrid, true); got != false {
		t.Errorf("qdrant.hybrid = %v, want false", got)
	}
	if got := configkit.GetInt(tools.QdrantTimeoutSeconds, 999); got != 5 {
		t.Errorf("qdrant.timeoutSeconds = %d, want 5", got)
	}
	if got := configkit.GetInt(tools.EmbeddingTimeoutSeconds, 999); got != 12 {
		t.Errorf("embedding.timeoutSeconds = %d, want 12", got)
	}
	if got := configkit.GetString(tools.QdrantBaseUrl, "WRONG"); got != "http://x:6333" {
		t.Errorf("qdrant.baseUrl = %q, want http://x:6333", got)
	}
	if got := configkit.GetString(tools.QdrantCollection, "WRONG"); got != "kb1" {
		t.Errorf("qdrant.collection = %q, want kb1", got)
	}
	if got := configkit.GetString(tools.EmbeddingBaseUrl, "WRONG"); got != "http://e:11434/v1" {
		t.Errorf("embedding.baseUrl = %q, want http://e:11434/v1", got)
	}
	if got := configkit.GetString(tools.EmbeddingModel, "WRONG"); got != "bge-m3" {
		t.Errorf("embedding.model = %q, want bge-m3", got)
	}
	if got := configkit.GetString(tools.EmbeddingApiKey, "WRONG"); got != "ek" {
		t.Errorf("embedding.apiKey = %q, want ek", got)
	}
	// YAML 浮点经 viper.GetString 必须能原样读出（qdrant 的 configFloat 依赖此路径）
	raw := configkit.GetString(tools.QdrantScoreThreshold)
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || strconv.FormatFloat(v, 'g', -1, 64) != "0.9" {
		t.Errorf("%s raw=%q parsed=%v err=%v, want 0.9", tools.QdrantScoreThreshold, raw, v, err)
	}
}

// CLI 显式传参必须覆盖 config.yml（bind 让 agent/qdrant/embedding 键获得命令行覆盖能力）
func TestBindAgentQdrantCLIOverridesConfig(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(cfg, []byte("agent:\n  maxIterations: 3\n  stream: false\nqdrant:\n  baseUrl: \"http://cfg:1\"\n  topK: 9\n  collection: \"kbc\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bindCLI(t, cfg,
		"--"+runtime.AgentMaxIterations+"=42",
		"--"+runtime.AgentStream+"=true",
		"--"+tools.QdrantBaseUrl+"=http://cli:2",
		"--"+tools.QdrantTopK+"=8",
		"--"+tools.QdrantCollection+"=kbl",
		"--"+tools.QdrantScoreThreshold+"=0.5",
	)

	if got := configkit.GetInt(runtime.AgentMaxIterations, 999); got != 42 {
		t.Errorf("agent.maxIterations = %d, want 42", got)
	}
	if got := configkit.GetBool(runtime.AgentStream, false); got != true {
		t.Errorf("agent.stream = %v, want true", got)
	}
	if got := configkit.GetString(tools.QdrantBaseUrl, "WRONG"); got != "http://cli:2" {
		t.Errorf("qdrant.baseUrl = %q, want http://cli:2", got)
	}
	if got := configkit.GetInt(tools.QdrantTopK, 999); got != 8 {
		t.Errorf("qdrant.topK = %d, want 8", got)
	}
	if got := configkit.GetString(tools.QdrantCollection, "WRONG"); got != "kbl" {
		t.Errorf("qdrant.collection = %q, want kbl", got)
	}
	raw := configkit.GetString(tools.QdrantScoreThreshold)
	if v, err := strconv.ParseFloat(raw, 64); err != nil || v != 0.5 {
		t.Errorf("qdrant.scoreThreshold raw=%q parsed=%v err=%v, want 0.5", raw, v, err)
	}
}
