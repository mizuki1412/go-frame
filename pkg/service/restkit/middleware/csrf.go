package middleware

import (
	"net/http"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
)

// CsrfGuard 防 CSRF：写请求（非 GET/HEAD/OPTIONS）必须把会话令牌放在请求头。
//
// 前端请求层对所有 XHR/上传统一带 Authorization 头（如 web-frame/request），
// 跨站表单/导航无法设置自定义请求头，所以只带 cookie 的写请求属于第三方页面借用会话，
// 一律拒绝。GET（浏览器直开的下载地址）仍认 cookie。
//
// 登录前后尚无令牌可带的入口（登录、验证码、登出）通过 exemptPaths 逐个放行，
// 只做精确匹配，不做前缀匹配。挂载位置须在业务路由之前（main 里 AddActions 之前 Use）。
func CsrfGuard(exemptPaths ...string) router.Handler {
	exempt := make(map[string]bool, len(exemptPaths))
	for _, p := range exemptPaths {
		if p = strings.TrimSpace(p); p != "" {
			exempt[p] = true
		}
	}
	return func(ctx *context.Context) {
		_, cookieErr := ctx.Proxy.Cookie(context.CookieTokenKey)
		if csrfPass(ctx.Request.Method, ctx.Request.URL.Path, ctx.Request.Header.Get(context.HeaderTokenKey), cookieErr != nil, exempt) {
			ctx.Proxy.Next()
			return
		}
		ctx.Json(context.RestRet{Result: context.ResultAuthErr, Message: "会话凭证缺失，请刷新页面后重试"})
		ctx.Proxy.Abort()
	}
}

// csrfPass 写请求是否放行（纯函数，便于单测）：
// 安全方法、豁免路径、请求头带令牌、根本没有会话 cookie（公开接口交给后续鉴权按未登录处理）均放行；
// 仅「带 cookie 会话却没有请求头令牌」的写请求拒绝。
func csrfPass(method, path, headerToken string, noCookie bool, exempt map[string]bool) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if exempt[path] {
		return true
	}
	token := strings.TrimSpace(strings.TrimPrefix(headerToken, context.BearerPrefix))
	if token != "" && token != "undefined" {
		return true
	}
	return noCookie
}
