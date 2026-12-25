package sessionstore

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// AgentRunTimeout 单轮运行（含模型请求与工具执行的完整一轮）的整轮超时秒数，
	// 0 表示不限制。默认 600（参考 Pi 系最小 Coding Agent 的 10 分钟整轮上限）。
	AgentRunTimeout = "agent.runTimeout"
)
