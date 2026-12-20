package middleware

import (
	"crypto/subtle"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/router"
)

// SharedSecret 内部触发接口的共享密钥校验（定时任务、数据修复等无登录态路由）。
//
// 密钥从 query 或表单参数 name 读取（name 为空时用 "secret"），与 getSecret()
// 返回值做常量时间比对；getSecret() 返回空串表示未配置、直接放行（仅限内网部署）。
// 配置读取由调用方注入，避免框架绑定具体项目的配置键。
func SharedSecret(name string, getSecret func() string) router.Handler {
	if name == "" {
		name = "secret"
	}
	return func(ctx *context.Context) {
		want := getSecret()
		if want == "" {
			ctx.Proxy.Next()
			return
		}
		got := ctx.Proxy.Query(name)
		if got == "" {
			got = ctx.Proxy.PostForm(name)
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			ctx.JsonError("密钥校验失败")
			ctx.Proxy.Abort()
			return
		}
		ctx.Proxy.Next()
	}
}
