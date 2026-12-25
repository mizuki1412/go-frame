package runtime

import (
	"github.com/mizuki1412/go-frame/agent/runtime/sessionstore"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// llm.* 大模型配置（OpenAI chat completions / Anthropic messages 兼容接口）
	// LLMBaseUrl 大模型服务地址（OpenAI 兼容端点）
	LLMBaseUrl = "llm.baseUrl"
	// LLMApiKey 大模型 API Key
	LLMApiKey = "llm.apiKey"
	// LLMMaxTokens 限制单次生成最大 token 数（anthropic-messages 协议下必填，未配置时默认 8192）
	LLMMaxTokens = "llm.maxTokens"
	// LLMApiType 接口协议类型，支持 openai-chat-completions（默认）/ anthropic-messages
	LLMApiType = "llm.apiType"
	// agent.* Agent 运行时配置
	// AgentSkillsDir skill 目录（每个子目录一个 skill，含 SKILL.md）
	AgentSkillsDir = "agent.skillsDir"
	// AgentStream 是否开启流式输出
	AgentStream = "agent.stream"
	// AgentMaxIterations 单次运行内 model→tool 循环的最大轮数（0 表示框架默认 20）
	AgentMaxIterations = "agent.maxIterations"
	// AgentCheckpointDir ADK CheckPointStore 的本地存储目录（用于中断后 Resume 恢复执行状态）。
	// 留空表示不启用 checkpoint 持久化（Runner 的 CheckPointStore 为 nil）。
	AgentCheckpointDir = "agent.checkpointDir"
	// AgentWorkspaceDir agent 工作区目录：文件系统工具（ls/read/write/edit/glob/grep/execute）
	// 的操作路径未指明绝对路径时，相对该目录解析（命令也在该目录下执行）。
	// 留空默认取程序启动时的工作目录（os.Getwd()）。
	AgentWorkspaceDir = "agent.workspaceDir"
	// AgentSessionDir 会话历史的本地持久化目录（每个 session ID 一个目录：
	// history.json 存完整消息历史，perf.json 存调用事件数组（每次模型/工具调用的耗时明细），
	// 进程重启后输入 session <id> 可恢复历史对话）。留空表示不持久化会话历史。
	AgentSessionDir = "agent.sessionDir"
	// AgentSummarizationTriggerTokens 会话历史 token 触发阈值：超过后由 summarization
	// 中间件把旧历史压缩为一条摘要消息（模型调用前的临时改写，不落盘）。
	// 0 表示不启用摘要压缩。默认 100000。
	AgentSummarizationTriggerTokens = "agent.summarizationTriggerTokens"
	// AgentToolResultMaxChars 单条工具结果的最大字符数：超出部分由 reduction 中间件
	// 卸载到本地临时文件、原位替换为截断提示（模型可用 read_file 取回全文）。
	// 0 表示不截断。默认 50000（与 eino reduction 默认一致）。
	AgentToolResultMaxChars = "agent.toolResultMaxChars"
	// AgentToolResultClearTokens 发送模型前统计历史中工具结果总 token：超过该阈值时
	// 由 reduction 中间件把较早的工具结果替换为占位提示（原文已卸载到本地文件）。
	// 0 表示不清理。默认 160000（与 eino reduction 默认一致；小上下文模型建议调低）。
	AgentToolResultClearTokens = "agent.toolResultClearTokens"
	// AgentAgentsMdFiles 注入模型输入的 AGENTS.md 文件列表（英文逗号分隔；
	// 相对路径按 agent.workspaceDir 解析，注入发生在模型调用前、不进会话历史）。
	// 留空表示不注入。默认 "AGENTS.md"（工作区无此文件时静默跳过）。
	AgentAgentsMdFiles = "agent.agentsMdFiles"
	// mcp.* MCP 服务器配置
	// McpServers MCP 服务器配置，map 键为服务器名（注册的工具名会加 "<服务器名>__" 前缀）。
	// 每个服务器支持字段：transport（stdio/sse/http，默认 stdio）、command/args/env（stdio）、
	// url/headers（sse/http）、tools（只注册指定工具，留空注册全部）、
	// timeoutSeconds（单次工具调用超时秒数，默认 60，0 不限制）。
	// 结构化 map 无法用 cobra flag 表达，故不注册 flag，仅由 config.yml 提供
	// （未绑定 flag 的键：config.yml 值直接可见，业务侧 GetStringMap 以空 map 兜底）。
	McpServers = "mcp.servers"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(LLMBaseUrl, "", "大模型服务地址（OpenAI 兼容端点）")
		f.String(LLMApiKey, "", "大模型 API Key")
		f.String(configkit.LLMModel, "", "大模型名称")
		f.Int(LLMMaxTokens, 0, "单次生成最大 token 数，0 表示不限制")
		f.String(LLMApiType, "openai-chat-completions", "接口协议类型：openai-chat-completions / anthropic-messages")
		f.String(AgentSkillsDir, "", "skill 目录（每个子目录一个 skill，含 SKILL.md）")
		f.Bool(AgentStream, true, "是否开启流式输出")
		f.Int(AgentMaxIterations, 20, "单次运行内 model→tool 循环的最大轮数，0 表示框架默认")
		f.String(AgentCheckpointDir, "", "CheckPointStore 本地目录，留空不启用 checkpoint")
		f.String(AgentWorkspaceDir, "", "agent 工作区目录，留空取程序启动时的工作目录")
		f.String(AgentSessionDir, "", "会话历史持久化目录，留空不持久化会话历史")
		f.Int(sessionstore.AgentRunTimeout, 600, "单轮运行超时秒数（含模型请求与工具执行），0 不限制")
		f.Int(AgentSummarizationTriggerTokens, 100000, "会话历史 token 压缩触发阈值，0 不启用摘要压缩")
		f.Int(AgentToolResultMaxChars, 50000, "单条工具结果最大字符数，超出卸载到本地文件，0 不截断")
		f.Int(AgentToolResultClearTokens, 160000, "历史工具结果总 token 清理阈值，0 不清理")
		f.String(AgentAgentsMdFiles, "AGENTS.md", "注入模型输入的 AGENTS.md 文件列表（逗号分隔，相对工作区解析），留空不注入")

		// mineru 文档解析服务配置（键常量在 configkit；业务实现在下游 mineru/ 项目）
		f.String(configkit.MineruApiKey, "", "MinerU API Key（Bearer 认证），本地匿名部署留空")
		f.String(configkit.MineruTier, "basic", "解析档位：flash/basic/standard/advanced")
		f.Int(configkit.MineruPollTimeoutSeconds, 1800, "单文件解析轮询预算秒数，0 不限制")
		f.Int(configkit.MineruPdfChunkPages, 200, "大 PDF 分片页数上限：超出按页范围拆成多个任务后合并，0=不拆分")
		f.Int(configkit.MineruPdfChunkConcurrency, 2, "单个大 PDF 内部的分片并发度：除首片外其余分片同时派发，1=串行")
		f.Bool(configkit.MineruImageParse, true, "Office 产物图片二次解析并合并回 markdown（仅 Office 源）")
		f.Int(configkit.MineruProbeIntervalSeconds, 30, "被摘除节点的后台探活间隔秒数，0=关闭后台探活")
	})
}
