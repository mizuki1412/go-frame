package router

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
)

// stubAuthName 模拟一个鉴权中间件函数名（注册期由反射取名字，故需要真实函数）。
func stubAuth(c *context.Context) { c.Proxy.Next() }

func newAuditRouter() *Router {
	e := gin.New()
	return &Router{Proxy: e, ProxyGroup: &e.RouterGroup}
}

func TestRouteAuthSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := newAuditRouter()
	// 根路由无鉴权
	r.Get("/login", func(c *context.Context) {})
	// 分组挂鉴权 → 子路由继承
	g := r.Group("/admin", func(c *context.Context) { c.Proxy.Next() })
	_ = g // stub 不是已知鉴权名，不应被算作鉴权
	g.Post("/del", func(c *context.Context) {})

	infos := r.RouteAuthInfos()
	if len(infos) != 2 {
		t.Fatalf("应记录 2 条路由，实际 %d", len(infos))
	}
	for _, e := range infos {
		if e.Protected() {
			t.Errorf("%s %s 不应被算作已鉴权（stub 不是 Auth*）", e.Method, e.Path)
		}
	}
	var _ = strings.Contains // keep import if later extended
}

// 用真实鉴权中间件名（通过 RegisterAuthName 注入 stub 名）验证继承与审计。
func TestRouteAuthInheritance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	RegisterAuthName("stubAuth")
	r := newAuditRouter()
	g := r.Group("/admin", stubAuth)
	g.Post("/del", func(c *context.Context) {})

	infos := r.RouteAuthInfos()
	if len(infos) != 1 || infos[0].Path != "/admin/del" {
		t.Fatalf("路由记录不符: %+v", infos)
	}
	if !infos[0].Protected() || !strings.Contains(infos[0].Auth[0], "stubAuth") {
		t.Errorf("应记录继承的鉴权中间件，实际 %+v", infos[0])
	}
	if got := r.UnprotectedRoutes("GET /login"); len(got) != 0 {
		t.Errorf("未保护的路由应被审计发现，实际 %+v", got)
	}
}
