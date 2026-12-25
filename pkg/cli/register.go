package cli

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// RegisterFlags 注册配置 flag：root 命令创建前调用先排队，root 命令创建时统一挂到
// root 的 PersistentFlags（随后由 bind 绑进 viper）；root 命令创建之后调用则立即挂载。
// 必须在 cli.Execute() 之前完成注册；flag 名请带域前缀（pflag 同名重复注册会 panic）。
//
// 实际实现下沉到 pkg/service/configkit（依赖链末端的叶子包），
// 因此各 kit 可在自己的 init() 中直接注册自有 flag 而不与 pkg/cli 形成 import 环。
func RegisterFlags(fn func(*pflag.FlagSet)) {
	configkit.RegisterFlags(fn)
}
