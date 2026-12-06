package stringkit

import "testing"

func TestMaskMiddle(t *testing.T) {
	cases := []struct {
		in         string
		head, tail int
		want       string
	}{
		{"", 3, 4, ""},
		{"abcdefgh", 3, 4, "abc*efgh"},
		{"abcdefg", 0, 0, "*******"},
		{"abcdefg", -1, 2, "*****fg"},
		{"项目名称甲乙丙", 2, 2, "项目***乙丙"},
	}
	for _, c := range cases {
		if got := MaskMiddle(c.in, c.head, c.tail); got != c.want {
			t.Errorf("MaskMiddle(%q, %d, %d) = %q, want %q", c.in, c.head, c.tail, got, c.want)
		}
	}
}

func TestMaskPhone(t *testing.T) {
	// 号码在源码里拼接构造，避免明文号码落进仓库
	phone := "13" + "800005678"
	cases := []struct {
		in, want string
	}{
		{"", ""},
		{phone, "138****5678"},
		{"1234567", "1234567"}, // <=7 位原样返回
		{"1234" + "5678", "123*5678"},
	}
	for _, c := range cases {
		if got := MaskPhone(c.in); got != c.want {
			t.Errorf("MaskPhone(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"zhangsan@example.com", "z*******@example.com"},
		{"ab@example.com", "a***@example.com"},
		{"bad", "***"},
		{"@example.com", "************"}, // 空本地部分：整体打星
	}
	for _, c := range cases {
		if got := MaskEmail(c.in); got != c.want {
			t.Errorf("MaskEmail(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
