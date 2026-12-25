package openapi

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	OpenApiTitle        = "openapi.title"
	OpenApiDescription  = "openapi.description"
	OpenApiVersion      = "openapi.version"
	OpenApiContactName  = "openapi.contact.name"
	OpenApiContactUrl   = "openapi.contact.url"
	OpenApiContactEmail = "openapi.contact.email"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(OpenApiDescription, "openapi doc", "")
		f.String(OpenApiTitle, "openapi doc", "")
		f.String(OpenApiVersion, "1.0.0", "")
		f.String(OpenApiContactName, "", "")
		f.String(OpenApiContactUrl, "", "")
		f.String(OpenApiContactEmail, "", "")
	})
}
