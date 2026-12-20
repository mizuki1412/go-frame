package stringkit

import (
	"crypto/rand"
	"math/big"

	"github.com/mizuki1412/go-frame/pkg/class/exception"
)

const (
	randomDigitsCharset = "0123456789"
	randomAlnumCharset  = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// RandomDigits 生成 n 位数字随机串（可含前导 0），基于 crypto/rand。
// 用于验证码、订单号、邀请码等安全敏感场景；需要可预测的随机请用 mathkit。
func RandomDigits(n int) string {
	return RandomString(randomDigitsCharset, n)
}

// RandomAlnum 生成 n 位数字+大小写字母随机串，基于 crypto/rand。
func RandomAlnum(n int) string {
	return RandomString(randomAlnumCharset, n)
}

// RandomString 从 charset 独立均匀采样生成 n 个字符的随机串；n<=0 或 charset
// 为空返回空串。crypto/rand 不可用时 panic（不静默降级到弱随机源）。
func RandomString(charset string, n int) string {
	if n <= 0 || charset == "" {
		return ""
	}
	b := make([]byte, n)
	max := big.NewInt(int64(len(charset)))
	for i := range b {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(exception.New("stringkit: crypto/rand 不可用: " + err.Error()))
		}
		b[i] = charset[idx.Int64()]
	}
	return string(b)
}
