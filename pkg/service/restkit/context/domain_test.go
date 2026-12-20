package context

import "testing"

func TestDomain(t *testing.T) {
	ctx := newTestContext(t, "GET", "http://example.com/x", "", "")
	if got := ctx.Domain(); got != "http://example.com" {
		t.Fatalf("Domain = %q, want http://example.com", got)
	}

	// 反向代理终结 TLS：以 X-Forwarded-Proto 为准（大小写不敏感）
	ctx.Request.Header.Set("X-Forwarded-Proto", "HTTPS")
	if got := ctx.Domain(); got != "https://example.com" {
		t.Fatalf("代理下 Domain = %q, want https://example.com", got)
	}
}
