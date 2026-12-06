package cmdkit

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// screen 极简终端回放器：只实现本包用到的控制序列
// （\r 回车、\n 换行、CSI 2K 清行、CSI nA 上移、CSI ?25l/h 光标显隐），
// 用于断言「多行原地刷新不留残影、光标停在块末行」。
type screen struct {
	lines [][]rune
	row   int
	col   int
}

func newScreen() *screen { return &screen{lines: [][]rune{{}}} }

// String 渲染为多行文本（去掉行尾空白）。
func (s *screen) String() string {
	out := make([]string, len(s.lines))
	for i, l := range s.lines {
		out[i] = strings.TrimRight(string(l), " ")
	}
	return strings.Join(out, "\n")
}

// write 回放一段输出。
func (s *screen) write(b []byte) {
	txt := string(b)
	for i := 0; i < len(txt); {
		switch {
		case strings.HasPrefix(txt[i:], "\x1b["):
			end := strings.IndexAny(txt[i+2:], "ABCDEFGHJKSTfhlm")
			if end < 0 {
				return
			}
			s.csi(txt[i+2:i+2+end], txt[i+2+end])
			i += 2 + end + 1
		case txt[i] == '\r':
			s.col = 0
			i++
		case txt[i] == '\n':
			s.row++
			s.col = 0
			for len(s.lines) <= s.row {
				s.lines = append(s.lines, nil)
			}
			i++
		default:
			r := []rune(txt[i:])[0]
			for len(s.lines[s.row]) < s.col {
				s.lines[s.row] = append(s.lines[s.row], ' ')
			}
			if s.col < len(s.lines[s.row]) {
				s.lines[s.row][s.col] = r
			} else {
				s.lines[s.row] = append(s.lines[s.row], r)
			}
			s.col++
			i += len(string(r))
		}
	}
}

// csi 处理控制序列（只覆盖 2K / nA / ?25h / ?25l）。
func (s *screen) csi(params string, final byte) {
	switch final {
	case 'A':
		n, err := strconv.Atoi(params)
		if err != nil || n < 1 {
			n = 1
		}
		s.row = max(s.row-n, 0)
		s.col = 0
	case 'K':
		if params == "2" {
			s.lines[s.row] = nil
			s.col = 0
		}
	case 'h', 'l':
		// 光标显隐，回放忽略
	}
}

// writerFunc 让 io.Writer 指向回放器。
type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) {
	f(p)
	return len(p), nil
}

// TestMultiNoResidue 回放真实输出：多行增长、日志穿插、Finish 后
// 屏幕上不得残留任何进行中帧，最终只留 Finish 打印的终态行。
func TestMultiNoResidue(t *testing.T) {
	sc := newScreen()
	m := newTestMultiProgress(writerFunc(sc.write))
	m.width = 0 // 不截断，便于逐字比对

	a := m.AddRow("alpha", 10)
	b := m.AddRow("beta", 0)
	a.Add(3)
	b.Add(1)
	c := m.AddRow("gamma", 20) // 行数增长
	a.Add(4)
	m.Printf("log line") // 日志穿插
	b.Done()
	c.Add(5)
	a.Done()
	c.Done()
	m.Finish()

	got := strings.TrimRight(sc.String(), "\n")
	lines := strings.Split(got, "\n")
	// 日志行（Printf 已作为普通输出打印）+ 三行终态
	if len(lines) != 4 {
		t.Fatalf("Finish 后应留 1 行日志 + 3 行终态，实际 %d 行：\n%s", len(lines), got)
	}
	if lines[0] != "log line" {
		t.Errorf("首行应是穿插的日志：%q", lines[0])
	}
	for _, want := range []string{"alpha", "10/10", "100%", "完成"} {
		if !strings.Contains(lines[1], want) {
			t.Errorf("alpha 终态行应含 %q：%q", want, lines[1])
		}
	}
	if !strings.Contains(lines[2], "beta") || !strings.Contains(lines[2], "完成") {
		t.Errorf("beta 终态行异常：%q", lines[2])
	}
	if !strings.Contains(lines[3], "20/20") || !strings.Contains(lines[3], "完成") {
		t.Errorf("gamma 终态行异常：%q", lines[3])
	}
	if strings.Contains(got, "等待中") || strings.Contains(got, "已用") {
		t.Errorf("不应残留进行中帧：\n%s", got)
	}
}

// TestMultiShrinkRows 块行数收缩（Footer 移除）后不残留旧行。
func TestMultiShrinkRows(t *testing.T) {
	sc := newScreen()
	m := newTestMultiProgress(writerFunc(sc.write))
	m.width = 0
	r := m.AddRow("task", 10)
	r.Add(5)
	m.Footer("footer-line")
	m.Footer("") // 收缩一行
	m.Finish()

	got := strings.TrimRight(sc.String(), "\n")
	if strings.Contains(got, "footer-line") {
		t.Fatalf("移除的汇总行不应残留：\n%s", got)
	}
	if n := len(strings.Split(got, "\n")); n != 1 {
		t.Fatalf("应只剩 1 行终态，实际 %d 行：\n%s", n, got)
	}
}

// TestMultiSpinTicks 转轮按 interval 重绘且帧推进（Start 后未知总数行走转轮）。
func TestMultiSpinTicks(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	r := m.AddRow("spin", 0)
	r.Start()
	time.Sleep(20 * time.Millisecond)
	if !strings.Contains(w.String(), "\x1b[?25l") {
		t.Fatal("转轮期间应隐藏光标")
	}
	if !containsAny(w.String(), []string{"|", "/", "-", "\\"}) {
		t.Fatalf("应渲染转轮帧：%q", w.String())
	}
}

// containsAny 任一子串命中。
func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// TestMultiPercentFloor 百分比向下取整、不越界（99.9% 显示 99%，不出现 100% 未完成）。
func TestMultiPercentFloor(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	r := m.AddRow("edge", 1000)
	r.Add(999)
	line := m.Display()[0]
	if !strings.Contains(line, "999/1000") || !strings.Contains(line, "99%") {
		t.Fatalf("999/1000 应显示 99%%：%q", line)
	}
	if strings.Contains(line, "100%") {
		t.Fatalf("未完成不应显示 100%%：%q", line)
	}
}

// TestMultiSetTotalUpgrade 未知总数行 SetTotal 后从「N 条」升级为进度条。
func TestMultiSetTotalUpgrade(t *testing.T) {
	var w testWriter
	m := newTestMultiProgress(&w)
	defer m.Close()
	r := m.AddRow("scan", 0)
	r.Add(7)
	if got := m.Display()[0]; !strings.Contains(got, "7 条") {
		t.Fatalf("未知总数应显示条数：%q", got)
	}
	r.SetTotal(10)
	got := m.Display()[0]
	if !strings.Contains(got, "7/10") || !strings.Contains(got, "█") {
		t.Fatalf("SetTotal 后应升级为进度条：%q", got)
	}
}
