package regexkit

import "regexp"

// IsPhone 中国大陆手机号：1 开头、第二位 3-9、共 11 位。
// 旧规则 1[34578] 会漏掉 166/19x 等号段，已按现行号段收紧。
func IsPhone(val string) bool {
	ok, _ := regexp.Match("^1[3-9]\\d{9}$", []byte(val))
	return ok
}

func IsIP(val string) bool {
	ok, _ := regexp.Match("^((2(5[0-5]|[0-4]\\d))|[0-1]?\\d{1,2})(\\.((2(5[0-5]|[0-4]\\d))|[0-1]?\\d{1,2})){3}$", []byte(val))
	return ok
}
