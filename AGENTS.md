# AGENTS.md

Go scaffold for vibe-coding REST services (gin + viper + cobra + sqlx/squirrel + PostgreSQL), plus an eino-ADK agent demo. Repo docs/comments are in Chinese; match that style.

## Must read first

`doc/effective_go.md` — 编写本项目代码的规范依据（三源融合知识图谱：官方 Effective Go + 《Go专家编程》 + 《Mastering Go》，末章含本项目对照审计清单）。

## Current state (verified)

- Build, vet and tests all green (re-verified 2026-12-21；首次验证于 webkit-sample 前后端对齐改造后: 权限不足 403 分档、userdao.List 返回 (list,total) 分页、mod/common 文件模块). The required verification for every change is:
    ```
    go build ./... && go vet ./... && gofmt -l . && go test ./...
    ```
    Caveat: on a Windows checkout with `core.autocrlf=true`, `gofmt -l .` lists nearly every file because files are CRLF on disk (repo stores LF). `gofmt -d` shows content-identical diffs — treat that as clean; only real formatting diffs count.
- Tests: pkg infra (`pkg/class`, `pkg/library/cmdkit`, `pkg/library/cryptokit`, `pkg/library/framekit`, `pkg/service/tokenkit`, `pkg/service/sqlkit`（免 DB 的 SQL 生成单测）, `pkg/service/restkit/context|middleware`（BindForm/中间件单测）, …) plus `agent/runtime`（含 mcp）与 `agent/runtime/sessionstore` and `pkg/cli` (bind_agent_test); mod 侧仅 `mod/user/service`（session_service_test.go），no lint config, no CI.
- Module path `github.com/mizuki1412/go-frame` 为正式发布路径（2026-12-20 起，GitHub 远端 `github.com/mizuki1412/go-frame` 为发布仓库，v1.0.0 起可直接 `go get`）；项目名 `go-frame` 仍为脚手架名称，派生项目自行改名时模块路径与 import 前缀一并处理。
- Go toolchain: go 1.27.0 (go.mod `go 1.27.0`).
- Business modules: `mod/user/`, `mod/common/`（文件上传/下载/列表/删除，存储在 project.dir 下 common/，路径校验在 service.safeRelPath）. Agent runtime lives outside `mod/` in `agent/` (infra-like, may not be imported by `mod/*`).
- **`mod/*` 对下游项目只作代码参考，禁止被下游项目直接 import**（2026-11-21 起）：下游项目要用某个 mod，必须把该 mod 目录整体复制到项目自己的 `mod/` 下（连同其传递依赖的 mod），并把 import 前缀改写为项目自身模块路径后维护；`pkg/*` 仍作为框架库正常引用。已有实践：plm-server 复制了 `mod/user` + `mod/common` 为 `plm/mod/user` + `plm/mod/common`，不再引用 `github.com/mizuki1412/go-frame/mod/*`。

## Layout

```
pkg/                          # reusable infra, MUST NOT depend on mod/*
  class/                        nullable DB wrappers: String, Int64, Time, Decimal, ArrInt, MapString, File, etc.
  library/*kit/                 pure utility packages
  service/*kit/                 infra kits: restkit, sqlkit, configkit, logkit（含通用按日分类日志 Daily 与 AI 交互日志）, tokenkit, rediskit, aikit, mqttkit, netkit, cachekit, cronkit, excelkit, pdfkit, serialkit, storagekit
  cli/                          cobra root command + viper config binding
agent/                        # eino-ADK agent runtime（规范见 agent/AGENTS.md）
  runtime/                      model.go (chat model factory), runner.go (Runner + middleware wiring)
  runtime/sessionstore/         会话历史持久化：每个 session ID 一个目录（history.json 消息历史 + perf.json 调用耗时明细）
  tools/                        qdrant.go（Qdrant 知识库检索 kb_search）、robot/（Windows 桌面自动化 desk_* 工具集，详见 agent/AGENTS.md）
mod/<name>/                   # business module, strict 4 layers（模块开发手册见 mod/AGENTS.md）
  mod.go                        All() []func(*router.Router) — aggregate each resource's Init
  model/                        entity structs (db/json/pk/table tags only, no HTTP tags)
  dao/<resource>dao/            embeds sqlkit.Dao[T] + CascadeOpts + query methods
  service/                      function-style (no structs), business logic + TxArea orchestration
  controller/<resource>/        index.go (routing + OpenAPI), *_controller.go (handlers)
cmd/                          # extra cobra subcommands, registered via cli.AddChildCMD(...)
                                agent.go（agent demo REPL）, mqtt.go, tcp_server.go, web_static_server.go,
                                progress.go（多行进度条演示）
sql/                          # user 模块 DDL：user.mysql8.sql（MySQL 8.0+）/ user.pgsql.sql（PG 12+），两版语义一致
main.go                       # cli.RootCMD(...) → user.Init()（注册权限数据源）→ restkit.AddActions(user.All()...) → restkit.Run()
```

## 子目录 AGENTS.md（就近生效的深度规范）

| 文件 | 内容 |
| --- | --- |
| `mod/AGENTS.md` | 模块开发手册：四层边界、Naming、路由+OpenAPI、Response、BindForm、cascade、新增模块 checklist、mod/user 参照实现 |
| `pkg/AGENTS.md` | pkg 红线（禁 import mod/*）、新增 kit/配置键家族接线清单 |
| `pkg/service/sqlkit/AGENTS.md` | DAO/SQL 约定：Ctx 变体、UpsertObj、EscapeName、QueryStreamMap、WithSchema TX 快照、RawPlaceholder、DSN/params 值语义 |
| `pkg/service/tokenkit/AGENTS.md` | 会话存储布局、双闸门过期、Principal 缓存与失效、uid string 约定、fail closed |
| `agent/AGENTS.md` | runner 中间件编排、sessionstore、MCP 接入、Windows 约束集中地 |

AGENTS.md 标准支持层级发现（就近生效）：改某子目录代码时以该目录的 AGENTS.md 为准；本根文件只保留跨切面红线与地图，勿把深度内容回填到这里。

## Config

- 配置键常量**就近定义在拥有它的包里并导出**（各 kit 的 `flags.go`/`keys.go`，如 `sqlkit.DBDriver`、`logkit.LogPath`；下游可直接 import 引用），仅**跨包共享或业务在下游**的键放 `pkg/service/configkit/keys.go`（`project.dir`、`llm.model`、`mineru.*`）。flag 由各归属包 `init()` 里 `configkit.RegisterFlags` 注册（`cli.RegisterFlags` 是门面）。读取一律 `configkit.GetString/GetInt/GetBool(key, default...)`，**禁止直接读 viper、禁止裸字符串 key**。新增 kit/配置键的接线清单见 `pkg/AGENTS.md`。
- Defaults: `:10000` for REST server; `/v3/api-docs` serves the OpenAPI JSON (no bundled UI). REST 另有 `rest.requestBodySize`（请求体上限 MB，默认 32，0 不限制，经 `middleware.MaxBody` 接线）与 `rest.logRequestBody`（请求参数 info 级日志开关，默认 true，pwd/password/passwd 自动掩码）。
- 跨域（2026-12-06 收紧）：`middleware.Cors` 只对「与请求 Host 同主机」的 Origin 与 `rest.corsAllowOrigins` 白名单（逗号分隔完整 Origin）回写 `Access-Control-Allow-Origin` + `Allow-Credentials`；**不再无条件反射 Origin**（原实现允许任意站点携带 cookie 跨域调用）。跨站前后端部署须显式配置白名单，否则浏览器会拦下跨域请求。
- 会话 cookie（`context.SetTokenCookie`）：`Domain` 只取 `context.TokenCookieDomain`（空 = host-only），**不再从 Origin 头推断**；`Secure` 在请求走 TLS 时自动开启，反向代理终结 TLS 的部署需启动时置 `context.TokenCookieSecure = true`；`SameSite` 默认 Lax（`context.TokenCookieSameSite`）。
- `middleware.Recover` 对非 `exception.Exception` 的 panic 只把原文写日志，响应固定「系统内部错误」（防内部细节外泄）；面向用户的提示一律 `panic(exception.New(...))`。
- DB 另有 `db.sslMode`（PG/Kingbase sslmode：disable/require/verify-ca/verify-full，默认 disable）。DSN 构建细节（utf8mb4/loc、建连超时默认值）、`DataSourceParam.Params` 的值分类/引号语义，以及 **Apache Doris 的 PREPARE 限制与 `interpolateParams` 解法**（UNION ALL 等语句 prepare 报 `Only support prepare SelectStmt`）见 `pkg/service/sqlkit/AGENTS.md`。
- Config file: `config.yaml` in working dir, override with `-c/--config`.
- Env placeholders: after `ReadInConfig`, `loadConfig` expands `${ENV_NAME}` in string config values to `os.Getenv(ENV_NAME)`; unset vars expand to empty string (2026-09-19, VERSION 20260919).
- Key families（常量所在包即拥有者，各包 `flags.go`/`keys.go`）: rest/restkit、db/sqlkit、token/tokenkit、redis/rediskit、logger/logkit 等，外加 agent 栈：
    - `logger.*`: logger.path/name/level/type/max-size/max-remain/max-backups + `logger.daily`（默认 true：主日志按天生成 `<logger.path>/<logger.name>-<YYYY-MM-DD>.log`，超 max-size 拆分 `<name>-<日期>.1.log`…，按 max-remain 天清理；false 用 lumberjack 单文件 `<name>.log`，max-backups 仅该模式生效）+ `logger.aiLog`（默认 true，AI 交互日志走 `logkit.Daily("ai-chat")`：`<logger.path>/ai-chat/<日期>.log`，JSON Lines：用户输入 / agent→LLM / LLM 回复，复用 path/max-size/max-remain；实现见 `pkg/service/logkit/ailog.go` + `daily.go` 与 `agent/runtime/ailog.go`，`agent/runtime` 模型调用自动埋点；未配置 logger.path 不生效）. 其他分类复用 `logkit.Daily("<category>")`（同一套按日 JSONL/拆分/清理，category 为单级目录名）.
    - `token.*`: expire（会话绝对上限/小时，默认 168）、idle（空闲窗口/小时，默认 1，`<=0` 退化为不滑动）、multiLogin（是否多端在线，默认 true）。token 不透明、无签名密钥，**没有 `token.secret` 这一类密钥配置**。
    - `llm.*`: baseUrl, apiKey, model, maxTokens, apiType (`openai-chat-completions` 默认 / `anthropic-messages`).
    - `agent.*`: skillsDir, stream, maxIterations, checkpointDir, workspaceDir, sessionDir, runTimeout, summarizationTriggerTokens, toolResultMaxChars, toolResultClearTokens, agentsMdFiles — 全部留空安全降级（不启用对应能力）.
    - `qdrant.*` / `embedding.*`: qdrant.baseUrl/apiKey/collection/vectorName/textField/topK/candidates/scoreThreshold/hybrid/timeoutSeconds + embedding.baseUrl/apiKey/model/timeoutSeconds（qdrant.baseUrl + qdrant.collection + embedding.baseUrl + embedding.model 配齐才注册 kb_search 工具；入库索引命令在业务侧 `kb/`）.
    - `mcp.*`: servers（map 结构，仅 config.yml 提供、不绑 cobra flag）— 详见 `agent/AGENTS.md`.
    - `mineru.*`: nodes/apiKey/tier/pollTimeoutSeconds/pdfChunkPages/… — MinerU 文档解析节点池配置，业务实现在下游 `mineru/` 项目。键常量在 `pkg/service/configkit/keys.go`（轻量叶子包，下游只 import configkit 即可引用），标量 flag 注册在 `agent/runtime/flags.go`（nodes 为 map 不绑 flag，同 mcp.servers 例外）.

## Conventions（跨切面红线）

### Layer boundaries

```
controller: ctx.BindForm(&params) → call service → ctx.JsonSuccess(ret)
service:    business logic, TxArea, cross-dao assembly, panic(exception.New("...")) on error
dao:        SQL only — parameterized Where("col=?", v), WhereJsonbPathEq, WithRecursiveRaw. Never fmt.Sprintf.
model:      struct tags: db, json, pk, table, auto, logicDel, comment, default, validate.
```

**Forbidden**: controller→dao direct call, dao business logic, service touching `*context.Context`, model with HTTP tags, `pkg/*` importing `mod/*`.

（Naming、路由/OpenAPI、Response format、BindForm、cascade、新增模块 checklist → `mod/AGENTS.md`。）

### Sensitive fields / security

- `Pwd` and similar must be `json:"-"`.
- Passwords use bcrypt (`cryptokit.HashPwd`/`CheckPwd`); legacy MD5 hashes are lazily upgraded to bcrypt on successful login (`cryptokit.NeedUpgrade`). Never write new MD5 password code.
- 密码强度规则集中在 `cryptokit.PwdError`：≥8 字符（按 rune 计）且大写/小写/数字/特殊四类全含，非 ASCII 一律计入特殊符号，与前端 `[^A-Za-z0-9]` 口径一致——两边改一处必须同步另一处。
- Never hardcode secrets/connection strings.
- Delete operations must nullify unique fields (phone, username) to avoid dirty data.

### Payload encryption (RSA+AES 报文加密)
- Primitives in `cryptokit/rsa_aes.go`: `GenerateRSAKeyPair` / `RSADecrypt`（OAEP-SHA256 优先、回退 PKCS1v15，兼容 jsencrypt 与 WebCrypto 两类前端）/ `RSAEncrypt` / `AuthAESEncrypt|Decrypt`（AES-256-CBC+HMAC-SHA256 encrypt-then-MAC，密钥材料 64B = AESKey(32)+MACKey(32)）。
- Middleware `restkit/middleware/payload_crypto.go`：`DecryptRequest()`（解密请求体重写 `Request.Body`，`BindForm` 无感知）、`EncryptResponse()`（缓冲响应体加密回 `{"body":...}` + `X-Enc-Payload` 头；panic 时回落明文错误信封）。挂载即强制，缺 `X-Enc-Key` 头直接拒绝；两者同挂共用同一把密钥。不适用于 SSE/文件下载。
- `restkit.EnablePayloadCrypto(path ...string)` 注册公钥端点（默认 `GET /payload/publicKey`），须在 `Run()` 前调用一次。
- `restkit.ProtectPayloadCrypto(prefixes ...string)` 按路径前缀对敏感路由启用报文加解密（写请求强制解密、响应强制加密），配合 `EnablePayloadCrypto` 的公钥下发端点使用。
- 私钥配置 `crypto.rsaPrivateKey`（PKCS#8 PEM，支持 `${ENV}`）；留空自动生成临时密钥并告警——多实例部署必须配置统一私钥。协议：`X-Enc-Key = base64(RSA(base64(64B密钥材料)))`（内层 base64 因 jsencrypt 仅支持 ASCII 入参；WebCrypto 裸 64B 亦兼容）；加密信封 `{"body":"base64(IV(16)||AES-CBC-PKCS7(明文)||HMAC-SHA256(32))"}`。

## 派生项目引用口径（go-frame 作为框架被复用时）

- 本文件与各子目录 AGENTS.md 是随仓库演进的规范文档；业务项目应把**自己要遵守的条目蒸馏进自己的 AGENTS.md**，不要整篇复制（会各自腐烂）。
- 引用用 **go.work 相对口径**（如 `../../scaffold/go-frame/AGENTS.md`），勿按机器绝对路径深链——目录会迁移，绝对路径会静默失效（cssc-plm-server 踩过）。
- 前端框架层 web-frame（独立仓库、嵌套克隆分发）自带 `web-frame/AGENTS.md` 随代码走，前后端规范以各自仓库文件为准。
