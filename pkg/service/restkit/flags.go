package restkit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	restctx "github.com/mizuki1412/go-frame/pkg/service/restkit/context"
	"github.com/mizuki1412/go-frame/pkg/service/restkit/middleware"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// ProfileDev 开发模式
	ProfileDev = "profile.dev"
	// RestServerPort rest server相关配置
	RestServerPort = "rest.port"
	// RestServerBase base path
	RestServerBase = "rest.base"
	// RestRequestBodySize 请求体大小上限，单位MB；0 表示不限制
	RestRequestBodySize = "rest.requestBodySize"
	// RestPPROF 是否开启rest server 的pprof接口： /debug/pprof
	RestPPROF = "rest.pprof"
	// RestReadTimeout 读完整请求（含 body）的最大时长，单位秒；0 表示不限制
	RestReadTimeout = "rest.readTimeout"
	// RestReadHeaderTimeout 读请求头的最大时长，单位秒（防 slowloris 慢请求头攻击）；0 表示不限制
	RestReadHeaderTimeout = "rest.readHeaderTimeout"
	// RestWriteTimeout 从请求头读完到响应写完的最大时长，单位秒；0 表示不限制。
	// 注意：SSE 等长连接场景（ssehelper）必须保持 0，否则事件流会被写超时截断
	RestWriteTimeout = "rest.writeTimeout"
	// RestIdleTimeout keep-alive 空闲连接回收时长，单位秒；0 表示不限制
	RestIdleTimeout = "rest.idleTimeout"
	// RestTrustedProxies 受信代理 CIDR 列表，逗号分隔；空则不信任任何代理头。
	// 仅在反向代理后部署且需要取真实客户端 IP 时配置（如 "10.0.0.0/8"）
	RestTrustedProxies = "rest.trustedProxies"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.Bool(ProfileDev, false, "开发模式 default:false")
		f.String(RestServerBase, "", "rest base url")
		f.String(RestServerPort, "10000", "")
		f.Int(RestRequestBodySize, 32, "限制request最大，单位MB，0不限制")
		f.Bool(restctx.RestLogRequestBody, true, "打印请求参数(info级，密码等敏感字段掩码)")
		f.String(RestTrustedProxies, "", "受信代理CIDR列表，逗号分隔；空则不信任任何代理头")
		f.String(middleware.RestCorsAllowOrigins, "", "跨域Origin白名单，逗号分隔（如 https://admin.example.com）；空=仅同主机")
		f.Bool(RestPPROF, false, "开启pprof, /debug/pprof")
		f.Int(RestReadTimeout, 60, "读完整请求(含body)超时/秒，0不限制")
		f.Int(RestReadHeaderTimeout, 10, "读请求头超时/秒(防slowloris慢速攻击)，0不限制")
		f.Int(RestWriteTimeout, 0, "响应写超时/秒；0不限制(SSE等长连接场景必须保持0)")
		f.Int(RestIdleTimeout, 120, "keep-alive空闲连接回收/秒，0不限制")
	})
}
