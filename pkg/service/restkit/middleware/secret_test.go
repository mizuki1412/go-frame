package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// doSharedSecret 起一个挂 SharedSecret 的最小引擎，返回响应。
func doSharedSecret(t *testing.T, target, body, want string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/x", wrapHandler(SharedSecret("secret", func() string { return want })), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// 未配置密钥（空串）放行：仅内网部署可留空。
func TestSharedSecretUnconfigured(t *testing.T) {
	w := doSharedSecret(t, "/x", "", "")
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("未配置应放行: code=%d body=%q", w.Code, w.Body.String())
	}
}

// query 参数命中放行。
func TestSharedSecretQueryPass(t *testing.T) {
	w := doSharedSecret(t, "/x?secret=s3cret", "", "s3cret")
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("query 密钥应放行: code=%d body=%q", w.Code, w.Body.String())
	}
}

// 表单参数命中放行。
func TestSharedSecretFormPass(t *testing.T) {
	w := doSharedSecret(t, "/x", "secret=s3cret", "s3cret")
	if w.Code != http.StatusOK || w.Body.String() != "ok" {
		t.Fatalf("form 密钥应放行: code=%d body=%q", w.Code, w.Body.String())
	}
}

// 密钥不匹配拒绝，且不进入业务 handler。
func TestSharedSecretReject(t *testing.T) {
	w := doSharedSecret(t, "/x?secret=bad", "", "s3cret")
	if w.Code == http.StatusOK || w.Body.String() == "ok" {
		t.Fatalf("错误密钥不应放行: code=%d body=%q", w.Code, w.Body.String())
	}
}
