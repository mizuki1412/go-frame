package cryptokit

import "testing"

// CheckPwdWithLegacy 覆盖：bcrypt 分支不需升级；自定义存量哈希（带盐 MD5）
// 命中后标记升级；错误密码拒绝。
func TestCheckPwdWithLegacy(t *testing.T) {
	saltedMD5 := func(p string) string { return MD5(MD5(p) + "salt") }
	stored := saltedMD5("pwd-测试")

	ok, needUpgrade := CheckPwdWithLegacy("pwd-测试", stored, saltedMD5)
	if !ok || !needUpgrade {
		t.Fatalf("存量哈希应命中且待升级，ok=%v needUpgrade=%v", ok, needUpgrade)
	}
	if ok, _ := CheckPwdWithLegacy("wrong", stored, saltedMD5); ok {
		t.Errorf("错误密码不应通过自定义存量哈希校验")
	}

	bcryptHash := HashPwd("pwd-测试")
	ok, needUpgrade = CheckPwdWithLegacy("pwd-测试", bcryptHash, saltedMD5)
	if !ok || needUpgrade {
		t.Fatalf("bcrypt 应命中且不升级，ok=%v needUpgrade=%v", ok, needUpgrade)
	}
}

func TestCheckPwdDelegatesToLegacyMD5(t *testing.T) {
	// CheckPwd 与旧行为一致：无盐 MD5 命中且 NeedUpgrade 为 true
	pwd := "legacy"
	if !CheckPwd(pwd, MD5(pwd)) {
		t.Errorf("CheckPwd 应兼容无盐 MD5")
	}
	if !NeedUpgrade(MD5(pwd)) {
		t.Errorf("MD5 应判定为待升级")
	}
}
