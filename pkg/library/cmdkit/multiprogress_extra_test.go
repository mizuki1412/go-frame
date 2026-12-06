package cmdkit

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMultiRemoveRow 移除行：块收缩、被移除行后续更新静默、移除非本块行无操作。
func TestMultiRemoveRow(t *testing.T) {
	sc := newScreen()
	m := newTestMultiProgress(writerFunc(sc.write))
	m.width = 0 // 不截断，便于逐字比对

	a := m.AddRow("alpha", 10)
	b := m.AddRow("beta", 10)
	c := m.AddRow("gamma", 10)
	a.Add(3)
	b.Add(5)
	c.Add(7)

	m.RemoveRow(b) // 移除中间行
	if got := len(m.Display()); got != 2 {
		t.Fatalf("移除后应剩 2 行，实际 %d：%v", got, m.Display())
	}
	// 块在屏上收缩为 2 行，且被移除行不留残影
	if m.drawn != 2 {
		t.Fatalf("drawn 应同步为 2，实际 %d", m.drawn)
	}
	if got := sc.String(); strings.Contains(got, "beta") {
		t.Fatalf("被移除的行不应残留：\n%s", got)
	}
	// 保留的行仍在原相对顺序
	lines := m.Display()
	if !strings.Contains(lines[0], "alpha") || !strings.Contains(lines[1], "gamma") {
		t.Fatalf("保留行顺序错误：%v", lines)
	}

	// 被移除行的后续更新静默（不再触发写屏）
	before := sc.String()
	b.Add(100)
	b.Note("迟到的更新")
	b.Done()
	if got := sc.String(); got != before {
		t.Fatalf("已移除行的更新应静默：\n%s", got)
	}
	if got := len(m.Display()); got != 2 {
		t.Fatalf("已移除行不应回到块里：%v", m.Display())
	}

	// 重复移除 / 移除非本块行 / nil 均无操作
	m.RemoveRow(b)
	m.RemoveRow(&Row{mp: m, title: "外来行"})
	m.RemoveRow(nil)
	if got := len(m.Display()); got != 2 {
		t.Fatalf("无效移除不应改变块：%v", m.Display())
	}

	// 移除最后一行 → 块清空
	m.RemoveRow(a)
	m.RemoveRow(c)
	if got := len(m.Display()); got != 0 {
		t.Fatalf("全部移除后应无行：%v", m.Display())
	}
	if m.drawn != 0 {
		t.Fatalf("全部移除后 drawn 应为 0，实际 %d", m.drawn)
	}
}

// TestMultiRemoveRowKeepsBlockBounded 长时间运行场景：不断增行并及时移除已结束的行，
// 块高度始终有界（回归：行只增不减时块超过终端高度，光标上移失同步、屏上留残影）。
func TestMultiRemoveRowKeepsBlockBounded(t *testing.T) {
	sc := newScreen()
	m := newTestMultiProgress(writerFunc(sc.write))
	m.width = 0

	for i := range 200 {
		r := m.AddRow("任务"+string(rune('a'+i%26)), 10)
		r.Add(5)
		if len(m.Display()) > 4 {
			t.Fatalf("第 %d 轮块高度失控：%d 行", i, len(m.Display()))
		}
		r.Done()
		m.RemoveRow(r)
	}
	if got := len(m.Display()); got != 0 {
		t.Fatalf("循环结束后块应为空：%v", m.Display())
	}
	if got := sc.String(); strings.Contains(got, "完成") {
		t.Fatalf("已移除的终态行不应残留：\n%s", got)
	}
}

// TestMultiManualRedrawNoAutoWrite 手动重绘：状态更新不写屏，只有 Flush/Printf 写屏，
// 且不启动转轮 goroutine（转轮无法与外部输出互斥）。
func TestMultiManualRedrawNoAutoWrite(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w, MultiConfig{ManualRedraw: true})
	defer m.Close()

	a := m.AddRow("甲", 10)
	if got := w.String(); got != "" {
		t.Fatalf("手动模式下 AddRow 不应写屏：%q", got)
	}
	a.Add(5)
	a.Note("进行中")
	m.Footer("汇总")
	if got := w.String(); got != "" {
		t.Fatalf("手动模式下状态更新不应写屏：%q", got)
	}
	if m.drawn != 0 {
		t.Fatalf("未 Flush 前 drawn 应为 0，实际 %d", m.drawn)
	}
	// Display 反映最新状态（状态照样维护）
	lines := m.Display()
	if len(lines) != 2 || !strings.Contains(lines[0], "5/10") || !strings.Contains(lines[1], "汇总") {
		t.Fatalf("状态应已维护：%v", lines)
	}

	// Flush 才写屏
	m.Flush()
	if got := w.String(); !strings.Contains(got, "5/10") {
		t.Fatalf("Flush 应写屏：%q", got)
	}
	if m.drawn != 2 {
		t.Fatalf("Flush 后 drawn 应为 2，实际 %d", m.drawn)
	}
	// 手动模式下不启动转轮：等待若干节拍也不应有任何输出
	before := w.String()
	time.Sleep(30 * time.Millisecond)
	if got := w.String(); got != before {
		t.Fatalf("手动模式不应有转轮自动重绘：%q", got)
	}
	if m.spinning {
		t.Fatal("手动模式不应启动转轮 goroutine")
	}

	// Printf 擦块 → 打印 → 重绘，仍是原子的一写一画
	m.Printf("日志行")
	out := w.String()
	if !strings.Contains(out, "日志行") || !strings.Contains(out, "5/10") {
		t.Fatalf("Printf 应打印日志并重绘块：%q", out)
	}
}

// TestMultiManualRedrawEraseHold 手动重绘配合 Erase：擦块后状态更新不会把块画回来，
// 调用方可在外部输出期间让块保持擦除状态（这正是「日志落屏窗口」需要的语义）。
func TestMultiManualRedrawEraseHold(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w, MultiConfig{ManualRedraw: true})
	defer m.Close()

	a := m.AddRow("甲", 10)
	m.Flush()
	m.Erase()
	if m.drawn != 0 {
		t.Fatalf("Erase 后 drawn 应为 0，实际 %d", m.drawn)
	}
	// 擦块后的状态更新不写屏——外部输出期间块保持擦除
	a.Add(1)
	a.Note("外部输出中")
	if got := w.String(); strings.Count(got, "1/10") != 0 {
		t.Fatalf("擦块后状态更新不应写屏：%q", got)
	}
	// 外部输出结束，显式重绘
	m.Flush()
	if got := w.String(); !strings.Contains(got, "1/10") {
		t.Fatalf("Flush 应把最新状态画回来：%q", got)
	}
}

// TestTerminalWidth 导出的宽度查询：非 *os.File（缓冲区/管道）取不到尺寸返回 0，
// 调用方据此走「宽度未知」分支；真实终端返回正列数。
func TestTerminalWidth(t *testing.T) {
	if got := TerminalWidth(&testWriter{}); got != 0 {
		t.Fatalf("非 *os.File 应返回 0，实际 %d", got)
	}
	if got := TerminalWidth(nil); got != 0 {
		t.Fatalf("nil writer 应返回 0，实际 %d", got)
	}
	// 与内部实现同源：构造时用的就是它
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	if m.width != TerminalWidth(&w) {
		t.Fatalf("构造取值应与 TerminalWidth 同源：%d vs %d", m.width, TerminalWidth(&w))
	}
}

// TestMultiWidthRefresh 终端宽度实时刷新：窗口缩窄后按新宽度截断（回归：宽度只在构造时
// 取一次，缩窄后行会实际折行，逻辑行数与物理行数不等导致光标上移失同步）。
func TestMultiWidthRefresh(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	width := 80
	m.widthFn = func(io.Writer) int { return width }

	r := m.AddRow("标题", 100)
	r.Add(50)
	wide := m.Display()[0]
	if got := displayWidth(wide); got > 79 {
		t.Fatalf("80 列终端下行宽应 ≤79，实际 %d：%q", got, wide)
	}

	width = 40 // 模拟窗口缩窄
	m.Flush()
	narrow := m.Display()[0]
	if got := displayWidth(narrow); got > 39 {
		t.Fatalf("缩窄到 40 列后行宽应 ≤39，实际 %d：%q", got, narrow)
	}
	if !strings.HasSuffix(strings.TrimRight(narrow, " "), "…") {
		t.Fatalf("超宽应截断并以省略号结尾：%q", narrow)
	}

	width = 0 // 探测失败：不做截断
	m.Flush()
	if got := m.Display()[0]; got != wide {
		t.Fatalf("宽度未知时应原样返回：%q vs %q", got, wide)
	}
}

// TestMultiManualRedrawConcurrent 手动重绘 + 并发更新 + 并发 Flush：无竞态、无死锁。
func TestMultiManualRedrawConcurrent(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w, MultiConfig{ManualRedraw: true})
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
	// 主协程并发 Flush（外部输出结束后重绘）
	wg.Go(func() {
		for range 20 {
			m.Flush()
		}
	})
	wg.Wait()
	for i, line := range m.Display() {
		if !strings.Contains(line, "50/50") {
			t.Fatalf("第 %d 行应达 50/50：%q", i, line)
		}
	}
}
