//go:build windows

package cmdkit

import (
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// enableVT 在 Windows 控制台开启 ANSI 转义（VT）处理，失败静默。
// Windows Terminal 默认已开启；直接跑在 conhost（旧 cmd.exe/PowerShell 宿主）时
// 需显式设置，否则 \x1b[2K、光标上移等序列会被原样打印成乱码。
// 非控制台句柄（重定向/管道）GetConsoleMode 失败，直接返回。
func enableVT(w io.Writer) {
	f, ok := w.(*os.File)
	if !ok {
		return
	}
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return
	}
	if mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING != 0 {
		return
	}
	_ = windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
}
