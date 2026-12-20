package timekit

import (
	"time"
)

func Sleep(millisecond int64) {
	time.Sleep(time.Duration(millisecond) * time.Millisecond)
}

// TrimDayStart 修整为当日开始时间
func TrimDayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// StartOfDay 返回 t 所在自然日的零点，时区取全局配置 timekit.GetLocation()。
// 与 TrimDayStart 的区别：后者沿用 t 自身时区，本函数适用于「按业务时区算日界」。
func StartOfDay(t time.Time) time.Time {
	loc := GetLocation()
	if loc == nil {
		loc = time.Local
	}
	t = t.In(loc)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
}

// StartOfDayTs 时间戳（秒）所在自然日零点，时区同 StartOfDay。
func StartOfDayTs(ts int64) int64 {
	return StartOfDay(time.Unix(ts, 0)).Unix()
}

// WeekStart 返回 t 所在周（周一起算）的周一零点，时区同 StartOfDay。
// offsetWeeks 为周偏移：0 本周、-1 上周、1 下周。
func WeekStart(t time.Time, offsetWeeks int) time.Time {
	start := StartOfDay(t)
	wd := int(start.Weekday())
	if wd == 0 { // 周日归入本周第 7 天，周一才是周首
		wd = 7
	}
	return start.AddDate(0, 0, -(wd-1)+offsetWeeks*7)
}

// NextWeekday 返回 t 当日或之后最近的一次 wd 零点（复刻 PHP strtotime("monday")
// 的「含当天」语义），时区同 StartOfDay。
func NextWeekday(t time.Time, wd time.Weekday) time.Time {
	start := StartOfDay(t)
	delta := (int(wd) - int(start.Weekday()) + 7) % 7
	return start.AddDate(0, 0, delta)
}

// TrimMonthStart 修整为当月开始时间
func TrimMonthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

// TrimDayNext 修整为下一日开始时间
func TrimDayNext(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
}

// TrimMonthNext 修整为下月开始时间
func TrimMonthNext(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
}

// CountDaysInMonth 计算一个月的最大天数
func CountDaysInMonth(year int, month time.Month) (days int) {
	if month != time.February {
		if month == time.April || month == time.June || month == time.September || month == time.November {
			return 30
		} else {
			return 31
		}
	} else {
		if ((year%4) == 0 && (year%100) != 0) || (year%400) == 0 {
			return 29
		} else {
			return 28
		}
	}
}

// MonthInterval 相差月份数, 不算day
func MonthInterval(t1 time.Time, t2 time.Time) int {
	yearInterval := t1.Year() - t2.Year()
	if yearInterval > 0 {
		monthInterval := int(t1.Month()) - int(t2.Month())
		return yearInterval*12 + monthInterval
	} else {
		yearInterval = 0 - yearInterval
		monthInterval := int(t2.Month()) - int(t1.Month())
		return yearInterval*12 + monthInterval
	}
}
