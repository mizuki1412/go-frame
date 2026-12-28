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
	// LogMaxBackups 最大保留个数（仅 logger.daily=false 的 lumberjack 单文件模式生效）
	LogMaxBackups = "logger.max-backups"
	// LogMaxSize 单文件最大size： megabytes
	LogMaxSize = "logger.max-size"
	// LogDaily 主日志是否按天生成新文件（默认 true）：
	// <logger.path>/<logger.name>-<YYYY-MM-DD>.log，超 logger.max-size 拆分 <name>-<日期>.1.log…，
	// 按 logger.max-remain 天清理（含当天）；false 时保持 lumberjack 单文件轮转（<name>.log）。
	LogDaily = "logger.daily"
	LogLevel = "logger.level"
	LogType  = "logger.type"
	// LogAiLog 是否记录 AI 交互日志（走 logkit.Daily("ai-chat")：<日志目录>/ai-chat/<日期>.log，JSON Lines）。
	// 复用 logger.path / logger.max-size（单文件上限 MB）/ logger.max-remain（保留天数）；
	// 仅在配置了 logger.path（开启文件日志）时生效。
	LogAiLog = "logger.aiLog"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(LogPath, "", "日志目录；空则表示在project.dir/log下；不填不开启文件日志")
		f.String(LogName, "main", "日志文件名，无后缀")
		f.Int(LogMaxRemain, 0, "最大保留天数")
		f.Int(LogMaxBackups, 0, "最大保留个数（仅 logger.daily=false 生效）")
		f.Int(LogMaxSize, 20, "单文件最大尺寸")
		f.Bool(LogDaily, true, "主日志按天生成新文件（<name>-<日期>.log）")
		f.String(LogLevel, "", "日志等级 debug/info/warn/error")
		f.String(LogType, "text", "日志写入时的格式 text/json")
		f.Bool(LogAiLog, true, "是否记录 AI 交互日志（<logger.path>/ai-chat/<日期>.log）")
	})
}
