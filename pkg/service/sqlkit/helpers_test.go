package sqlkit

import "testing"

func TestNormalizePage(t *testing.T) {
	cases := []struct {
		page, size, wantPage, wantSize uint64
	}{
		{0, 0, 1, DefaultPageSize},
		{0, 20, 1, 20},
		{3, 0, 3, DefaultPageSize},
		{3, 50, 3, 50},
		{1, DefaultMaxPageSize, 1, DefaultMaxPageSize},
		{1, DefaultMaxPageSize + 1, 1, DefaultMaxPageSize},
		{1, ^uint64(0), 1, DefaultMaxPageSize},
	}
	for _, c := range cases {
		page, size := NormalizePage(c.page, c.size)
		if page != c.wantPage || size != c.wantSize {
			t.Errorf("NormalizePage(%d, %d) = (%d, %d), want (%d, %d)", c.page, c.size, page, size, c.wantPage, c.wantSize)
		}
	}
	// 自定义上限；上限 0 回落默认值
	if _, size := NormalizePageMax(1, 500, 100); size != 100 {
		t.Errorf("NormalizePageMax 上限 100 应截断，实际 %d", size)
	}
	if _, size := NormalizePageMax(1, 50, 0); size != 50 {
		t.Errorf("NormalizePageMax 上限 0 应回落默认上限，实际 %d", size)
	}
}

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{
		"":         "",
		"abc":      "abc",
		"%":        `\%`,
		"_":        `\_`,
		`\`:        `\\`,
		"a%b_c":    `a\%b\_c`,
		`100%完成`:   `100\%完成`,
		`C:\tmp\%`: `C:\\tmp\\\%`,
		`\\%`:      `\\\\\%`,
	}
	for in, want := range cases {
		if got := EscapeLike(in); got != want {
			t.Errorf("EscapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}
