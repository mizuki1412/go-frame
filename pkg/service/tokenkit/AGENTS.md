# pkg/service/tokenkit/AGENTS.md — 会话与权限判定

不透明 token 会话 + `Principal` 权限判定的权威所在。`token.*` 配置键（expire/idle/multiLogin）一览见根 AGENTS.md；HTTP 侧用法（中间件守卫、401/403 分档）见 `mod/AGENTS.md`。

token 为**不透明随机串**（crypto/rand 32 字节 hex），不含载荷，状态全部以服务端会话记录为准。取代了原来的 `pkg/service/jwtkit`（已删除，含其 `jwt.*` 配置与 `jwt.secret` 密钥项）。换来三件事：剔出即时生效、无需签名密钥（消灭「空密钥」P0）、多端/顶号/在线列表天然是 Redis 原语。

## 存储布局

（逻辑 key，redis 后端自动加 `redis.prefix`；未配置 `redis.host` 时退回进程内内存，仅限单机开发与单测）

| key            | 类型   | 内容                                                   |
| -------------- | ------ | ------------------------------------------------------ |
| `tk:t:<token>` | STRING | 会话 JSON，TTL = `token.idle`                          |
| `tk:u:<uid>`   | SET    | 该用户在线的 token 集合                                |
| `tk:online`    | ZSET   | 全局在线索引，member=token，score=最后活跃时间（毫秒） |

## 语义与坑

- 两道独立过期闸门：`token.idle` 管「多久没动」（鉴权滑动续期；会话记录写入按「距上次落库超空闲窗口一半」节流，在线索引 score 每次鉴权都更新），`token.expire` 管「总共能活多久」（以 `LoginTime` 为基准，**续期无法延长**）。`token.multiLogin=false` 时新登录顶掉该用户全部旧会话。
- 公开 API：`Create/Parse/Refresh/Destroy/DestroyByUser/ListByUser/OnlineCount/ListOnline/ListOnlineOf/LastActive`。`Refresh` 返回 `(*Session, bool)`（鉴权中间件据此免二次解析）；**LastActive 的实时权威在 `tk:online` 的 score**，展示类读取（`LastActive/ListOnline/ListOnlineOf`）一律取 score，会话记录里的字段允许 idle/2 滞后。
- **用户 id 一律是不透明 `string`**（`Session.UserId` / `Principal.UserId` / `Loader` / `PrincipalOf` / `InvalidatePrincipal` 全部如此）。tokenkit 只把 id 当标识用于建索引与传参，**不做任何数值假设**——自增 bigint 由调用方 `strconv.FormatInt` 成十进制串，UUID/雪花 id 原样传入；业务层的 `int64` ↔ `string` 转换只发生在边界（mod/user 在 `service.uidOf` 与 `cast.ToInt64`）。
- HTTP 层取身份用 `ctx.GetUidStr() string`（首选）；`ctx.GetUid() int64` 仅供 id 确为数值型的业务层，**非数字 id 会静默返回 0，调用方须自行校验**。
- `OnlineSession.UserId` 刻意用外层 `int64` 字段遮蔽内层 tokenkit 的 `string` 版，让在线列表的 `userId` 与用户模块其余接口保持数字类型一致。
- `tokenkit/authz.go` 定义 `Principal`（UserId/Department/Roles/Privileges/Exclude）与 `HasPerm/HasPrivilege/HasRole/HasDept/IsDeptUnder`，**nil 一律拒绝（fail closed）**。`Principal` 有 1 分钟 `cachekit` 缓存，改角色/部门/剔除项后必须调 `tokenkit.InvalidatePrincipal(uid)`（角色变更用 `service.InvalidateRolePrincipals(roleId)` 反查受影响用户）。
- restkit 侧对应物：`ctx.GetToken/GetSession/GetUidStr/GetUid/IsLogin/RefreshToken/DestroyToken/SetTokenCookie/SessionOptions`（`context/token.go`）与 `ctx.Principal/HasPerm/HasPermAll/HasRole/HasDept/MustPerm`（`context/authz.go`）。
- 传给 service 层的是 `*tokenkit.Principal` 而非 `*context.Context`——service 不接触 HTTP 语义的上下文。
- `ListOnline` 会先按空闲窗口批量清理在线索引的僵尸成员再分页；页内逐条回读会话记录，**单页 limit 建议 ≤200**。
