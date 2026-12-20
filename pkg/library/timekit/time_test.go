package timekit

import (
	"testing"
	"time"
)

// 固定日历：2026-12-16 为周三，2026-12-20 为周日。
func at(y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, GetLocation())
}

func TestStartOfDay(t *testing.T) {
	got := StartOfDay(at(2026, 12, 16, 23, 59))
	want := time.Date(2026, 12, 16, 0, 0, 0, 0, GetLocation())
	if !got.Equal(want) {
		t.Fatalf("StartOfDay = %v, want %v", got, want)
	}
}

func TestStartOfDayTs(t *testing.T) {
	ts := at(2026, 12, 16, 9, 30).Unix()
	got := StartOfDayTs(ts)
	want := time.Date(2026, 12, 16, 0, 0, 0, 0, GetLocation()).Unix()
	if got != want {
		t.Fatalf("StartOfDayTs = %d, want %d", got, want)
	}
}

func TestWeekStart(t *testing.T) {
	// 周三 → 本周一
	got := WeekStart(at(2026, 12, 16, 15, 0), 0)
	want := time.Date(2026, 12, 14, 0, 0, 0, 0, GetLocation())
	if !got.Equal(want) {
		t.Fatalf("WeekStart(周三,0) = %v, want %v", got, want)
	}
	// 周日也归入本周（周一为周首）
	got = WeekStart(at(2026, 12, 20, 9, 0), 0)
	if !got.Equal(want) {
		t.Fatalf("WeekStart(周日,0) = %v, want %v", got, want)
	}
	// 上周/下周偏移
	if got = WeekStart(at(2026, 12, 16, 15, 0), -1); !got.Equal(time.Date(2026, 12, 7, 0, 0, 0, 0, GetLocation())) {
		t.Fatalf("WeekStart(-1) = %v", got)
	}
	if got = WeekStart(at(2026, 12, 16, 15, 0), 1); !got.Equal(time.Date(2026, 12, 21, 0, 0, 0, 0, GetLocation())) {
		t.Fatalf("WeekStart(1) = %v", got)
	}
}

func TestNextWeekday(t *testing.T) {
	// 周一当天含当天
	if got := NextWeekday(at(2026, 12, 14, 8, 0), time.Monday); !got.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, GetLocation())) {
		t.Fatalf("NextWeekday(周一) = %v", got)
	}
	// 周三 → 下周一
	if got := NextWeekday(at(2026, 12, 16, 8, 0), time.Monday); !got.Equal(time.Date(2026, 12, 21, 0, 0, 0, 0, GetLocation())) {
		t.Fatalf("NextWeekday(周三) = %v", got)
	}
	// 周日 → 次日周一
	if got := NextWeekday(at(2026, 12, 20, 8, 0), time.Monday); !got.Equal(time.Date(2026, 12, 21, 0, 0, 0, 0, GetLocation())) {
		t.Fatalf("NextWeekday(周日) = %v", got)
	}
}
