package logkit

import (
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

// withTestConsole 打开控制台开关并把默认 logger 指向丢弃，供回调触发顺序断言
func withTestConsole(t *testing.T) {
	t.Helper()
	prevEnabled, prevDefault, prevFile := consoleEnabled, slog.Default(), fileLogger
	consoleEnabled = true
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	fileLogger = nil
	t.Cleanup(func() {
		consoleEnabled, fileLogger = prevEnabled, prevFile
		slog.SetDefault(prevDefault)
		OnConsoleWrite = nil
		OnConsoleWritten = nil
	})
}

// TestConsoleCallbacksPaired 写前/写后回调成对触发，且顺序为「写前 → 写日志 → 写后」。
func TestConsoleCallbacksPaired(t *testing.T) {
	withTestConsole(t)
	var order []string
	OnConsoleWrite = func() { order = append(order, "before") }
	OnConsoleWritten = func() { order = append(order, "after") }

	Info("普通日志")
	ErrorOrigin("错误日志")
	Debug("调试日志")

	want := []string{"before", "after", "before", "after", "before", "after"}
	if len(order) != len(want) {
		t.Fatalf("回调次数应成对：%v", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("回调顺序错误：%v，期望 %v", order, want)
		}
	}
}

// TestConsoleCallbacksNilSafe 回调为 nil 时不 panic（默认态）。
func TestConsoleCallbacksNilSafe(t *testing.T) {
	withTestConsole(t)
	OnConsoleWrite = nil
	OnConsoleWritten = nil
	Info("日志")
	Error("错误")
	Debug("调试")
}

// TestConsoleCallbacksSkippedWhenConsoleOff 控制台关闭时两个回调都不触发。
func TestConsoleCallbacksSkippedWhenConsoleOff(t *testing.T) {
	withTestConsole(t)
	consoleEnabled = false
	called := 0
	OnConsoleWrite = func() { called++ }
	OnConsoleWritten = func() { called++ }
	Info("日志")
	if called != 0 {
		t.Fatalf("控制台关闭时不应触发回调，实际 %d 次", called)
	}
}

// TestConsoleCallbacksConcurrent 并发写日志：每个写前回调恰好配一个写后回调。
func TestConsoleCallbacksConcurrent(t *testing.T) {
	withTestConsole(t)
	var mu sync.Mutex
	before, after := 0, 0
	OnConsoleWrite = func() { mu.Lock(); before++; mu.Unlock() }
	OnConsoleWritten = func() { mu.Lock(); after++; mu.Unlock() }

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			switch i % 3 {
			case 0:
				Info("日志")
			case 1:
				ErrorOrigin("错误")
			default:
				Debug("调试")
			}
		})
	}
	wg.Wait()
	if before != 50 || after != 50 {
		t.Fatalf("回调应各触发 50 次：before=%d after=%d", before, after)
	}
}

// TestErrorChainSingleCallback Error/ErrorException 经 ErrorOrigin 走，只触发一次回调对
// （不因调用链层层转发而重复触发）。
func TestErrorChainSingleCallback(t *testing.T) {
	withTestConsole(t)
	before, after := 0, 0
	OnConsoleWrite = func() { before++ }
	OnConsoleWritten = func() { after++ }

	Error("错误")
	if before != 1 || after != 1 {
		t.Fatalf("Error 应只触发一次回调对：before=%d after=%d", before, after)
	}
	ErrorException(exception.New("原始错误"), "附加")
	if before != 2 || after != 2 {
		t.Fatalf("ErrorException 应只触发一次回调对：before=%d after=%d", before, after)
	}
}

// TestInfoFileNoCallbacks InfoFile 只写文件日志，不触发控制台回调。
func TestInfoFileNoCallbacks(t *testing.T) {
	withTestConsole(t)
	called := 0
	OnConsoleWrite = func() { called++ }
	OnConsoleWritten = func() { called++ }
	InfoFile("仅文件")
	if called != 0 {
		t.Fatalf("InfoFile 不应触发控制台回调，实际 %d 次", called)
	}
}
