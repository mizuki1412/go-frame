package middleware

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// CryptoRsaPrivateKey 报文加密 RSA 私钥（PEM，PKCS#8）。
	// 留空则启动后首次使用时自动生成临时密钥（前端每请求现取公钥，重启换钥不影响使用）；
	// 多实例部署必须配置统一私钥，字符串支持 ${ENV} 环境变量占位。
	CryptoRsaPrivateKey = "crypto.rsaPrivateKey"
	// RestCorsAllowOrigins 跨域 Origin 白名单，逗号分隔的完整 Origin（scheme://host[:port]）。
	// 为空时只放行与请求 Host 同主机的 Origin；前后端跨站部署（如 admin.example.com 调
	// api.example.com）必须显式列出，否则浏览器会拦下跨域请求。
	RestCorsAllowOrigins = "rest.corsAllowOrigins"
)
