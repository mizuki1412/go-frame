package ssehelper

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
)

func newSSETestContext() (*context.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	r := httptest.NewRequest(http.MethodPost, "/sse", nil)
	c.Request = r
	return &context.Context{Proxy: c, Request: r, Response: c.Writer}, w
}

func TestStreamOpenEventHeartbeatClose(t *testing.T) {
	ctx, w := newSSETestContext()
	s := NewStream(ctx, 10*time.Millisecond)
	if err := s.Open(); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := s.SendEvent("delta", map[string]any{"content": "你好"}); err != nil {
		t.Fatalf("SendEvent: %v", err)
	}
	if err := s.SendComment("custom"); err != nil {
		t.Fatalf("SendComment: %v", err)
	}
	// 等待至少一次心跳
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(w.Body.String(), ": ping\n\n") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	s.Close()
	s.Close() // 重复 Close 安全
	if err := s.SendEvent("delta", map[string]any{"content": "x"}); err == nil {
		t.Fatal("Close 后 SendEvent 应返回错误")
	}

	body := w.Body.String()
	for _, want := range []string{
		": connected\n\n",
		"event: delta\ndata: {\"content\":\"你好\"}\n\n",
		": custom\n\n",
		": ping\n\n",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("响应缺少 %q，实际: %q", want, body)
		}
	}
	h := w.Header()
	if got := h.Get("Content-Type"); got != "text/event-stream; charset=utf-8" {
		t.Fatalf("Content-Type=%q", got)
	}
	if got := h.Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering=%q", got)
	}
}
