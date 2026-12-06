package cmdkit

import (
	"strings"
	"unicode"

	xwidth "golang.org/x/text/width"
)

// displayWidth 字符串在等宽终端下占用的列数：东亚宽/全角字符 2 列，
// 组合符/格式符 0 列，其余 1 列。
// 说明：emoji 与部分歧义字符（如 █ … ✓）按 1 列估算——足够对齐中英混排标题。
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeDisplayWidth(r)
	}
	return n
}

// runeDisplayWidth 单字符显示宽度。
func runeDisplayWidth(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	switch xwidth.LookupRune(r).Kind() {
	case xwidth.EastAsianWide, xwidth.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}

// truncateWidth 按显示宽度截断 s；超宽时以 "…" 结尾，结果宽度不超过 w。
func truncateWidth(s string, w int) string {
	if w <= 0 || displayWidth(s) <= w {
		return s
	}
	var b strings.Builder
	cur := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if cur+rw > w-1 { // 预留 1 列给省略号
			break
		}
		b.WriteRune(r)
		cur += rw
	}
	return b.String() + "…"
}

// padWidth 右侧补空格到显示宽度 w；已超宽时原样返回。
func padWidth(s string, w int) string {
	if n := w - displayWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// padLeftWidth 左侧补空格到显示宽度 w（数字列右对齐）；已超宽时原样返回。
func padLeftWidth(s string, w int) string {
	if n := w - displayWidth(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}
