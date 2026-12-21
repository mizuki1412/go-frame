package storagekit

import (
	"path/filepath"
	"strings"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

// SafeRel 校验 name 为 base 目录下的安全相对路径并返回归一结果（/ 分隔）。
// 拒绝空名、绝对路径、盘符（:）、反斜杠与 .. 上跳；Join 后必须仍以 base/ 开头。
func SafeRel(base, name string) string {
	if strings.TrimSpace(name) == "" {
		panic(exception.New("文件名不能为空"))
	}
	if filepath.IsAbs(name) || strings.ContainsRune(name, '\\') ||
		strings.Contains(name, "..") || strings.Contains(name, ":") {
		panic(exception.New("非法文件路径"))
	}
	rel := filepath.ToSlash(filepath.Join(base, filepath.ToSlash(name)))
	// Join 后必须仍以 base/ 开头，杜绝任何绕过
	if !strings.HasPrefix(rel, base+"/") {
		panic(exception.New("非法文件路径"))
	}
	return rel
}
