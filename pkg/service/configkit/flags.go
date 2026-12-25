package configkit

import (
	"github.com/spf13/pflag"
)

// flagRegistrars 收集各包 init() 中提交的 flag 注册回调。
// 永久保存：root 命令重建时（测试场景）可重复应用到新的 FlagSet。
var flagRegistrars []func(*pflag.FlagSet)

// rootFlags root 命令的持久 flag 集合；由 pkg/cli 在创建 root 命令时设置。
var rootFlags *pflag.FlagSet

// RegisterFlags 注册配置 flag：root 命令创建前调用先排队，root 命令创建时统一挂到
// root 的 PersistentFlags（随后由 cli 的 bind 绑进 viper）；root 命令创建之后调用则立即挂载。
// 必须在 cli.Execute() 之前完成注册；flag 名请带域前缀（pflag 同名重复注册会 panic）。
//
// 本包是依赖链末端的叶子包（只依赖 pflag），因此各 kit 可在自己的 init() 中
// 直接调用它注册自有 flag，不会与 pkg/cli 形成 import 环。
func RegisterFlags(fn func(*pflag.FlagSet)) {
	if rootFlags != nil {
		fn(rootFlags)
		return
	}
	flagRegistrars = append(flagRegistrars, fn)
}

// SetRootFlags 由 pkg/cli 设置 root 的持久 flag 集合，并执行全部已登记的注册回调。
// 供 pkg/cli 使用，业务代码请用 RegisterFlags。
func SetRootFlags(f *pflag.FlagSet) {
	rootFlags = f
	for _, fn := range flagRegistrars {
		fn(f)
	}
}

// ResetRootFlags 清空 root 挂载点（不丢弃已登记的注册回调），仅供测试重置全局状态。
func ResetRootFlags() {
	rootFlags = nil
}
