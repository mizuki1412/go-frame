package sqlkit

import (
	"strconv"
	"time"
)

// Audit 可审计实体接口：模型实现 SetCreate/SetUpdate 后，
// 可用 FillCreate/FillUpdate 统一填充 create_man/create_time/update_man/update_time 审计列。
type Audit interface {
	SetCreate(id string, t time.Time)
	SetUpdate(id string, t time.Time)
}

// FillCreate 新建审计列填充：create/update 均填当前人、当前时间。
func FillCreate(a Audit, uid int64) {
	t := time.Now()
	a.SetCreate(auditUidString(uid), t)
	a.SetUpdate(auditUidString(uid), t)
}

// FillUpdate 更新审计列填充：只更新 update_man/update_time。
func FillUpdate(a Audit, uid int64) {
	a.SetUpdate(auditUidString(uid), time.Now())
}

func auditUidString(uid int64) string {
	if uid <= 0 {
		return ""
	}
	return strconv.FormatInt(uid, 10)
}
