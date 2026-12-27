package stringkit

import "unicode/utf8"

// TruncateRunes 按字符（rune）截断到最多 max 个字符，不追加省略号；max<=0 返回空串。
// 用于限制问题长度、检索 query、片段摘要等中文文本，避免按字节截断切坏 UTF-8。
func TruncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// TruncateRunesEllipsis 超长时截断并以 "…" 结尾（"…" 占一个字符位）；max<=0 返回空串。
func TruncateRunesEllipsis(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	if max == 1 {
		return string([]rune(s)[:1])
	}
	return string([]rune(s)[:max-1]) + "…"
}
