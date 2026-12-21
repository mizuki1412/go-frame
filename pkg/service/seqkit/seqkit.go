// Package seqkit 通用序列号分配：按 group_tag 行级锁自增（要求 group_tag 唯一索引）。
package seqkit

import (
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/library/cryptokit"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

const tableDDL = "CREATE TABLE IF NOT EXISTS `sequence_generator` (" +
	"`id` varchar(100) NOT NULL COMMENT '标识'," +
	"`name` varchar(200) DEFAULT NULL COMMENT '名称'," +
	"`group_tag` varchar(200) DEFAULT NULL COMMENT '分组标记'," +
	"`current_value` bigint DEFAULT NULL COMMENT '当前值'," +
	"`create_time` datetime DEFAULT NULL COMMENT '建立时间'," +
	"`update_time` datetime DEFAULT NULL COMMENT '更新时间'," +
	"PRIMARY KEY (`id`)" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='序列'"

const indexDDL = "CREATE UNIQUE INDEX `uk_sequence_group_tag` ON `sequence_generator` (`group_tag`)"

// EnsureTable 建序列号表（幂等）：表不存在则建，唯一索引已存在（1061）则跳过。
func EnsureTable(ds ...*sqlkit.DataSource) {
	d := sqlkit.DefaultDataSource()
	if len(ds) > 0 {
		d = ds[0]
	}
	d.Exec(tableDDL, nil)
	if _, err := d.DBPool.Exec(indexDDL); err != nil {
		var me *mysql.MySQLError
		if !errors.As(err, &me) || me.Number != 1061 {
			panic(exception.New("创建序列号索引失败: " + err.Error()))
		}
	}
}

// Next 按分组自增并返回新值。行级锁（FOR UPDATE）保证并发安全；首次分配插入 current_value=step。
func Next(groupTag string, step int64) int64 {
	if groupTag == "" {
		panic(exception.New("group_tag不能为空"))
	}
	if step <= 0 {
		step = 1
	}
	ds := sqlkit.DefaultDataSource()
	tx := ds.BeginTX()
	defer tx.Rollback()
	// 行级锁读，无行则插入
	row := tx.QueryRow("SELECT `current_value` FROM `sequence_generator` WHERE `group_tag`=? FOR UPDATE", groupTag)
	var cur int64
	err := row.Scan(&cur)
	if err != nil {
		// 首次分配
		if _, e := tx.Exec(
			"INSERT INTO `sequence_generator` (`id`,`name`,`group_tag`,`current_value`,`create_time`,`update_time`) VALUES (?,?,?,?,NOW(),NOW())",
			cryptokit.UUID32(), groupTag, groupTag, step); e != nil {
			panic(exception.New("分配序列号失败: " + e.Error()))
		}
		if e := tx.Commit(); e != nil {
			panic(exception.New("分配序列号失败: " + e.Error()))
		}
		return step
	}
	next := cur + step
	if _, e := tx.Exec("UPDATE `sequence_generator` SET `current_value`=?, `update_time`=NOW() WHERE `group_tag`=?", next, groupTag); e != nil {
		panic(exception.New("分配序列号失败: " + e.Error()))
	}
	if e := tx.Commit(); e != nil {
		panic(exception.New("分配序列号失败: " + e.Error()))
	}
	return next
}

// Current 读当前值（不消费）。
func Current(groupTag string) int64 {
	ds := sqlkit.DefaultDataSource()
	var cur int64
	_ = ds.DBPool.Get(&cur, "SELECT `current_value` FROM `sequence_generator` WHERE `group_tag`=?", groupTag)
	return cur
}

// Daily 取当日流水业务编号：yymmdd + 当日流水（宽度 digits，超宽自然扩位）。
func Daily(tag string, digits int) string {
	return DailyAt(tag, digits, time.Now())
}

// DailyAt 同 Daily，指定时间（日界按传入时间的时区）。
func DailyAt(tag string, digits int, t time.Time) string {
	return dailyCode(t, digits, Next(dailyBucket(tag, t), 1))
}

func dailyBucket(tag string, t time.Time) string {
	return tag + ":" + t.Format("20060102")
}

func dailyCode(t time.Time, digits int, seq int64) string {
	return t.Format("060102") + fmt.Sprintf("%0*d", digits, seq)
}
