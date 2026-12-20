package stringkit

import "testing"

func TestRandomDigits(t *testing.T) {
	s := RandomDigits(6)
	if len(s) != 6 {
		t.Fatalf("RandomDigits(6) 长度应为 6，got %q", s)
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			t.Fatalf("RandomDigits 出现非数字字符: %q", s)
		}
	}
	if RandomDigits(0) != "" || RandomDigits(-1) != "" {
		t.Errorf("n<=0 应返回空串")
	}
	// 32 位数字两次完全相同的概率可忽略
	if RandomDigits(32) == RandomDigits(32) {
		t.Errorf("两次 RandomDigits(32) 不应相同")
	}
}

func TestRandomAlnum(t *testing.T) {
	s := RandomAlnum(16)
	if len(s) != 16 {
		t.Fatalf("RandomAlnum(16) 长度应为 16，got %q", s)
	}
	if !matchCharset(s, randomAlnumCharset) {
		t.Fatalf("RandomAlnum 出现非法字符: %q", s)
	}
}

func TestRandomString(t *testing.T) {
	if RandomString("", 8) != "" || RandomString("ab", 0) != "" {
		t.Errorf("空字符集或 n<=0 应返回空串")
	}
	s := RandomString("ab", 20)
	if !matchCharset(s, "ab") {
		t.Fatalf("RandomString 超出字符集: %q", s)
	}
}

func matchCharset(s, charset string) bool {
	set := make(map[rune]struct{}, len(charset))
	for _, c := range charset {
		set[c] = struct{}{}
	}
	for _, c := range s {
		if _, ok := set[c]; !ok {
			return false
		}
	}
	return true
}
