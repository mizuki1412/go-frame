package middleware

import (
	"strconv"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
	"github.com/mizuki1412/go-frame/pkg/service/tokenkit"
)

// GuardRule 一条路径守卫规则：命中后要求 perm，Label 只用于错误提示。
type GuardRule struct {
	Perm  string
	Label string
}

// PathGuard 精确路径守卫（业务无关）：把「路径 → 权限码」的判定集中到一处，
// 未命中任何规则的路径原样放行。
//
//   - rules：显式规则表（精确匹配，非前缀），适合少量例外；
//   - fallback：其余路径的兜底判定（如「生成式端点默认收敛到某权限码」），返回 guarded=false 表示放行；
//   - hasPerm：业务侧权限判定（userId 为 tokenkit 的不透明字符串 id），返回 true 才放行。
//
// 未登录/会话失效 401；已登录但权限不足 403。须在业务路由注册前 Use
// （gin 的组中间件只对之后注册的路由生效）。
func PathGuard(rules map[string]GuardRule, fallback func(path string) (GuardRule, bool), hasPerm func(userId, perm string) bool) router.Handler {
	return func(ctx *context.Context) {
		rule, guarded := rules[ctx.Request.URL.Path]
		if !guarded && fallback != nil {
			rule, guarded = fallback(ctx.Request.URL.Path)
		}
		if !guarded {
			ctx.Proxy.Next()
			return
		}
		s, ok := tokenkit.Refresh(ctx.GetToken())
		if !ok {
			ctx.Json(context.RestRet{Result: context.ResultAuthErr, Message: "登录失效"})
			ctx.Proxy.Abort()
			return
		}
		if hasPerm == nil || !hasPerm(s.UserId, rule.Perm) {
			ctx.Json(context.RestRet{Result: context.ResultPermErr, Message: "无权限访问" + rule.Label})
			ctx.Proxy.Abort()
			return
		}
		ctx.Proxy.Next()
	}
}

// NumericHasPerm 把 tokenkit 的字符串 userId 转成 int64 后交给业务权限判定——
// 绝大多数业务模块的 sys_user.id 是 bigint，用本助手即可，避免每个项目重复写 ParseInt。
func NumericHasPerm(hasPerm func(uid int64, perm string) bool) func(string, string) bool {
	return func(userId, perm string) bool {
		uid, err := strconv.ParseInt(userId, 10, 64)
		if err != nil {
			return false // 非数字 id 一律按无权限处理（fail closed）
		}
		return hasPerm(uid, perm)
	}
}
