// Package migratekit 数据库初始化脚本执行助手：SQL 脚本语句切分 + 逐句执行 + 容错。
package migratekit

import (
	"database/sql"
	"errors"
	"os"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// Options 控制脚本执行行为。零值可用：不容忍任何错误，错误交给 OnError。
type Options struct {
	// TolerateCodes 视为「已达成目标状态」而静默跳过的 MySQL 错误码
	// （如 1061 索引已存在、1091 列已不存在）。
	TolerateCodes []uint16
	// OnError 非容忍错误的回调（stmt, err）；nil 时忽略该错误并继续执行后续语句。
	OnError func(stmt string, err error)
}

// Result 执行结果计数。
type Result struct {
	Executed int // 成功执行的语句数
	Skipped  int // 命中 TolerateCodes 跳过的语句数
	Failed   int // 失败（已回调 OnError）的语句数
}

// ExecScript 按语句切分并逐句执行 script。单条失败不中断（与初始化脚本的幂等重跑口径一致）。
func ExecScript(db *sql.DB, script string, opt Options) Result {
	var res Result
	for _, stmt := range SplitSQL(script) {
		if _, err := db.Exec(stmt); err != nil {
			if isTolerated(err, opt.TolerateCodes) {
				res.Skipped++
				continue
			}
			res.Failed++
			if opt.OnError != nil {
				opt.OnError(stmt, err)
			}
			continue
		}
		res.Executed++
	}
	return res
}

// ExecFile 读取 path 并执行其中的 SQL 脚本。
func ExecFile(db *sql.DB, path string, opt Options) (Result, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	return ExecScript(db, string(b), opt), nil
}

func isTolerated(err error, codes []uint16) bool {
	var me *mysql.MySQLError
	if !errors.As(err, &me) {
		return false
	}
	for _, c := range codes {
		if me.Number == c {
			return true
		}
	}
	return false
}

// SplitSQL 把脚本切成单条语句：跳过 -- 注释与空白（本仓库脚本仅含 -- 注释）；
// '...'、"..."、`...` 内的分号与注释符不参与切分，字典种子文案含分号不受影响。
func SplitSQL(script string) []string {
	var (
		out   []string
		sb    strings.Builder
		inStr byte
	)
	for i := 0; i < len(script); i++ {
		c := script[i]
		if inStr == 0 {
			if c == '-' && i+1 < len(script) && script[i+1] == '-' { // 行注释，跳至行尾
				for i < len(script) && script[i] != '\n' {
					i++
				}
				sb.WriteByte(' ') // 注释吞掉的换行以空格补位，避免相邻 token 粘连
				continue
			}
			switch c {
			case '\'', '"', '`':
				inStr = c
			case ';':
				if s := strings.TrimSpace(sb.String()); s != "" {
					out = append(out, s)
				}
				sb.Reset()
				continue
			}
			sb.WriteByte(c)
			continue
		}
		sb.WriteByte(c)
		if c == '\\' && inStr != '`' && i+1 < len(script) { // 字符串内反斜杠转义；反引号标识符不转义
			i++
			sb.WriteByte(script[i])
			continue
		}
		if c == inStr {
			// 引号闭合；'' / "" 连写为转义引号，仍在字符串内（反引号无连写转义）
			if i+1 < len(script) && script[i+1] == c && inStr != '`' {
				i++
				sb.WriteByte(script[i])
				continue
			}
			inStr = 0
		}
	}
	if s := strings.TrimSpace(sb.String()); s != "" {
		out = append(out, s)
	}
	return out
}
