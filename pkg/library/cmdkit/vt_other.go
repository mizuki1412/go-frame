//go:build !windows

package cmdkit

import "io"

// enableVT 非 Windows 平台无需额外开启（终端默认解释 ANSI 序列）。
func enableVT(io.Writer) {}
