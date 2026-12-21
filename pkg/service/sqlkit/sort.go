package sqlkit

import "strings"

// ParseSort 解析 "col,dir" 风格排序参数（dir 仅识别 desc，缺省升序）。
// col 是否合法仍由调用方按模型列白名单校验（见 OrderBySort）。
func ParseSort(s string) (col string, desc bool, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false, false
	}
	parts := strings.Split(s, ",")
	col = strings.TrimSpace(parts[0])
	if col == "" {
		return "", false, false
	}
	if len(parts) > 1 && strings.EqualFold(strings.TrimSpace(parts[1]), "desc") {
		desc = true
	}
	return col, desc, true
}

// OrderBySort 按 "col,dir" 排序参数对白名单列排序；参数缺失或列不在白名单时回落默认列。
// defaultCol 为空时不做任何排序。
func OrderBySort[T any](dao SelectDao[T], sort string, whitelist map[string]bool, defaultCol string, defaultDesc bool) SelectDao[T] {
	col, desc, ok := ParseSort(sort)
	if ok && whitelist[col] {
		if desc {
			return dao.OrderByDesc(col)
		}
		return dao.OrderBy(col)
	}
	if defaultCol == "" {
		return dao
	}
	if defaultDesc {
		return dao.OrderByDesc(defaultCol)
	}
	return dao.OrderBy(defaultCol)
}

// OrderByNullsLast 按 col 排序且 NULL 一律垫底（未设置截止时间等空值排最后）。
func OrderByNullsLast[T any](dao SelectDao[T], col string, desc bool) SelectDao[T] {
	expr := col + " IS NULL, " + col
	if desc {
		expr += " DESC"
	}
	return dao.OrderByExpr(expr)
}
