package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
)

func TestCsrfPass(t *testing.T) {
	exempt := map[string]bool{
		"/user/login": true, "/user/loginByUsername": true, "/user/logout": true, "/user/getVerifyCode": true,
	}
	cases := []struct {
		name, method, path, header string
		noCookie, want             bool
	}{
		{"GET 仅 cookie 放行（下载地址）", "GET", "/common/download/private", "", true, true},
		{"HEAD 放行", "HEAD", "/user/info", "", false, true},
		{"OPTIONS 预检放行", "OPTIONS", "/project/create", "", true, true},
		{"POST 带请求头令牌放行", "POST", "/project/create", "abc123", false, true},
		{"POST Bearer 前缀放行", "POST", "/project/create", "Bearer abc123", false, true},
		{"POST 仅 cookie 拒绝", "POST", "/project/create", "", false, false},
		{"POST 请求头为 undefined 视同缺失", "POST", "/parameter/del", "undefined", false, false},
		{"POST 无 cookie 无令牌：公开接口交给后续鉴权", "POST", "/user/login", "", true, true},
		{"登录豁免", "POST", "/user/login", "", false, true},
		{"用户名登录豁免", "POST", "/user/loginByUsername", "", false, true},
		{"登出豁免", "POST", "/user/logout", "", false, true},
		{"验证码豁免", "POST", "/user/getVerifyCode", "", false, true},
		{"豁免只认完整路径", "POST", "/getVerifyCode", "", false, false},
		{"PUT 仅 cookie 拒绝", "PUT", "/user/admin/update", "", false, false},
		{"DELETE 仅 cookie 拒绝", "DELETE", "/work_item/del", "", false, false},
		{"豁免不按前缀扩散", "POST", "/user/login/x", "", false, false},
	}
	for _, c := range cases {
		if got := csrfPass(c.method, c.path, c.header, c.noCookie, exempt); got != c.want {
			t.Errorf("%s: csrfPass(%s %s header=%q noCookie=%v) = %v, want %v", c.name, c.method, c.path, c.header, c.noCookie, got, c.want)
		}
	}
}

// 中间件接线：只带 cookie 的 POST 401 且不进 handler；带请求头令牌放行；豁免路径放行。
func TestCsrfGuardOnGin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	reached := false
	r := gin.New()
	r.Use(wrapHandler(CsrfGuard("/user/login")))
	hit := func(c *gin.Context) { reached = true; c.String(http.StatusOK, "ok") }
	r.POST("/project/create", hit)
	r.POST("/user/login", hit)
	r.GET("/file/download", hit)

	cases := []struct {
		name, method, path string
		header, cookie     string
		wantStatus         int
		wantReached        bool
	}{
		{"POST 仅 cookie 拒绝", http.MethodPost, "/project/create", "", "tok", http.StatusUnauthorized, false},
		{"POST 带令牌放行", http.MethodPost, "/project/create", "tok", "", http.StatusOK, true},
		{"POST 仅 cookie 的豁免路径放行", http.MethodPost, "/user/login", "", "tok", http.StatusOK, true},
		{"GET 仅 cookie 放行", http.MethodGet, "/file/download", "", "tok", http.StatusOK, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached = false
			req := httptest.NewRequest(c.method, c.path, nil)
			if c.header != "" {
				req.Header.Set(context.HeaderTokenKey, c.header)
			}
			if c.cookie != "" {
				req.AddCookie(&http.Cookie{Name: context.CookieTokenKey, Value: c.cookie})
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != c.wantStatus || reached != c.wantReached {
				t.Fatalf("status=%d reached=%v body=%q, want status=%d reached=%v", w.Code, reached, w.Body.String(), c.wantStatus, c.wantReached)
			}
		})
	}
}
