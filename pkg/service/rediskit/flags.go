package rediskit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	RedisHost   = "redis.host"
	RedisPort   = "redis.port"
	RedisPwd    = "redis.pwd"
	RedisDB     = "redis.db"
	RedisPrefix = "redis.prefix"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(RedisPrefix, "", "redis key的前缀")
		f.String(RedisHost, "", "redis host")
		f.String(RedisPort, "", "")
		f.String(RedisDB, "", "redis db 数据库号")
		f.String(RedisPwd, "", "")
	})
}
