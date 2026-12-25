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
- 通用助手（2026-12-21 新增，纯增量）：`sqlkit.Reorder(dao, id, beforeId, afterId, notFoundMsg, scopeWhere)` 按 sequence 拖拽重排（同谓词用于 SELECT 与逐条 UPDATE）；`sqlkit.OrderBySort(dao, sort, whitelist, defaultCol, defaultDesc)` 白名单排序；`sqlkit.OrderByNullsLast(dao, col, desc)` NULL 垫底；`sqlkit.ParseSort`；`sqlkit.Audit` + `sqlkit.FillCreate/FillUpdate` 审计列填充。

## DSN 构建与 DataSourceParam.Params 值语义

- `db.sslMode`（PG/Kingbase sslmode：disable/require/verify-ca/verify-full，默认 disable；MySQL DSN 固定 utf8mb4，loc 取 timekit 时区）。**建连超时默认值**：mysql DSN 自动追加 `timeout=10s`、PG/Kingbase 追加 `connect_timeout=10`，避免主机不可达/半开链路时无限阻塞在拨号上；params 显式配了同名 `timeout` 则不追加默认值。
- `DataSourceParam.Params`（json `params`）为 mysql 参数，追加到 DSN、go-sql-driver 在每个新连接上 SET 生效（如 `sql_mode` 放宽零日期写入、`lock_wait_timeout` 压 MDL 等锁时长，2026-10 datax 引入）。值分两类处理：驱动级参数（`timeout`/`readTimeout`/`writeTimeout`/`interpolateParams` 等，见 `driverLevelMysqlParam` 表）由 go-sql-driver 自己解析，值是 Go 形态（`5m`、`true`），**不经引号包裹**；其余为系统变量，按 SQL 值语义由 `quoteParamSQLValue` 归一：字符串型自动补单引号（驱动把参数原样拼成 `SET <key> = <value>`，漏引号时含逗号的值会 1064、建连即 panic），数字与 true/false/on/off/default/null 原样保留，已带单引号的值不再处理。
- **注意 `DefaultDataSource()` 不读 `db.params`**：它只从固定配置键（常量定义在本包 `sqlkit/flags.go`：`DBDriver`/`DBHost`/`DBPort`/`DBName`/`DBUser`/`DBPwd`/`DBMaxOpen`/`DBMaxIdle`/`DBMaxLife`/`DBSSLMode`）读 driver/host/port/user/pwd/name/maxOpen/maxIdle/maxLife/sslMode，`Params` 恒为空。要让某个查询用上 `interpolateParams` 等驱动级参数，须自行 `sqlkit.NewDataSource(DataSourceParam{..., Params: map[string]string{...}})` 构造数据源再传给 `sqlkit.New[T](ds)`（见下节 Doris 场景）。

## Apache Doris：PREPARE 限制与 interpolateParams（2026-11-25 ais-data-go 踩坑）

- 现象：Doris 走 MySQL 协议时，`Dao.QueryRaw` 带 `?` 参数的语句若含 `UNION ALL`（或 Doris 认定的非简单 SelectStmt），在 **prepare 阶段**即报错 `Error 1105 (HY000): errCode = 2, detailMessage = Only support prepare SelectStmt or NativeInsertStmt`——单条简单 SELECT 能 prepare，UNION ALL 不行。根因是 go-sql-driver 默认用服务端 prepare（`COM_STMT_PREPARE`），而 Doris 的 prepare 只接受单条 SelectStmt/NativeInsertStmt。
- 解法：给数据源加 **`interpolateParams=true`**。go-sql-driver 收到该参数后改走客户端内插——`interpolateParams()` 把 `?` 按 SQL 字面量安全转义后拼进 SQL，再以文本协议 `comQuery` 直接发送，**不发送 PREPARE**，从而绕过该限制（等价 JDBC 的 `useServerPrepStmts=false`）。值转义由驱动保证，**不要手工拼字符串拼参数值**（引号/反斜杠/注入风险）。
- 用法（go-frame 的 `DefaultDataSource` 读不到 `db.params`，须自建数据源）：
  ```go
  ds := sqlkit.NewDataSource(sqlkit.DataSourceParam{
      Driver: configkit.GetString(sqlkit.DBDriver), Host: configkit.GetString(sqlkit.DBHost),
      Port: configkit.GetString(sqlkit.DBPort), User: configkit.GetString(sqlkit.DBUser),
      Pwd: configkit.GetString(sqlkit.DBPwd), Name: configkit.GetString(sqlkit.DBName),
      MaxOpen: 8, MaxIdle: 2,
      Params: map[string]string{"interpolateParams": "true"},
  })
  dao := sqlkit.New[SomeModel](ds) // SomeModel 须带 db/table tag
  ```
- 适用面：不止 UNION ALL——Doris 上任何服务端 prepare 受限的语句（部分 DDL、多语句组合等）都可用该参数走文本协议规避。`interpolateParams=true` 对普通参数化查询也安全（驱动转义），可按需对整库开启；但注意它**不支持 unsafe collation**（如 gbk，驱动建连即拒绝），utf8mb4 无此问题。
