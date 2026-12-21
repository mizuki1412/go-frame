package seqkit

import (
	"testing"
	"time"
)

func TestDailyHelpers(t *testing.T) {
	tm := time.Date(2026, 11, 21, 10, 0, 0, 0, time.Local)
	if got := dailyBucket("work_item", tm); got != "work_item:20261121" {
		t.Errorf("dailyBucket = %q", got)
	}
	if got := dailyCode(tm, 3, 7); got != "261121007" {
		t.Errorf("dailyCode = %q", got)
	}
	if got := dailyCode(tm, 3, 1234); got != "2611211234" {
		t.Errorf("超宽应自然扩位: %q", got)
	}
}
