package ssehelper

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
)

// DefaultStreamHeartbeatInterval 请求级 SSE 流默认心跳间隔。
// 模型思考/首 token 等待期间定期写注释帧，防止反向代理或浏览器掐断长连接。
const DefaultStreamHeartbeatInterval = 15 * time.Second

// Stream 请求级 SSE 流式响应写入器（与 ssehelper 的 clientId 推送注册表是两套模型）：
// 一次 HTTP 请求内由 handler 主动顺序下发命名事件，适合 AI 流式问答等「请求-响应」场景。
//
// 特性：
//   - Open 写入 SSE 响应头（含 X-Accel-Buffering: no）并预刷注释帧，让客户端立即拿到响应头；
//   - SendEvent 写具名事件（event: <name>\ndata: <json>\n\n）；
//   - 后台定时发送心跳注释帧（: ping），与事件写入共用互斥锁串行化；
//   - Close 先停心跳并等待其退出，再关闭写入，保证 handler 返回后不再写响应。
//
// 用法：
//
//	w := ssehelper.NewStream(ctx, ssehelper.DefaultStreamHeartbeatInterval)
//	if err := w.Open(); err != nil { return }
//	defer w.Close()
//	_ = w.SendEvent("meta", map[string]any{"session_id": id})
//	_ = w.SendEvent("delta", map[string]any{"content": "..."})
type Stream struct {
	ctx       *context.Context
	heartbeat time.Duration
	mu        sync.Mutex
	closed    bool
	stop      chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup
}

// NewStream 创建请求级 SSE 流：heartbeat<=0 时不发心跳，>0 时每 heartbeat 写一次注释帧。
func NewStream(ctx *context.Context, heartbeat time.Duration) *Stream {
	return &Stream{ctx: ctx, heartbeat: heartbeat, stop: make(chan struct{})}
}

// Open 写入 SSE 响应头并预刷一条注释帧；heartbeat>0 时启动心跳协程。
// Open 失败时调用方直接返回即可（无需 Close；如已 defer Close，重复 Close 也安全）。
func (s *Stream) Open() error {
	h := s.ctx.Proxy.Writer.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	// 关闭 Nginx 反向代理缓冲，保证增量实时下发
	h.Set("X-Accel-Buffering", "no")
	s.ctx.Proxy.Status(http.StatusOK)
	err := s.writeRaw(": connected\n\n")
	if err != nil {
		return err
	}
	if s.heartbeat > 0 {
		s.startHeartbeat()
	}
	return nil
}

// startHeartbeat 定时写 SSE 注释帧（客户端不感知）；写失败即退出，由 Close 回收。
func (s *Stream) startHeartbeat() {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-s.stop:
				return
			case <-ticker.C:
				if err := s.writeRaw(": ping\n\n"); err != nil {
					return
				}
			}
		}
	}()
}

// SendEvent 写一条具名 SSE 事件：event: <event>\ndata: <json>\n\n。
func (s *Stream) SendEvent(event string, data any) error {
	event = strings.TrimSpace(event)
	if event == "" {
		event = "message"
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.writeRaw(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
}

// SendComment 写一条 SSE 注释帧（客户端不感知），如 ": keep-alive"。
func (s *Stream) SendComment(text string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	return s.writeRaw(": " + text + "\n\n")
}

// writeRaw 持锁写原始 SSE 帧并立即 Flush；已关闭或写失败返回错误并标记关闭。
func (s *Stream) writeRaw(frame string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("sse stream 已关闭")
	}
	if _, err := s.ctx.Proxy.Writer.WriteString(frame); err != nil {
		s.closed = true
		return err
	}
	s.ctx.Proxy.Writer.Flush()
	return nil
}

// Close 停止心跳并等待心跳协程退出，随后禁止后续写入。可重复调用。
func (s *Stream) Close() {
	s.stopOnce.Do(func() { close(s.stop) })
	// 未启动心跳时 wg 计数为 0，Wait 立即返回
	s.wg.Wait()
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}
