package cmdkit

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestMultiProgress 走真实构造路径后强制开启（终端检测对非 *os.File 恒禁用），
// 并关掉重绘节流，让每一步都能断言到输出。
func newTestMultiProgress(w io.Writer, cfg ...MultiConfig) *MultiProgress {
	m := NewMultiProgress(w, cfg...)
	m.enabled = true
	m.minGap = 0
	if len(cfg) == 0 || cfg[0].Interval == 0 {
		m.interval = 2 * time.Millisecond
	}
	return m
}

// TestDisplayWidth 中文/全角 2 列、ASCII 1 列、组合符 0 列。
func TestDisplayWidth(t *testing.T) {
	cases := []struct {
		s    string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"中文", 4},
		{"a中b", 4},
		{"█░", 2},
		{"e\u0301", 1}, // e + 组合重音
	}
	for _, c := range cases {
		if got := displayWidth(c.s); got != c.want {
			t.Errorf("displayWidth(%q) = %d，期望 %d", c.s, got, c.want)
		}
	}
}

// TestPadAndTruncate 中英混排按显示宽度对齐，超宽截断加省略号。
func TestPadAndTruncate(t *testing.T) {
	if got := padWidth("中文", 6); got != "中文  " {
		t.Errorf("padWidth 中文 -> %q", got)
	}
	if got := padWidth("abcdef", 3); got != "abcdef" {
		t.Errorf("超宽不应截断：%q", got)
	}
	if got := padLeftWidth("7", 3); got != "  7" {
		t.Errorf("padLeftWidth -> %q", got)
	}
	got := truncateWidth("下载数据文件", 5)
	if displayWidth(got) > 5 || !strings.HasSuffix(got, "…") {
		t.Errorf("truncateWidth -> %q（宽度 %d）", got, displayWidth(got))
	}
	if got := truncateWidth("短", 5); got != "短" {
		t.Errorf("未超宽不应截断：%q", got)
	}
}

// TestMultiDisabledSilent 非终端时全 API 静默：零输出。
func TestMultiDisabledSilent(t *testing.T) {
	var w testWriter
	m := NewMultiProgress(&w)
	r := m.AddRow("任务", 10)
	r.Add(5)
	m.Footer("汇总")
	m.Printf("日志 %d", 1)
	m.Finish()
	m.Close()
	if got := w.String(); !strings.Contains(got, "日志 1") {
		t.Fatalf("非终端时 Printf 应退化为普通打印：%q", got)
	}
	if strings.ContainsAny(w.String(), "\x1b") {
		t.Fatalf("非终端不应输出控制符：%q", w.String())
	}
}

// TestMultiRenderRows 多行渲染：标题对齐、进度条、百分比、状态、标注齐全。
func TestMultiRenderRows(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w, MultiConfig{BarWidth: 10, ShowIndex: true})
	defer m.Close()

	a := m.AddRow("下载", 100)
	b := m.AddRow("很长的中文标题需要对齐", 0)
	a.Add(50)
	b.Add(7)
	b.Note("复用 7")

	lines := m.Display()
	if len(lines) != 2 {
		t.Fatalf("应有 2 行，实际 %d：%v", len(lines), lines)
	}
	for _, want := range []string{"[1/2]", "下载", "50/100", "50%", "█", "░"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("第一行应包含 %q：%q", want, lines[0])
		}
	}
	for _, want := range []string{"[2/2]", "7 条", "（复用 7）"} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("第二行应包含 %q：%q", want, lines[1])
		}
	}
}

// TestMultiTitleAutoWidth 标题列按最长标题自动对齐（中英混排显示宽度）。
func TestMultiTitleAutoWidth(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	m.AddRow("短", 10)
	m.AddRow("中文标题", 10)
	lines := m.Display()
	// 按显示宽度（而非字节下标）比较状态列起始列
	colOf := func(line, sub string) int {
		i := strings.Index(line, sub)
		if i < 0 {
			return -1
		}
		return displayWidth(line[:i])
	}
	colA, colB := colOf(lines[0], "等待中"), colOf(lines[1], "等待中")
	if colA < 0 || colA != colB {
		t.Fatalf("两行状态列未对齐（列 %d / %d）：%q / %q", colA, colB, lines[0], lines[1])
	}
}

// TestMultiTerminalStates 完成/失败/跳过终态渲染，终态不再接受更新。
func TestMultiTerminalStates(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	done := m.AddRow("完成项", 10)
	done.Add(4)
	done.Done()
	fail := m.AddRow("失败项", 10)
	fail.Fail("校验和不一致")
	skip := m.AddRow("跳过项", 10)
	skip.Skip("上游未提供")

	lines := m.Display()
	if !strings.Contains(lines[0], "10/10") || !strings.Contains(lines[0], "100%") || !strings.Contains(lines[0], "完成") {
		t.Errorf("完成行应补齐总数：%q", lines[0])
	}
	if !strings.Contains(lines[1], "失败：校验和不一致") {
		t.Errorf("失败行应带原因：%q", lines[1])
	}
	if !strings.Contains(lines[2], "跳过：上游未提供") {
		t.Errorf("跳过行应带原因：%q", lines[2])
	}
	// 终态幂等：再 Done/Add 不改变状态与计数
	done.Add(100)
	if got := m.Display()[0]; !strings.Contains(got, "10/10") {
		t.Errorf("终态后不应再接受 Add：%q", got)
	}
}

// TestMultiFooter Footer 渲染在末行，空串移除。
func TestMultiFooter(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	m.AddRow("任务", 10)
	m.Footer("总计 1/2")
	lines := m.Display()
	if len(lines) != 2 || !strings.Contains(lines[1], "总计 1/2") {
		t.Fatalf("汇总行缺失：%v", lines)
	}
	m.Footer("")
	if got := m.Display(); len(got) != 1 {
		t.Fatalf("空串应移除汇总行：%v", got)
	}
}

// TestMultiPrintfAboveBlock Printf 先擦除块再打印，块内不残留旧内容。
func TestMultiPrintfAboveBlock(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	m.AddRow("任务", 10)
	m.Printf("[info] 第 %d 条日志", 1)
	out := w.String()
	if !strings.Contains(out, "[info] 第 1 条日志") {
		t.Fatalf("日志未输出：%q", out)
	}
	if !strings.Contains(out, "\x1b[2K") {
		t.Fatalf("打印前应擦除进度行：%q", out)
	}
}

// TestMultiFinishKeepsFinalLines Finish 擦除动态块后按普通行输出最终状态，幂等。
func TestMultiFinishKeepsFinalLines(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	a := m.AddRow("甲", 10)
	a.Done()
	b := m.AddRow("乙", 10)
	b.Fail("超时")
	m.Finish()
	m.Finish() // 幂等
	out := w.String()
	if n := strings.Count(out, "甲"); n < 2 {
		t.Fatalf("Finish 应保留最终状态行（渲染帧 + 最终行）：%q", out)
	}
	if !strings.Contains(out, "失败：超时") {
		t.Fatalf("最终行应含失败原因：%q", out)
	}
	if !strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("Finish 应恢复光标：%q", out)
	}
	// 关闭后更新静默
	a.Add(1)
	if n := strings.Count(w.String(), "甲"); n != strings.Count(out, "甲") {
		t.Fatal("Finish 后不应再输出")
	}
}

// TestMultiDynamicRows 运行中增行：块行数随之增长，光标定位序列正确。
func TestMultiDynamicRows(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	m.AddRow("一", 10)
	if got := len(m.Display()); got != 1 {
		t.Fatalf("应有 1 行，实际 %d", got)
	}
	m.AddRow("二", 10)
	m.AddRow("三", 10)
	if got := len(m.Display()); got != 3 {
		t.Fatalf("动态增行后应有 3 行，实际 %d", got)
	}
	if m.drawn != 3 {
		t.Fatalf("drawn 应同步为 3，实际 %d", m.drawn)
	}
	// 1→2 行无需上移，2→3 行需上移 1 行
	if !strings.Contains(w.String(), "\x1b[1A") {
		t.Fatalf("行数增长时应上移光标重绘：%q", w.String())
	}
}

// TestMultiCloseRestoresCursor Close 擦除块并恢复光标；之后的 Printf 静默。
func TestMultiCloseRestoresCursor(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	m.AddRow("任务", 10)
	m.Close()
	out := w.String()
	if !strings.Contains(out, "\x1b[?25h") {
		t.Fatalf("Close 应恢复光标：%q", out)
	}
	before := len(out)
	m.Printf("关闭后")
	if len(w.String()) != before {
		t.Fatal("Close 后 Printf 应静默")
	}
}

// TestMultiConcurrent 并发更新多行 + 转轮 tick：无死锁、无竞态、计数正确。
func TestMultiConcurrent(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	rows := make([]*Row, 4)
	for i := range rows {
		rows[i] = m.AddRow("并发", 50)
	}
	var wg sync.WaitGroup
	for _, r := range rows {
		wg.Go(func() {
			for range 50 {
				r.Add(1)
				r.Note("进行中")
			}
		})
	}
	wg.Wait()
	for i, line := range m.Display() {
		if !strings.Contains(line, "50/50") {
			t.Fatalf("第 %d 行应达 50/50：%q", i, line)
		}
	}
}

// TestMultiSanitize 标题/标注/失败原因中的换行与控制符被清洗，不破坏块布局。
func TestMultiSanitize(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	r := m.AddRow("多行\n标题\t带控制符\x07", 10)
	r.Note("标注\n换行")
	r.Fail("原因\r带\n换行")
	lines := m.Display()
	if len(lines) != 1 {
		t.Fatalf("清洗后应仍是单行，实际 %d 行：%v", len(lines), lines)
	}
	if strings.ContainsAny(lines[0], "\n\r\t\x07") {
		t.Fatalf("渲染结果不应含控制符：%q", lines[0])
	}
	if !strings.Contains(lines[0], "失败：原因 带 换行") {
		t.Fatalf("失败原因应清洗为单行：%q", lines[0])
	}
}
