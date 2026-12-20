package regexkit

import "testing"

func TestIsPhone(t *testing.T) {
	valid := []string{"13800138000", "16612345678", "19912345678", "14712345678"}
	for _, p := range valid {
		if !IsPhone(p) {
			t.Errorf("IsPhone(%q) 应为 true", p)
		}
	}
	invalid := []string{"", "1380013800", "138001380001", "12800138000", "23800138000", "1380013800a"}
	for _, p := range invalid {
		if IsPhone(p) {
			t.Errorf("IsPhone(%q) 应为 false", p)
		}
	}
}
