package migratekit

import (
	"strings"
	"testing"
)

func TestSplitSQL(t *testing.T) {
	script := "-- 注释；带分号\n" +
		"CREATE TABLE `a;b` (id int);\n" +
		"INSERT INTO t VALUES ('x;y', 'it\\'s');\n" +
		"SELECT \"a;b\" FROM t; -- 尾注释\n"
	got := SplitSQL(script)
	if len(got) != 3 {
		t.Fatalf("语句条数 = %d, want 3: %#v", len(got), got)
	}
	if !strings.Contains(got[0], "`a;b`") {
		t.Errorf("反引号内分号不应切分: %s", got[0])
	}
	if !strings.Contains(got[1], "'x;y'") || !strings.Contains(got[1], "it\\'s") {
		t.Errorf("字符串内分号/转义不应切分: %s", got[1])
	}
	if got[2] != `SELECT "a;b" FROM t` {
		t.Errorf("双引号内分号不应切分: %q", got[2])
	}

	if out := SplitSQL("INSERT INTO t VALUES ('a''b;c')"); len(out) != 1 {
		t.Errorf("'' 连写转义不应切分: %#v", out)
	}
	if out := SplitSQL("  -- only comment\n"); len(out) != 0 {
		t.Errorf("纯注释不应产出语句: %#v", out)
	}
}
