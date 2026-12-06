package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// doCors 起一个挂 Cors 的最小引擎；host 为请求 Host，origin 为空表示不带 Origin 头。
func doCors(t *testing.T, method, host, origin string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(wrapHandler(Cors()))
	r.Any("/x", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	req := httptest.NewRequest(method, "/x", nil)
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// 同主机（忽略端口）默认放行：本地代理/同域多端口开发可用。
func TestCorsSameHostAllowed(t *testing.T) {
	w := doCors(t, http.MethodPost, "localhost:9988", "http://localhost:5173")
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("同主机 Origin 应放行，ACAO=%q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("放行时 Allow-Credentials 应为 true，实际 %q", got)
	}
	if got := w.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("放行时 Vary 应为 Origin，实际 %q", got)
	}
}

// 跨站 Origin 默认拒绝：不回 ACAO，浏览器会拦下跨域请求（凭证不会被借用）。
func TestCorsCrossSiteRejected(t *testing.T) {
	w := doCors(t, http.MethodPost, "plm.example.com", "https://evil.example.net")
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("跨站 Origin 不应回 ACAO，实际 %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("未放行时不应回 Allow-Credentials，实际 %q", got)
	}
}

// 无 Origin（同源/非浏览器客户端）不写 CORS 头。
func TestCorsNoOrigin(t *testing.T) {
	w := doCors(t, http.MethodGet, "plm.example.com", "")
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("无 Origin 不应写 ACAO，实际 %q", got)
	}
}

// 预检：始终 204，放行与否只体现在 ACAO 上。
func TestCorsPreflight(t *testing.T) {
	w := doCors(t, http.MethodOptions, "plm.example.com", "https://admin.example.com")
	if w.Code != http.StatusNoContent {
		t.Fatalf("预检应 204，实际 %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("白名单未配置时跨站预检不应放行，实际 %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatal("预检应带 Allow-Methods")
	}
}

// 白名单解析与匹配（直接测纯函数，避免改全局配置影响同包其他用例）：
// 只认完整 Origin（scheme+host[:port]），非法项丢弃。
func TestCorsAllowlist(t *testing.T) {
	allow := parseCorsAllowOrigins(" https://admin.example.com , bad, https://plm-admin.example.com:8443/ ")
	if len(allow) != 2 {
		t.Fatalf("应解析出 2 个合法 Origin，实际 %v", allow)
	}
	cases := []struct {
		origin string
		host   string
		want   bool
	}{
		{"https://admin.example.com", "api.example.com", true},
		{"https://plm-admin.example.com:8443", "api.example.com", true},
		{"http://admin.example.com", "api.example.com", false},           // scheme 不同不放行
		{"https://admin.example.com.evil.net", "api.example.com", false}, // 后缀伪装不放行
		{"https://admin.example.com", "api.example.com:8443", true},
		{"https://user@admin.example.com", "api.example.com", false}, // 带 userinfo 拒绝
		{"invalid", "api.example.com", false},
	}
	for _, c := range cases {
		if got := corsOriginAllowed(c.origin, c.host, allow); got != c.want {
			t.Errorf("corsOriginAllowed(%q, %q) = %v, want %v", c.origin, c.host, got, c.want)
		}
	}
	// 同主机永远放行，与白名单无关
	if !corsOriginAllowed("http://localhost:5173", "localhost:9988", nil) {
		t.Error("同主机 Origin 应放行")
	}
}
