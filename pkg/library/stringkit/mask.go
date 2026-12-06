package stringkit

import "strings"

// MaskMiddle 中间打星：保留前 head 个与后 tail 个字符，其余按原长度替换为 *。
// head/tail 为负按 0 处理；长度不足以保留首尾时整体打星（宁可多遮，不漏原文）。
func MaskMiddle(s string, head, tail int) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	if head < 0 {
		head = 0
	}
	if tail < 0 {
		tail = 0
	}
	if len(r) <= head+tail {
		return strings.Repeat("*", len(r))
	}
	return string(r[:head]) + strings.Repeat("*", len(r)-head-tail) + string(r[len(r)-tail:])
}

// MaskPhone 手机号掩码：保留前 3 位与后 4 位，中间按原长度打星（如 138****5678）。
// 长度 <=7（不足以保留首尾）或空值时原样返回。
func MaskPhone(phone string) string {
	r := []rune(phone)
	if len(r) <= 7 {
		return phone
	}
	return string(r[:3]) + strings.Repeat("*", len(r)-7) + string(r[len(r)-4:])
}

// MaskEmail 邮箱掩码：本地部分只留首字符，其余打星（至少 3 个星），域名保留。
// 无 @ 或本地部分为空时按 MaskMiddle(s, 0, 0) 整体打星。
func MaskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		return MaskMiddle(email, 0, 0)
	}
	local, domain := email[:at], email[at:]
	r := []rune(local)
	stars := len(r) - 1
	if stars < 3 {
		stars = 3
	}
	return string(r[0]) + strings.Repeat("*", stars) + domain
}
