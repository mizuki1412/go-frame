package middleware

import (
	"slices"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
	"github.com/mizuki1412/go-frame/pkg/service/tokenkit"
)

// 本文件提供路由级鉴权拦截。链路为：登录态 → 域 → 权限/角色/部门。
// 每个拦截器都自带登录态校验，可直接挂在 router.Group 上独立使用；
// 也可以先用 AuthLogin 统一挡住匿名请求，再叠加更细的拦截器。
//
// 失败分两档：登录失效/域不匹配用 context.ResultAuthErr(401)，
// 权限/角色/部门不足用 context.ResultPermErr(403)——前端据此区分
// 「跳登录页」与「仅提示无权限」，避免缺权限用户被 401 重载逻辑带进死循环。

// AuthMarkerKey 是挂在 gin.Context 上的标记键：记录本请求链路里出现过的鉴权中间件名称。
// 供 router.AuditAuth 在只读请求里收集「哪些路由声明了鉴权」，不改变运行时行为。
const AuthMarkerKey = "_auth_middlewares"

func markAuth(ctx *context.Context, name string) {
	v, _ := ctx.Proxy.Get(AuthMarkerKey)
	list, _ := v.([]string)
	ctx.Proxy.Set(AuthMarkerKey, append(list, name))
}

// AuthLogin 登录态校验：token 必须能解析出未过期的服务端会话。
// 不传 scopes 表示不校验域（兼容既有 app 端路由）。
//
// 鉴权通过即滑动续期：重置会话 TTL 并刷新在线列表里的最后活跃时间。
// 会话绝对上限（token.expire）以 LoginTime 为基准，续期无法绕过。
func AuthLogin(scopes ...string) router.Handler {
	return func(ctx *context.Context) {
		markAuth(ctx, "AuthLogin")
		if !authenticate(ctx, scopes...) {
			return
		}
		ctx.Proxy.Next()
	}
}

// AuthPerm 权限校验：登录 + 拥有给定权限之一（OR 语义）。
// 权限码支持通配，持有 "user:*" 即可通过 "user:add"；持有 "*" 通过一切。
func AuthPerm(perms ...string) router.Handler {
	return func(ctx *context.Context) {
		markAuth(ctx, "AuthPerm")
		if !authenticate(ctx) {
			return
		}
		if !ctx.HasPerm(perms...) {
			denyPerm(ctx, "无权限："+strings.Join(perms, "|"))
			return
		}
		ctx.Proxy.Next()
	}
}

// AuthPermAll 权限校验：登录 + 同时拥有全部给定权限（AND 语义）。
func AuthPermAll(perms ...string) router.Handler {
	return func(ctx *context.Context) {
		markAuth(ctx, "AuthPermAll")
		if !authenticate(ctx) {
			return
		}
		if !ctx.HasPermAll(perms...) {
			denyPerm(ctx, "权限不足："+strings.Join(perms, "|"))
			return
		}
		ctx.Proxy.Next()
	}
}

// AuthRole 角色校验：登录 + 持有给定角色之一（OR 语义）。
func AuthRole(roleIds ...int64) router.Handler {
	return func(ctx *context.Context) {
		markAuth(ctx, "AuthRole")
		if !authenticate(ctx) {
			return
		}
		if !ctx.HasRole(roleIds...) {
			denyPerm(ctx, "无角色权限")
			return
		}
		ctx.Proxy.Next()
	}
}

// AuthDept 部门校验：登录 + 属于给定部门之一（OR 语义）。
// 用户无部门时恒不通过。需要「本部门及子部门」语义时由调用方先展开子树
// （mod/user 的 service.DepartmentsOf）。
func AuthDept(deptIds ...int64) router.Handler {
	return func(ctx *context.Context) {
		markAuth(ctx, "AuthDept")
		if !authenticate(ctx) {
			return
		}
		if !ctx.HasDept(deptIds...) {
			denyPerm(ctx, "无部门权限")
			return
		}
		ctx.Proxy.Next()
	}
}

// authenticate 校验登录态与 token 域，通过则滑动续期；失败直接写 401 并 Abort。
// 返回 false 表示请求已被终结，调用方必须立即 return。
func authenticate(ctx *context.Context, scopes ...string) bool {
	// Refresh 内部先 Parse 做存在性/过期判定，返回的会话直接缓存进请求上下文，
	// 后续 GetSession（域校验、取 uid 等）不再二次打存储
	s, ok := tokenkit.Refresh(ctx.GetToken())
	if !ok {
		deny(ctx, "登录失效")
		return false
	}
	ctx.CacheSession(s)
	if len(scopes) > 0 && !slices.Contains(scopes, s.Scope) {
		deny(ctx, "登录状态域不匹配，请从对应入口登录")
		return false
	}
	return true
}

// deny 统一写 401 响应并 Abort（登录失效/域不匹配）。
func deny(ctx *context.Context, message string) {
	ctx.Json(context.RestRet{Result: context.ResultAuthErr, Message: message})
	ctx.Proxy.Abort()
}

// denyPerm 写 403 响应并 Abort（权限/角色/部门不足）。
// 与 401 分档：前端收到 403 只提示，不跳登录、不整页刷新。
func denyPerm(ctx *context.Context, message string) {
	ctx.Json(context.RestRet{Result: context.ResultPermErr, Message: message})
	ctx.Proxy.Abort()
}
