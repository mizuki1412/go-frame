package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/tokenkit"
)

func issueTestToken(t *testing.T, userId string) string {
	t.Helper()
	tokenkit.UseMemoryBackend()
	return tokenkit.Create(userId)
}

func TestPathGuardOnGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// 测试用的显式规则 + 兜底：/open 放行、/reserved 兜底要求 data:manage
	rules := map[string]GuardRule{
		"/admin": {Perm: "admin:manage", Label: "管理"},
	}
	fallback := func(path string) (GuardRule, bool) {
		if path == "/reserved" {
			return GuardRule{Perm: "data:manage", Label: "数据管理"}, true
		}
		return GuardRule{}, false
	}
	hasPerm := func(userId, perm string) bool {
		return userId == "42" && perm == "data:manage"
	}
	reached := false
	r := gin.New()
	r.Use(wrapHandler(PathGuard(rules, fallback, hasPerm)))
	hit := func(c *gin.Context) { reached = true; c.String(http.StatusOK, "ok") }
	for _, p := range []string{"/open", "/admin", "/reserved"} {
		r.GET(p, hit)
	}

	cases := []struct {
		name, path string
		withToken  bool
		wantStatus int
		wantBody   string
		reached    bool
	}{
		{"未登记路径放行", "/open", true, http.StatusOK, "ok", true},
		{"显式规则权限不足 403", "/admin", true, http.StatusForbidden, "无权限访问管理", false},
		{"兜底规则放行", "/reserved", true, http.StatusOK, "ok", true},
		{"兜底规则无会话 401", "/reserved", false, http.StatusUnauthorized, "登录失效", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached = false
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			if c.withToken {
				req.Header.Set(context.HeaderTokenKey, issueTestToken(t, "42"))
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != c.wantStatus || !strings.Contains(w.Body.String(), c.wantBody) || reached != c.reached {
				t.Fatalf("status=%d body=%q reached=%v, want %d %q %v", w.Code, w.Body.String(), reached, c.wantStatus, c.wantBody, c.reached)
			}
		})
	}
}

func TestNumericHasPerm(t *testing.T) {
	fn := NumericHasPerm(func(uid int64, perm string) bool { return uid == 42 && perm == "p" })
	if !fn("42", "p") {
		t.Error("数字 id 应正常判定")
	}
	if fn("abc", "p") || fn("42", "q") {
		t.Error("非数字 id 与错误权限码应拒绝")
	}
}
