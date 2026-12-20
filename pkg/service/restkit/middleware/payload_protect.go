package middleware

import (
	"net/http"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/service/restkit/context"
)

// ProtectPayloadCrypto 按路径前缀对敏感路由启用报文加解密（配合 EnablePayloadCrypto 的公钥下发端点使用）。
//
// 命中前缀的路由：非 GET 请求强制走 DecryptRequest（无 X-Enc-Key 头直接拒绝），
// 响应一律走 EncryptResponse（前端凭同一把 X-Enc-Key 密钥解密；panic 时 Recover
// 在本中间件外层补写明文错误信封，前端按 X-Enc-Payload 头缺失自动跳过解密）。
// 未命中前缀的路由原样放行——业务 CRUD、上传下载等保持明文，按需扩名单即可。
//
// 用法（restkit.Run 之前）：
//
//	restkit.EnablePayloadCrypto()
//	restkit.ProtectPayloadCrypto("/user/", "/role/", "/department/")
//
// 前端对应调用 payloadCryptoEnable({include: [...同一名单...]})，两侧名单保持同步。
func ProtectPayloadCrypto(prefixes ...string) func(ctx *context.Context) {
	return func(ctx *context.Context) {
		path := ctx.Request.URL.Path
		hit := false
		for _, p := range prefixes {
			if strings.HasPrefix(path, p) {
				hit = true
				break
			}
		}
		if !hit {
			ctx.Proxy.Next()
			return
		}
		if ctx.Request.Method != http.MethodGet {
			// GET 无请求体，仅响应需要加密；写类请求强制解密（缺头/解密失败时已 abort）
			DecryptRequest()(ctx)
			if ctx.Proxy.IsAborted() {
				return
			}
		}
		EncryptResponse()(ctx)
	}
}
