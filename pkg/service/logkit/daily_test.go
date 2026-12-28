package logkit

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/spf13/viper"
)

func testWriter(t *testing.T, dir string, maxBytes int64, maxRemain int) *dailyWriter {
	t.Helper()
	w, err := newDailyWriter(dir, maxBytes, maxRemain)
	if err != nil {
		t.Fatalf("newDailyWriter: %v", err)
	}
	w.loc = time.UTC
	t.Cleanup(func() { _ = w.close() })
	return w
}

func readFileLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return lines
}

// TestDailyWriterDailyRotation 按日分文件，同日续写、跨日切新文件
func TestDailyWriterDailyRotation(t *testing.T) {
	dir := t.TempDir()
	w := testWriter(t, dir, 0, 0)
	cur := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return cur }

	if err := w.writeLine([]byte(`{"n":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := w.writeLine([]byte(`{"n":2}`)); err != nil {
		t.Fatal(err)
	}
	cur = time.Date(2026, 12, 29, 0, 0, 1, 0, time.UTC)
	if err := w.writeLine([]byte(`{"n":3}`)); err != nil {
		t.Fatal(err)
	}

	day1 := readFileLines(t, filepath.Join(dir, "2026-12-28.log"))
	if len(day1) != 2 || day1[0] != `{"n":1}` || day1[1] != `{"n":2}` {
		t.Fatalf("day1 lines = %v", day1)
	}
	day2 := readFileLines(t, filepath.Join(dir, "2026-12-29.log"))
	if len(day2) != 1 || day2[0] != `{"n":3}` {
		t.Fatalf("day2 lines = %v", day2)
	}
}

// TestDailyWriterSplitBySize 单文件超上限拆分为 <date>.1.log …；重启后同日先续写最后一个仍有空间的分片
func TestDailyWriterSplitBySize(t *testing.T) {
	dir := t.TempDir()
	longLine := `{"n":"1234"}` // 13 字节 + 换行 = 14 字节
	shortLine := `{"a":1}`     // 7 字节 + 换行 = 8 字节
	w := testWriter(t, dir, 40, 0)
	cur := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return cur }

	// 两条长行 28 字节写入 .log
	for range 2 {
		if err := w.writeLine([]byte(longLine)); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.close()

	// 模拟进程重启：新的写入器打开同一天，28+8=36 未超上限 → 续写 .log；再写一条 44>40 → 拆到 .1.log
	w2 := testWriter(t, dir, 40, 0)
	w2.loc = time.UTC
	w2.now = func() time.Time { return cur }
	for _, l := range []string{shortLine, shortLine, shortLine} {
		if err := w2.writeLine([]byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	_ = w2.close()

	if got := len(readFileLines(t, filepath.Join(dir, "2026-12-28.log"))); got != 3 {
		t.Fatalf(".log 分片行数 = %d，期望 3（重启后应续写最后分片）", got)
	}
	if got := len(readFileLines(t, filepath.Join(dir, "2026-12-28.1.log"))); got != 2 {
		t.Fatalf(".1.log 分片行数 = %d，期望 2", got)
	}
}

// TestDailyWriterCleanup 超过保留天数（含当天共 N 天）的日期文件被清理，无关文件保留
func TestDailyWriterCleanup(t *testing.T) {
	dir := t.TempDir()
	keep := []string{"2026-12-26.log", "2026-12-27.2.log", "2026-12-28.log", "notes.txt"}
	drop := []string{"2026-12-25.log", "2026-12-25.1.log", "2026-12-20.log"}
	for _, name := range append(append([]string{}, keep...), drop...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := testWriter(t, dir, 0, 3) // 保留 12-26/27/28
	w.now = func() time.Time { return time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC) }
	if err := w.writeLine([]byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("应保留 %s: %v", name, err)
		}
	}
	for _, name := range drop {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("应删除 %s, err=%v", name, err)
		}
	}
}

// TestNamedDailyWriterPrefix 主日志按日文件模式：<prefix>-<date>.log，超限拆分同名分片，
// 清理只删同前缀过期日期文件，不动其他前缀 / 旧单文件 / 无前缀日期文件
func TestNamedDailyWriterPrefix(t *testing.T) {
	dir := t.TempDir()
	keep := []string{"bdgk-2026-12-27.log", "plm-2026-12-24.log", "2026-12-24.log", "bdgk.log", "notes.txt"}
	drop := []string{"bdgk-2026-12-24.log", "bdgk-2026-12-25.1.log"}
	for _, name := range append(append([]string{}, keep...), drop...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w, err := newNamedDailyWriter(dir, "bdgk", 26, 3) // 保留 12-26/27/28
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.close() })
	w.loc = time.UTC
	w.now = func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) }

	line := `{"n":"1234"}` // 12 字符 + 换行 = 13 字节；26 字节上限下 2 行一个分片
	for range 3 {
		if err := w.writeLine([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.close()

	if got := len(readFileLines(t, filepath.Join(dir, "bdgk-2026-12-28.log"))); got != 2 {
		t.Fatalf("bdgk-2026-12-28.log 行数 = %d，期望 2", got)
	}
	if got := len(readFileLines(t, filepath.Join(dir, "bdgk-2026-12-28.1.log"))); got != 1 {
		t.Fatalf("bdgk-2026-12-28.1.log 行数 = %d，期望 1", got)
	}
	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("应保留 %s: %v", name, err)
		}
	}
	for _, name := range drop {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("应删除 %s, err=%v", name, err)
		}
	}
}

// TestDailyLineWriter 主日志 slog 写入适配：一次 Write 一条记录，去掉自带换行后追加
func TestDailyLineWriter(t *testing.T) {
	dir := t.TempDir()
	w := testWriter(t, dir, 0, 0)
	w.now = func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC) }
	lw := &dailyLineWriter{w: w}
	n, err := lw.Write([]byte("hello world\n"))
	if err != nil || n != len("hello world\n") {
		t.Fatalf("Write = (%d, %v)", n, err)
	}
	if _, err := lw.Write([]byte("second line\r\n")); err != nil {
		t.Fatal(err)
	}
	lines := readFileLines(t, filepath.Join(dir, "2026-12-28.log"))
	if len(lines) != 2 || lines[0] != "hello world" || lines[1] != "second line" {
		t.Fatalf("lines = %v", lines)
	}
}

// TestDailyLogDisabledWithoutPath 未配置 logger.path 时分类日志不启用、写入为空操作
func TestDailyLogDisabledWithoutPath(t *testing.T) {
	d := Daily("disabled-test")
	if d.Enabled() {
		t.Fatal("未配置 logger.path 时不应启用分类日志")
	}
	d.Append(map[string]any{"a": 1})
	d.AppendLine([]byte(`{"raw":true}`))
	d.Flush()
	d.Close()
}

// TestDailyLogGenericCategory 通用分类日志：category 作为目录名参数、Append/AppendLine 异步落盘、同分类单例
func TestDailyLogGenericCategory(t *testing.T) {
	dir := t.TempDir()
	configkit.Set(LogPath, dir)
	configkit.Set(LogMaxSize, 20)
	configkit.Set(LogMaxRemain, 0)
	t.Cleanup(func() {
		viper.Set(LogPath, nil)
		viper.Set(LogMaxSize, nil)
		viper.Set(LogMaxRemain, nil)
	})

	d := Daily("audit-trace")
	t.Cleanup(d.Close)
	if Daily("audit-trace") != d {
		t.Fatal("同一分类应返回同一 DailyLog 实例")
	}
	if !d.Enabled() {
		t.Fatal("配置 logger.path 后分类日志应启用")
	}
	d.Append(map[string]any{"action": "login", "uid": 42})
	d.AppendLine([]byte("{\"raw\":true}\n")) // 末尾换行应被去掉，不会产生空行
	d.Flush()

	files, err := filepath.Glob(filepath.Join(dir, "audit-trace", "*.log"))
	if err != nil || len(files) != 1 {
		t.Fatalf("期望 1 个分类日志文件, files=%v err=%v", files, err)
	}
	lines := readFileLines(t, files[0])
	if len(lines) != 2 {
		t.Fatalf("期望 2 行，实际 %d: %v", len(lines), lines)
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("第一行应为合法 JSON: %v (%s)", err, lines[0])
	}
	if first["action"] != "login" || first["uid"] != float64(42) {
		t.Fatalf("第一行内容异常: %v", first)
	}
	if lines[1] != `{"raw":true}` {
		t.Fatalf("第二行原始文本异常: %q", lines[1])
	}

	// 非法分类名（目录穿越 / 分隔符）属编程错误，直接 panic
	for _, bad := range []string{"", "../evil", "a/b", ".hidden"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("非法分类名 %q 应 panic", bad)
				}
			}()
			Daily(bad)
		}()
	}
}
