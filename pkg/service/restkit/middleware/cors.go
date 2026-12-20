package middleware

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/cli/configkey"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
)

// Cors 跨域中间件。
//
// 只有「与请求 Host 同主机」的 Origin 和 rest.corsAllowOrigins 白名单内的 Origin 才会回写
// Access-Control-Allow-Origin（并允许携带凭证）。原实现无条件反射请求里的 Origin，
// 等于允许任意站点携带用户 cookie 跨域读写本服务（SameSite=None 或旧浏览器的部署直接失守）。
// 白名单为空时只放行同主机（忽略端口，兼容本地多端口开发与反向代理）；
// 前后端跨站部署时必须在配置里显式列出完整 Origin（如 https://admin.example.com）。
func Cors() router.Handler {
	allowOrigins := parseCorsAllowOrigins(configkit.GetString(configkey.RestCorsAllowOrigins, ""))
	return func(c *context.Context) {
		origin := strings.TrimSpace(c.Request.Header.Get("Origin"))
		if origin != "" && corsOriginAllowed(origin, c.Request.Host, allowOrigins) {
			c.Proxy.Header("Access-Control-Allow-Origin", origin)
			c.Proxy.Header("Access-Control-Allow-Credentials", "true")
			// 响应头随 Origin 变化：告知缓存按 Origin 分桶，避免一个站点的响应命中另一个
			c.Proxy.Header("Vary", "Origin")
		}
		c.Proxy.Header("Access-Control-Allow-Headers", "Content-Type, AccessToken, X-CSRF-Token, Authorization, Accept, Token")
		// 方法表须覆盖 Router 的全部注册能力：原缺 PUT/DELETE，
		// 注册了这两类方法的接口跨域预检（OPTIONS）必失败
		c.Proxy.Header("Access-Control-Allow-Methods", "POST, GET, PUT, DELETE, PATCH, OPTIONS")
		// Max-Age 让浏览器缓存预检结果，避免每次跨域请求都重发 OPTIONS
		c.Proxy.Header("Access-Control-Max-Age", "600")
		// Expose-Headers 须含 Content-Disposition：前端 download() 靠它解析文件名，
		// 跨域时浏览器只暴露列在白名单里的响应头
		c.Proxy.Header("Access-Control-Expose-Headers", "Content-Length, Content-Disposition, Access-Control-Allow-Origin, Access-Control-Allow-Headers, Content-Type, Authorization,Token")
		// 放行所有OPTIONS方法（未获放行的 Origin 同样 204，但缺 Allow-Origin，浏览器会拦下真实请求）
		if c.Request.Method == http.MethodOptions {
			c.Proxy.Status(http.StatusNoContent)
			c.Proxy.Abort()
			return
		}
		c.Proxy.Next()
	}
}

// parseCorsAllowOrigins 解析逗号分隔的 Origin 白名单，归一为小写 "scheme://host[:port]"。
// 非法项直接丢弃（配置错误不应放宽为放行全部）。
func parseCorsAllowOrigins(raw string) []string {
	out := make([]string, 0, 4)
	for _, item := range strings.Split(raw, ",") {
		if key, ok := normalizeOrigin(item); ok {
			out = append(out, key)
		}
	}
	return out
}

// normalizeOrigin 把 Origin 字符串归一为小写 "scheme://host[:port]"；要求 scheme 与 host 齐备。
func normalizeOrigin(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return "", false
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), true
}

// corsOriginAllowed 判断 Origin 是否放行：同主机（忽略端口）默认放行，其余须命中白名单。
func corsOriginAllowed(origin, host string, allowOrigins []string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return false
	}
	if strings.EqualFold(u.Hostname(), hostOnly(host)) {
		return true
	}
	key := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	for _, allow := range allowOrigins {
		if key == allow {
			return true
		}
	}
	return false
}

// hostOnly 去掉 Host 里的端口：cookie/CORS 比较只关心主机名。
func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
