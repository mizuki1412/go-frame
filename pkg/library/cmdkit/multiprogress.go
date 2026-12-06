package cmdkit

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// 多行进度外观默认值。
const (
	multiMaxTitleWidth   = 28
	multiDefaultBarWidth = progressBarWidth
)

// RowState 进度行状态。
type RowState int

const (
	RowPending RowState = iota // 等待中（未开始）
	RowRunning                 // 进行中
	RowDone                    // 完成
	RowFailed                  // 失败
	RowSkipped                 // 跳过
)

// String 状态中文名。
func (s RowState) String() string {
	switch s {
	case RowRunning:
		return "进行中"
	case RowDone:
		return "完成"
	case RowFailed:
		return "失败"
	case RowSkipped:
		return "跳过"
	default:
		return "等待中"
	}
}

// MultiConfig 多行进度外观配置；零值取默认
// （200ms 节拍、20 列进度条、标题按最长自动对齐、不显示序号）。
type MultiConfig struct {
	Interval   time.Duration // 转轮与重绘节拍
	BarWidth   int           // 进度条宽度（列）
	TitleWidth int           // 标题列固定宽度；0 = 按最长标题自动，上限 multiMaxTitleWidth
	ShowIndex  bool          // 行首显示 [i/N] 序号
	// ManualRedraw 手动重绘：true 时不启动转轮 goroutine，且状态更新（AddRow/RemoveRow/
	// 行更新/Footer）只改状态不写屏——写屏只发生在调用方显式调用 Flush() 或 Printf() 时。
	// 适用于调用方需要与外部输出（不经 Printf 的日志写入）严格互斥的场景：转轮只持本块
	// 自己的锁、无法感知外部写入，可能把块画进别人的输出中间；手动模式下调用方自己掌握
	// 写屏时机，可在外部写入期间让块保持擦除状态。手动模式不自动刷新「已用」时长，
	// 由调用方按自己的节拍 Flush
	ManualRedraw bool
}

// MultiProgress 控制台多行原地进度块：每行一个任务（标题 + 进度 + 状态 + 标注），
// 支持运行中动态增行、行数变化、普通日志穿插（Printf），整体作为一个块重绘。
//
// 与 ProgressBar 一致：进度写构造传入的流，日志应走 stderr；w 非字符设备时全局静默
// （除非 ProgressEnv=1 强制启用）；零值不可用，须经 NewMultiProgress。
type MultiProgress struct {
	w        io.Writer
	enabled  bool
	interval time.Duration
	minGap   time.Duration // 连续重绘最小间隔（实质状态变化不受限）
	barWidth int
	titleW   int // 固定标题列宽，0 = 自动
	showIdx  bool
	manual   bool                // 手动重绘：转轮不启动，重绘由 Flush 驱动
	width    int                 // 终端列数，0 = 未知（不做整行截断）
	widthFn  func(io.Writer) int // 终端宽度读取入口，nil = terminalWidth（测试注入）

	mu         sync.Mutex
	closed     bool
	rows       []*Row
	footer     string
	spinIndex  int
	drawn      int  // 当前屏幕上占用的行数
	dirty      bool // 节流窗口内被吞的更新：转轮下个节拍补画
	lastDraw   time.Time
	cursorHide bool
	spinning   bool
	spinDone   chan struct{}
	spinWG     sync.WaitGroup
}

// Row 多行进度中的一行。由 MultiProgress.AddRow 创建，方法并发安全。
// 经 MultiProgress.RemoveRow 移除后脱离所在块：后续更新静默（不再触发重绘）。
type Row struct {
	mp      *MultiProgress
	removed bool // 已从块中移除：更新静默
	title   string
	state   RowState
	done    int64
	total   int64 // >0 渲染进度条；否则转轮 + 累计条数
	note    string
	message string // 失败/跳过原因
	begin   time.Time
	end     time.Time
}

// NewMultiProgress 创建多行进度块；w 非字符设备时全局静默（重定向不产生控制符），
// 除非 ProgressEnv=1 强制启用。Windows 下自动开启控制台 ANSI（VT）处理。
func NewMultiProgress(w io.Writer, cfg ...MultiConfig) *MultiProgress {
	m := &MultiProgress{w: w, interval: progressTick, minGap: progressMinGap, barWidth: multiDefaultBarWidth}
	if len(cfg) > 0 {
		c := cfg[0]
		if c.Interval > 0 {
			m.interval = c.Interval
		}
		if c.BarWidth > 0 {
			m.barWidth = c.BarWidth
		}
		if c.TitleWidth > 0 {
			m.titleW = c.TitleWidth
		}
		m.showIdx = c.ShowIndex
		m.manual = c.ManualRedraw
	}
	if os.Getenv(ProgressEnv) != "1" {
		f, isFile := w.(*os.File)
		if !isFile {
			return m
		}
		st, err := f.Stat()
		if err != nil || st.Mode()&os.ModeCharDevice == 0 {
			return m
		}
	}
	m.enabled = true
	m.width = terminalWidth(w)
	enableVT(w)
	return m
}

// Enabled 是否真的在渲染（非终端且未强制启用时为 false）。
func (m *MultiProgress) Enabled() bool { return m.enabled }

// AddRow 追加一行并立即重绘；total<=0 表示总数未知（转轮 + 累计条数）。
// 返回的行句柄用于后续更新；可在运行过程中随时追加。
func (m *MultiProgress) AddRow(title string, total int64) *Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := &Row{mp: m, title: title, total: total}
	m.rows = append(m.rows, r)
	m.drawLocked(true)
	return r
}

// RemoveRow 移除一行并重绘（块随之收缩）；r 不属于本块时无操作。
// 移除后该行句柄脱离本块：后续对它的更新静默，不再反映到画面上，调用方不应再持有使用。
// 长时间运行、任务数不固定的场景必须及时移除已结束的行——块一旦超过终端高度，
// 光标上移够不到屏幕顶部，原地重绘就会失同步并在屏上留下残影。
func (m *MultiProgress) RemoveRow(r *Row) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || r == nil {
		return
	}
	for i, row := range m.rows {
		if row != r {
			continue
		}
		m.rows = append(m.rows[:i], m.rows[i+1:]...)
		r.removed = true
		m.drawLocked(true)
		return
	}
}

// Flush 立即重绘当前状态（绕过节流）：供「同步断言帧内容」的场景与日志回调后
// 的确定性重绘使用。正常业务流无需调用——被节流吞掉的更新由转轮 tick 补画；
// 手动重绘模式（ManualRedraw）下它是唯一的写屏入口。
func (m *MultiProgress) Flush() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled || m.closed {
		return
	}
	if w := m.currentWidthLocked(); w != m.width {
		m.width = w
	}
	m.dirty = false
	m.paintCurrentLocked()
}

// Footer 设置块底部汇总行（如「总计 3/10 行」）；空串移除。并发安全。
func (m *MultiProgress) Footer(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.footer == s {
		return
	}
	m.footer = s
	m.drawLocked(true)
}

// Printf 在进度块上方打印一行普通输出：先擦除进度块，打印后重绘，
// 避免日志与进度行互相覆盖。非终端时退化为普通打印。并发安全。
func (m *MultiProgress) Printf(format string, args ...any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	msg := fmt.Sprintf(format, args...)
	if !m.enabled {
		_, _ = fmt.Fprintln(m.w, msg)
		return
	}
	m.eraseBlockLocked()
	_, _ = fmt.Fprintln(m.w, msg)
	m.paintCurrentLocked()
}

// Display 当前帧纯文本（无控制符），供测试与上层复用渲染逻辑；不含光标/擦除序列。
func (m *MultiProgress) Display() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.renderLinesLocked()
}

// Erase 擦除屏幕上的进度块（不动行数据）：供「日志落屏前擦屏」类回调使用——
// 外部日志写完屏幕后，下一次面板事件或转轮节拍会整体重绘。未启用或块不在屏上时无操作。
func (m *MultiProgress) Erase() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.eraseBlockLocked()
}

// TruncateWidth 按终端显示宽度截断字符串（东亚宽字符按 2 列计），超宽时以 "…" 结尾；
// 供上层复用本包的宽度语义（如截断文件名）。
func TruncateWidth(s string, w int) string {
	return truncateWidth(s, w)
}

// DisplayWidth 字符串在等宽终端下的显示列数（东亚宽字符按 2 列计）；
// 供上层复用本包的宽度语义。
func DisplayWidth(s string) int {
	return displayWidth(s)
}

// TerminalWidth 终端列数（实时读取，窗口缩放后即反映新值）；w 非 *os.File 或取不到
// 尺寸时返回 0（调用方应视为「宽度未知」：不做截断，或按自己的兜底宽度处理）。
// 供上层复用本包的宽度语义（如自行拼装状态行时按当前宽度截断），免得各自引入
// 终端探测依赖。
func TerminalWidth(w io.Writer) int {
	return terminalWidth(w)
}

// SetEnabledForTest 强制启用渲染（绕过终端检测），仅供外部包测试使用；
// 生产代码应依赖 NewMultiProgress 的自动检测或 CMDKIT_PROGRESS=1。
func (m *MultiProgress) SetEnabledForTest() {
	m.enabled = true
}

// Finish 结束：擦除动态块并把每行最终状态作为普通输出保留（含耗时）。
// 幂等；之后的更新与 Printf 静默忽略。
func (m *MultiProgress) Finish() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	lines := m.renderLinesLocked()
	if m.enabled {
		m.stopSpinLocked()
		m.eraseBlockLocked()
		for _, l := range lines {
			_, _ = fmt.Fprintln(m.w, l)
		}
		m.showCursorLocked()
	}
	m.mu.Unlock()
	m.spinWG.Wait()
}

// Close 退出兜底：擦除进度块、恢复光标；不保留最终状态。幂等。
func (m *MultiProgress) Close() {
	m.mu.Lock()
	m.closed = true
	m.stopSpinLocked()
	m.eraseBlockLocked()
	m.showCursorLocked()
	m.mu.Unlock()
	m.spinWG.Wait()
}

// Start 把行从「等待中」切换为「进行中」；用于只转轮、不累计计数的任务。
func (r *Row) Start() {
	r.update(false, func() { r.startLocked() })
}

// SetTotal 设定/修正总数：运行中从「未知总数」升级为进度条；<=0 表示未知。
func (r *Row) SetTotal(total int64) {
	r.update(false, func() {
		if r.terminal() {
			return
		}
		r.total = total
	})
}

// Set 设置已完成量（绝对值）并标记为进行中。
func (r *Row) Set(done int64) {
	r.update(false, func() {
		if r.terminal() {
			return
		}
		r.startLocked()
		r.done = done
	})
}

// Add 累加已完成量并标记为进行中。
func (r *Row) Add(n int64) {
	r.update(false, func() {
		if r.terminal() {
			return
		}
		r.startLocked()
		r.done += n
	})
}

// Note 设置附加标注（渲染为「（…）」跟在行尾）；空串清除。标注不变不重绘。
func (r *Row) Note(note string) {
	r.update(false, func() {
		if r.terminal() || r.note == note {
			return
		}
		r.note = note
	})
}

// Title 修改行标题。
func (r *Row) Title(title string) {
	r.update(false, func() {
		if r.terminal() || r.title == title {
			return
		}
		r.title = title
	})
}

// Done 标记完成；已知总数时补齐到总数。
func (r *Row) Done() {
	r.update(true, func() {
		if r.terminal() {
			return
		}
		r.startLocked()
		r.state = RowDone
		if r.total > 0 {
			r.done = r.total
		}
		r.end = time.Now()
	})
}

// Fail 标记失败并附原因（可为空）。
func (r *Row) Fail(msg string) {
	r.update(true, func() {
		if r.terminal() {
			return
		}
		r.startLocked()
		r.state = RowFailed
		r.message = msg
		r.end = time.Now()
	})
}

// Skip 标记跳过并附原因（可为空）。
func (r *Row) Skip(msg string) {
	r.update(true, func() {
		if r.terminal() {
			return
		}
		r.startLocked()
		r.state = RowSkipped
		r.message = msg
		r.end = time.Now()
	})
}

// update 统一「加锁 → 变更 → 重绘」，避免每个方法重复模板。
// force=false 时受 minGap 节流（高频 Add/Note 不该拖慢业务）；状态跃迁（完成/失败/跳过）
// 走 force，保证终态立刻可见。行已移除或块已关闭时静默。
func (r *Row) update(force bool, fn func()) {
	m := r.mp
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || r.removed {
		return
	}
	fn()
	m.drawLocked(force)
}

// terminal 是否已到终态（完成/失败/跳过），终态不再接受更新。
func (r *Row) terminal() bool {
	return r.state == RowDone || r.state == RowFailed || r.state == RowSkipped
}

// startLocked 置为进行中并记录开始时间，持锁调用。
func (r *Row) startLocked() {
	if r.state != RowPending {
		return
	}
	r.state = RowRunning
	r.begin = time.Now()
}

// elapsed 已用时长：终态取结束时间，进行中取当前。
func (r *Row) elapsed() time.Duration {
	if !r.end.IsZero() {
		return r.end.Sub(r.begin)
	}
	return time.Since(r.begin)
}

// renderLinesLocked 生成当前帧各行文本，持锁调用。
func (m *MultiProgress) renderLinesLocked() []string {
	if !m.enabled || (len(m.rows) == 0 && m.footer == "") {
		return nil
	}
	titleW := m.titleWidthLocked()
	spin := m.nextFrameLocked()
	lines := make([]string, 0, len(m.rows)+1)
	for i, r := range m.rows {
		lines = append(lines, m.fitLocked(r.render(i, len(m.rows), titleW, m.barWidth, spin)))
	}
	if m.footer != "" {
		lines = append(lines, m.fitLocked(m.footer))
	}
	return lines
}

// titleWidthLocked 标题列宽度：配置优先，否则按最长标题（上限 multiMaxTitleWidth）。
func (m *MultiProgress) titleWidthLocked() int {
	if m.titleW > 0 {
		return m.titleW
	}
	w := 0
	for _, r := range m.rows {
		w = max(w, displayWidth(r.title))
	}
	return min(w, multiMaxTitleWidth)
}

// fitLocked 按终端宽度截断整行（留 1 列避免自动换行破坏光标定位）；宽度未知时原样返回。
func (m *MultiProgress) fitLocked(line string) string {
	if m.width <= 1 {
		return line
	}
	return truncateWidth(line, m.width-1)
}

// nextFrameLocked 当前转轮帧并前进一格，持锁调用。
func (m *MultiProgress) nextFrameLocked() string {
	f := spinnerFrames[m.spinIndex%len(spinnerFrames)]
	m.spinIndex++
	return string(f)
}

// drawLocked 重绘整个块；force=false 时受节流限制——被节流吞掉的更新置 dirty 标记，
// 由转轮 tick 在下个节拍补画（minGap 只为压帧率，不丢状态）。持锁调用。
// 手动重绘模式下本函数不写屏（只维护 dirty），写屏统一由 paintLocked 的显式调用方
// （Flush/Printf/Finish）触发——这样调用方才能在外部输出期间让块保持擦除状态。
func (m *MultiProgress) drawLocked(force bool) {
	if !m.enabled || m.closed {
		return
	}
	if !force && time.Since(m.lastDraw) < m.minGap {
		m.dirty = true
		return
	}
	m.dirty = false
	// 终端宽度每次重绘都重新读取：窗口缩窄后按旧宽度截断会让行实际折行，
	// 逻辑行数与物理行数不等，光标上移随即失同步
	if w := m.currentWidthLocked(); w != m.width {
		m.width = w
	}
	if m.manual {
		m.dirty = true // 状态已变，等调用方 Flush
		return
	}
	m.paintCurrentLocked()
}

// paintCurrentLocked 渲染当前帧并写到屏幕（无行时擦块），持锁调用。
func (m *MultiProgress) paintCurrentLocked() {
	lines := m.renderLinesLocked()
	if len(lines) == 0 {
		m.eraseBlockLocked()
		return
	}
	m.lastDraw = time.Now()
	m.hideCursorLocked()
	m.startSpinLocked()
	m.paintLocked(lines)
}

// paintLocked 把 lines 覆盖写到块区域，多退少补；持锁调用。
func (m *MultiProgress) paintLocked(lines []string) {
	if m.drawn == 0 {
		for i, l := range lines {
			if i > 0 {
				_, _ = fmt.Fprint(m.w, "\n")
			}
			_, _ = fmt.Fprint(m.w, "\r\x1b[2K", l)
		}
		m.drawn = len(lines)
		return
	}
	if m.drawn > 1 {
		_, _ = fmt.Fprintf(m.w, "\x1b[%dA", m.drawn-1)
	}
	total := max(m.drawn, len(lines))
	for i := 0; i < total; i++ {
		var l string
		if i < len(lines) {
			l = lines[i]
		}
		_, _ = fmt.Fprint(m.w, "\r\x1b[2K", l)
		if i < total-1 {
			_, _ = fmt.Fprint(m.w, "\n")
		}
	}
	// 行数变少时上移，让光标停在当前最后一行（块外残行已清空）
	if total > len(lines) {
		_, _ = fmt.Fprintf(m.w, "\x1b[%dA", total-len(lines))
	}
	m.drawn = len(lines)
}

// eraseBlockLocked 擦除块并把光标移回块首行，持锁调用。
func (m *MultiProgress) eraseBlockLocked() {
	if !m.enabled || m.drawn == 0 {
		return
	}
	if m.drawn > 1 {
		_, _ = fmt.Fprintf(m.w, "\x1b[%dA", m.drawn-1)
	}
	for i := 0; i < m.drawn; i++ {
		_, _ = fmt.Fprint(m.w, "\r\x1b[2K")
		if i < m.drawn-1 {
			_, _ = fmt.Fprint(m.w, "\n")
		}
	}
	if m.drawn > 1 {
		_, _ = fmt.Fprintf(m.w, "\x1b[%dA", m.drawn-1)
	}
	m.drawn = 0
}

// hideCursorLocked 隐藏光标（转轮期间），持锁调用。
func (m *MultiProgress) hideCursorLocked() {
	if m.cursorHide {
		return
	}
	_, _ = fmt.Fprint(m.w, "\x1b[?25l")
	m.cursorHide = true
}

// showCursorLocked 恢复光标，持锁调用。
func (m *MultiProgress) showCursorLocked() {
	if !m.enabled || !m.cursorHide {
		return
	}
	_, _ = fmt.Fprint(m.w, "\x1b[?25h")
	m.cursorHide = false
}

// startSpinLocked 启动转轮 goroutine（已在跑或手动重绘模式则忽略），持锁调用。
func (m *MultiProgress) startSpinLocked() {
	if m.spinning || m.manual {
		return
	}
	m.spinning = true
	m.spinDone = make(chan struct{})
	m.spinWG.Go(m.spin)
}

// stopSpinLocked 通知转轮退出；等待由调用方在解锁后 spinWG.Wait() 完成（避免持锁等待死锁）。
func (m *MultiProgress) stopSpinLocked() {
	if !m.spinning {
		return
	}
	m.spinning = false
	close(m.spinDone)
}

// spin 按节拍重绘；退出信号只结束循环，清行/光标由持锁调用方完成。
func (m *MultiProgress) spin() {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		select {
		case <-m.spinDone:
			return
		case <-ticker.C:
			m.mu.Lock()
			if m.spinning {
				// dirty：节流窗口内有过被吞的更新，到点补画
				m.drawLocked(m.dirty)
			}
			m.mu.Unlock()
		}
	}
}

// render 单行文本。
func (r *Row) render(idx, count, titleW, barW int, spin string) string {
	var b strings.Builder
	if r.mp.showIdx {
		fmt.Fprintf(&b, "[%d/%d] ", idx+1, count)
	}
	b.WriteString(padWidth(truncateWidth(sanitizeText(r.title), titleW), titleW))
	b.WriteString("  ")
	b.WriteString(r.detail(barW, spin))
	b.WriteString(noteSuffix(sanitizeText(r.note)))
	return b.String()
}

// detail 状态与进度部分。
func (r *Row) detail(barW int, spin string) string {
	switch r.state {
	case RowPending:
		return "等待中"
	case RowDone:
		if r.total > 0 {
			return fmt.Sprintf("%s %d/%d  100%%  完成  用时 %s",
				renderBarWidth(r.done, r.total, barW), r.done, r.total, formatElapsed(r.elapsed()))
		}
		return fmt.Sprintf("%d 条  完成  用时 %s", r.done, formatElapsed(r.elapsed()))
	case RowFailed:
		return "失败" + reasonSuffix(r.message)
	case RowSkipped:
		return "跳过" + reasonSuffix(r.message)
	default:
		return r.progressPart(barW, spin) + "  已用 " + formatElapsed(r.elapsed())
	}
}

// progressPart 进行中的进度片段：已知总数走进度条 + 百分比，未知走转轮 + 条数。
func (r *Row) progressPart(barW int, spin string) string {
	if r.total > 0 {
		done := min(r.done, r.total)
		return fmt.Sprintf("%s %d/%d  %d%%", renderBarWidth(r.done, r.total, barW), done, r.total, done*100/r.total)
	}
	return fmt.Sprintf("%s %d 条", spin, r.done)
}

// reasonSuffix 失败/跳过原因后缀（"：原因"），空原因为空串。
func reasonSuffix(msg string) string {
	if msg == "" {
		return ""
	}
	return "：" + sanitizeText(msg)
}

// sanitizeText 把换行/制表/其他 C0 控制符替换为空格：
// 这些字符会打乱块的行数与光标定位，渲染前必须清洗。
func sanitizeText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// currentWidthLocked 当前终端列数（经 widthFn 注入，便于测试模拟窗口缩放），持锁调用。
func (m *MultiProgress) currentWidthLocked() int {
	if m.widthFn != nil {
		return m.widthFn(m.w)
	}
	return terminalWidth(m.w)
}

// terminalWidth 终端列数；w 非 *os.File 或取不到尺寸时返回 0。
func terminalWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if !ok {
		return 0
	}
	width, _, err := term.GetSize(int(f.Fd()))
	if err != nil || width <= 0 {
		return 0
	}
	return width
}
