package sqlkit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	DBDriver  = "db.driver"
	DBHost    = "db.host"
	DBPort    = "db.port"
	DBUser    = "db.user"
	DBPwd     = "db.pwd"
	DBName    = "db.name"
	DBMaxOpen = "db.maxOpen"
	DBMaxIdle = "db.maxIdle"
	DBMaxLife = "db.maxLife"
	DBSSLMode = "db.sslMode"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(DBDriver, "", "postgres/mysql/mssql")
		f.String(DBHost, "", "")
		f.String(DBPort, "", "")
		f.String(DBName, "", "")
		f.String(DBUser, "", "")
		f.String(DBPwd, "", "")
		f.Int(DBMaxOpen, 25, "最大连接")
		f.Int(DBMaxIdle, 5, "最大空闲连接")
		f.Int(DBMaxLife, 10, "单位/分钟")
		f.String(DBSSLMode, "disable", "PG/Kingbase 的 sslmode（disable/require/verify-ca/verify-full）")
	})
}
