package cli

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/restkit"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
	"testing"
)

func TestRegisterFlags(t *testing.T) {
	viper.Reset()
	oldRoot := rootCmd
	rootCmd = nil
	configkit.ResetRootFlags()
	t.Cleanup(func() {
		rootCmd = oldRoot
		configkit.ResetRootFlags()
	})

	// RootCMD 之前（模块包 init() 的时机）注册：排队，RootCMD 时挂到 root 的 PersistentFlags。
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String("demo.mode", "basic", "")
	})
	root := &cobra.Command{Use: "main", Run: func(*cobra.Command, []string) {}}
	RootCMD(root)
	if root.PersistentFlags().Lookup("demo.mode") == nil {
		t.Fatal("demo.mode flag not registered by RootCMD")
	}

	// RootCMD 之后、Execute 之前注册：立即挂载。
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.Int("demo.count", 2, "")
	})

	child := &cobra.Command{Use: "child", Run: func(*cobra.Command, []string) {}}
	root.AddCommand(child)
	if err := child.ParseFlags([]string{"--demo.mode=advanced", "--demo.count=5"}); err != nil {
		t.Fatal(err)
	}
	bind(child)

	if got := configkit.GetString("demo.mode", "WRONG"); got != "advanced" {
		t.Errorf("demo.mode = %q, want advanced", got)
	}
	if got := configkit.GetInt("demo.count", -1); got != 5 {
		t.Errorf("demo.count = %d, want 5", got)
	}
	// 各业务包 init() 注册的 flag 也必须挂上（rest.* 由 pkg/service/restkit 注册）
	if root.PersistentFlags().Lookup(restkit.RestServerPort) == nil {
		t.Fatal("rest.port flag not registered by RootCMD")
	}
}
