package stringkit

import "testing"

func TestTruncateRunes(t *testing.T) {
	cases := []struct {
		in              string
		max             int
		plain, ellipsis string
	}{
		{"你好世界", 0, "", ""},
		{"你好世界", 4, "你好世界", "你好世界"},
		{"你好世界", 2, "你好", "你…"},
		{"你好世界", 1, "你", "你"},
		{"abc", 5, "abc", "abc"},
	}
	for _, c := range cases {
		if got := TruncateRunes(c.in, c.max); got != c.plain {
			t.Fatalf("TruncateRunes(%q,%d)=%q want %q", c.in, c.max, got, c.plain)
		}
		if got := TruncateRunesEllipsis(c.in, c.max); got != c.ellipsis {
			t.Fatalf("TruncateRunesEllipsis(%q,%d)=%q want %q", c.in, c.max, got, c.ellipsis)
		}
	}
}
