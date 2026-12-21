package storagekit

import "testing"

func TestSafeRel(t *testing.T) {
	if got := SafeRel("common", "private/x.txt"); got != "common/private/x.txt" {
		t.Errorf("SafeRel 正常路径 = %q", got)
	}
	bad := []string{"", " ", "../x", "a/../../x", "a\\b", "C:/x"}
	for _, name := range bad {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("SafeRel 应拒绝 %q", name)
				}
			}()
			_ = SafeRel("common", name)
		}()
	}
}
