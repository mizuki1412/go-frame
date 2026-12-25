package cli

import (
	"errors"
	"os"
	"regexp"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// envPlaceholderRe 配置值中的 ${ENV_NAME} 占位符（ENV_NAME 为合法环境变量名）
var envPlaceholderRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// 这里将在 run 之后执行
func loadConfig() {
	explicit := viper.GetString("config") != ""
	if explicit {
		viper.SetConfigFile(viper.GetString("config"))
	} else {
		viper.SetConfigName("config")
		viper.SetConfigType("yaml")
		viper.AddConfigPath(".")
	}
	err := viper.ReadInConfig()
	if err == nil {
		expandEnvPlaceholders()
		return
	}
	// P1 修复：原实现吞掉全部错误。搜索模式下「未找到配置文件」属正常（纯 flag/环境变量启动）；
	// 但显式指定路径（-c）缺失、或 YAML 解析失败必须报错——
	// 否则服务会带着默认配置静默起跑（叠加空 JWT 密钥等问题，隐患极大）。
	var cfgNotFound viper.ConfigFileNotFoundError
	if !explicit && errors.As(err, &cfgNotFound) {
		return
	}
	panic(exception.New("配置文件加载失败: " + err.Error()))
}

// expandEnvPlaceholders 将配置中形如 ${ENV_NAME} 的字符串值展开为环境变量值。
// 环境变量未设置时展开为空串（调用方应自行校验敏感键）。
func expandEnvPlaceholders() {
	for _, key := range viper.AllKeys() {
		raw, ok := viper.Get(key).(string)
		if !ok || !envPlaceholderRe.MatchString(raw) {
			continue
		}
		viper.Set(key, envPlaceholderRe.ReplaceAllStringFunc(raw, func(m string) string {
			// m 形如 ${NAME}，去掉 ${ 与 } 取变量名
			return os.Getenv(m[2 : len(m)-1])
		}))
	}
}

func bind(cmd *cobra.Command) {
	// 所有类型flag
	err := viper.BindPFlags(cmd.Flags())
	if err != nil {
		panic(err)
	}
}
