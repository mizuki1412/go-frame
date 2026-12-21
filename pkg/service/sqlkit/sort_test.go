package sqlkit

import (
	"strings"
	"testing"

	"github.com/mizuki1412/go-frame/pkg/class"
	"github.com/mizuki1412/go-frame/pkg/class/const/sqlconst"
)

func TestParseSort(t *testing.T) {
	cases := []struct {
		in   string
		col  string
		desc bool
		ok   bool
	}{
		{"", "", false, false},
		{"name", "name", false, true},
		{"name,desc", "name", true, true},
		{" name , DESC ", "name", true, true},
		{"name,asc", "name", false, true},
		{",desc", "", false, false},
	}
	for _, c := range cases {
		col, desc, ok := ParseSort(c.in)
		if col != c.col || desc != c.desc || ok != c.ok {
			t.Errorf("ParseSort(%q) = (%q,%v,%v), want (%q,%v,%v)", c.in, col, desc, ok, c.col, c.desc, c.ok)
		}
	}
}

func TestOrderBySort(t *testing.T) {
	dao := newSqlkitDao(sqlconst.Mysql)
	wl := map[string]bool{"name": true, "create_time": true}

	sql, _ := OrderBySort(dao.Select(), "name,desc", wl, "create_time", true).Sql()
	if !strings.Contains(sql, "ORDER BY `name` DESC") {
		t.Fatalf("白名单列未按其方向排序: %s", sql)
	}
	sql, _ = OrderBySort(dao.Select(), "name", wl, "create_time", true).Sql()
	if !strings.Contains(sql, "ORDER BY `name`") || strings.Contains(sql, "`name` DESC") {
		t.Fatalf("默认升序错误: %s", sql)
	}
	sql, _ = OrderBySort(dao.Select(), "pwd,desc", wl, "create_time", true).Sql()
	if !strings.Contains(sql, "ORDER BY `create_time` DESC") {
		t.Fatalf("不在白名单应回落默认排序: %s", sql)
	}
	sql, _ = OrderBySort(dao.Select(), "", wl, "create_time", true).Sql()
	if !strings.Contains(sql, "ORDER BY `create_time` DESC") {
		t.Fatalf("空排序应回落默认排序: %s", sql)
	}
}

func TestOrderByNullsLast(t *testing.T) {
	dao := newSqlkitDao(sqlconst.Mysql)
	sql, _ := OrderByNullsLast(dao.Select(), "end_at", true).Sql()
	if !strings.Contains(sql, "ORDER BY end_at IS NULL, end_at DESC") {
		t.Fatalf("NULL 垫底降序表达式错误: %s", sql)
	}
	sql, _ = OrderByNullsLast(dao.Select(), "end_at", false).Sql()
	if !strings.Contains(sql, "ORDER BY end_at IS NULL, end_at") || strings.Contains(sql, "end_at DESC") {
		t.Fatalf("NULL 垫底升序表达式错误: %s", sql)
	}
}

type reorderTestItem struct {
	Id       string `db:"id" pk:"true" table:"reorder_test_item"`
	Pid      string `db:"pid"`
	Sequence int64  `db:"sequence"`
}

func TestReorderInsert(t *testing.T) {
	item := func(id string) *reorderTestItem { return &reorderTestItem{Id: id} }
	idOf := func(it *reorderTestItem) string { return it.Id }
	rest := []*reorderTestItem{item("a"), item("b"), item("c")}
	obj := item("x")

	ids := func(list []*reorderTestItem) string {
		s := ""
		for _, it := range list {
			s += it.Id
		}
		return s
	}
	if got := ids(reorderInsert(rest, obj, "b", "", idOf)); got != "axbc" {
		t.Errorf("before 锚点落位错误: %s", got)
	}
	if got := ids(reorderInsert(rest, obj, "", "b", idOf)); got != "abxc" {
		t.Errorf("after 锚点落位错误: %s", got)
	}
	if got := ids(reorderInsert(rest, obj, "", "", idOf)); got != "abcx" {
		t.Errorf("无锚点应落末尾: %s", got)
	}
	if got := ids(reorderInsert(rest, obj, "nope", "", idOf)); got != "abcx" {
		t.Errorf("锚点缺失应落末尾: %s", got)
	}
	if ids(rest) != "abc" {
		t.Errorf("reorderInsert 不应修改原切片: %s", ids(rest))
	}
}

type reorderPkModel struct {
	Id class.String `db:"id" pk:"true" table:"reorder_pk_model"`
}

func TestPrimaryKeyString(t *testing.T) {
	dao := Dao[reorderPkModel]{}
	dao.dataSource = &DataSource{Driver: sqlconst.Mysql}
	dao.modelMeta = dao.modelMeta.init(reorderPkModel{}, dao.dataSource)
	obj := &reorderPkModel{Id: class.NewString("abc")}
	if got := primaryKeyString(dao, obj); got != "abc" {
		t.Errorf("primaryKeyString = %q, want abc", got)
	}
}
