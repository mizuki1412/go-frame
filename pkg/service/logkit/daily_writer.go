package logkit

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/mizuki1412/go-frame/pkg/library/timekit"
)

// dailyWriter 按日轮转的追加行写入器（仅由单个 goroutine 或外层加锁后调用，非并发安全）：
//   - 每天一个文件：<dir>/<YYYY-MM-DD>.log；prefix 非空时为 <dir>/<prefix>-<YYYY-MM-DD>.log
//     （category 日志用空 prefix；主日志用 logger.name 作 prefix。当日重启续写同一文件）
//   - 单文件超过 maxBytes 时按序号拆分：<日期>.1.log、<日期>.2.log …（无序号为第 0 个分片）
//   - maxRemainDays>0 时，每次跨日清理保留 N 天（含当天）以前的同前缀日期文件
type dailyWriter struct {
	dir           string
	prefix        string // 文件名前缀（空=直接用日期作文件名）；非空时文件名为 <prefix>-<日期>.log
	maxBytes      int64
	maxRemainDays int
	loc           *time.Location
	now           func() time.Time // 便于测试注入时钟

	day        string   // 当前打开文件对应的日期（YYYY-MM-DD）
	part       int      // 当前拆分序号（0 起）
	file       *os.File // 当前写入文件；nil 表示未打开
	size       int64    // 当前文件已有字节数
	cleanedDay string   // 最近一次清理过期文件所依据的日期
}

// newDailyWriter 创建分类日志写入器（文件名为 <YYYY-MM-DD>.log）并确保目录存在
func newDailyWriter(dir string, maxBytes int64, maxRemainDays int) (*dailyWriter, error) {
	return newNamedDailyWriter(dir, "", maxBytes, maxRemainDays)
}

// newNamedDailyWriter 创建带文件名前缀的按日写入器（文件名为 <prefix>-<YYYY-MM-DD>.log）；
// prefix 为空时等价于 newDailyWriter。主日志传 logger.name。
func newNamedDailyWriter(dir, prefix string, maxBytes int64, maxRemainDays int) (*dailyWriter, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	loc := timekit.GetLocation()
	if loc == nil {
		loc = time.Local
	}
	return &dailyWriter{
		dir:           dir,
		prefix:        prefix,
		maxBytes:      maxBytes,
		maxRemainDays: maxRemainDays,
		loc:           loc,
		now:           time.Now,
	}, nil
}

// fileName 日期+分片序号的文件名：无前缀时 <day>.log / <day>.<n>.log；
// 有前缀时 <prefix>-<day>.log / <prefix>-<day>.<n>.log（n>0）
func (w *dailyWriter) fileName(day string, part int) string {
	base := day
	if w.prefix != "" {
		base = w.prefix + "-" + day
	}
	if part == 0 {
		return base + ".log"
	}
	return fmt.Sprintf("%s.%d.log", base, part)
}

// writeLine 追加一行（自动补换行），按需切换日期文件 / 拆分新文件
func (w *dailyWriter) writeLine(line []byte) error {
	day := w.now().In(w.loc).Format("2006-01-02")
	if day != w.day || w.file == nil {
		if err := w.rotateDay(day); err != nil {
			return err
		}
	}
	// 单行本身超过上限时允许超限写入当前文件（一条记录不可拆），下一条再换新文件
	if w.maxBytes > 0 && w.size > 0 && w.size+int64(len(line))+1 > w.maxBytes {
		if err := w.rotatePart(); err != nil {
			return err
		}
	}
	n, err := w.file.Write(append(line, '\n'))
	if err != nil {
		return err
	}
	w.size += int64(n)
	return nil
}

// rotateDay 关闭旧文件并打开指定日期文件：已有当日分片时续写最后一个分片
func (w *dailyWriter) rotateDay(day string) error {
	w.closeFile()
	w.day = day
	w.part = 0
	w.size = 0
	parts, err := w.existingParts(day)
	if err == nil && len(parts) > 0 {
		maxPart := -1
		for p := range parts {
			if p > maxPart {
				maxPart = p
			}
		}
		w.part = maxPart
		w.size = parts[maxPart]
	}
	if err := w.openPart(w.part); err != nil {
		return err
	}
	if w.maxRemainDays > 0 && w.cleanedDay != day {
		w.cleanup(day)
		w.cleanedDay = day
	}
	return nil
}

// rotatePart 切到下一个拆分序号文件
func (w *dailyWriter) rotatePart() error {
	w.closeFile()
	w.part++
	w.size = 0
	return w.openPart(w.part)
}

// openPart 以追加方式打开指定日期+分片文件（不存在则创建）
func (w *dailyWriter) openPart(part int) error {
	path := filepath.Join(w.dir, w.fileName(w.day, part))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
	}
	w.file = f
	return nil
}

func (w *dailyWriter) closeFile() {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
}

// close 关闭当前文件（写入器退出时调用）
func (w *dailyWriter) close() error {
	var err error
	if w.file != nil {
		err = w.file.Close()
		w.file = nil
	}
	return err
}

// existingParts 扫描目录，返回指定日期已有的分片及其大小（part → bytes）
func (w *dailyWriter) existingParts(day string) (map[int]int64, error) {
	base := regexp.QuoteMeta(day)
	if w.prefix != "" {
		base = regexp.QuoteMeta(w.prefix) + `-` + base
	}
	re := regexp.MustCompile(`^` + base + `(?:\.(\d+))?\.log$`)
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return nil, err
	}
	parts := make(map[int]int64)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		part := 0
		if m[1] != "" {
			if _, err := fmt.Sscanf(m[1], "%d", &part); err != nil {
				continue
			}
		}
		var size int64
		if fi, err := e.Info(); err == nil {
			size = fi.Size()
		}
		parts[part] = size
	}
	return parts, nil
}

// cleanup 清理超过 maxRemainDays 天（含当天共保留 N 天）的日期文件；只删除匹配本写入器
// 前缀（prefix）的日期文件，失败静默忽略
func (w *dailyWriter) cleanup(today string) {
	t, err := time.ParseInLocation("2006-01-02", today, w.loc)
	if err != nil || w.maxRemainDays <= 0 {
		return
	}
	keepFrom := t.AddDate(0, 0, -(w.maxRemainDays - 1))
	re := regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:\.\d+)?\.log$`)
	if w.prefix != "" {
		re = regexp.MustCompile(`^` + regexp.QuoteMeta(w.prefix) + `-(\d{4}-\d{2}-\d{2})(?:\.\d+)?\.log$`)
	}
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		d, err := time.ParseInLocation("2006-01-02", m[1], w.loc)
		if err != nil || !d.Before(keepFrom) {
			continue
		}
		_ = os.Remove(filepath.Join(w.dir, e.Name()))
	}
}
