# agent/AGENTS.md — eino-ADK agent 运行时

eino ADK (`github.com/cloudwego/eino/adk`) based ReAct agent, exposed as `go-frame agent` REPL 子命令（cmd/agent.go）。

**边界**：agent runtime lives outside `mod/` in `agent/`（infra-like，**不可被 `mod/*` import**）。

## 结构

```
agent/runtime/model.go        NewChatModel — 按 llm.apiType 构造 openai / claude 模型（统一包一层 loggingChatModel 记录 AI 交互日志）
agent/runtime/ailog.go        AI 交互日志自动埋点：包装模型 Generate/Stream，记录 messages/tools/response/usage/耗时/错误到 logkit（<日志目录>/ai-chat/<日期>.log）；Stream 用 Copy(2)+ConcatMessages 拼完整回复；多模态图片只留占位
agent/runtime/chat.go         ChatCompletion / ChatCompletionVision（ctx 无轮次时 EnsureTurn 自动建轮，scene=chat_completion*）
agent/runtime/toolagent.go    StreamToolAgent — 轻量 ReAct Agent（单一 agent，无子 agent/无 skill）：按名称挂载业务工具（InMemoryTool 或现成 tool.InvokableTool），流式吐出纯文本。用于业务问答/客服等不落会话的调用（ctx 无轮次时自动建轮，scene=agent 名、input=最后一条用户消息）
agent/runtime/runner.go       NewRunner — ChatModelAgent + 中间件编排：
                                filesystem 中间件（ls/read/write/edit/glob/grep/execute，经 windowsSafeBackend 包装：
                                GlobInfo/GrepRaw 对不存在目录返回空、Execute 用 resolveShell 替代硬编码 /bin/sh）、
                                skill 中间件（agent.skillsDir 存在时加载）、toolErrorSoftener（工具报错转为文本结果回给模型自纠，
                                而非 NodeRunError 崩溃）、kb_search 知识库检索工具按需注册
agent/runtime/sessionstore/   会话历史 + perf 事件持久化（history.json / perf.json），session <id> 恢复、resume 恢复 checkpoint
agent/runtime/mcp.go          MCP 外部工具接入：LoadMCPTools/CloseMCPClients，注册工具名加 "<服务器名>__" 前缀
agent/tools/qdrant.go         知识库检索工具 kb_search：OpenAI 兼容 embedding 向量化 + Qdrant Query API（稠密 + BM25 全文 RRF 混合，失败降级纯向量），另导出 KBSearch/EmbedTexts/DoQdrant 供下游 kb 索引命令复用
agent/tools/qdrant_write.go   索引写入侧工具集：EnsureQdrantCollection（建集合/校验维度/补齐文本+integer+keyword 索引）、QdrantListCollections、QdrantCountPoints、QdrantDeletePointsByFilter、QdrantUpsertPoints（重试）、QdrantScrollPoints、QdrantBatchSetPayload、EmbedTextsWithRetry（429 退避）
agent/memory/turn.go          对话回合生命周期门面：BeginTurn（解析/续接会话 + 旧客户端历史清洗导入 + 载入最近历史）、AppendUser、Complete（脱离请求取消写库 + AfterTurn）、Abort（MarkInterrupted）
agent/memory/httpapi/         基于 restkit 的通用用户侧 REST：InitMemory（/list /delete /clear /profile）、InitSessions（/sessionList /sessionMessages /sessionDelete），Options 传 namespace/scene/scene_id 字段名（如 book_id）
agent/tools/robot/           Windows 桌面自动化 desk_* 工具集（窗口/截图/键鼠/剪贴板/等待，基于 robotgo/win 无 CGO 子包）；供业务侧经 runtime.RunnerOptions.ExtraTools 注册，非默认启用
```

## 约定

- Config keys all optional & degrade gracefully：键常量就近定义并导出在 `agent/runtime/flags.go`（llm.*、agent.*、`McpServers`）与 `agent/tools/flags.go`（qdrant.*、embedding.*），新 agent 配置项也放这里；标量 flag 经同文件 `init()` 里 `configkit.RegisterFlags` 绑定为 cobra flag（map 型如 `mcp.servers` 不绑 flag）。mineru 标量 flag 也在 `agent/runtime/flags.go`，但键常量放 `pkg/service/configkit/keys.go`（供下游 mineru 包轻量引用）。
- **AI 交互日志（`logger.aiLog`，默认开启）**：`agent/runtime.NewChatModel` 返回的模型统一包 `loggingChatModel`，每次 Generate/Stream 都落一条 `type=llm` 事件（`messages` 为模型实际收到的完整输入，含 system/工具定义），一轮交互的 `turnId` 由 `logkit.WithAITurn/EnsureAITurn` 建立（`sessionstore.Session.Run` 已按 `agent_repl` 建轮；业务可自行 `logkit.WithAITurn(ctx, input, logkit.AIMeta{Scene, UserID, SessionID, Fields})` 补充场景与元信息）。落盘：`logkit.Daily("ai-chat")` → `<logger.path>/ai-chat/<YYYY-MM-DD>.log`（JSON Lines，`<日期>.1.log` 按 `logger.max-size` 拆分，`logger.max-remain` 天清理；队列满丢弃不阻塞调用；`logkit.AIFlush/AIClose` 优雅退出）。存储选型见 bdgk-server `feats/26-ai-interaction-log-design.md`。
- **MCP 外部工具（`mcp.servers`）**：`map` 键 = 服务器名（map 结构无法绑 cobra flag，仅 config.yml 提供），每服务器可配 `transport`（stdio/sse/http）、`command/args/env`（stdio）、`url/headers`（sse/http）、`tools` 白名单（留空注册全部）、`timeoutSeconds`（单次调用超时，默认 60）。单个 server 连接失败记日志跳过，REPL 退出统一 `CloseMCPClients`。
- 子命令注册走 `cli.AddChildCMD(AgentCMD())`（不依赖配置文件的用 `AddChildCMDWithoutConfig`，如 version）。
- Windows 约束集中在 `windowsSafeBackend`/`resolveShell`，勿在工具层散落 `runtime.GOOS` 分支。
