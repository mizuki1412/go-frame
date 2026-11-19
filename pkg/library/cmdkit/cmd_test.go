package cmdkit

import (
	"io"
	"os/exec"
	"strings"
	"testing"
)

// P2-12 起步单测：getRet 的 P2-4 回归——无尾换行的最后一行不能丢。

// newEchoCmd 起一个即刻退出的子进程（输出丢弃），仅用于满足 getRet 内的 cmd.Wait()。
// 用 go 自身保证跨平台可用。
func newEchoCmd(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("go", "version")
	if err := cmd.Start(); err != nil {
		t.Skipf("无法启动子进程（跳过）: %v", err)
	}
	return cmd
}

func TestGetRetKeepsLastLineWithoutNewline(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"常规多行带尾换行", "line1\nline2\n", "line1\nline2\n"},
		{"最后一行无尾换行（P2-4 回归）", "line1\nline2", "line1\nline2"},
		{"单行无换行", "only", "only"},
		{"空输出", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := newEchoCmd(t)
			stdout := io.NopCloser(strings.NewReader(tt.in))
			stderr := io.NopCloser(strings.NewReader(""))
			got, err := getRet(stdout, stderr, cmd)
			if err != nil {
				t.Fatalf("getRet error: %v", err)
			}
			if got != tt.want {
				t.Errorf("getRet = %q, want %q", got, tt.want)
			}
		})
	}
}

// newFailCmd 起一个退出码非 0 的子进程（go 无法识别的子命令，退出码 2）。
func newFailCmd(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("go", "notacommand-for-test")
	if err := cmd.Start(); err != nil {
		t.Skipf("无法启动子进程（跳过）: %v", err)
	}
	return cmd
}

// P3 回归：退出码 0 时 stderr 内容只是警告（ffmpeg/ffprobe 习惯），不得转 error。
func TestGetRetIgnoresStderrOnZeroExit(t *testing.T) {
	cmd := newEchoCmd(t)
	stdout := io.NopCloser(strings.NewReader("out\n"))
	stderr := io.NopCloser(strings.NewReader("[warn] something"))
	got, err := getRet(stdout, stderr, cmd)
	if err != nil {
		t.Fatalf("退出码 0 时 stderr 不应转 error，got %v", err)
	}
	if got != "out\n" {
		t.Errorf("getRet = %q, want %q", got, "out\n")
	}
}

// P3 回归：退出码非 0 才是失败，错误信息要并入 stderr 内容。
func TestGetRetFailsOnNonZeroExit(t *testing.T) {
	cmd := newFailCmd(t)
	stdout := io.NopCloser(strings.NewReader(""))
	stderr := io.NopCloser(strings.NewReader("boom"))
	_, err := getRet(stdout, stderr, cmd)
	if err == nil {
		t.Fatalf("退出码非 0 应返回 error")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Errorf("错误信息应包含 stderr 内容，got %v", err)
	}
}

func TestRunRejectsEmptyCommand(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("空 command 应 panic")
		}
	}()
	_, _ = Run(nil)
}
