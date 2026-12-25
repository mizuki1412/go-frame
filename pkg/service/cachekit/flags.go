package cachekit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	// CacheWrapperTTL cachekit wrapper函数默认的ttl
	CacheWrapperTTL = "cache.wrapper.ttl"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.Int(CacheWrapperTTL, 1, "wrapper ttl 默认1s")
	})
}
