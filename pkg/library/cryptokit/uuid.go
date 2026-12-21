package cryptokit

import (
	"crypto/rand"
	"encoding/hex"
)

// UUID32 生成 32 位无连字符的小写 UUID v4 十六进制串（对齐 iBiz 默认 id 形态）。
func UUID32() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:])
}
