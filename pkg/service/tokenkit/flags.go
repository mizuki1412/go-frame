package tokenkit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// TokenExpire 会话绝对上限/小时：即使一直活跃，超过该时长也必须重新登录。
	// 与 TokenIdle 是两道独立闸门——idle 管「多久没动」，expire 管「总共能活多久」。
	TokenExpire = "token.expire"
	// TokenIdle 会话空闲窗口/小时：每次鉴权通过即重置会话 TTL（滑动续期），
	// 空闲超过该窗口未请求即登录失效；<=0 时退化为不滑动（窗口=TokenExpire）。
	TokenIdle = "token.idle"
	// TokenMultiLogin 是否允许同一账号多端同时在线。
	// false 时新登录会剔出该用户此前所有会话（仅保留最新一个）。
	TokenMultiLogin = "token.multiLogin"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.Int(TokenExpire, 168, "token 会话绝对上限/小时（连续活跃也会到期，须重新登录）")
		f.Int(TokenIdle, 1, "token 空闲窗口/小时（滑动续期：每次鉴权通过即重置；<=0 退化为不滑动）")
		f.Bool(TokenMultiLogin, true, "是否允许同一账号多端同时在线；false 时新登录剔出旧会话")
	})
}
