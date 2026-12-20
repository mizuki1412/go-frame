package context

import (
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/tokenkit"
	"github.com/spf13/cast"
)

// gin.Context 中的缓存 key。
const (
	ctxKeyToken   = "token"
	ctxKeySession = "token-session"
)

// SetTokenCookie 把登录时签发的 token 写入 cookie。
//
// 会话记录本身已由 tokenkit.Create 落库，这里只负责浏览器侧的持有。
// expireAt 为 cookie 的存活上限，通常传 tokenkit.ExpireTtl() 时的时间点。
func (ctx *Context) SetTokenCookie(token string, expireAt time.Time) {
	// cookie 域只取配置：不再从 Origin 头推断——Origin 由请求方控制，推断出的 Domain
	// 可能把会话 cookie 放大到父域（同域其他子站可读）；未配置时用 host-only（最严格）。
	domain := TokenCookieDomain
	maxAge := 0
	if !expireAt.IsZero() {
		maxAge = int(time.Until(expireAt).Seconds())
		if maxAge < 0 {
			maxAge = 0
		}
	}
	// 请求走 TLS 时强制 Secure：防止会话 cookie 经明文 HTTP 泄露。
	// 反向代理终结 TLS（后端只见 HTTP）的部署需在启动时置 TokenCookieSecure = true。
	secure := TokenCookieSecure || ctx.Request.TLS != nil
	// B3: 显式构造 http.Cookie，支持 SameSite/Secure
	ctx.Proxy.SetSameSite(TokenCookieSameSite)
	ctx.Proxy.SetCookie(CookieTokenKey, token, maxAge, "/", domain, secure, true)
}

// GetToken 返回登录时签发的原始 token 字符串（惰性读取，请求内只解析一次）。
//
// ⚠️ 必须用这个原始字符串做会话查询/销毁，不能重新签发——它是服务端会话的主键。
func (ctx *Context) GetToken() string {
	return ctx.ReadToken()
}

// CacheSession 把已解析的会话缓存进请求上下文，供 GetSession 复用，
// 避免鉴权中间件 Refresh 拿到会话后同请求内再次打存储解析。
func (ctx *Context) CacheSession(s *tokenkit.Session) {
	ctx.Set(ctxKeySession, s)
}

// GetSession 解析并返回当前登录会话，无效会话（不存在/已过期/已剔出）返回 nil。
// 解析结果缓存在请求上下文中，多次调用只打一次存储。
//
// 本方法只读不续期；滑动续期由 middleware.AuthLogin 在鉴权通过后统一做。
func (ctx *Context) GetSession() *tokenkit.Session {
	if s, ok := ctx.Get(ctxKeySession).(*tokenkit.Session); ok {
		return s
	}
	token := ctx.GetToken()
	if token == "" {
		return nil
	}
	s := tokenkit.Parse(token)
	// 缓存结果（含 nil）：未登录请求后续再取不必重复解析
	ctx.Set(ctxKeySession, s)
	return s
}

// GetUidStr 当前登录用户 id（不透明字符串），未登录返回空串。
// 这是取用户身份的**首选入口**：tokenkit 不对 id 类型做任何假设，
// 用字符串才能同时容纳自增 bigint、雪花 id 与 UUID。
func (ctx *Context) GetUidStr() string {
	if s := ctx.GetSession(); s != nil {
		return s.UserId
	}
	return ""
}

// GetUid 把当前登录用户 id 转成 int64，未登录返回 0。
//
// 仅供用户 id 确实是数值型的业务层使用（如 mod/user 的 sys_user.id bigint）；
// id 为非数字串时返回 0——**调用方须自行校验**，否则会把「解析失败」当成
// 「用户 0」继续执行。若你的 id 不是数值型，请一律用 GetUidStr。
func (ctx *Context) GetUid() int64 {
	return cast.ToInt64(ctx.GetUidStr())
}

// IsLogin 当前请求是否携带有效登录会话。
func (ctx *Context) IsLogin() bool { return ctx.GetSession() != nil }

// RefreshToken 续期当前会话（滑动窗口重置），返回是否续期成功。
// 供「刷新 token」类接口使用。
func (ctx *Context) RefreshToken() bool {
	token := ctx.GetToken()
	if token == "" {
		return false
	}
	_, ok := tokenkit.Refresh(token)
	return ok
}

// DestroyToken 销毁当前会话（登出），并清掉请求内的缓存与浏览器侧 cookie。
func (ctx *Context) DestroyToken() {
	token := ctx.GetToken()
	if token == "" {
		return
	}
	tokenkit.Destroy(token)
	ctx.Set(ctxKeySession, (*tokenkit.Session)(nil))
	// 同步清 cookie：否则浏览器会把已失效的 token 继续带到过期（最长 token.expire），
	// 登出后仍显示「带着会话」的痕迹；清空用同域属性，保证能覆盖登录时写入的那条。
	ctx.Proxy.SetSameSite(TokenCookieSameSite)
	ctx.Proxy.SetCookie(CookieTokenKey, "", -1, "/", TokenCookieDomain, TokenCookieSecure || ctx.Request.TLS != nil, true)
}

// ClientIp 客户端 IP（已按 rest.trustedProxies 校正 X-Forwarded-For）。
func (ctx *Context) ClientIp() string { return ctx.Proxy.ClientIP() }

// UserAgent 客户端 UA。
func (ctx *Context) UserAgent() string { return ctx.Request.UserAgent() }

// SessionOptions 登录时传给 tokenkit.Create 的会话选项，填好客户端信息。
func (ctx *Context) SessionOptions(scope string) []tokenkit.Option {
	return []tokenkit.Option{
		tokenkit.WithScope(scope),
		tokenkit.WithClient(ctx.ClientIp(), ctx.UserAgent()),
	}
}
