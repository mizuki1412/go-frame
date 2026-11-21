# pkg/service/sqlkit/AGENTS.md — 数据访问约定

`Dao[T]` 泛型 DAO + squirrel SQL 生成的基础设施包。业务模块侧的用法与四层边界见 `mod/AGENTS.md`；`db.*` 配置键族一览见根 AGENTS.md。

## 约定

- 全链路提供 `*context.Context` 的 `Ctx` 后缀变体（`OneCtx/ListCtx/PageCtx/CountCtx/ExecCtx/QueryRawCtx/SelectOneByIdCtx/...`）；无 ctx 的老方法等价于 `context.Background()`，REST/异步场景需要超时与取消传播时用 Ctx 变体。
- `UpsertObj(dest, conflictCols...)`：PG/SQLite 走 `ON CONFLICT(...) DO UPDATE`、MySQL 走 `ON DUPLICATE KEY UPDATE`，更新列为全部可更新列减主键/自增/冲突列；`Replace()` 仅 MySQL/SQLite（其他驱动提前 panic）。`InsertBatch` 按列数自动分片（单语句参数 ≤32768，防 PG 65535 协议上限），无需手动分批。
- `WhereJsonbPathText/Eq` 的 key 与值均已参数化，key 可直接接用户输入（此前 key 被包成标识符，PG 上报 column not exist）；`SelectEx/SelectPrefix` 的排除参数传未转义字段名。
- 昂贵 debug 日志参数（如 args 的 JSON 序列化）用 `logkit.DebugEnabled()` 先判级再拼装，勿在调用点无条件求值。
- `WithSchema` 的拷贝持有创建那一刻的 TX 快照：在父 ds `BeginTX` 之前创建则其读写不进父事务，需要事务时先 BeginTX 再 WithSchema。
- `EscapeName` 对标识符内部定界符翻倍（mysql/taos 的 `` ` `` → `` `` ``，PG/Oracle/DM 的 `"` → `""`），不经它手工拼转义符是唯一合法路径；只包外层会把含反引号的列名（现实中存在，如 `` concat(scjj.`统一社会信用代码`, ...) ``）提前闭合成 1064。
- `QueryStreamMap(sql, fn(row) error, args...)` 流式读取：逐行回调、不整页积攒（mysql 驱动 Next 本就是逐行惰性读网络包），大表/宽行/大字段场景内存 O(1)。fn 返回 error 立即终止并原样上抛；scan/迭代错误同样返回 error（不像 QueryListMap 走 panic）；查询建立失败仍 panic 可被 RecoverFuncWrapper 捕获。fn 的 map 仅当轮回调有效；流式占用一个连接直到迭代结束，需并发写入时连接池 maxOpen ≥ 2。免 DB 单测见 datasource_stream_test.go 的内存 fake driver。
- 不走 squirrel 的原生 SQL 拼接（如业务侧批量 INSERT 参数化）用导出的 `sqlkit.RawPlaceholder(driver, index)` 按驱动生成占位符（pg/kingbase `$n`、dm/oracle `:n`、其余 `?`），配合 `Exec(sql, args)` 参数化执行；不要手工拼值进 SQL 文本——值含引号/反斜杠时只有驱动转义是安全的（`FormatRawValue` 只转义 `'` 不转义 `\`，仅适用于拼 where 条件等键值可控场景）。

## DSN 构建与 DataSourceParam.Params 值语义

- `db.sslMode`（PG/Kingbase sslmode：disable/require/verify-ca/verify-full，默认 disable；MySQL DSN 固定 utf8mb4，loc 取 timekit 时区）。**建连超时默认值**：mysql DSN 自动追加 `timeout=10s`、PG/Kingbase 追加 `connect_timeout=10`，避免主机不可达/半开链路时无限阻塞在拨号上；params 显式配了同名 `timeout` 则不追加默认值。
- `DataSourceParam.Params`（json `params`）为 mysql 参数，追加到 DSN、go-sql-driver 在每个新连接上 SET 生效（如 `sql_mode` 放宽零日期写入、`lock_wait_timeout` 压 MDL 等锁时长，2026-10 datax 引入）。值分两类处理：驱动级参数（`timeout`/`readTimeout`/`writeTimeout`/`interpolateParams` 等，见 `driverLevelMysqlParam` 表）由 go-sql-driver 自己解析，值是 Go 形态（`5m`、`true`），**不经引号包裹**；其余为系统变量，按 SQL 值语义由 `quoteParamSQLValue` 归一：字符串型自动补单引号（驱动把参数原样拼成 `SET <key> = <value>`，漏引号时含逗号的值会 1064、建连即 panic），数字与 true/false/on/off/default/null 原样保留，已带单引号的值不再处理。
