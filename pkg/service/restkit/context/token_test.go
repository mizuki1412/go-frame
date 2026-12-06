package context

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// setCookie 调一次 SetTokenCookie 并返回响应里的 Set-Cookie 头。
func setCookie(t *testing.T, req *http.Request) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	ctx := &Context{Proxy: c, Request: req, Response: c.Writer}
	ctx.SetTokenCookie("tok-abc", time.Now().Add(time.Hour))
	values := w.Header().Values("Set-Cookie")
	if len(values) != 1 {
		t.Fatalf("应写出一条 Set-Cookie，实际 %v", values)
	}
	return values[0]
}

// cookie 域只取配置、不再从 Origin 推断：请求方伪造 Origin 不能把会话 cookie 放大到父域。
func TestSetTokenCookieIgnoresOrigin(t *testing.T) {
	old := TokenCookieDomain
	TokenCookieDomain = ""
	defer func() { TokenCookieDomain = old }()

	req := httptest.NewRequest(http.MethodPost, "http://api.example.com/user/login", nil)
	req.Header.Set("Origin", "https://example.com")
	got := setCookie(t, req)
	if strings.Contains(strings.ToLower(got), "domain=") {
		t.Fatalf("未配置域时不应写 Domain（host-only），实际: %s", got)
	}
	for _, want := range []string{"token=tok-abc", "Path=/", "HttpOnly"} {
		if !strings.Contains(got, want) {
			t.Errorf("Set-Cookie 缺少 %q: %s", want, got)
		}
	}
}

// 显式配置的域仍然生效。
func TestSetTokenCookieConfiguredDomain(t *testing.T) {
	old := TokenCookieDomain
	TokenCookieDomain = ".example.com"
	defer func() { TokenCookieDomain = old }()

	got := setCookie(t, httptest.NewRequest(http.MethodPost, "https://api.example.com/user/login", nil))
	if !strings.Contains(got, "Domain=example.com") {
		t.Fatalf("配置的 Domain 应生效，实际: %s", got)
	}
}

// 请求走 TLS 时自动加 Secure；纯 HTTP 且未显式开启时不加（本地开发可用）。
func TestSetTokenCookieSecureOnTLS(t *testing.T) {
	oldSecure := TokenCookieSecure
	TokenCookieSecure = false
	defer func() { TokenCookieSecure = oldSecure }()

	plain := setCookie(t, httptest.NewRequest(http.MethodPost, "http://localhost:9988/user/login", nil))
	if strings.Contains(plain, "Secure") {
		t.Fatalf("纯 HTTP 不应加 Secure: %s", plain)
	}

	req := httptest.NewRequest(http.MethodPost, "https://plm.example.com/user/login", nil)
	req.TLS = &tls.ConnectionState{}
	withTLS := setCookie(t, req)
	if !strings.Contains(withTLS, "Secure") {
		t.Fatalf("TLS 请求应加 Secure: %s", withTLS)
	}
}

// 登出销毁会话时必须同步清浏览器侧 cookie：否则失效 token 会被继续带到过期（最长 168h）。
func TestDestroyTokenClearsCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "http://localhost:9988/user/logout", nil)
	req.Header.Set(HeaderTokenKey, "tok-to-destroy")
	c.Request = req
	ctx := &Context{Proxy: c, Request: req, Response: c.Writer}
	ctx.DestroyToken()

	values := w.Header().Values("Set-Cookie")
	if len(values) != 1 {
		t.Fatalf("登出应写出一条清 cookie 的 Set-Cookie，实际 %v", values)
	}
	got := values[0]
	if !strings.Contains(got, "token=") || !strings.Contains(got, "Max-Age=0") {
		t.Fatalf("应为清空 token 的过期 cookie，实际: %s", got)
	}
	if !strings.Contains(got, "HttpOnly") {
		t.Errorf("清 cookie 也应带 HttpOnly: %s", got)
	}
}
