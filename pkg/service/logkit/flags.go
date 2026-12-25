package logkit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	LogConsole = "logger.console"
	// LogPath 日志目录: 不设置则不写入文件
	LogPath = "logger.path"
	// LogName 文件名，无后缀
	LogName = "logger.name"
	// LogMaxRemain 最大保留天数
	LogMaxRemain = "logger.max-remain"
	// LogMaxBackups 最大保留个数
	LogMaxBackups = "logger.max-backups"
	// LogMaxSize 单文件最大size： megabytes
	LogMaxSize = "logger.max-size"
	LogLevel   = "logger.level"
	LogType    = "logger.type"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(LogPath, "", "日志目录；空则表示在project.dir/log下；不填不开启文件日志")
		f.String(LogName, "main", "日志文件名，无后缀")
		f.Int(LogMaxRemain, 0, "最大保留天数")
		f.Int(LogMaxBackups, 0, "最大保留个数")
		f.Int(LogMaxSize, 20, "单文件最大尺寸")
		f.String(LogLevel, "", "日志等级 debug/info/warn/error")
		f.String(LogType, "text", "日志写入时的格式 text/json")
	})
}
