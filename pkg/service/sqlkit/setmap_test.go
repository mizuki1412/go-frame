package sqlkit

import (
	"strings"
	"testing"

	"github.com/mizuki1412/go-frame/pkg/class/const/sqlconst"
)

// SetMap 批量设置列：列名按方言转义，值全部参数化。
func TestUpdateSetMap(t *testing.T) {
	dao := newSqlkitDao(sqlconst.Mysql)
	sql, args := dao.Update().
		SetMap(map[string]any{"username": "u1", "pwd": "p1"}).
		Where("id=?", int64(7)).
		Sql()
	if !strings.Contains(sql, "`username` = ?") || !strings.Contains(sql, "`pwd` = ?") {
		t.Fatalf("SetMap 列名未转义或缺失: %s", sql)
	}
	if len(args) != 3 {
		t.Fatalf("参数数量错误: %v", args)
	}
	found := map[any]bool{}
	for _, a := range args {
		found[a] = true
	}
	if !found["u1"] || !found["p1"] || !found[int64(7)] {
		t.Fatalf("参数缺失: %v", args)
	}
}
