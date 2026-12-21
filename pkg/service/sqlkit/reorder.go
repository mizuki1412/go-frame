package sqlkit

import (
	"reflect"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

// Reorder 在 sequence 列上做拖拽排序：把 id 移到 beforeId 前 / afterId 后，
// 并把范围内的 sequence 整体重排为 1..N（事务内逐条 UPDATE）。
//
// notFoundMsg 为 id 不存在时的提示文案（空则「记录不存在」）。
// scopeWhere 可选：接收按 id 取到的对象，返回附加 WHERE 谓词（含占位符）与参数；
// 同一条谓词同时用于范围 SELECT 与逐条 UPDATE，保证两处范围一致；nil 表示全表范围。
// 模型主键为 Dao 的 pk 字段（支持 string 与 class.String）。
func Reorder[T any](dao Dao[T], id, beforeId, afterId, notFoundMsg string, scopeWhere func(*T) (string, []any)) {
	obj := dao.Select().Where("id=?", id).One()
	if obj == nil {
		if notFoundMsg == "" {
			notFoundMsg = "记录不存在"
		}
		panic(exception.New(notFoundMsg))
	}
	sel := dao.Select()
	var scopeSQL string
	var scopeArgs []any
	if scopeWhere != nil {
		scopeSQL, scopeArgs = scopeWhere(obj)
		sel = sel.Where(scopeSQL, scopeArgs...)
	}
	list := sel.OrderBy("sequence").List()
	rest := make([]*T, 0, len(list))
	for _, it := range list {
		if primaryKeyString(dao, it) != id {
			rest = append(rest, it)
		}
	}
	out := reorderInsert(rest, obj, beforeId, afterId, func(it *T) string { return primaryKeyString(dao, it) })
	tx := dao.DataSource().BeginTX()
	defer tx.Rollback()
	for i, it := range out {
		args := []any{int64(i + 1), primaryKeyString(dao, it)}
		sqlStr := "UPDATE " + dao.Table() + " SET " + dao.EscapeNames("sequence")[0] + "=? WHERE " + dao.EscapeNames("id")[0] + "=?"
		if scopeWhere != nil {
			sqlStr += " AND " + scopeSQL
			args = append(args, scopeArgs...)
		}
		if _, err := tx.Exec(sqlStr, args...); err != nil {
			panic(exception.New("排序失败: " + err.Error()))
		}
	}
	if err := tx.Commit(); err != nil {
		panic(exception.New("排序失败: " + err.Error()))
	}
}

// reorderInsert 把 obj 按锚点插入 rest（rest 不含 obj）：beforeId 前 / afterId 后，
// 锚点缺失或都为空时落到末尾。返回新切片，不修改 rest 的底层数组。
func reorderInsert[T any](rest []*T, obj *T, beforeId, afterId string, idOf func(*T) string) []*T {
	idx := len(rest)
	if beforeId != "" {
		for i, it := range rest {
			if idOf(it) == beforeId {
				idx = i
				break
			}
		}
	} else if afterId != "" {
		for i, it := range rest {
			if idOf(it) == afterId {
				idx = i + 1
				break
			}
		}
	}
	out := append(rest[:idx:idx], obj)
	out = append(out, rest[idx:]...)
	return out
}

// primaryKeyString 取模型主键的字符串值（兼容 string 与 class.String 字段）。
func primaryKeyString[T any](dao Dao[T], obj *T) string {
	if len(dao.modelMeta.allPKs) == 0 {
		panic(exception.New("sqlkit.Reorder: 模型缺少主键定义"))
	}
	v := reflect.ValueOf(obj).Elem().FieldByIndex(dao.modelMeta.allPKs[0].RStruct.Index)
	if v.Kind() == reflect.String {
		return v.String()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName("String"); f.IsValid() && f.Kind() == reflect.String {
			return f.String()
		}
	}
	panic(exception.New("sqlkit.Reorder: 主键须为 string 或 class.String"))
}
