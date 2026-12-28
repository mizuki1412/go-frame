package logkit

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mizuki1412/go-frame/pkg/library/timekit"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
)

// CategoryAIChat AI 交互日志的分类目录名（<日志目录>/ai-chat/<日期>.log）
const CategoryAIChat = "ai-chat"

// dailyQueueSize 每个分类异步写入队列的容量：突发时缓冲，满了直接丢弃日志（不阻塞调用方）
const dailyQueueSize = 256

// DailyLog 通用「按日分类日志」存储：<logkit 日志目录>/<category>/<YYYY-MM-DD>.log。
//
// 每行一条记录：Append 把值序列化为一行 JSON，AppendLine 追加调用方给定的原始行（如已序列化的 JSON）。
// 复用 logkit 配置：logger.path（日志目录，未配置则不启用）、logger.max-size（单文件上限 MB，
// 超出拆为 <日期>.1.log、<日期>.2.log…，单行本身超限时允许该行超限写入）、logger.max-remain
// （保留天数，含当天；0 不清理）。写入经内存队列异步落盘，队列满丢弃并计数，不阻塞调用方。
// 同一 category 全进程共享一个句柄/队列（Daily 返回同一实例）；同一日志目录假设只有一个写进程。
type DailyLog struct {
	category string
	mu       sync.Mutex
	sink     *dailySink
	inited   bool
	closed   bool
}

var dailyLogs sync.Map // category -> *DailyLog

var categoryRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Daily 获取指定分类的按日日志存储（全进程单例，首次使用时按配置初始化）。
// category 为单级目录名（字母/数字/._- 组成），如 "ai-chat"；非法分类名属编程错误，直接 panic。
func Daily(category string) *DailyLog {
	if !categoryRe.MatchString(category) {
		panic("logkit: 非法日志分类名: " + category)
	}
	if v, ok := dailyLogs.Load(category); ok {
		return v.(*DailyLog)
	}
	v, _ := dailyLogs.LoadOrStore(category, &DailyLog{category: category})
	return v.(*DailyLog)
}

func (d *DailyLog) getSink() *dailySink {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	if !d.inited {
		d.inited = true
		d.sink = openDailySink(d.category)
	}
	return d.sink
}

// Enabled 该分类日志是否启用（配置了 logger.path 且未 Close）
func (d *DailyLog) Enabled() bool {
	return d.getSink() != nil
}

// Append 把 v 序列化为一行 JSON 并提交异步写入；v 在调用返回后不应再被修改（异步序列化）。
// 未启用/序列化失败/队列满时静默丢弃（队列满经 logkit.Error 提示），不阻塞调用方。
func (d *DailyLog) Append(v any) {
	s := d.getSink()
	if s == nil {
		return
	}
	s.enqueue(dailyItem{val: v}) // JSON 序列化在写盘 goroutine 内完成，不占调用方耗时
}

// AppendLine 追加一行原始内容（不带换行；末尾换行会被去掉）。未启用/队列满时静默丢弃。
func (d *DailyLog) AppendLine(line []byte) {
	s := d.getSink()
	if s == nil {
		return
	}
	line = bytes.TrimRight(line, "\r\n")
	s.enqueue(dailyItem{line: append([]byte(nil), line...)})
}

// Flush 等待当前队列中已提交的记录全部落盘（测试与进程优雅退出用）；最多等 5 秒。
func (d *DailyLog) Flush() {
	s := d.getSink()
	if s == nil {
		return
	}
	done := make(chan struct{})
	select {
	case s.q <- dailyItem{done: done}:
	case <-time.After(5 * time.Second):
		return
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// Close 把已入队的记录落盘并关闭当前文件（进程优雅退出/测试用）；Close 后该分类不再写入。
func (d *DailyLog) Close() {
	d.mu.Lock()
	s := d.sink
	d.sink = nil
	d.closed = true
	d.inited = true
	d.mu.Unlock()
	if s != nil {
		s.shutdown()
	}
}

// --- 分类写入 sink（队列 + 写盘 goroutine） ---

type dailyItem struct {
	val  any
	line []byte
	done chan struct{} // 非 nil 表示 Flush 屏障：此前已入队的记录都已落盘
}

type dailySink struct {
	category  string
	q         chan dailyItem
	w         *dailyWriter
	dropped   atomic.Int64
	stop      chan struct{} // Close 信号：排空队列后关闭文件退出
	done      chan struct{} // loop 退出完成
	closeOnce sync.Once
}

// openDailySink 按配置创建分类 sink：未配置 logger.path（未开启文件日志）时返回 nil
func openDailySink(category string) *dailySink {
	if !configkit.Exist(LogPath) {
		return nil
	}
	maxSizeMB := configkit.GetInt(LogMaxSize, 20)
	if maxSizeMB <= 0 {
		maxSizeMB = 20
	}
	w, err := newDailyWriter(filepath.Join(Dir(), category),
		int64(maxSizeMB)*1024*1024, configkit.GetInt(LogMaxRemain, 0))
	if err != nil {
		Error("[daily] 初始化分类日志目录失败，已关闭", "category", category, "err", err.Error())
		return nil
	}
	s := &dailySink{
		category: category,
		q:        make(chan dailyItem, dailyQueueSize),
		w:        w,
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go s.loop()
	return s
}

func (s *dailySink) enqueue(it dailyItem) {
	select {
	case s.q <- it:
		if n := s.dropped.Swap(0); n > 0 {
			Info("[daily] 队列恢复，此前丢弃分类日志", "category", s.category, "dropped", n)
		}
	default:
		if n := s.dropped.Add(1); n == 1 || n%100 == 0 {
			Error("[daily] 写入队列已满，丢弃分类日志", "category", s.category, "dropped", n)
		}
	}
}

func (s *dailySink) loop() {
	defer close(s.done)
	defer func() { _ = s.w.close() }()
	for {
		select {
		case it := <-s.q:
			s.handle(it)
		case <-s.stop:
			// Close：排空已入队记录后退出（通道不关闭，避免并发 Append 向已关闭通道发送）
			for {
				select {
				case it := <-s.q:
					s.handle(it)
				default:
					return
				}
			}
		}
	}
}

func (s *dailySink) handle(it dailyItem) {
	if it.done != nil {
		close(it.done)
		return
	}
	line := it.line
	if line == nil {
		b, err := json.Marshal(it.val)
		if err != nil {
			Error("[daily] 序列化分类日志失败", "category", s.category, "err", err.Error())
			return
		}
		line = b
	}
	if err := s.w.writeLine(line); err != nil {
		Error("[daily] 写入分类日志失败", "category", s.category, "dir", s.w.dir, "err", err.Error())
	}
}

// shutdown 排空队列并关闭文件（幂等）
func (s *dailySink) shutdown() {
	s.closeOnce.Do(func() {
		close(s.stop)
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
		}
	})
}

var (
	locOnce sync.Once
	loc     *time.Location
)

// logLocation 返回项目时区（time.location），未配置或加载失败回退系统本地时区
func logLocation() *time.Location {
	locOnce.Do(func() {
		loc = timekit.GetLocation()
		if loc == nil {
			loc = time.Local
		}
	})
	return loc
}
