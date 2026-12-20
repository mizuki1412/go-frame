package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/tokenkit"
)

// OnlineSession 的 UserId 有内外两层同名成员：内层是 tokenkit 的 string 版，
// 外层是 int64 版。这是有意为之（encoding/json 按深度就近取字段，外层胜出），
// 目的是让在线列表的 userId 与用户模块其余接口的数字类型保持一致。
// 本用例把该 JSON 契约钉死——若哪天有人"清理"掉外层字段，这里会立刻失败。
func TestOnlineSessionUserIdIsNumeric(t *testing.T) {
	s := OnlineSession{
		Session: tokenkit.Session{UserId: "42", Scope: "app"},
		Id:      tokenkit.Ref("tok-1"),
		UserId:  42,
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal 失败: %v", err)
	}
	got := string(data)
	if !strings.Contains(got, `"userId":42`) {
		t.Errorf("userId 应序列化为数字 42，实际: %s", got)
	}
	if strings.Contains(got, `"userId":"42"`) {
		t.Errorf("内层 string 版 UserId 不应出现在 JSON 中，实际: %s", got)
	}
	// 内层的其他字段仍应透传，确认遮蔽只影响同名成员
	if !strings.Contains(got, `"scope":"app"`) {
		t.Errorf("内层字段应正常透传，实际: %s", got)
	}
	// 会话引用随行下发，剔出单个会话时回传
	if !strings.Contains(got, `"id":"`+tokenkit.Ref("tok-1")+`"`) {
		t.Errorf("应下发会话引用 id，实际: %s", got)
	}
}

// 在线会话接口绝不序列化原始 token：结构体只内嵌 Session（不含 tokenkit.Online.Token），
// 即便请求方把 token 塞进 JSON 也只会被丢弃，不会在响应里回显。
func TestOnlineSessionNeverExposesToken(t *testing.T) {
	var s OnlineSession
	if err := json.Unmarshal([]byte(`{"userId":7,"id":"ref-1","token":"secret-bearer","loginTime":"2026-01-01T00:00:00Z"}`), &s); err != nil {
		t.Fatalf("Unmarshal 失败: %v", err)
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("Marshal 失败: %v", err)
	}
	if strings.Contains(string(data), "secret-bearer") || strings.Contains(strings.ToLower(string(data)), "token") {
		t.Errorf("响应不得包含 token，实际: %s", data)
	}
	if s.Id != "ref-1" || s.UserId != 7 {
		t.Errorf("Id = %q, UserId = %d", s.Id, s.UserId)
	}
	if !s.LoginTime.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("LoginTime = %s", s.LoginTime)
	}
}

// 反序列化时外层数字 id 优先，且不会因为内层 string 字段类型不符而报错。
func TestOnlineSessionUnmarshal(t *testing.T) {
	var s OnlineSession
	err := json.Unmarshal([]byte(`{"userId":7,"id":"abc","loginTime":"2026-01-01T00:00:00Z"}`), &s)
	if err != nil {
		t.Fatalf("Unmarshal 失败: %v", err)
	}
	if s.UserId != 7 {
		t.Errorf("UserId = %d, want 7", s.UserId)
	}
	if s.Id != "abc" {
		t.Errorf("Id = %q, want %q", s.Id, "abc")
	}
	if s.LoginTime.IsZero() {
		t.Error("LoginTime 应经由内层 Session 反序列化")
	}
}
