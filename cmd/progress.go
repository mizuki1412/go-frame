package cmd

import (
	"fmt"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/mizuki1412/go-frame/pkg/library/cmdkit"
	"github.com/spf13/cobra"
)

// ProgressDemoCMD 多行进度条演示：每行一个任务（标题 + 进度条 + 状态 + 标注），
// 覆盖运行中动态增行、未知总数转轮、失败/跳过、日志穿插与底部汇总。
func ProgressDemoCMD() *cobra.Command {
	var (
		rows int
		tick time.Duration
	)
	cmd := &cobra.Command{
		Use:   "progress-demo",
		Short: "多行进度条演示（cmdkit.MultiProgress）",
		Long: `多行进度条演示。

每行 = 一个任务：标题 | 进度条 | done/total | 百分比 | 已用时间 | 标注。
演示要点：
  - 已知总数：进度条 + 百分比
  - 未知总数：转轮 + 累计条数（不设 total，扫完再 SetTotal 升级为进度条）
  - 运行中动态增行（AddRow 随时追加）
  - 失败 / 跳过终态（Fail/Skip 附原因）
  - 日志穿插（Printf：擦除进度块 → 打印 → 重绘）
  - 底部汇总（Footer）
  - 非终端（重定向）自动静默；CMDKIT_PROGRESS=1 可强制渲染`,
		Run: func(cmd *cobra.Command, args []string) {
			runProgressDemo(rows, tick)
		},
	}
	cmd.Flags().IntVar(&rows, "rows", 4, "初始任务行数")
	cmd.Flags().DurationVar(&tick, "tick", 60*time.Millisecond, "单步模拟耗时")
	return cmd
}

// runProgressDemo 演示主流程：并发跑若干模拟任务，主协程负责日志与动态增行。
func runProgressDemo(rowCount int, tick time.Duration) {
	rowCount = max(rowCount, 1)
	// 进度写 stdout，日志/告警仍走 stderr，两者不互相覆盖
	m := cmdkit.NewMultiProgress(os.Stdout, cmdkit.MultiConfig{BarWidth: 24, ShowIndex: true})
	defer m.Close()
	if !m.Enabled() {
		fmt.Fprintln(os.Stderr, "[提示] 当前输出不是终端，进度已静默；需要强制渲染请设置 CMDKIT_PROGRESS=1")
	}

	// 行数与完成数由同一把锁维护，汇总行才有正确的分母
	var (
		statMu   sync.Mutex
		finished int
		total    int
	)
	addRow := func(title string, n int64) *cmdkit.Row {
		statMu.Lock()
		total++
		statMu.Unlock()
		return m.AddRow(title, n)
	}
	markDone := func() {
		statMu.Lock()
		finished++
		f, t := finished, total
		statMu.Unlock()
		m.Footer(fmt.Sprintf("汇总：%d/%d 行已结束", f, t))
	}

	// 第一行：未知总数的扫描任务（转轮 + 累计条数），扫完才知道总数
	scan := addRow("扫描目录", 0)
	// 其余行：已知总数的分片任务
	type task struct {
		row  *cmdkit.Row
		step int64
	}
	tasks := make([]task, 0, rowCount)
	for i := range rowCount {
		total := int64(20 + rand.IntN(40))
		tasks = append(tasks, task{
			row:  addRow(fmt.Sprintf("处理数据分片 #%d（中文标题对齐）", i+1), total),
			step: total,
		})
	}

	var wg sync.WaitGroup

	// 扫描行：边扫边报条数，结束后 SetTotal 把转轮升级为满进度条
	wg.Go(func() {
		var scanned int64
		for scanned < 120 {
			time.Sleep(tick)
			scanned += int64(3 + rand.IntN(6))
			scan.Set(scanned)
		}
		scan.SetTotal(scanned)
		scan.Note("复用 8 个")
		scan.Done()
		markDone()
	})

	// 分片任务：部分行人为失败 / 跳过，演示终态渲染
	for i, t := range tasks {
		wg.Go(func() {
			for done := int64(0); done < t.step; {
				time.Sleep(tick)
				n := min(int64(2), t.step-done)
				done += n
				t.row.Add(n)
			}
			switch i {
			case 1:
				t.row.Fail("校验和不一致")
			case 2:
				t.row.Skip("上游未提供")
			default:
				t.row.Done()
			}
			markDone()
		})
	}

	// 主协程：日志穿插 + 运行中动态增行
	time.Sleep(tick * 5)
	m.Printf("[info] 已连接数据源，开始处理 %d 个分片", len(tasks))
	time.Sleep(tick * 5)
	late := addRow("补充任务（运行中动态增行）", 12)
	for n := int64(0); n < 12; n += 2 {
		time.Sleep(tick)
		late.Add(2)
	}
	late.Done()
	markDone()
	m.Printf("[warn] 分片 #2 校验失败，已记录待重试")
	wg.Wait()

	m.Finish()
	fmt.Fprintln(os.Stderr, "演示结束")
}
