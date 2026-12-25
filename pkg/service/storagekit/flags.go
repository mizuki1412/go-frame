package storagekit

import (
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/pflag"
)

// 本包拥有的配置键常量（导出供下游引用）。
const (
	FSEndpoint  = "fs.endpoint"
	FSAccessKey = "fs.accessKey"
	FSSecret    = "fs.secret"
	// ProjectName 项目的唯一名称（业务名称）
	ProjectName = "project.name"
	// ProjectSubDir4PublicDownload 配置用于公共下载的子目录名称，逗号分隔
	ProjectSubDir4PublicDownload  = "project.publicDir"
	ProjectSubDir4PrivateDownload = "project.privateDir"
)

// 本包拥有的配置 flag 在此注册，cli.RootCMD 时统一挂到 root 的 PersistentFlags。
func init() {
	configkit.RegisterFlags(func(f *pflag.FlagSet) {
		f.String(configkit.ProjectDir, ".", "项目目录")
		f.String(ProjectName, "app", "项目名称")
		f.String(ProjectSubDir4PublicDownload, "", "项目目录中用于公共下载的开放目录（一层），逗号分隔，.表示所有")
		f.String(ProjectSubDir4PrivateDownload, "", "项目目录中用于私有下载的开放目录（一层），逗号分隔，.表示所有")
		f.String(FSEndpoint, "127.0.0.1:9000", "")
		f.String(FSAccessKey, "", "")
		f.String(FSSecret, "", "")
	})
}
