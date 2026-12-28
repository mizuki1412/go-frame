# pkg/AGENTS.md — 可复用基础设施

**红线：`pkg/*` 禁止 import `mod/*`**（依赖方向只能 mod→pkg）。各 kit 的一句话职责见根 AGENTS.md 的 Layout 地图；深度规范就近取：`pkg/service/sqlkit/AGENTS.md`、`pkg/service/tokenkit/AGENTS.md`。

## 安全与通用助手（2026-12-06 从 plm-server 上移，业务项目直接用）

| 组件 | 位置 | 用途 |
| --- | --- | --- |
| `middleware.CsrfGuard(exemptPaths...)` | `pkg/service/restkit/middleware/csrf.go` | 写请求必须带 `Authorization` 头（只带 cookie 的写请求 401），防 CSRF；豁免路径精确匹配 |
| `middleware.PathGuard(rules, fallback, hasPerm)` + `NumericHasPerm` | `pkg/service/restkit/middleware/pathguard.go` | 业务无关的精确路径守卫机制：显式规则表 + 兜底判定；业务只提供权限码表与判定函数 |
| `router.RouteAuthInfos/UnprotectedRoutes` + `RegisterAuthName` | `pkg/service/restkit/router/auth_audit.go` | 注册期记录每条路由的鉴权中间件（AuthLogin/AuthPerm/AuthRole/AuthDept 自动识别），可写启动/单测断言「没有裸奔路由」 |
| `tokenkit.Ref/ResolveRef` | `pkg/service/tokenkit/token.go` | 会话引用（token 摘要）与反查；在线会话接口不下发明文 token，踢人按引用操作 |
| `sqlkit.NormalizePage/NormalizePageMax` + `EscapeLike` | `pkg/service/sqlkit/utils.go` | 分页兜底（page/size<=0 防 panic、单页封顶）与 LIKE 元字符转义 |
| `stringkit.MaskMiddle/MaskPhone/MaskEmail` | `pkg/library/stringkit/mask.go` | 列表批量出口的通用脱敏助手 |
| `cmdkit.MultiProgress` + `MultiConfig` | `pkg/library/cmdkit/multiprogress.go` | 多行原地进度块：每行一个任务（标题/进度条/百分比/状态/标注），支持运行中增行、**`RemoveRow` 移除行**、`Printf` 日志穿插、`Footer` 汇总、`Erase`/`Flush`（「日志落屏前擦屏」回调与同步重绘）；非终端自动静默（`CMDKIT_PROGRESS=1` 强制）。显示宽度按东亚宽字符 2 列计算（`width.go`），Windows 自动开 VT（`vt_windows.go`）。高频更新受节流时由转轮 tick 补画（dirty 标记），终态（Done/Fail/Skip）与 `Flush` 不受节流。**终端宽度每次重绘实时重读**（窗口缩窄后按旧宽度截断会让行实际折行、逻辑行数与物理行数不等，光标上移随即失同步）。**`ManualRedraw` 手动重绘**：不启动转轮、状态更新只改状态不写屏，写屏只发生在 `Flush`/`Printf`——供调用方与外部输出（不经 `Printf` 的日志写入）严格互斥（转轮只持本块自己的锁，无法感知外部写入，会把块画进别人的输出中间）。长时间运行、任务数不固定的场景必须及时 `RemoveRow`——块超过终端高度后光标上移够不到屏幕顶部，原地重绘失同步并留残影 |
| `cmdkit.TerminalWidth` / `TruncateWidth` / `DisplayWidth` | `pkg/library/cmdkit/multiprogress.go` | 供上层复用本包宽度语义的导出助手：`TerminalWidth(w io.Writer) int` 实时读终端列数（`w` 非 `*os.File` 或取不到尺寸时返回 0，调用方应视为「宽度未知」走自己的兜底）；`TruncateWidth(s, w)` 按显示宽度截断（东亚宽字符 2 列，超宽以 `…` 结尾）；`DisplayWidth(s)` 显示列数。上层自行拼装状态行时用它们截断，**不必各自引入终端探测依赖** |
| `logkit.OnConsoleWrite` / `OnConsoleWritten` | `pkg/service/logkit/logger.go` | 控制台日志写前/写后回调（成对触发，仅 `log.console` 开启时）：供「固定状态行」类界面形成「擦除 → 外部输出 → 重绘」的确定性互斥，无需靠时间窗口兜底（历史缺陷：只有写前回调时，擦除与日志真正落屏之间有时间差，别的 goroutine 会把状态块画回来）。回调内不应再写控制台日志（会递归触发）；`InfoFile` 不触发 |
| `logkit.Daily(category)` 通用按日分类日志 + AI 交互日志 + 主日志按日文件 | `pkg/service/logkit/daily.go`、`daily_writer.go`、`ailog.go`、`logger.go` | `<logger.path>/<category>/<日期>.log`（category 为单级目录名，如 `ai-chat`）：`Daily(category)` 取分类单例，`Append(v)`（异步 JSON 序列化）/`AppendLine([]byte)` 追加一行，`Enabled/Flush/Close`；按 `logger.max-size` 拆分 `<日期>.N.log`、按 `logger.max-remain` 天清理（含当天）、异步队列满丢弃不阻塞。主日志 `logger.daily=true`（默认）用同一 `dailyWriter` 生成 `<logger.path>/<logger.name>-<YYYY-MM-DD>.log`（`dailyLineWriter` 同步追加，超限拆 `<name>-<日期>.N.log`，清理仅匹配同前缀；`logger.daily=false` 回退 lumberjack 单文件）。AI 交互日志构建在其上：`WithAITurn/EnsureAITurn/AITurnFrom` 建轮共享 turnId，`AIWrite/AIFlush/AIClose/AIEnabled`，事件 `AIEvent`（input 用户输入 / llm 模型调用含 messages/response/usage/耗时/错误），开关 `logger.aiLog`（默认 true，未配置 `logger.path` 不生效）。`agent/runtime` 已在模型层自动埋点 |

| `middleware.SharedSecret(name, getSecret)` | `pkg/service/restkit/middleware/secret.go` | 内部触发接口（定时任务/数据修复等无登录态路由）共享密钥校验：query/表单参数常量时间比对，配置为空放行 |
| `context.Context.Domain()` | `pkg/service/restkit/context/request_helper.go` | 当前请求 `scheme://host`（尊重 `X-Forwarded-Proto`），拼绝对 URL/回调地址用 |
| `sqlkit.UpdateDao.SetMap(map)` | `pkg/service/sqlkit/dao_builder_update.go` | 批量 SET，列名按方言转义；key 必须来自代码白名单（列名不能参数化） |
| `timekit.StartOfDay/StartOfDayTs/WeekStart/NextWeekday` | `pkg/library/timekit/time.go` | 按全局时区算日界/周界（周一为周首），替代各业务重复的 todayMidnight/lastMonday |
| `stringkit.RandomDigits/RandomAlnum/RandomString` | `pkg/library/stringkit/rand.go` | crypto/rand 随机串（验证码/邀请码/盐）；mathkit 的 rand 是 math/rand，安全场景勿用 |
| `cryptokit.CheckPwdWithLegacy` | `pkg/library/cryptokit/crypto.go` | 自定义存量哈希（如带盐 MD5）校验并返回是否需升级 bcrypt，替代登录处手写懒升级 |
| sqlkit 驱动自动注册 | `pkg/service/sqlkit/drivers.go` | mysql/pq 驱动随 sqlkit 包注册，业务 main 无需再 blank import |

## 新增 kit / 配置键家族接线清单

1. 配置键常量**就近定义在拥有它的包里并导出**（各 kit 的 `flags.go`；只读不注册 flag 的包放 `keys.go`）——下游会 import 这些 kit 包，所以常量必须导出；仅多包共享的键（`project.dir`、`llm.model`）或业务在下游的键（`mineru.*`）放 `pkg/service/configkit/keys.go`。全局 `pkg/cli/configkey` 已废弃删除，不要再建。
2. cobra flag 在**拥有该配置的包**里用 `configkit.RegisterFlags(func(f *pflag.FlagSet) {...})` 注册（见各 kit 的 `flags.go`，如 `pkg/service/sqlkit/flags.go`）；`cli.RegisterFlags` 是同义的门面。注册器实现在叶子包 `pkg/service/configkit`（依赖链末端），因此各 kit 可在自己的 `init()` 里注册而**不会与 `pkg/cli` 形成 import 环**。`RootCMD` 时统一挂 root `PersistentFlags`。
   - **一个 flag 只能有一个注册方**：跨包共享的键（如 `rest.logRequestBody` 被 restkit 与 context 读取）只归「配置归属包」注册，其他包只读取，否则 pflag 同名重复注册直接 panic。
   - flag 只在**被 import 的包**存在：没 import 的包，其配置 flag 不存在（yaml 里配了照样能读到，只是没有 `--flag` 覆盖能力）。单测里要用某包的 flag，需显式 `_ "import"` 该包。
3. 读取一律 `configkit.GetString/GetInt/GetBool(key, default...)` — **禁止直接读 viper**。
4. agent 系新配置项：llm/agent/mcp 放 `agent/runtime/flags.go`（常量 + flag 同文件），qdrant/embedding（知识库检索）放 `agent/tools/flags.go`（全部可选、留空安全降级）。
5. 在根 AGENTS.md 的 Config 键族登记一行（地图与实现同步腐烂）。
