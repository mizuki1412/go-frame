package router

import (
	"reflect"
	"runtime"
	"strings"
)

// 路由鉴权审计：在注册期记录每条路由声明过的鉴权中间件（不执行 handler，无副作用）。
// 用途：测试/启动时断言「没有裸奔的写接口」——新加控制器忘了挂 AuthLogin/AuthPerm 会立刻暴露。
//
// 识别方式：middleware.Auth* 的函数名（runtime 反射），避免 router 反向 import middleware 造成循环依赖。
// 业务自定义鉴权中间件（名字不含下列模式）可调用 RegisterAuthName 追加模式。
var authNamePatterns = []string{"AuthLogin", "AuthPerm", "AuthRole", "AuthDept"}

// RegisterAuthName 追加一个鉴权中间件函数名模式（大小写敏感的子串匹配）。
func RegisterAuthName(pattern string) {
	if pattern = strings.TrimSpace(pattern); pattern != "" {
		authNamePatterns = append(authNamePatterns, pattern)
	}
}

func handlerName(h Handler) string {
	if h == nil {
		return ""
	}
	f := runtime.FuncForPC(reflect.ValueOf(h).Pointer())
	if f == nil {
		return ""
	}
	return f.Name()
}

func isAuthHandler(h Handler) bool {
	name := handlerName(h)
	if name == "" {
		return false
	}
	for _, p := range authNamePatterns {
		if strings.Contains(name, p) {
			return true
		}
	}
	return false
}

// RouteAuth 一条路由的注册期鉴权快照。
type RouteAuth struct {
	Method string
	Path   string
	Auth   []string // 声明过的鉴权中间件函数名（可能多个）
}

// Protected 是否声明过任意鉴权中间件。
func (r RouteAuth) Protected() bool { return len(r.Auth) > 0 }

type routeRegistry struct {
	entries []RouteAuth
}

// reg 惰性取注册表（root Router 由外部直接构造时 registry 可能为空）。
func (router *Router) reg() *routeRegistry {
	if router.registry == nil {
		router.registry = &routeRegistry{}
	}
	return router.registry
}

// record 登记一条路由及其继承的鉴权中间件链。
func (router *Router) record(method, path string) {
	auth := append([]string{}, router.authNames...)
	router.reg().entries = append(router.reg().entries, RouteAuth{
		Method: method,
		Path:   router.openapiFullPath(path),
		Auth:   auth,
	})
}

// RouteAuthInfos 返回全部已注册路由的鉴权快照（只读副本）。
func (router *Router) RouteAuthInfos() []RouteAuth {
	out := make([]RouteAuth, len(router.reg().entries))
	copy(out, router.reg().entries)
	return out
}

// UnprotectedRoutes 返回未声明任何鉴权中间件的路由；ignorePaths 里的路径（显式公开的登录、
// 下载地址、文档端点等）会被排除。精确匹配 Method + Path，不做前缀匹配。
func (router *Router) UnprotectedRoutes(ignorePaths ...string) []RouteAuth {
	ignore := make(map[string]bool, len(ignorePaths))
	for _, p := range ignorePaths {
		ignore[p] = true
	}
	var out []RouteAuth
	for _, e := range router.RouteAuthInfos() {
		if e.Protected() || ignore[e.Method+" "+e.Path] {
			continue
		}
		out = append(out, e)
	}
	return out
}
