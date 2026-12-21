package cryptokit

import (
	"regexp"
	"testing"
)

var uuid32Rx = regexp.MustCompile(`^[0-9a-f]{12}4[0-9a-f]{3}[89ab][0-9a-f]{15}$`)

func TestUUID32(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := UUID32()
		if len(id) != 32 || !uuid32Rx.MatchString(id) {
			t.Fatalf("UUID32 格式错误: %q", id)
		}
		if seen[id] {
			t.Fatalf("UUID32 重复: %q", id)
		}
		seen[id] = true
	}
}
