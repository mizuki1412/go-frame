package runtime

import (
	"context"

	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
)

// 接口协议类型
const (
	// apiTypeOpenAIChatCompletions OpenAI chat completions 协议（/chat/completions）
	apiTypeOpenAIChatCompletions = "openai-chat-completions"
	// apiTypeAnthropicMessages Anthropic messages 协议（/v1/messages）
	apiTypeAnthropicMessages = "anthropic-messages"
)

// claudeMaxTokensDefault claude 组件 MaxTokens 为必填项，未配置时的默认上限
const claudeMaxTokensDefault = 8192

// NewChatModel 基于配置创建 ChatModel，按 llm.apiType 分派到对应协议的组件。
// 返回值统一包装为 loggingChatModel：每次 Generate/Stream 调用都会记录一份
// AI 交互日志（请求消息 + 回复 + 耗时/用量/错误，见 agent/runtime/ailog.go）。
func NewChatModel() (model.ToolCallingChatModel, error) {
	cm, err := newBaseChatModel()
	if err != nil {
		return nil, err
	}
	return wrapChatModel(cm), nil
}

// newBaseChatModel 按 llm.apiType 创建未包装的底层模型
func newBaseChatModel() (model.ToolCallingChatModel, error) {
	apiType := configkit.GetString(LLMApiType, apiTypeOpenAIChatCompletions)
	switch apiType {
	case apiTypeOpenAIChatCompletions:
		return newOpenAIChatModel()
	case apiTypeAnthropicMessages:
		return newClaudeChatModel()
	default:
		return nil, exception.New("不支持的 llm.apiType: " + apiType + "（支持: " + apiTypeOpenAIChatCompletions + ", " + apiTypeAnthropicMessages + "）")
	}
}

// newOpenAIChatModel 创建 OpenAI 兼容的 ChatModel（chat completions 协议）
func newOpenAIChatModel() (model.ToolCallingChatModel, error) {
	var maxTokens *int
	if mt := configkit.GetInt(LLMMaxTokens); mt > 0 {
		maxTokens = &mt
	}

	cm, err := openai.NewChatModel(context.Background(), &openai.ChatModelConfig{
		BaseURL:             configkit.GetString(LLMBaseUrl),
		APIKey:              configkit.GetString(LLMApiKey),
		Model:               configkit.GetString(configkit.LLMModel),
		MaxCompletionTokens: maxTokens,
	})
	if err != nil {
		return nil, exception.New("创建 ChatModel 失败: " + err.Error())
	}
	return cm, nil
}

// newClaudeChatModel 创建 Anthropic messages 协议的 ChatModel
func newClaudeChatModel() (model.ToolCallingChatModel, error) {
	baseURL := configkit.GetString(LLMBaseUrl)
	// claude 组件 MaxTokens 必填，未配置时回退到默认值
	maxTokens := configkit.GetInt(LLMMaxTokens)
	if maxTokens <= 0 {
		maxTokens = claudeMaxTokensDefault
	}

	cm, err := claude.NewChatModel(context.Background(), &claude.Config{
		BaseURL:   &baseURL,
		APIKey:    configkit.GetString(LLMApiKey),
		Model:     configkit.GetString(configkit.LLMModel),
		MaxTokens: maxTokens,
	})
	if err != nil {
		return nil, exception.New("创建 ChatModel 失败: " + err.Error())
	}
	return cm, nil
}
