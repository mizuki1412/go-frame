package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

// doPanic 起一个挂 Recover 的引擎，handler 按给定值 panic。
func doPanic(t *testing.T, v any) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(wrapHandler(Recover()))
	r.GET("/x", func(c *gin.Context) { panic(v) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	return w
}

// 非业务异常（runtime error/第三方库 panic）的原文只进日志，不回给客户端：
// 防止把 SQL 文本、文件路径、类型断言信息等内部细节泄露出去。
func TestRecoverMasksNonExceptionPanic(t *testing.T) {
	w := doPanic(t, errors.New("secret: SELECT * FROM sys_user"))
	body := w.Body.String()
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("应返回 500，实际 %d", w.Code)
	}
	if !strings.Contains(body, "系统内部错误") {
		t.Fatalf("应返回通用错误提示，实际: %s", body)
	}
	if strings.Contains(body, "secret") || strings.Contains(body, "SELECT") {
		t.Fatalf("内部错误原文不应出现在响应中，实际: %s", body)
	}
}

// 业务异常（panic(exception.New(...))）的提示照旧透传，前端提示不受影响。
func TestRecoverKeepsExceptionMessage(t *testing.T) {
	w := doPanic(t, exception.New("工作项不存在"))
	body := w.Body.String()
	if !strings.Contains(body, "工作项不存在") {
		t.Fatalf("业务提示应透传，实际: %s", body)
	}
}

// 已写出响应的 handler panic 不重复写（避免 gin 双写告警）。
func TestRecoverSkipsWrittenResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(wrapHandler(Recover()))
	r.GET("/x", func(c *gin.Context) {
		c.String(http.StatusOK, "partial")
		panic(errors.New("boom"))
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	if w.Code != http.StatusOK || w.Body.String() != "partial" {
		t.Fatalf("已写响应不应被覆盖，实际 %d %q", w.Code, w.Body.String())
	}
}
