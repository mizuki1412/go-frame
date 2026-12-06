# mod/AGENTS.md — 业务模块开发手册

业务模块严格四层（model → dao → service → controller）。本文件是新增/修改模块的就近规范，**mod/user 是参照实现**（权限、级联、事务、分页全套齐活，拿不准先看它）；框架层深度规范按根 AGENTS.md 的子目录索引取（sqlkit/tokenkit 各有就近 AGENTS.md）。

## 新增模块 checklist

1. 建四层目录（model → dao → service → controller），对照下文 Naming 表与 mod/user 参照实现。
2. `controller/<resource>/index.go` 写 `Init(router *router.Router)`（路由 + OpenAPI，规范见下）。
3. 把各 resource 的 `Init` 聚合进 `mod/<name>/mod.go` 的 `All() []func(*router.Router)`。
4. `main.go` 在 `restkit.AddActions(...)` **之前**调用模块注册；模块若有自己的权限数据，在 `mod.go` 加 `Init()` 注册 `tokenkit.SetLoader`，并在 `main.go` 中于 `AddActions` 之前调用（未注册时鉴权 **fail closed**，管理员接口对所有人关闭）。
5. 为新模块的权限码补 `sql/*.sql` 的 `sys_privilege_constant` 种子（否则字典接口不展示但鉴权已生效）。
6. Verify: `go build ./... && go vet ./... && gofmt -l . && go test ./...`

## 模块结构

```
mod/<name>/
  mod.go                        All() []func(*router.Router) — aggregate each resource's Init
  model/                        entity structs (db/json/pk/table tags only, no HTTP tags)
  dao/<resource>dao/            embeds sqlkit.Dao[T] + CascadeOpts + query methods
  service/                      function-style (no structs), business logic + TxArea orchestration
  controller/<resource>/        index.go (routing + OpenAPI), *_controller.go (handlers)
```

## 分层边界

```
controller: ctx.BindForm(&params) → call service → ctx.JsonSuccess(ret)
service:    business logic, TxArea, cross-dao assembly, panic(exception.New("...")) on error
dao:        SQL only — parameterized Where("col=?", v), WhereJsonbPathEq, WithRecursiveRaw. Never fmt.Sprintf.
model:      struct tags: db, json, pk, table, auto, logicDel, comment, default, validate.
```

**Forbidden**: controller→dao direct call, dao business logic, service touching `*context.Context`, model with HTTP tags, `pkg/*` importing `mod/*`.

## Naming

| Element            | Rule                                                              | Example                                   |
| ------------------ | ----------------------------------------------------------------- | ----------------------------------------- |
| Module dir         | `mod/<singular_lower>/`                                           | `mod/user/`                               |
| Resource dir       | `dao/<resource>dao/`, `controller/<resource>/`                    | `dao/userdao/`, `controller/user/`        |
| DAO struct         | `type Dao struct { sqlkit.Dao[model.User] }`                      | embedded                                  |
| DAO New            | `userdao.New(opts CascadeOpts, ds ...*sqlkit.DataSource) Dao`     |                                           |
| Service            | `package service`, function-style (no struct)                     | `func Login(username, phone, pwd string)` |
| Controller handler | `func Xxx(ctx *context.Context)`                                  | `LoginByUsername`, `ListUsers`            |
| Init               | `func Init(router *router.Router)` — one per resource sub-package | in `index.go`                             |
| Route prefix       | `/<resource>` or `/<resource>/admin`                              | `/user`, `/user/admin`                    |

## Routing + OpenAPI

```go
router.Group("/user/login").Post("", Login).Api(
    openapi.Tag("user:用户模块"),
    openapi.Summary("登录"),
    openapi.ReqParam(loginParam{}),
    openapi.Response(ResLogin{}),
    openapi.Security(nil),  // nil = no auth required
)
```

- Mandatory: `Tag`, `Summary`.
- Guard with `middleware.AuthLogin()` / `AuthPerm()` / `AuthPermAll()` / `AuthRole()` / `AuthDept()`; open endpoints get `openapi.Security(nil)`.
- 鉴权失败分两档：**登录失效/域不匹配用 `context.ResultAuthErr`(401)**（`middleware.deny`），**权限/角色/部门不足用 `context.ResultPermErr`(403)**（`middleware.denyPerm`、`ctx.MustPerm` panic 也带 403 业务码）。前端框架层（web-frame）对 401 清会话跳登录页、对 403 仅提示——新增拦截器时保持这个分档，勿把权限不足打回 401（会触发前端跳登录死循环）。
- `main.go` 必须先调 `user.Init()`（注册 tokenkit 权限数据源）再 `restkit.AddActions(...)`；未注册时鉴权 **fail closed**，管理员接口对所有人关闭。
- 鉴权语义深度（Principal 装配/失效/通配）见 `pkg/service/tokenkit/AGENTS.md`。

## Response format

```json
{ "result": 0, "message": "", "data": {}, "total": 0 }
```

- 0 = success, 401 = 登录失效, 403 = 权限不足（HTTP 状态同步 403）, 500 = business error (from `panic(exception.New(...))`, caught by `middleware.Recover`; `exception.NewCode(code, ...)` 的 300~999 业务码随 result 透传).
- `ctx.JsonSuccess(data...)`, `ctx.JsonSuccessWithPage(data, total)`, `ctx.JsonError(msg)`, `ctx.JsonErrorCode(code, msg)`.
- 列表分页约定：dao 层 `List(param)` 返回 `(list, total)`（分页时 total 为 count 结果，不分页为 len）；service 层接 `PageNum/PageSize`（`PageSize<=0` 不分页）；controller 用 `JsonSuccessWithPage`。前端配套 `parsePage`（web-frame `backend/go-frame/page.js`）把 `{data,total}` 映射为 kit-pagination-page 的 `{data,currentPage,total,totalPage}`。

## 请求绑定 BindForm

- `BindForm` 原生 `[]string` 字段按**重复键**绑定（2026-11-19，此前原生切片不在 binders 表内，绑出 nil → required 误报，如 `/work_item/del` 的 `ids`）：form/query 合并取全部值、过滤空串项，路由 Param 单值兜底；单测见 restkit context_test.go 的 TestBindStructStringSlice*。JSON body 的 `[]string` 走 ShouldBindJSON 整体绑定（body 优先于 query）；嵌套对象数组等复杂结构仍需前端显式 `Content-Type: application/json`。
- **不要 `ctx.BindForm(&model.X{})` 全量绑定再落库（2026-12-06）**：模型里带审计列（create_man/create_time/update_man/update_time）、状态与服务端管理字段，整模型绑定等于让客户端提交这些字段（审计伪造/越权改状态）。新建/更新用独立 DTO 只列业务白名单字段；更新必须在 service 层先查库中旧值并回填 create 列后再 `UpdateObj`（`plmkit.FillUpdate` 只覆盖 update 两列）。参照 mod/user 的 UpdateUser 与生成式 service 的 update 模板。
- 分页接口在 service 层先过 `sqlkit.NormalizePage(page, size)`（未传按第 1 页/每页 10，单页封顶 2000）：`sqlkit.Page` 对 page/size<=0 直接 panic。LIKE 模糊参数用 `sqlkit.EscapeLike` 转义 `% _ \`（值仍走 `?` 绑定，转义只为不让通配符匹配全表）。
- 在线会话对外接口**不下发原始 token**：用 `tokenkit.Ref(token)` 生成会话引用（32 位摘要）、`tokenkit.ResolveRef(ref)` 反查，`kickoutToken` 类接口按引用操作；原始 token 是登录凭证，出现在响应里等于把会话交给调用方重放。参考实现见 mod/user/service/session_service.go。

## DAO cascade

```go
type CascadeOpts struct { Role bool; Department bool }
var OptsDefault = CascadeOpts{Role: true, Department: true}
// New registers cascades via dao.WithCascadeOpts(opts, func(obj *T, ctx sqlkit.CascadeCtx) { ... })
```

Batch strategy with `WithCascadeBatchLinks` to avoid N+1. No byte enums.

## 参照实现：mod/user 数据模型

- `sys_user` 单列 `department`（部门决定数据范围）；角色为**多对多**：`sys_user_role` 中间表（组合主键 userid+roleid，无逻辑删除），`User.Roles []*Role` 无 db tag，仅由 `userdao` 的 `NewCascadeManyLink` 经中间表批量装配（整批 2 条 SQL）。角色为全局对象，`Role` **不再有 Department**。
- `immutable`（user/role/department）是正式列，不再塞 Extend；`Extend` 只放 `privilegeExclude`。`role id=0` 为内置超级管理员（`model.RoleIdSuperAdmin`），持有者禁止经管理员接口改绑/删除。
- **权限判定的运行时权威在 `tokenkit.Principal`**（多角色并集 − 剔除，且支持 `*` 通配）；`service.LoadPrincipal` 是唯一的 `Principal` 装配入口。`model.User.HasPrivilege` 只做精确匹配，供 model 层内部使用。
- 权限码常量集中在 `model/privilege.go`，与 `sql/*.sql` 的 `sys_privilege_constant` 种子数据一一对应（两边必须同步）。内置超级管理员角色种子 `privileges = ['*']`。
- 鉴权数据源装配用 `tokenkit.SetLoader(service.LoadPrincipal)`；新增业务模块时要为其权限码与 `sys_privilege_constant` 补种子，否则字典接口不展示但鉴权已生效。
- 角色绑定为整体替换语义（`userroledao.ReplaceForUser`：先删后插），AddUser/UpdateUser 中用户行与绑定同事务（`sqlkit.TxArea` + 用 `targetDS` 构造 dao）。
- 四张业务表均有 `createdt`/`updatedt`，服务层每次 `UpdateObj` 前显式 `UpdateDt.Set(time.Now())`（sqlkit 不自动填充）。
